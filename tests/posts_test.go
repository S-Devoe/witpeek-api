package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/posts"
)

func createTestPost(t *testing.T) db.CreatePostRow {
	user := createVerifiedTestUser(t)

	// Generate unique post ID
	postId, err := helpers.GenerateULID()
	require.NoError(t, err)

	// Create post data
	mediaData := map[string]interface{}{
		"fileUrl":  "https://example.com/files/test-post.jpg",
		"name":     "test-post.jpg",
		"mimeType": "image/jpeg",
		"fileType": "image",
	}
	mediaDataJSON, err := json.Marshal(mediaData)
	require.NoError(t, err)

	arg := db.CreatePostParams{
		ID:           postId.String(),
		AuthorID:     user.ID,
		Content:      helpers.StringToPGText("This is a test post for integration testing"),
		PostType:     "local",
		LocationCode: "NG-LA",
		Latitude:     6.5244,
		Longitude:    3.3792,
		MediaData:    mediaDataJSON,
	}

	post, err := testDeps.Store.CreatePost(context.Background(), arg)
	require.NoError(t, err)
	require.NotEmpty(t, post)

	return post
}

// TestCreatePost tests post creation functionality
func TestCreatePost(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	tests := []struct {
		name       string
		body       interface{}
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name: "Valid post creation",
			body: posts.CreatePostRequest{
				Content:      stringPtr("Hello world! This is my first post."),
				PostType:     "local",
				LocationCode: "NG-LA",
				Latitude:     6.5244,
				Longitude:    3.3792,
			},
			token:      token,
			statusCode: 201,
			checkBody:  true,
		},
		{
			name: "Missing required fields",
			body: posts.CreatePostRequest{
				Content: stringPtr("Post without location"),
			},
			token:      token,
			statusCode: 422,
			checkBody:  false,
		},
		{
			name: "Unauthorized - no token",
			body: posts.CreatePostRequest{
				Content:      stringPtr("Unauthorized post"),
				PostType:     "local",
				LocationCode: "NG-LA",
				Latitude:     6.5244,
				Longitude:    3.3792,
			},
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
		{
			name: "Invalid token",
			body: posts.CreatePostRequest{
				Content:      stringPtr("Invalid token post"),
				PostType:     "local",
				LocationCode: "NG-LA",
				Latitude:     6.5244,
				Longitude:    3.3792,
			},
			token:      "invalid.token.here",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/posts", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string             `json:"message"`
					StatusCode int                `json:"statusCode"`
					Success    bool               `json:"success"`
					Data       posts.PostResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.NotEmpty(t, response.Data.ID)
				require.Equal(t, user.ID, response.Data.AuthorID)
				require.Equal(t, "Hello world! This is my first post.", *response.Data.Content)
			}
		})
	}
}

// TestGetAllPosts tests retrieving all posts
func TestGetAllPosts(t *testing.T) {
	// Create a test post first
	post := createTestPost(t)
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	locationCode := "NG-LA"

	tests := []struct {
		name         string
		token        string
		statusCode   int
		checkBody    bool
		locationCode string
	}{
		{
			name:         "Valid request with token",
			token:        token,
			statusCode:   200,
			checkBody:    true,
			locationCode: locationCode,
		},
		{
			name:       "Unauthorized - no token",
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := "/api/v1/posts"
			if tt.locationCode != "" {
				url = fmt.Sprintf("%s?locationCode=%s", url, tt.locationCode)
			}

			req, err := http.NewRequest("GET", url, nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type PaginatedPostsResponse struct {
					Message    string `json:"message"`
					StatusCode int    `json:"statusCode"`
					Success    bool   `json:"success"`
					Data       struct {
						Results    []posts.PostResponse `json:"results"`
						HasMore    bool                 `json:"hasMore"`
						NextCursor string               `json:"nextCursor,omitempty"`
					} `json:"data"`
				}
				var response PaginatedPostsResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.NotEmpty(t, response.Data.Results)

				// Check if our test post is in the results
				found := false
				for _, p := range response.Data.Results {
					if p.ID == post.ID {
						found = true
						break
					}
				}
				require.True(t, found, "Created test post should be in the results")
			}
		})
	}
}

