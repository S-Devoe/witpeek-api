package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/posts"
	"go.uber.org/mock/gomock"
)

func TestGetPostsForMapHandler(t *testing.T) {
	// clearMapCache makes the DB path deterministic despite the shared global
	// cache key in the real Redis used by the suite.
	clearMapCache := func(ts *TestSuite) {
		if ts.RedisClient != nil {
			ts.RedisClient.Client.Del(context.Background(), posts.MapPostsCacheKey)
		}
	}

	t.Run("returns last-24h posts with no pagination or per-viewer state", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		clearMapCache(ts)
		defer clearMapCache(ts)

		postID := RandomULID()
		ts.MockStore.EXPECT().
			GetPostsForMap(gomock.Any()).
			Return([]db.GetPostsForMapRow{
				{
					ID:           postID,
					AuthorID:     RandomULID(),
					Content:      pgtype.Text{String: "on the map", Valid: true},
					LocationCode: "US-TX",
					CountryCode:  "US",
					StateCode:    "US-TX",
					Latitude:     29.7604,
					Longitude:    -95.3698,
					LikesCount:   3,
					CreatedAt:    time.Now(),
				},
			}, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/posts/map", ts.AuthMiddlewareForTest(), handler.GetPostsForMapHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/posts/map", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)

		var body struct {
			Data posts.GetPostsForMapResponse `json:"data"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Len(t, body.Data.Results, 1)

		got := body.Data.Results[0]
		require.Equal(t, postID, got.ID)
		require.Equal(t, 29.7604, got.Latitude)
		require.Equal(t, -95.3698, got.Longitude)
		require.Equal(t, "US-TX", got.StateCode)
		require.False(t, got.IsLiked, "global map payload must not carry per-viewer like state")
	})

	t.Run("serves repeat requests from the cache", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		if ts.RedisClient == nil {
			t.Skip("cache behaviour requires Redis")
		}
		clearMapCache(ts)
		defer clearMapCache(ts)

		// The DB must be hit at most once; the second request comes from cache.
		ts.MockStore.EXPECT().
			GetPostsForMap(gomock.Any()).
			Return([]db.GetPostsForMapRow{
				{ID: RandomULID(), AuthorID: RandomULID(), CreatedAt: time.Now()},
			}, nil).
			Times(1)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/posts/map", ts.AuthMiddlewareForTest(), handler.GetPostsForMapHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)

		first := ts.MakeAuthenticatedRequest(http.MethodGet, "/posts/map", nil, token)
		require.Equal(t, http.StatusOK, first.Code)

		second := ts.MakeAuthenticatedRequest(http.MethodGet, "/posts/map", nil, token)
		require.Equal(t, http.StatusOK, second.Code)
	})
}
