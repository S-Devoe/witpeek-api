package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/auth"
	db "github.com/witpeek/internal/db/sqlc"
	"go.uber.org/mock/gomock"
)

func TestRequestLoginOtpHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          func() map[string]interface{}
		buildStubs    func(ts *TestSuite, email string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "User Not Found",
			body: func() map[string]interface{} {
				email := GenerateEmailAddress()
				return map[string]interface{}{
					"email":  email,
					"_email": email, // Store for buildStubs
				}
			},
			buildStubs: func(ts *TestSuite, email string) {
				ts.MockStore.EXPECT().
					GetUserByEmail(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByEmailRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Missing Email",
			body: func() map[string]interface{} {
				return map[string]interface{}{}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Invalid Email Format",
			body: func() map[string]interface{} {
				return map[string]interface{}{
					"email": "invalid-email",
				}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Empty Body",
			body: func() map[string]interface{} {
				return map[string]interface{}{}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			body := tc.body()

			// Extract email if present for buildStubs
			var email string
			if e, ok := body["_email"].(string); ok {
				email = e
				delete(body, "_email") // Remove internal field before sending
			}

			tc.buildStubs(ts, email)

			handler := auth.NewHandler(ts.GetDeps())
			ts.App.Post("/auth/request-login-otp", handler.RequestLoginOtpHandler)

			resp := ts.MakeRequest(http.MethodPost, "/auth/request-login-otp", body)
			tc.checkResponse(t, resp)
		})
	}
}

func TestValidateLoginOtpHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          func() map[string]interface{}
		buildStubs    func(ts *TestSuite, email string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "User Not Found",
			body: func() map[string]any {
				email := GenerateEmailAddress()
				return map[string]any{
					"otp":    "1234", // OTP must be 4 digits
					"email":  email,
					"_email": email, // Store for buildStubs
				}
			},
			buildStubs: func(ts *TestSuite, email string) {
				ts.MockStore.EXPECT().
					GetUserByEmail(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByEmailRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Missing OTP",
			body: func() map[string]any {
				email := GenerateEmailAddress()
				return map[string]any{
					"email": email,
				}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Missing Email",
			body: func() map[string]interface{} {
				return map[string]any{
					"otp": "1234",
				}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},

		{
			name: "Invalid OTP Length",
			body: func() map[string]interface{} {
				email := GenerateEmailAddress()
				return map[string]any{
					"email": email,
					"otp":   "123456",
				}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			body := tc.body()

			// Extract email data if present for buildStubs
			var email string
			if e, ok := body["_email"].(string); ok {
				email = e
				delete(body, "_email") // Only remove internal field, keep email in body
			}

			tc.buildStubs(ts, email)

			handler := auth.NewHandler(ts.GetDeps())
			ts.App.Post("/auth/verify-login-otp", handler.ValidateLoginOtpHandler)

			resp := ts.MakeRequest(http.MethodPost, "/auth/verify-login-otp", body)
			tc.checkResponse(t, resp)
		})
	}
}

func TestVerifyUserByEmailHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          func() map[string]interface{}
		buildStubs    func(ts *TestSuite, email string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "User Not Found",
			body: func() map[string]any {
				email := GenerateEmailAddress()
				return map[string]any{
					"email":  email,
					"otp":    "1234", // OTP must be 4 digits
					"_email": email,
				}
			},
			buildStubs: func(ts *TestSuite, email string) {
				ts.MockStore.EXPECT().
					GetUserByEmail(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByEmailRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Already Verified",
			body: func() map[string]interface{} {
				email := GenerateEmailAddress()
				return map[string]interface{}{
					"email":  email,
					"otp":    "1234", // OTP must be 4 digits
					"_email": email,
				}
			},
			buildStubs: func(ts *TestSuite, email string) {
				ts.MockStore.EXPECT().
					GetUserByEmail(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByEmailRow{
						ID:                RandomULID(),
						IsAccountVerified: true,
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusBadRequest, resp.Code)
			},
		},
		{
			name: "Missing OTP",
			body: func() map[string]interface{} {
				email := GenerateEmailAddress()
				return map[string]interface{}{
					"email": email,
				}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Missing Email",
			body: func() map[string]interface{} {
				return map[string]interface{}{
					"otp": "1234",
				}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Empty Body",
			body: func() map[string]interface{} {
				return map[string]interface{}{}
			},
			buildStubs: func(ts *TestSuite, email string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			body := tc.body()

			// Extract email if present for buildStubs
			var email string
			if e, ok := body["_email"].(string); ok {
				email = e
				delete(body, "_email")
			}

			tc.buildStubs(ts, email)

			handler := auth.NewHandler(ts.GetDeps())
			ts.App.Post("/auth/verify", handler.VerifyUserByEmailHandler)

			resp := ts.MakeRequest(http.MethodPost, "/auth/verify", body)
			tc.checkResponse(t, resp)
		})
	}
}

func TestLogoutHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite, userID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Logout",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				// NotificationHandler.DeactivateUserDevices calls getUserDevicesFromDB which calls GetActiveDevicesByUserID
				ts.MockStore.EXPECT().
					GetActiveDevicesByUserID(gomock.Any(), gomock.Any()).
					Times(1).
					Return([]db.UserDevice{}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite, userID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
		{
			name: "Unauthorized - Invalid Token",
			setupAuth: func(ts *TestSuite) string {
				return "invalid-token"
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

			// Logout requires Redis for notification handler
			ts.RequireRedis()

			token := tc.setupAuth(ts)

			// Extract userID from token for mocking if we have a valid token
			var userID string
			if token != "" && token != "invalid-token" {
				payload, err := ts.TokenMaker.VerifyToken(token)
				if err == nil {
					userID = payload.Sub
				}
			}

			tc.buildStubs(ts, userID)

			handler := auth.NewHandler(ts.GetDeps())
			ts.App.Post("/auth/logout", ts.AuthMiddlewareForTest(), handler.LogoutHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodPost, "/auth/logout", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodPost, "/auth/logout", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