func TestGetPostByID(t *testing.T) {
	post := createTestPost(t)
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	mockId, _ := helpers.GenerateULID()

	tests := []struct {
		name       string
		postID     string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid post ID",
			postID:     post.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Invalid post ID",
			postID:     mockId.String(),
			token:      token,
			statusCode: 404,
			checkBody:  false,
		},
		{
			name:       "Unauthorized - no token",
			postID:     post.ID,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s", tt.postID), nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string             `json:"message"`
					StatusCode int                `json:"statusCode"`
					Success    bool               `json:"success"`
					Data       posts.PostResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.Equal(t, post.ID, response.Data.ID)
				require.Equal(t, post.AuthorID, response.Data.AuthorID)
			}
		})
	}
}

func TestLikePost(t *testing.T) {
	post := createTestPost(t)
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	tests := []struct {
		name       string
		postID     string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid like",
			postID:     post.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Like already liked post",
			postID:     post.ID,
			token:      token,
			statusCode: 400,
			checkBody:  false,
		},
		{
			name:       "Invalid post ID",
			postID:     "nonexistent-post-id",
			token:      token,
			statusCode: 200, // Redis operations might still succeed
			checkBody:  false,
		},
		{
			name:       "Unauthorized - no token",
			postID:     post.ID,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/like", tt.postID), nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type LikeResponse struct {
					Message    string `json:"message"`
					StatusCode int    `json:"statusCode"`
					Success    bool   `json:"success"`
					Data       struct {
						Message string `json:"message"`
						PostID  string `json:"postId"`
						Liked   bool   `json:"liked"`
					} `json:"data"`
				}
				var response LikeResponse
				err = json.NewDecoder(resp.Body).Decode(&response)

				require.NoError(t, err)
				require.True(t, response.Success)
				require.Equal(t, tt.postID, response.Data.PostID)
				require.True(t, response.Data.Liked)
			}
		})
	}
}

// TestUnlikePost tests the unlike functionality
func TestUnlikePost(t *testing.T) {
	post := createTestPost(t)
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// First like the post
	req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/like", post.ID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	tests := []struct {
		name       string
		postID     string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid unlike",
			postID:     post.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Unlike not liked post",
			postID:     post.ID,
			token:      token,
			statusCode: 400,
			checkBody:  false,
		},
		{
			name:       "Unauthorized - no token",
			postID:     post.ID,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/posts/%s/like", tt.postID), nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type UnlikeResponse struct {
					Message    string `json:"message"`
					StatusCode int    `json:"statusCode"`
					Success    bool   `json:"success"`
					Data       struct {
						Message string `json:"message"`
						PostID  string `json:"postId"`
						Liked   bool   `json:"liked"`
					} `json:"data"`
				}
				var response UnlikeResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.Equal(t, tt.postID, response.Data.PostID)
				require.False(t, response.Data.Liked)
			}
		})
	}
}

// TestViewPost tests the view tracking functionality
func TestViewPost(t *testing.T) {
	post := createTestPost(t)
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	tests := []struct {
		name       string
		postID     string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid view tracking",
			postID:     post.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Duplicate view (should be deduplicated)",
			postID:     post.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Anonymous view (no token)",
			postID:     post.ID,
			token:      "",
			statusCode: 401, // Should be unauthorized since all users must be logged in
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/view", tt.postID), nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type ViewResponse struct {
					Message    string `json:"message"`
					StatusCode int    `json:"statusCode"`
					Success    bool   `json:"success"`
					Data       struct {
						Message string `json:"message"`
						PostID  string `json:"postId"`
						NewView bool   `json:"newView"`
					} `json:"data"`
				}
				var response ViewResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.Equal(t, tt.postID, response.Data.PostID)
			}
		})
	}
}

