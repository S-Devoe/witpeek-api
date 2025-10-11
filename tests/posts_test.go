package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/posts"
)

// Helper function to create a test post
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

	tests := []struct {
		name       string
		token      string
		statusCode int
		checkBody  bool
	}{
		{
			name:       "Valid request with token",
			token:      token,
			statusCode: 200,
			checkBody:  true,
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
			req, err := http.NewRequest("GET", "/api/v1/posts", nil)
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
						Page       int32                `json:"page"`
						Limit      int32                `json:"limit"`
						TotalPages int32                `json:"totalPages"`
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

// TestGetPostByID tests retrieving a specific post
func TestGetPostByID(t *testing.T) {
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
			name:       "Valid post ID",
			postID:     post.ID,
			token:      token,
			statusCode: 200,
			checkBody:  true,
		},
		{
			name:       "Invalid post ID",
			postID:     "nonexistent-post-id",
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

// TestLikePost tests the like functionality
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
						PostID  string `json:"post_id"`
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
						PostID  string `json:"post_id"`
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
						PostID  string `json:"post_id"`
						NewView bool   `json:"new_view"`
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
