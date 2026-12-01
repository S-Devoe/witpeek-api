package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/posts"
	"go.uber.org/mock/gomock"
)

func TestCreatePostHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          map[string]interface{}
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite, userID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Create Post",
			body: map[string]interface{}{
				"content":      "This is a test post",
				"locationCode": "US-NY",
				"latitude":     40.7128,
				"longitude":    -74.0060,
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				postID := RandomULID()
				ts.MockStore.EXPECT().
					CreatePost(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.CreatePostRow{
						ID:           postID,
						AuthorID:     userID,
						Content:      pgtype.Text{String: "This is a test post", Valid: true},
						LocationCode: "US-NY",
						CreatedAt:    time.Now(),
					}, nil)

				// Incident response settings should be created after post
				ts.MockStore.EXPECT().
					CreateIncidentResponseSettings(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.IncidentResponseSetting{
						ID:               RandomULID(),
						SourceType:       db.IncidentSourceType("post"),
						SourceID:         postID,
						AuthorID:         userID,
						IsResponseActive: true,
						CreatedAt:        time.Now(),
						UpdatedAt:        time.Now(),
					}, nil)

				// GetUserByID is called to get author info for notification
				ts.MockStore.EXPECT().
					GetUserByID(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.User{
						ID:   userID,
						Name: pgtype.Text{String: "Test User", Valid: true},
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusCreated, resp.Code)
			},
		},
		{
			name: "Validation Failed - Missing Content",
			body: map[string]interface{}{
				"locationCode": "US-NY",
				"latitude":     40.7128,
				"longitude":    -74.0060,
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Validation Failed - Missing Location Code",
			body: map[string]interface{}{
				"content":   "Test post",
				"latitude":  40.7128,
				"longitude": -74.0060,
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Unauthorized - No Token",
			body: map[string]interface{}{
				"content":      "This is a test post",
				"locationCode": "US-NY",
			},
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite, userID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token := tc.setupAuth(ts)
			tc.buildStubs(ts, "")

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Post("/posts", ts.AuthMiddlewareForTest(), handler.CreatePostHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("POST", "/posts", tc.body)
			} else {
				resp = ts.MakeAuthenticatedRequest("POST", "/posts", tc.body, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetAllPostsHandler(t *testing.T) {
	testCases := []struct {
		name          string
		queryParams   string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:        "OK - Get Local Posts",
			queryParams: "?postType=local&latitude=40.7128&longitude=-74.0060&countryCode=US",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserFeedLocation(gomock.Any(), gomock.Any()).
					Return(db.GetUserFeedLocationRow{CountryCode: "US", StateCode: "US-NY", HasLocation: true}, nil)
				mockPosts := []db.GetLocalPostsRow{
					{
						ID:            RandomULID(),
						AuthorID:      RandomULID(),
						Content:       pgtype.Text{String: "Test post 1", Valid: true},
						LocationCode:  "US-NY",
						CountryCode:   "US",
						StateCode:     "US-NY",
						LikesCount:    5,
						CommentsCount: 3,
						ViewsCount:    100,
						CreatedAt:     time.Now(),
						AuthorName:    pgtype.Text{String: "Test Author", Valid: true},
					},
				}
				ts.MockStore.EXPECT().
					GetLocalPosts(gomock.Any(), gomock.Any()).
					Return(mockPosts, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:        "OK - Empty Posts",
			queryParams: "?postType=local&latitude=40.7128&longitude=-74.0060&countryCode=US",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserFeedLocation(gomock.Any(), gomock.Any()).
					Return(db.GetUserFeedLocationRow{CountryCode: "US", StateCode: "US-NY", HasLocation: true}, nil)
				ts.MockStore.EXPECT().
					GetLocalPosts(gomock.Any(), gomock.Any()).
					Return([]db.GetLocalPostsRow{}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:        "Unauthorized - No Token",
			queryParams: "?postType=local&latitude=40.7128&longitude=-74.0060&countryCode=US",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token := tc.setupAuth(ts)
			tc.buildStubs(ts)

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("GET", "/posts"+tc.queryParams, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("GET", "/posts"+tc.queryParams, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetPostByIdHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) (string, string) // returns (token, userID)
		postID        string
		buildStubs    func(ts *TestSuite, userID, postID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Get Post By ID",
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				token := ts.CreateToken(user.ID)
				return token, user.ID
			},
			postID: RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {
				// First, GetUserByIdOrEmailorFullPhoneNumber is called to validate logged-in user
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: userID}, nil)

				// Then GetPostByID is called
				ts.MockStore.EXPECT().
					GetPostByID(gomock.Any(), gomock.Any()).
					Return(db.GetPostByIDRow{
						ID:            postID,
						AuthorID:      RandomULID(),
						Content:       pgtype.Text{String: "Test content", Valid: true},
						LocationCode:  "US-NY",
						LikesCount:    5,
						CommentsCount: 3,
						ViewsCount:    100,
						CreatedAt:     time.Now(),
						AuthorName:    pgtype.Text{String: "Author", Valid: true},
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "Not Found - User Not Found",
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				token := ts.CreateToken(user.ID)
				return token, user.ID
			},
			postID: RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Not Found - Post Not Found",
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				token := ts.CreateToken(user.ID)
				return token, user.ID
			},
			postID: RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: userID}, nil)

				ts.MockStore.EXPECT().
					GetPostByID(gomock.Any(), gomock.Any()).
					Return(db.GetPostByIDRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) (string, string) {
				return "", ""
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token, userID := tc.setupAuth(ts)
			tc.buildStubs(ts, userID, tc.postID)

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Get("/posts/:postId", ts.AuthMiddlewareForTest(), handler.GetPostByIdHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("GET", "/posts/"+tc.postID, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("GET", "/posts/"+tc.postID, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestDeletePostHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) (string, string) // returns (token, userID)
		postID        string
		buildStubs    func(ts *TestSuite, userID, postID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Delete Post",
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				token := ts.CreateToken(user.ID)
				return token, user.ID
			},
			postID: RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {
				// GetPostByID is called first to verify ownership
				ts.MockStore.EXPECT().
					GetPostByID(gomock.Any(), gomock.Any()).
					Return(db.GetPostByIDRow{
						ID:       postID,
						AuthorID: userID,
					}, nil)

				// Then DeletePost is called
				ts.MockStore.EXPECT().
					DeletePost(gomock.Any(), postID).
					Return(int64(1), nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNoContent, resp.Code)
			},
		},
		{
			name: "Not Found - Post Not Found",
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				token := ts.CreateToken(user.ID)
				return token, user.ID
			},
			postID: RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {
				ts.MockStore.EXPECT().
					GetPostByID(gomock.Any(), gomock.Any()).
					Return(db.GetPostByIDRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Forbidden - Not Owner",
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				token := ts.CreateToken(user.ID)
				return token, user.ID
			},
			postID: RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {
				// Return post owned by different user
				ts.MockStore.EXPECT().
					GetPostByID(gomock.Any(), gomock.Any()).
					Return(db.GetPostByIDRow{
						ID:       postID,
						AuthorID: RandomULID(), // Different user
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusForbidden, resp.Code)
			},
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) (string, string) {
				return "", ""
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite, userID, postID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token, userID := tc.setupAuth(ts)
			tc.buildStubs(ts, userID, tc.postID)

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Delete("/posts/:postID", ts.AuthMiddlewareForTest(), handler.DeletePostHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("DELETE", "/posts/"+tc.postID, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("DELETE", "/posts/"+tc.postID, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

// Like/Unlike handlers use Redis Lua scripts - testing with real Redis
func TestLikePostHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		postID        string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
		requireRedis  bool
	}{
		{
			name: "OK - Like Post",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				// Redis Lua script should return success
				require.Equal(t, http.StatusOK, resp.Code)
			},
			requireRedis: true,
		},
		{
			name: "Bad Request - Missing Post ID",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			postID:     "",
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				// Empty postId results in 404 as route doesn't match
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
			requireRedis: false,
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
			requireRedis: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			if tc.requireRedis {
				ts.RequireRedis()
			}

			token := tc.setupAuth(ts)
			tc.buildStubs(ts)

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Post("/posts/:postId/like", ts.AuthMiddlewareForTest(), handler.LikePostHandler)

			var resp *TestResponse
			url := "/posts/" + tc.postID + "/like"
			if tc.postID == "" {
				url = "/posts//like" // This won't match the route
			}
			if token == "" {
				resp = ts.MakeRequest("POST", url, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("POST", url, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestUnlikePostHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		postID        string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
		requireRedis  bool
	}{
		{
			name: "OK - Unlike Post",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				// Unlike on a post that wasn't liked returns bad request
				// or OK if it was liked - depends on Redis state
				require.True(t, resp.Code == http.StatusOK || resp.Code == http.StatusBadRequest)
			},
			requireRedis: true,
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
			requireRedis: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			if tc.requireRedis {
				ts.RequireRedis()
			}

			token := tc.setupAuth(ts)
			tc.buildStubs(ts)

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Delete("/posts/:postId/like", ts.AuthMiddlewareForTest(), handler.UnlikePostHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("DELETE", "/posts/"+tc.postID+"/like", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("DELETE", "/posts/"+tc.postID+"/like", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestViewPostHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		postID        string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
		requireRedis  bool
	}{
		{
			name: "OK - View Post",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
			requireRedis: true,
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
			requireRedis: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			if tc.requireRedis {
				ts.RequireRedis()
			}

			token := tc.setupAuth(ts)
			tc.buildStubs(ts)

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Post("/posts/:postId/view", ts.AuthMiddlewareForTest(), handler.ViewPostHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("POST", "/posts/"+tc.postID+"/view", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("POST", "/posts/"+tc.postID+"/view", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetPostMetricsHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		postID        string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
		requireRedis  bool
	}{
		{
			name: "OK - Get Post Metrics",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
			requireRedis: true,
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			postID:     RandomULID(),
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
			requireRedis: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			if tc.requireRedis {
				ts.RequireRedis()
			}

			token := tc.setupAuth(ts)
			tc.buildStubs(ts)

			handler := posts.NewHandler(ts.GetDeps())
			ts.App.Get("/posts/:postId/metrics", ts.AuthMiddlewareForTest(), handler.GetPostMetricsHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("GET", "/posts/"+tc.postID+"/metrics", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("GET", "/posts/"+tc.postID+"/metrics", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