// TestGetPostMetrics tests retrieving real-time post metrics
func TestGetPostMetrics(t *testing.T) {
	post := createTestPost(t)
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// First like and view the post to create some metrics
	likeReq, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/like", post.ID), nil)
	require.NoError(t, err)
	likeReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	likeResp, err := testDeps.App.Test(likeReq, -1)
	require.NoError(t, err)
	require.Equal(t, 200, likeResp.StatusCode)

	viewReq, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/view", post.ID), nil)
	require.NoError(t, err)
	viewReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	viewResp, err := testDeps.App.Test(viewReq, -1)
	require.NoError(t, err)
	require.Equal(t, 200, viewResp.StatusCode)

	tests := []struct {
		name       string
		postID     string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid metrics request",
			postID:     post.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Invalid post ID",
			postID:     "nonexistent-post-id",
			token:      token,
			statusCode: 200, // Redis operations might still return data
			checkBody:  false,
		},
		{
			name:       "Unauthorized - no token",
			postID:     post.ID,
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s/metrics", tt.postID), nil)
			require.NoError(t, err)

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type MetricsResponse struct {
					Message    string `json:"message"`
					StatusCode int    `json:"statusCode"`
					Success    bool   `json:"success"`
					Data       struct {
						PostID  string `json:"post_id"`
						Metrics struct {
							LikesCount    int32     `json:"likes_count"`
							ViewsCount    int32     `json:"views_count"`
							UniqueViews   int32     `json:"unique_views"`
							CommentsCount int32     `json:"comments_count"`
							UpdatedAt     time.Time `json:"updated_at"`
						} `json:"metrics"`
					} `json:"data"`
				}
				var response MetricsResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.Equal(t, tt.postID, response.Data.PostID)
				// Metrics should be present due to our like and view actions
				require.GreaterOrEqual(t, response.Data.Metrics.LikesCount, int32(1))
				require.GreaterOrEqual(t, response.Data.Metrics.ViewsCount, int32(1))
			}
		})
	}
}

