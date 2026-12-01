package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/follow"
	"go.uber.org/mock/gomock"
)

func TestFollowUserHandler(t *testing.T) {
	follower := RandomVerifiedUser()
	followed := RandomVerifiedUser()

	testCases := []struct {
		name          string
		userToFollow  string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:         "OK - Follow User",
			userToFollow: followed.ID,
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(follower.ID)
			},
			buildStubs: func(ts *TestSuite) {
				// Called once for followed user validation, and potentially
				// again in the background goroutine for the follower's name lookup
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					AnyTimes().
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID: followed.ID,
					}, nil)

				ts.MockStore.EXPECT().
					FollowUser(gomock.Any(), gomock.Any()).
					Times(1).
					Return(int64(1), nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
				// Allow the background notification goroutine to complete
				time.Sleep(100 * time.Millisecond)
			},
		},
		{
			name:         "User Not Found",
			userToFollow: RandomULID(),
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(follower.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:         "Unauthorized - No Token",
			userToFollow: followed.ID,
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

			tc.buildStubs(ts)

			handler := follow.NewHandler(ts.GetDeps())
			ts.App.Post("/follow/:id", ts.AuthMiddlewareForTest(), handler.FollowUserHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodPost, "/follow/"+tc.userToFollow, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodPost, "/follow/"+tc.userToFollow, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestUnfollowUserHandler(t *testing.T) {
	follower := RandomVerifiedUser()
	followed := RandomVerifiedUser()

	testCases := []struct {
		name           string
		userToUnfollow string
		setupAuth      func(ts *TestSuite) string
		buildStubs     func(ts *TestSuite)
		checkResponse  func(t *testing.T, resp *TestResponse)
	}{
		{
			name:           "OK - Unfollow User",
			userToUnfollow: followed.ID,
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(follower.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID: followed.ID,
					}, nil)

				ts.MockStore.EXPECT().
					UnfollowUser(gomock.Any(), gomock.Any()).
					Times(1).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNoContent, resp.Code)
			},
		},
		{
			name:           "User Not Found",
			userToUnfollow: RandomULID(),
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(follower.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:           "Unauthorized - No Token",
			userToUnfollow: followed.ID,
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

			tc.buildStubs(ts)

			handler := follow.NewHandler(ts.GetDeps())
			ts.App.Delete("/follow/remove/:id", ts.AuthMiddlewareForTest(), handler.UnfollowUserHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodDelete, "/follow/remove/"+tc.userToUnfollow, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodDelete, "/follow/remove/"+tc.userToUnfollow, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
