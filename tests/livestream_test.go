package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/livestream"
	"go.uber.org/mock/gomock"
)

func TestCreateLiveStreamHandler(t *testing.T) {
	testCases := []struct {
		name          string
		body          map[string]interface{}
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite, userID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "Unauthorized - No Token",
			body: map[string]interface{}{
				"locationCode": "US-NY",
				"latitude":     40.7128,
				"longitude":    -74.0060,
			},
			setupAuth:  func(ts *TestSuite) string { return "" },
			buildStubs: func(ts *TestSuite, userID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
		{
			name: "Validation Failed - Missing Location Code",
			body: map[string]interface{}{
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
			name: "Validation Failed - Invalid Latitude",
			body: map[string]interface{}{
				"locationCode": "US-NY",
				"latitude":     100.0, // Invalid - must be between -90 and 90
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
			name: "Conflict - Already Has Active Stream",
			body: map[string]interface{}{
				"locationCode": "US-NY",
				"latitude":     40.7128,
				"longitude":    -74.0060,
			},
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					GetActiveLiveStreamByHostID(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetActiveLiveStreamByHostIDRow{ID: RandomULID()}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusConflict, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token := tc.setupAuth(ts)
			tc.buildStubs(ts, "")

			handler := livestream.NewHandler(ts.GetDeps())
			ts.App.Post("/livestreams", ts.AuthMiddlewareForTest(), handler.CreateLiveStreamHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodPost, "/livestreams", tc.body)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodPost, "/livestreams", tc.body, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

// Note: Most livestream handlers are stubs that return "not yet implemented"
// Tests for those handlers are skipped until they are implemented.

func TestGetLiveStreamHandler_Stub(t *testing.T) {
	t.Run("returns not implemented", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		streamID := RandomULID()

		handler := livestream.NewHandler(ts.GetDeps())
		ts.App.Get("/livestreams/:streamId", ts.AuthMiddlewareForTest(), handler.GetLiveStreamHandler)

		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/livestreams/"+streamID, nil, token)
		// This handler is a stub, so it returns 404 "not yet implemented"
		require.Equal(t, http.StatusNotFound, resp.Code)
	})
}