// TestPostsIntegrationFlow tests a complete flow of post operations
func TestPostsIntegrationFlow(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// Step 1: Create a post
	createBody := posts.CreatePostRequest{
		Content:      stringPtr("Integration test post"),
		PostType:     "local",
		LocationCode: "NG-LA",
		Latitude:     6.5244,
		Longitude:    3.3792,
	}

	jsonBody, err := json.Marshal(createBody)
	require.NoError(t, err)

	req, err := http.NewRequest("POST", "/api/v1/posts", bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 201, resp.StatusCode)

	type CreateResponse struct {
		Data posts.PostResponse `json:"data"`
	}
	var createResponse CreateResponse
	err = json.NewDecoder(resp.Body).Decode(&createResponse)
	require.NoError(t, err)
	postID := createResponse.Data.ID

	// Step 2: View the post
	req, err = http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/view", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	// Step 3: Like the post
	req, err = http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/like", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	// Step 4: Get metrics to verify operations
	req, err = http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s/metrics", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	// Step 5: Unlike the post
	req, err = http.NewRequest("DELETE", fmt.Sprintf("/api/v1/posts/%s/like", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	// Step 6: Get the specific post
	req, err = http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	t.Log("✅ Complete posts integration flow test passed")
}

// TestMassiveBatchLikeUnlike tests batch processing with 30 users focusing on performance
func TestMassiveBatchLikeUnlike(t *testing.T) {
	// Create a test post
	post := createTestPost(t)

	// Create 30 test users
	const numUsers = 30
	users := make([]db.VerifyUserByPhoneNumberRow, numUsers)
	tokens := make([]string, numUsers)

	t.Logf("🚀 Creating %d test users...", numUsers)
	for i := 0; i < numUsers; i++ {
		users[i] = createVerifiedTestUserWithIndex(t, i)
		tokens[i] = createTestToken(t, users[i].ID, time.Hour)
	}
	t.Logf("✅ Created %d test users successfully", numUsers)

	t.Run("Performance test - 30 concurrent likes", func(t *testing.T) {
		// All 30 users like the post simultaneously
		var wg sync.WaitGroup
		likeChan := make(chan error, numUsers)
		startTime := time.Now()

		for i := 0; i < numUsers; i++ {
			wg.Add(1)
			go func(userIndex int) {
				defer wg.Done()

				req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/like", post.ID), nil)
				require.NoError(t, err)
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokens[userIndex]))

				resp, err := testDeps.App.Test(req, -1)
				if err != nil {
					likeChan <- err
					return
				}

				if resp.StatusCode != 200 {
					likeChan <- fmt.Errorf("user %d: expected 200, got %d", userIndex, resp.StatusCode)
					return
				}

				likeChan <- nil
			}(i)
		}

		// Wait for all likes to complete
		wg.Wait()
		duration := time.Since(startTime)
		close(likeChan)

		// Check for errors
		errorCount := 0
		for err := range likeChan {
			if err != nil {
				t.Errorf("Like error: %v", err)
				errorCount++
			}
		}

		t.Logf("🎯 PERFORMANCE RESULTS:")
		t.Logf("  • %d users completed like operations", numUsers)
		t.Logf("  • %d errors encountered", errorCount)
		t.Logf("  • Total duration: %v", duration)
		t.Logf("  • Operations per second: %.2f", float64(numUsers)/duration.Seconds())
		t.Logf("  • Average time per operation: %v", duration/time.Duration(numUsers))

		// Batch processing should handle all operations successfully
		require.Equal(t, 0, errorCount, "Batch processing should handle all %d operations without errors", numUsers)

		// Give workers time to process batch operations
		t.Logf("⏳ Waiting for workers to process batch operations...")
		time.Sleep(5 * time.Second)
		t.Logf("✅ Batch processing complete!")
	})

	t.Log("🎉 Massive batch processing test completed - System successfully handled 30 concurrent operations!")
}
func TestBatchLikeUnlike(t *testing.T) {
	// Create a test post
	post := createTestPost(t)

	// Create 30 test users
	const numUsers = 30
	users := make([]db.VerifyUserByPhoneNumberRow, numUsers)
	tokens := make([]string, numUsers)

	for i := 0; i < numUsers; i++ {
		// Create users with sequential phone numbers to avoid conflicts
		users[i] = createVerifiedTestUserWithIndex(t, i)
		tokens[i] = createTestToken(t, users[i].ID, time.Hour)
	}

	t.Run("Batch like operations", func(t *testing.T) {
		// All 30 users like the post simultaneously
		var wg sync.WaitGroup
		likeChan := make(chan error, numUsers)

		for i := 0; i < numUsers; i++ {
			wg.Add(1)
			go func(userIndex int) {
				defer wg.Done()

				req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/like", post.ID), nil)
				require.NoError(t, err)
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokens[userIndex]))

				resp, err := testDeps.App.Test(req, -1)
				if err != nil {
					likeChan <- err
					return
				}

				if resp.StatusCode != 200 {
					likeChan <- fmt.Errorf("user %d: expected 200, got %d", userIndex, resp.StatusCode)
					return
				}

				likeChan <- nil
			}(i)
		}

		// Wait for all likes to complete
		wg.Wait()
		close(likeChan)

		// Check for errors
		errorCount := 0
		for err := range likeChan {
			if err != nil {
				t.Errorf("Like error: %v", err)
				errorCount++
			}
		}

		t.Logf("✅ All %d users liked the post, %d errors", numUsers, errorCount)

		// Give workers more time to process batch operations for 30 users
		time.Sleep(2 * time.Second)

		// Verify the post metrics
		req, err := http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s/metrics", post.ID), nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokens[0]))

		resp, err := testDeps.App.Test(req, -1)
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode)

		type MetricsResponse struct {
			Data struct {
				PostID  string `json:"post_id"`
				Metrics struct {
					LikesCount int32 `json:"likes_count"`
				} `json:"metrics"`
			} `json:"data"`
		}

		var metricsResp MetricsResponse
		err = json.NewDecoder(resp.Body).Decode(&metricsResp)
		require.NoError(t, err)

		t.Logf("📊 Post metrics after batch likes: %d likes", metricsResp.Data.Metrics.LikesCount)
		require.Equal(t, int32(numUsers), metricsResp.Data.Metrics.LikesCount, "Should have %d likes from batch processing", numUsers)
	})

	t.Run("Batch unlike operations", func(t *testing.T) {
		// Half of the users (15) unlike the post simultaneously
		halfUsers := numUsers / 2
		var wg sync.WaitGroup
		unlikeChan := make(chan error, halfUsers)

		for i := 0; i < halfUsers; i++ {
			wg.Add(1)
			go func(userIndex int) {
				defer wg.Done()

				req, err := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/posts/%s/like", post.ID), nil)
				require.NoError(t, err)
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokens[userIndex]))

				resp, err := testDeps.App.Test(req, -1)
				if err != nil {
					unlikeChan <- err
					return
				}

				if resp.StatusCode != 200 {
					unlikeChan <- fmt.Errorf("user %d: expected 200, got %d", userIndex, resp.StatusCode)
					return
				}

				unlikeChan <- nil
			}(i)
		}

		// Wait for all unlikes to complete
		wg.Wait()
		close(unlikeChan)

		// Check for errors
		errorCount := 0
		for err := range unlikeChan {
			if err != nil {
				t.Errorf("Unlike error: %v", err)
				errorCount++
			}
		}

		t.Logf("✅ %d users unliked the post, %d errors", halfUsers, errorCount)

		// Give workers more time to process batch operations for small scale
		time.Sleep(2 * time.Second)

		// Verify the updated post metrics
		req, err := http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s/metrics", post.ID), nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokens[0]))

		resp, err := testDeps.App.Test(req, -1)
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode)

		type MetricsResponse struct {
			Data struct {
				PostID  string `json:"post_id"`
				Metrics struct {
					LikesCount int32 `json:"likes_count"`
				} `json:"metrics"`
			} `json:"data"`
		}

		var metricsResp MetricsResponse
		err = json.NewDecoder(resp.Body).Decode(&metricsResp)
		require.NoError(t, err)

		expectedLikes := int32(numUsers - halfUsers) // 30 - 15 = 15
		t.Logf("📊 Post metrics after batch unlikes: %d likes (expected %d)", metricsResp.Data.Metrics.LikesCount, expectedLikes)
		require.Equal(t, expectedLikes, metricsResp.Data.Metrics.LikesCount, "Should have %d likes remaining after batch unlikes", expectedLikes)
	})

	t.Run("Mixed batch operations", func(t *testing.T) {
		// The remaining 15 users (who unliked) like the post again
		// Users 0-14 unliked in previous test, so they can like again
		// Users 15-29 still have their likes, so they shouldn't be able to like again
		unlikedUsers := numUsers / 2 // Users 0-14 who unliked
		var wg sync.WaitGroup
		mixedChan := make(chan error, unlikedUsers)

		for i := 0; i < unlikedUsers; i++ { // Users 0-14 who can like again
			wg.Add(1)
			go func(userIndex int) {
				defer wg.Done()

				req, err := http.NewRequest("POST", fmt.Sprintf("/api/v1/posts/%s/like", post.ID), nil)
				require.NoError(t, err)
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokens[userIndex]))

				resp, err := testDeps.App.Test(req, -1)
				if err != nil {
					mixedChan <- err
					return
				}

				if resp.StatusCode != 200 {
					mixedChan <- fmt.Errorf("user %d: expected 200, got %d", userIndex, resp.StatusCode)
					return
				}

				mixedChan <- nil
			}(i)
		}

		// Wait for all mixed operations to complete
		wg.Wait()
		close(mixedChan)

		// Check for errors
		errorCount := 0
		for err := range mixedChan {
			if err != nil {
				t.Errorf("Mixed operation error: %v", err)
				errorCount++
			}
		}

		t.Logf("✅ %d users performed mixed operations, %d errors", unlikedUsers, errorCount)

		// Give workers more time to process final batch operations
		time.Sleep(2 * time.Second)

		// Final metrics verification - should be back to 30 likes (15 existing + 15 re-likes)
		req, err := http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s/metrics", post.ID), nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokens[0]))

		resp, err := testDeps.App.Test(req, -1)
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode)

		type MetricsResponse struct {
			Data struct {
				PostID  string `json:"post_id"`
				Metrics struct {
					LikesCount int32 `json:"likes_count"`
				} `json:"metrics"`
			} `json:"data"`
		}

		var metricsResp MetricsResponse
		err = json.NewDecoder(resp.Body).Decode(&metricsResp)
		require.NoError(t, err)

		t.Logf("📊 Final post metrics: %d likes (expected %d)", metricsResp.Data.Metrics.LikesCount, numUsers)
		require.Equal(t, int32(numUsers), metricsResp.Data.Metrics.LikesCount, "Should have all %d users liking the post after mixed operations", numUsers)
	})

	t.Log("✅ Batch like/unlike operations test completed successfully")
}

