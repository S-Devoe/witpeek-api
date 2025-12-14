package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/comments"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"go.uber.org/mock/gomock"
)

func TestGetCommentsHandler(t *testing.T) {
	t.Run("success - get comments", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		postID := RandomULID()

		// Mock PostExists
		ts.MockStore.EXPECT().
			PostExists(gomock.Any(), postID).
			Return(true, nil)

		mockComments := []db.GetCommentsByPostIDRow{
			{
				ID:         RandomULID(),
				PostID:     postID,
				AuthorID:   RandomULID(),
				Content:    "Test comment 1",
				LikesCount: 5,
				CreatedAt:  time.Now(),
				AuthorName: pgtype.Text{String: "Test Author", Valid: true},
			},
			{
				ID:         RandomULID(),
				PostID:     postID,
				AuthorID:   RandomULID(),
				Content:    "Test comment 2",
				LikesCount: 10,
				CreatedAt:  time.Now().Add(-time.Hour),
				AuthorName: pgtype.Text{String: "Another Author", Valid: true},
			},
		}

		ts.MockStore.EXPECT().
			GetCommentsByPostID(gomock.Any(), gomock.Any()).
			Return(mockComments, nil)

		handler := comments.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		})

		ts.App.Get("/comments/:postId", ts.AuthMiddlewareForTest(), handler.GetCommentsHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/comments/"+postID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("success - empty comments", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		postID := RandomULID()

		ts.MockStore.EXPECT().
			PostExists(gomock.Any(), postID).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetCommentsByPostID(gomock.Any(), gomock.Any()).
			Return([]db.GetCommentsByPostIDRow{}, nil)

		handler := comments.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		})

		ts.App.Get("/comments/:postId", ts.AuthMiddlewareForTest(), handler.GetCommentsHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/comments/"+postID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("fail - post not found", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		postID := RandomULID()

		ts.MockStore.EXPECT().
			PostExists(gomock.Any(), postID).
			Return(false, nil)

		handler := comments.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		})

		ts.App.Get("/comments/:postId", ts.AuthMiddlewareForTest(), handler.GetCommentsHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/comments/"+postID, nil, token)
		require.Equal(t, http.StatusNotFound, resp.Code)
	})

	t.Run("fail - unauthorized", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		postID := RandomULID()

		handler := comments.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		})

		ts.App.Get("/comments/:postId", ts.AuthMiddlewareForTest(), handler.GetCommentsHandler)

		resp := ts.MakeRequest("GET", "/comments/"+postID, nil)
		require.Equal(t, http.StatusUnauthorized, resp.Code)
	})
}

// TestCreateCommentHandler tests the create comment endpoint with real Redis
func TestCreateCommentHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          map[string]interface{}
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
		requireRedis  bool
	}{
		{
			name: "OK - Create Comment",
			body: map[string]interface{}{
				"postId":  RandomULID(),
				"content": "This is a test comment",
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				// GetUserByID is called to get commenter info for notification
				ts.MockStore.EXPECT().
					GetUserByID(gomock.Any(), gomock.Any()).
					Return(db.User{
						ID:   RandomULID(),
						Name: pgtype.Text{String: "Commenter", Valid: true},
					}, nil).
					AnyTimes()

				// GetPostByID is called to get post author for notification
				ts.MockStore.EXPECT().
					GetPostByID(gomock.Any(), gomock.Any()).
					Return(db.GetPostByIDRow{
						ID:       RandomULID(),
						AuthorID: RandomULID(),
					}, nil).
					AnyTimes()
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
			requireRedis: true,
		},
		{
			name: "Validation Failed - Missing Post ID",
			body: map[string]interface{}{
				"content": "This is a test comment",
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
			requireRedis: false,
		},
		{
			name: "Validation Failed - Missing Content",
			body: map[string]interface{}{
				"postId": RandomULID(),
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
			requireRedis: false,
		},
		{
			name: "Unauthorized - No Token",
			body: map[string]interface{}{
				"postId":  RandomULID(),
				"content": "This is a test comment",
			},
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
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

			handler := comments.NewHandler(ts.GetDeps())
			ts.App.Post("/comments", ts.AuthMiddlewareForTest(), handler.CreateCommentHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("POST", "/comments", tc.body)
			} else {
				resp = ts.MakeAuthenticatedRequest("POST", "/comments", tc.body, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

// TestLikeCommentHandler tests the like comment endpoint with real Redis
func TestLikeCommentHandler(t *testing.T) {
	testCases := []struct {
		name          string
		commentID     string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
		requireRedis  bool
	}{
		{
			name:      "OK - Like Comment",
			commentID: RandomULID(),
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
			requireRedis: true,
		},
		{
			name:      "Bad Request - Missing Comment ID",
			commentID: "",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				// Empty comment ID results in 404 as route doesn't match
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
			requireRedis: false,
		},
		{
			name:      "Unauthorized - No Token",
			commentID: RandomULID(),
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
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

			handler := comments.NewHandler(ts.GetDeps())
			ts.App.Post("/comments/:commentId/like", ts.AuthMiddlewareForTest(), handler.LikeCommentHandler)

			var resp *TestResponse
			url := "/comments/" + tc.commentID + "/like"
			if tc.commentID == "" {
				url = "/comments//like"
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

// TestUnlikeCommentHandler tests the unlike comment endpoint with real Redis
func TestUnlikeCommentHandler(t *testing.T) {
	testCases := []struct {
		name          string
		commentID     string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
		requireRedis  bool
	}{
		{
			name:      "OK - Unlike Comment",
			commentID: RandomULID(),
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				// Unlike on a comment that wasn't liked returns bad request
				// or OK if it was liked - depends on Redis state
				require.True(t, resp.Code == http.StatusOK || resp.Code == http.StatusBadRequest)
			},
			requireRedis: true,
		},
		{
			name:      "Unauthorized - No Token",
			commentID: RandomULID(),
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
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

			handler := comments.NewHandler(ts.GetDeps())
			ts.App.Delete("/comments/:commentId/unlike", ts.AuthMiddlewareForTest(), handler.UnlikeCommentHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("DELETE", "/comments/"+tc.commentID+"/unlike", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("DELETE", "/comments/"+tc.commentID+"/unlike", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
