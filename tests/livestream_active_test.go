package tests

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/livestream"
	"go.uber.org/mock/gomock"
)

func TestGetMyActiveLiveStream(t *testing.T) {
	t.Run("returns the ongoing stream with credentials", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		hostID := RandomULID()
		streamID := RandomULID()
		ts.MockStore.EXPECT().GetActiveLiveStreamByHostID(gomock.Any(), hostID).
			Return(db.GetActiveLiveStreamByHostIDRow{
				ID: streamID, HostID: hostID, StreamID: streamID, RoomID: "room_x",
				Status: db.LiveStreamStatusLive, Latitude: 6.5, Longitude: 3.3,
				IsPublic: false, CreatedAt: time.Now(), UpdatedAt: time.Now(),
			}, nil)
		ts.MockStore.EXPECT().GetUserByID(gomock.Any(), hostID).
			Return(db.User{ID: hostID, Username: pgtype.Text{String: "host", Valid: true}}, nil)

		h := livestream.NewHandler(ts.GetDeps())
		ts.App.Get("/livestreams/me/active", ts.AuthMiddlewareForTest(), h.GetMyActiveLiveStreamHandler)

		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/livestreams/me/active", nil, ts.CreateToken(hostID))
		require.Equal(t, http.StatusOK, resp.Code)

		var body struct {
			Data struct {
				ID                string `json:"id"`
				IsPrivate         bool   `json:"isPrivate"`
				StreamCredentials *struct {
					CallID string `json:"callId"`
				} `json:"streamCredentials"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
		require.Equal(t, streamID, body.Data.ID)
		require.True(t, body.Data.IsPrivate)
		require.NotNil(t, body.Data.StreamCredentials)
	})

	t.Run("404 when nothing is ongoing", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		hostID := RandomULID()
		ts.MockStore.EXPECT().GetActiveLiveStreamByHostID(gomock.Any(), hostID).
			Return(db.GetActiveLiveStreamByHostIDRow{}, db.ErrRecordNotFound)

		h := livestream.NewHandler(ts.GetDeps())
		ts.App.Get("/livestreams/me/active", ts.AuthMiddlewareForTest(), h.GetMyActiveLiveStreamHandler)

		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/livestreams/me/active", nil, ts.CreateToken(hostID))
		require.Equal(t, http.StatusNotFound, resp.Code)
	})
}