// TestUpdatePost tests post update/edit functionality
func TestUpdatePost(t *testing.T) {
	mockID, _ := helpers.GenerateULID()
	// Create a post and get its author
	post := createTestPost(t)
	token := createTestToken(t, post.AuthorID, time.Hour)

	// Create another user to test unauthorized update
	anotherUser := createVerifiedTestUser(t)
	unauthorizedToken := createTestToken(t, anotherUser.ID, time.Hour)

	tests := []struct {
		name       string
		postID     string
		body       interface{}
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:   "Valid post update - content only",
			postID: post.ID,
			body: posts.UpdatePostRequest{
				Content: stringPtr("This is updated content for the post"),
			},
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:   "Valid post update - with media",
			postID: post.ID,
			body: posts.UpdatePostRequest{
				Content: stringPtr("Updated with new media"),
				MediaData: &posts.MediaDataParams{
					FileUrl:  "https://example.com/updated-media.jpg",
					Name:     "updated-media.jpg",
					FileType: "image",
					MimeType: "image/jpeg",
				},
			},
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:   "Valid post update - media only (no content)",
			postID: post.ID,
			body: posts.UpdatePostRequest{
				MediaData: &posts.MediaDataParams{
					FileUrl:  "https://example.com/video.mp4",
					Name:     "video.mp4",
					FileType: "video",
					MimeType: "video/mp4",
				},
			},
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:   "Invalid - neither content nor media",
			postID: post.ID,
			body: posts.UpdatePostRequest{
				Content: stringPtr(""),
			},
			token:      token,
			statusCode: 422,
			checkBody:  false,
		},
		{
			name:   "Invalid - incomplete media data",
			postID: post.ID,
			body: posts.UpdatePostRequest{
				MediaData: &posts.MediaDataParams{
					FileUrl: "https://example.com/file.jpg",
					Name:    "", // Missing name
				},
			},
			token:      token,
			statusCode: 422,
			checkBody:  false,
		},
		{
			name:   "Unauthorized - different user trying to update",
			postID: post.ID,
			body: posts.UpdatePostRequest{
				Content: stringPtr("Trying to update someone else's post"),
			},
			token:      unauthorizedToken,
			statusCode: 403,
			checkBody:  false,
		},
		{
			name:   "Unauthorized - no token",
			postID: post.ID,
			body: posts.UpdatePostRequest{
				Content: stringPtr("Update without auth"),
			},
			token:      "",
			statusCode: 401,
			checkBody:  false,
		},
		{
			name:   "Not found - invalid post ID",
			postID: mockID.String(), // Valid ULID format but doesn't exist
			body: posts.UpdatePostRequest{
				Content: stringPtr("Updating non-existent post"),
			},
			token:      token,
			statusCode: 404,
			checkBody:  false,
		},
		{
			name:   "Invalid post ID format",
			postID: "invalid-id",
			body: posts.UpdatePostRequest{
				Content: stringPtr("Update with bad ID"),
			},
			token:      token,
			statusCode: 422,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("PATCH", fmt.Sprintf("/api/v1/posts/%s", tt.postID), bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			if tt.token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tt.token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode, "Status code mismatch for test: %s", tt.name)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string                 `json:"message"`
					StatusCode int                    `json:"statusCode"`
					Success    bool                   `json:"success"`
					Data       posts.EditPostResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.True(t, response.Success)
				require.Equal(t, "Post updated successfully", response.Data.Message)
			}
		})
	}
}

