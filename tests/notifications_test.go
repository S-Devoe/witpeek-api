package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/notifications"
	"go.uber.org/mock/gomock"
)

func TestNotificationRegisterDevice(t *testing.T) {
	validBody := func(userID string) map[string]interface{} {
		return map[string]interface{}{
			"userId":      userID,
			"deviceToken": "test-device-token-123",
			"deviceType":  "ios",
			"deviceName":  "iPhone 14",
			"appVersion":  "1.0.0",
			"osVersion":   "16.0",
			"deviceId":    "device-id-123",
		}
	}

	testCases := []struct {
		name          string
		body          func(callerID string) map[string]interface{}
		authenticated bool
		buildStubs    func(ts *TestSuite, callerID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:          "OK - Register Device",
			body:          validBody,
			authenticated: true,
			buildStubs: func(ts *TestSuite, callerID string) {
				ts.MockStore.EXPECT().
					RegisterDeviceToken(gomock.Any(), gomock.Any()).
					Times(1).
					DoAndReturn(func(_ any, arg db.RegisterDeviceTokenParams) (db.UserDevice, error) {
						require.Equal(t, callerID, arg.UserID)
						return db.UserDevice{}, nil
					})
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			// The userId in the body is ignored: a caller can't register a device
			// to receive someone else's notifications.
			name:          "OK - Body userId Is Ignored",
			body:          func(string) map[string]interface{} { return validBody(RandomULID()) },
			authenticated: true,
			buildStubs: func(ts *TestSuite, callerID string) {
				ts.MockStore.EXPECT().
					RegisterDeviceToken(gomock.Any(), gomock.Any()).
					Times(1).
					DoAndReturn(func(_ any, arg db.RegisterDeviceTokenParams) (db.UserDevice, error) {
						require.Equal(t, callerID, arg.UserID)
						return db.UserDevice{}, nil
					})
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:          "Unauthorized - No Token",
			body:          validBody,
			authenticated: false,
			buildStubs: func(ts *TestSuite, _ string) {
				ts.MockStore.EXPECT().RegisterDeviceToken(gomock.Any(), gomock.Any()).Times(0)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
		{
			name: "Validation Failed - Missing Device Token",
			body: func(string) map[string]interface{} {
				return map[string]interface{}{"deviceType": "ios"}
			},
			authenticated: true,
			buildStubs:    func(ts *TestSuite, _ string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Validation Failed - Invalid Device Type",
			body: func(string) map[string]interface{} {
				return map[string]interface{}{
					"deviceToken": "test-device-token-123",
					"deviceType":  "invalid",
				}
			},
			authenticated: true,
			buildStubs:    func(ts *TestSuite, _ string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			// Skip if Redis is not available (required for notification handlers)
			ts.RequireRedis()

			callerID := RandomULID()
			tc.buildStubs(ts, callerID)

			handler := notifications.NewNotificationHandler(ts.GetDeps())
			ts.App.Post("/notifications/register-device", ts.AuthMiddlewareForTest(), handler.RegisterDeviceHandler)

			var resp *TestResponse
			if tc.authenticated {
				resp = ts.MakeAuthenticatedRequest(http.MethodPost, "/notifications/register-device", tc.body(callerID), ts.CreateToken(callerID))
			} else {
				resp = ts.MakeRequest(http.MethodPost, "/notifications/register-device", tc.body(callerID))
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestNotificationDeactivateDevice(t *testing.T) {
	testCases := []struct {
		name          string
		deviceToken   string // Device token from URL param
		authenticated bool
		buildStubs    func(ts *TestSuite, callerID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:          "OK - Deactivate Own Device",
			deviceToken:   "test-device-token-123",
			authenticated: true,
			buildStubs: func(ts *TestSuite, callerID string) {
				ts.MockStore.EXPECT().
					DeactivateUserDeviceToken(gomock.Any(), db.DeactivateUserDeviceTokenParams{
						DeviceToken: "test-device-token-123",
						UserID:      callerID,
					}).
					Times(1).
					Return(int64(1), nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:          "Not Found - Someone Else's Device",
			deviceToken:   "other-users-token",
			authenticated: true,
			buildStubs: func(ts *TestSuite, _ string) {
				ts.MockStore.EXPECT().
					DeactivateUserDeviceToken(gomock.Any(), gomock.Any()).
					Times(1).
					Return(int64(0), nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:          "Unauthorized - No Token",
			deviceToken:   "test-device-token-123",
			authenticated: false,
			buildStubs: func(ts *TestSuite, _ string) {
				ts.MockStore.EXPECT().DeactivateUserDeviceToken(gomock.Any(), gomock.Any()).Times(0)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
		{
			name:          "Not Found - Missing Device Token",
			deviceToken:   "", // Empty device token - route won't match
			authenticated: true,
			buildStubs:    func(ts *TestSuite, _ string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			// Skip if Redis is not available (required for notification handlers)
			ts.RequireRedis()

			callerID := RandomULID()
			tc.buildStubs(ts, callerID)

			handler := notifications.NewNotificationHandler(ts.GetDeps())
			ts.App.Delete("/notifications/deactivate-device/:deviceToken", ts.AuthMiddlewareForTest(), handler.DeactivateDeviceHandler)

			url := "/notifications/deactivate-device/" + tc.deviceToken
			var resp *TestResponse
			if tc.authenticated {
				resp = ts.MakeAuthenticatedRequest(http.MethodDelete, url, nil, ts.CreateToken(callerID))
			} else {
				resp = ts.MakeRequest(http.MethodDelete, url, nil)
			}
			tc.checkResponse(t, resp)
		})
	}
}
