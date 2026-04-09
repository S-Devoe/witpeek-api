package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"go.uber.org/mock/gomock"

	alertsettings "github.com/witpeek/internal/alert_settings"
)

func TestCreateAlertSettingsHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          map[string]any
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite, userID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Create Alert Settings",
			body: map[string]any{
				"alertType":   "public",
				"alertRadius": 5000,
				"radiusUnit":  "meters",
				"latitude":    40.7128,
				"longitude":   -74.0060,
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					AlertSettingsExist(gomock.Any(), gomock.Any()).
					Return(false, nil)

				ts.MockStore.EXPECT().
					CreateAlertSettings(gomock.Any(), gomock.Any()).
					Return(db.CreateAlertSettingsRow{
						ID:          RandomULID(),
						UserID:      userID,
						AlertType:   db.AlertTypePublic,
						AlertRadius: 5000,
						Latitude:    40.7128,
						Longitude:   -74.0060,
						CreatedAt:   time.Now(),
						UpdatedAt:   time.Now(),
					}, nil)

				ts.MockStore.EXPECT().
					UpdateUserLocation(gomock.Any(), gomock.Any()).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusCreated, resp.Code)
			},
		},
		{
			name: "Conflict - Already Exists",
			body: map[string]any{
				"alertType":   "public",
				"alertRadius": 5000,
				"radiusUnit":  "meters",
				"latitude":    40.7128,
				"longitude":   -74.0060,
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					AlertSettingsExist(gomock.Any(), gomock.Any()).
					Return(true, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusConflict, resp.Code)
			},
		},
		{
			name: "Validation Failed - Invalid Alert Type",
			body: map[string]any{
				"alertType":   "invalid",
				"alertRadius": 5000,
				"radiusUnit":  "meters",
				"latitude":    40.7128,
				"longitude":   -74.0060,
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
			body: map[string]any{
				"alertType":   "public",
				"alertRadius": 5000,
				"radiusUnit":  "meters",
				"latitude":    40.7128,
				"longitude":   -74.0060,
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

			handler := alertsettings.NewHandler(ts.GetDeps())
			ts.App.Post("/alert-settings", ts.AuthMiddlewareForTest(), handler.CreateAlertSettingsHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("POST", "/alert-settings", tc.body)
			} else {
				resp = ts.MakeAuthenticatedRequest("POST", "/alert-settings", tc.body, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetAlertSettingsHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite, userID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Get Alert Settings",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					GetAlertSettingsByUserID(gomock.Any(), gomock.Any()).
					Return(db.GetAlertSettingsByUserIDRow{
						ID:          RandomULID(),
						UserID:      userID,
						AlertType:   db.AlertTypePublic,
						AlertRadius: 10000,
						Latitude:    40.7128,
						Longitude:   -74.0060,
						CreatedAt:   time.Now(),
						UpdatedAt:   time.Now(),
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "Not Found",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					GetAlertSettingsByUserID(gomock.Any(), gomock.Any()).
					Return(db.GetAlertSettingsByUserIDRow{}, db.ErrRecordNotFound)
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

			handler := alertsettings.NewHandler(ts.GetDeps())
			ts.App.Get("/alert-settings", ts.AuthMiddlewareForTest(), handler.GetAlertSettingsHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("GET", "/alert-settings", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("GET", "/alert-settings", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestUpdateAlertSettingsHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          map[string]any
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite, userID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Update Alert Type",
			body: map[string]any{
				"alertType": "private",
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					UpdateAlertSettings(gomock.Any(), gomock.Any()).
					Return(db.UpdateAlertSettingsRow{
						ID:          RandomULID(),
						UserID:      userID,
						AlertType:   db.AlertTypePrivate,
						AlertRadius: 10000,
						Latitude:    40.7128,
						Longitude:   -74.0060,
						CreatedAt:   time.Now(),
						UpdatedAt:   time.Now(),
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "Not Found - No Settings to Update",
			body: map[string]any{
				"alertType": "private",
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					UpdateAlertSettings(gomock.Any(), gomock.Any()).
					Return(db.UpdateAlertSettingsRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Validation Failed - No Fields Provided",
			body: map[string]any{},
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
			body: map[string]any{
				"alertType": "private",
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

			handler := alertsettings.NewHandler(ts.GetDeps())
			ts.App.Patch("/alert-settings", ts.AuthMiddlewareForTest(), handler.UpdateAlertSettingsHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("PATCH", "/alert-settings", tc.body)
			} else {
				resp = ts.MakeAuthenticatedRequest("PATCH", "/alert-settings", tc.body, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
