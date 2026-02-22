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
	testCases := []struct {
		name          string
		body          map[string]interface{}
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Register Device",
			body: map[string]interface{}{
				"userId":      RandomULID(),
				"deviceToken": "test-device-token-123",
				"deviceType":  "ios",
				"deviceName":  "iPhone 14",
				"appVersion":  "1.0.0",
				"osVersion":   "16.0",
				"deviceId":    "device-id-123",
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					RegisterDeviceToken(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.UserDevice{}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "Validation Failed - Missing User ID",
			body: map[string]interface{}{
				"deviceToken": "test-device-token-123",
				"deviceType":  "ios",
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Validation Failed - Missing Device Token",
			body: map[string]interface{}{
				"userId":     RandomULID(),
				"deviceType": "ios",
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Validation Failed - Invalid Device Type",
			body: map[string]interface{}{
				"userId":      RandomULID(),
				"deviceToken": "test-device-token-123",
				"deviceType":  "invalid",
			},
			buildStubs: func(ts *TestSuite) {},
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

			tc.buildStubs(ts)

			handler := notifications.NewNotificationHandler(ts.GetDeps())
			ts.App.Post("/notifications/register-device", handler.RegisterDeviceHandler)

			resp := ts.MakeRequest(http.MethodPost, "/notifications/register-device", tc.body)
			tc.checkResponse(t, resp)
		})
	}
}

func TestNotificationDeactivateDevice(t *testing.T) {
	testCases := []struct {
		name          string
		deviceToken   string // Device token from URL param
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:        "OK - Deactivate Device",
			deviceToken: "test-device-token-123",
			buildStubs: func(ts *TestSuite) {
				// DeactivateDevice calls store.DeactivateDevice
				ts.MockStore.EXPECT().
					DeactivateDevice(gomock.Any(), "test-device-token-123").
					Times(1).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:        "Not Found - Missing Device Token",
			deviceToken: "", // Empty device token - route won't match
			buildStubs:  func(ts *TestSuite) {},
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

			tc.buildStubs(ts)

			handler := notifications.NewNotificationHandler(ts.GetDeps())
			ts.App.Delete("/notifications/deactivate-device/:deviceToken", handler.DeactivateDeviceHandler)

			// URL path includes the device token
			url := "/notifications/deactivate-device/" + tc.deviceToken
			resp := ts.MakeRequest(http.MethodDelete, url, nil)
			tc.checkResponse(t, resp)
		})
	}
}
