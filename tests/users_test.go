package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
	"go.uber.org/mock/gomock"
)

func TestGetLoggedInUserHandler(t *testing.T) {
	user := RandomVerifiedUser()

	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Get Logged In User",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), db.GetUserByIdOrEmailorFullPhoneNumberParams{
						ID: user.ID,
					}).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID:                    user.ID,
						Name:                  user.Name,
						PhoneNumber:           user.PhoneNumber,
						CountryDialCode:       user.CountryDialCode,
						Country:               user.Country,
						FullPhoneNumber:       user.FullPhoneNumber,
						IsPhoneNumberVerified: user.IsPhoneNumberVerified,
						IsSuspended:           user.IsSuspended,
						ImageUrl:              user.ImageUrl,
						Email:                 user.Email,
						CreatedAt:             user.CreatedAt,
						UpdatedAt:             user.UpdatedAt,
						LocationEnabled:       user.LocationEnabled,
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "User Not Found",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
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
			name: "Unauthorized - Missing Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
		{
			name: "Unauthorized - Invalid Token",
			setupAuth: func(ts *TestSuite) string {
				return "invalid-token"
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

			handler := users.NewHandler(ts.GetDeps())
			ts.App.Get("/users/me", ts.AuthMiddlewareForTest(), handler.GetLoggedInUserHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodGet, "/users/me", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodGet, "/users/me", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetOtherUserProfileHandler(t *testing.T) {
	loggedInUser := RandomVerifiedUser()
	otherUser := RandomVerifiedUser()

	testCases := []struct {
		name          string
		userID        string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:   "OK - Get Other User Profile",
			userID: otherUser.ID,
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(loggedInUser.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetAnotherUserProfile(gomock.Any(), db.GetAnotherUserProfileParams{
						ID:         otherUser.ID,
						FollowerID: loggedInUser.ID,
					}).
					Times(1).
					Return(db.GetAnotherUserProfileRow{
						ID:       otherUser.ID,
						Name:     otherUser.Name,
						Username: otherUser.Username,
						ImageUrl: otherUser.ImageUrl,
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:   "User Not Found",
			userID: RandomULID(), // Use valid ULID format
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(loggedInUser.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetAnotherUserProfile(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetAnotherUserProfileRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:   "Validation Failed - Invalid User ID",
			userID: "invalid-id",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(loggedInUser.ID)
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name:   "Unauthorized - No Token",
			userID: otherUser.ID,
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

			// This handler requires Redis for caching
			ts.RequireRedis()

			tc.buildStubs(ts)

			handler := users.NewHandler(ts.GetDeps())
			ts.App.Get("/users/:id", ts.AuthMiddlewareForTest(), handler.GetOtherUserProfileHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodGet, "/users/"+tc.userID, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodGet, "/users/"+tc.userID, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestToggleUserLocationSharingHandler(t *testing.T) {
	user := RandomVerifiedUser()

	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Toggle Location",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				// First mock: GetUserByIdOrEmailHelper calls GetUserByIdOrEmailorFullPhoneNumber
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID:          user.ID,
						PhoneNumber: user.PhoneNumber,
					}, nil)
				// Second mock: ToggleUserLocationEnabled
				ts.MockStore.EXPECT().
					ToggleUserLocationEnabled(gomock.Any(), user.ID).
					Times(1).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "User Not Found",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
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
			name: "Unauthorized - No Token",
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

			handler := users.NewHandler(ts.GetDeps())
			ts.App.Patch("/users/location/toggle", ts.AuthMiddlewareForTest(), handler.ToggleUserLocationSharingHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodPatch, "/users/location/toggle", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodPatch, "/users/location/toggle", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
