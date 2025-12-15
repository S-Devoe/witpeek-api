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
		buildStubs    func(ts *TestSuite, phone PhoneNumberData)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "User Not Found",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber":     phone.PhoneNumber,
					"countryDialCode": phone.CountryDialCode,
					"_phone":          phone, // Store for buildStubs
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), db.GetUserByIdOrEmailorFullPhoneNumberParams{
						FullPhoneNumber: phone.FullPhoneNumber,
					}).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Missing Phone Number",
			body: func() map[string]interface{} {
				return map[string]interface{}{
					"countryDialCode": "+1",
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Missing Country Dial Code",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber": phone.PhoneNumber,
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Empty Body",
			body: func() map[string]interface{} {
				return map[string]interface{}{}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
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

			// Extract phone data if present for buildStubs
			var phone PhoneNumberData
			if p, ok := body["_phone"].(PhoneNumberData); ok {
				phone = p
				delete(body, "_phone") // Remove internal field before sending
			}

			tc.buildStubs(ts, phone)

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
		buildStubs    func(ts *TestSuite, phone PhoneNumberData)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "User Not Found",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber":     phone.PhoneNumber,
					"countryDialCode": phone.CountryDialCode,
					"otp":             "1234", // OTP must be 4 digits
					"_phone":          phone,
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), db.GetUserByIdOrEmailorFullPhoneNumberParams{
						FullPhoneNumber: phone.FullPhoneNumber,
					}).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Missing OTP",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber":     phone.PhoneNumber,
					"countryDialCode": phone.CountryDialCode,
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Missing Phone Number",
			body: func() map[string]interface{} {
				return map[string]interface{}{
					"countryDialCode": "+1",
					"otp":             "1234",
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Missing Country Dial Code",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber": phone.PhoneNumber,
					"otp":         "1234",
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Empty Body",
			body: func() map[string]interface{} {
				return map[string]interface{}{}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Invalid OTP Length",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber":     phone.PhoneNumber,
					"countryDialCode": phone.CountryDialCode,
					"otp":             "123456", // 6 digits is invalid, should be 4
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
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

			// Extract phone data if present for buildStubs
			var phone PhoneNumberData
			if p, ok := body["_phone"].(PhoneNumberData); ok {
				phone = p
				delete(body, "_phone")
			}

			tc.buildStubs(ts, phone)

			handler := auth.NewHandler(ts.GetDeps())
			ts.App.Post("/auth/verify-login-otp", handler.ValidateLoginOtpHandler)

			resp := ts.MakeRequest(http.MethodPost, "/auth/verify-login-otp", body)
			tc.checkResponse(t, resp)
		})
	}
}

func TestVerifyUserByPhoneNumberHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          func() map[string]interface{}
		buildStubs    func(ts *TestSuite, phone PhoneNumberData)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "User Not Found",
			body: func() map[string]any {
				phone := GeneratePhoneNumber()
				return map[string]any{
					"phoneNumber":     phone.PhoneNumber,
					"countryDialCode": phone.CountryDialCode,
					"otp":             "1234", // OTP must be 4 digits
					"_phone":          phone,
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), db.GetUserByIdOrEmailorFullPhoneNumberParams{
						FullPhoneNumber: phone.FullPhoneNumber,
					}).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Already Verified",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber":     phone.PhoneNumber,
					"countryDialCode": phone.CountryDialCode,
					"otp":             "1234", // OTP must be 4 digits
					"_phone":          phone,
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), db.GetUserByIdOrEmailorFullPhoneNumberParams{
						FullPhoneNumber: phone.FullPhoneNumber,
					}).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID:                    RandomULID(),
						FullPhoneNumber:       phone.FullPhoneNumber,
						IsPhoneNumberVerified: true,
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusBadRequest, resp.Code)
			},
		},
		{
			name: "Missing OTP",
			body: func() map[string]interface{} {
				phone := GeneratePhoneNumber()
				return map[string]interface{}{
					"phoneNumber":     phone.PhoneNumber,
					"countryDialCode": phone.CountryDialCode,
				}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Empty Body",
			body: func() map[string]interface{} {
				return map[string]interface{}{}
			},
			buildStubs: func(ts *TestSuite, phone PhoneNumberData) {},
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

			// Extract phone data if present for buildStubs
			var phone PhoneNumberData
			if p, ok := body["_phone"].(PhoneNumberData); ok {
				phone = p
				delete(body, "_phone")
			}

			tc.buildStubs(ts, phone)

			handler := auth.NewHandler(ts.GetDeps())
			ts.App.Post("/auth/verify", handler.VerifyUserByPhoneNumberHandler)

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