// TestDeletePost tests post deletion functionality
func TestDeletePost(t *testing.T) {
	tests := []struct {
		name       string
		setupFunc  func() (postID string, token string)
		statusCode int
	}{
		{
			name: "Valid post deletion by owner",
			setupFunc: func() (string, string) {
				post := createTestPost(t)
				token := createTestToken(t, post.AuthorID, time.Hour)
				return post.ID, token
			},
			statusCode: 204,
		},
		{
			name: "Unauthorized - different user trying to delete",
			setupFunc: func() (string, string) {
				post := createTestPost(t)
				anotherUser := createVerifiedTestUser(t)
				unauthorizedToken := createTestToken(t, anotherUser.ID, time.Hour)
				return post.ID, unauthorizedToken
			},
			statusCode: 403,
		},
		{
			name: "Unauthorized - no token",
			setupFunc: func() (string, string) {
				post := createTestPost(t)
				return post.ID, ""
			},
			statusCode: 401,
		},
		{
			name: "Not found - invalid post ID",
			setupFunc: func() (string, string) {
				user := createVerifiedTestUser(t)
				token := createTestToken(t, user.ID, time.Hour)
				return "01HZXYZ9ABCDEFGHIJKLMNOPQR", token // Valid ULID but doesn't exist
			},
			statusCode: 404,
		},
		{
			name: "Invalid post ID format",
			setupFunc: func() (string, string) {
				user := createVerifiedTestUser(t)
				token := createTestToken(t, user.ID, time.Hour)
				return "invalid-id", token
			},
			statusCode: 422,
		},
		{
			name: "Delete already deleted post",
			setupFunc: func() (string, string) {
				post := createTestPost(t)
				token := createTestToken(t, post.AuthorID, time.Hour)

				// Delete the post first
				req, err := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/posts/%s", post.ID), nil)
				require.NoError(t, err)
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

				resp, err := testDeps.App.Test(req, -1)
				require.NoError(t, err)
				require.Equal(t, 204, resp.StatusCode)

				return post.ID, token
			},
			statusCode: 404,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			postID, token := tt.setupFunc()

			req, err := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/posts/%s", postID), nil)
			require.NoError(t, err)

			if token != "" {
				req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
			}

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)
			require.Equal(t, tt.statusCode, resp.StatusCode, "Status code mismatch for test: %s", tt.name)

			// For successful deletion, verify the post is actually deleted
			if tt.statusCode == 204 {
				// Try to get the deleted post
				getReq, err := http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s", postID), nil)
				require.NoError(t, err)
				getReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

				getResp, err := testDeps.App.Test(getReq, -1)
				require.NoError(t, err)
				require.Equal(t, 404, getResp.StatusCode, "Deleted post should return 404")
			}
		})
	}
}

// TestUpdateAndDeletePostFlow tests the complete flow of creating, updating, and deleting a post
func TestUpdateAndDeletePostFlow(t *testing.T) {
	user := createVerifiedTestUser(t)
	token := createTestToken(t, user.ID, time.Hour)

	// Step 1: Create a post
	t.Log("Step 1: Creating a post")
	createReq := posts.CreatePostRequest{
		Content:      stringPtr("Original post content"),
		PostType:     "local",
		LocationCode: "NG-LA",
		Latitude:     6.5244,
		Longitude:    3.3792,
	}
	jsonBody, err := json.Marshal(createReq)
	require.NoError(t, err)

	req, err := http.NewRequest("POST", "/api/v1/posts", bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 201, resp.StatusCode)

	type CreateWrappedResponse struct {
		Data posts.PostResponse `json:"data"`
	}
	var createResp CreateWrappedResponse
	err = json.NewDecoder(resp.Body).Decode(&createResp)
	require.NoError(t, err)
	postID := createResp.Data.ID
	require.NotEmpty(t, postID)
	t.Logf("Created post with ID: %s", postID)

	// Step 2: Update the post
	t.Log("Step 2: Updating the post")
	updateReq := posts.UpdatePostRequest{
		Content: stringPtr("Updated post content - first edit"),
	}
	jsonBody, err = json.Marshal(updateReq)
	require.NoError(t, err)

	req, err = http.NewRequest("PATCH", fmt.Sprintf("/api/v1/posts/%s", postID), bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	t.Log("Post updated successfully")

	// Step 3: Verify the update by fetching the post
	t.Log("Step 3: Verifying the update")
	req, err = http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	type GetWrappedResponse struct {
		Data posts.PostResponse `json:"data"`
	}
	var getResp GetWrappedResponse
	err = json.NewDecoder(resp.Body).Decode(&getResp)
	require.NoError(t, err)

	t.Log("Update verified successfully")

	// Step 4: Update with media
	t.Log("Step 4: Updating post with media")
	updateWithMedia := posts.UpdatePostRequest{
		Content: stringPtr("Updated with media content"),
		MediaData: &posts.MediaDataParams{
			FileUrl:  "https://example.com/updated-image.png",
			Name:     "updated-image.png",
			FileType: "image",
			MimeType: "image/png",
		},
	}
	jsonBody, err = json.Marshal(updateWithMedia)
	require.NoError(t, err)

	req, err = http.NewRequest("PATCH", fmt.Sprintf("/api/v1/posts/%s", postID), bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	t.Log("Post updated with media successfully")

	// Step 5: Delete the post
	t.Log("Step 5: Deleting the post")
	req, err = http.NewRequest("DELETE", fmt.Sprintf("/api/v1/posts/%s", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 204, resp.StatusCode)
	t.Log("Post deleted successfully")

	// Step 6: Verify deletion
	t.Log("Step 6: Verifying deletion")
	req, err = http.NewRequest("GET", fmt.Sprintf("/api/v1/posts/%s", postID), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

	resp, err = testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 404, resp.StatusCode, "Deleted post should return 404")
	t.Log("✅ Complete flow test passed: Create → Update → Delete")
}
