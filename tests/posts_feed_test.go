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
	"github.com/witpeek/internal/geo"
	"github.com/witpeek/internal/posts"
	"go.uber.org/mock/gomock"
)

// stubGeocoder is a deterministic geo.ReverseGeocoder for handler tests so
// they don't need to reach the real geocoding API.
type stubGeocoder struct {
	loc geo.Location
	err error
}

func (s stubGeocoder) ReverseGeocode(latitude, longitude float64) (geo.Location, error) {
	return s.loc, s.err
}

var texasViewer = stubGeocoder{loc: geo.Location{CountryCode: "US", StateCode: "US-TX", StateName: "Texas"}}

// texasFeedLocation is the viewer's stored feed location used across these tests.
func texasFeedLocation() db.GetUserFeedLocationRow {
	return db.GetUserFeedLocationRow{
		CountryCode: "US",
		StateCode:   "US-TX",
		HasLocation: true,
	}
}

// TestFeedStateBasedFiltering verifies that the feed endpoint reads the viewer's
// stored country/state (no client coordinates) and passes them to the queries:
// local = viewer's state, national = viewer's country + not their state,
// international = outside the viewer's country.
func TestFeedStateBasedFiltering(t *testing.T) {
	t.Run("local feed queries by the viewer's stored state", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(texasFeedLocation(), nil)

		var captured db.GetLocalPostsParams
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetLocalPostsParams) ([]db.GetLocalPostsRow, error) {
				captured = params
				return []db.GetLocalPostsRow{}, nil
			})

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=local", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "US-TX", captured.StateCode, "local feed must filter by the viewer's stored state")
	})

	t.Run("national feed queries same country excluding the viewer's state", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(texasFeedLocation(), nil)

		var captured db.GetNationalPostsParams
		ts.MockStore.EXPECT().
			GetNationalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetNationalPostsParams) ([]db.GetNationalPostsRow, error) {
				captured = params
				return []db.GetNationalPostsRow{}, nil
			})

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=national", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "US", captured.CountryCode)
		require.Equal(t, "US-TX", captured.StateCode, "national feed must exclude the viewer's state")
	})

	t.Run("international feed uses the viewer's stored country", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(texasFeedLocation(), nil)

		var captured db.GetInternationalPostsParams
		ts.MockStore.EXPECT().
			GetInternationalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetInternationalPostsParams) ([]db.GetInternationalPostsRow, error) {
				captured = params
				return []db.GetInternationalPostsRow{}, nil
			})

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=international", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "US", captured.CountryCode)
	})

	t.Run("lazy-backfills codes from the stored point when none are saved yet", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		// The user has a location point but no derived codes yet.
		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(db.GetUserFeedLocationRow{
				CountryCode: "",
				StateCode:   "",
				Latitude:    29.7604,
				Longitude:   -95.3698,
				HasLocation: true,
			}, nil)

		// The geocoded codes must be persisted for next time.
		var persisted db.UpdateUserGeoCodesParams
		ts.MockStore.EXPECT().
			UpdateUserGeoCodes(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.UpdateUserGeoCodesParams) error {
				persisted = params
				return nil
			})

		var captured db.GetLocalPostsParams
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetLocalPostsParams) ([]db.GetLocalPostsRow, error) {
				captured = params
				return []db.GetLocalPostsRow{}, nil
			})

		deps := ts.GetDeps()
		deps.Geocoder = texasViewer
		handler := posts.NewHandler(deps)
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=local", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "US", persisted.CountryCode)
		require.Equal(t, "US-TX", persisted.StateCode)
		require.Equal(t, "US-TX", captured.StateCode)
	})

	t.Run("returns an empty feed when the viewer has no location", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(db.GetUserFeedLocationRow{HasLocation: false}, nil)

		// No feed query should be issued when there is nothing to bucket against.
		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=local", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)

		var body struct {
			Data struct {
				Results []posts.PostResponse `json:"results"`
			} `json:"data"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Empty(t, body.Data.Results)
	})
}

// TestCreatePostDerivesLocationCode verifies that a new post is bucketed by the
// state its coordinates fall in, not by whatever the client sends.
func TestCreatePostDerivesLocationCode(t *testing.T) {
	t.Run("country/state codes come from the post coordinates", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		userID := RandomULID()
		postID := RandomULID()

		var captured db.CreatePostParams
		ts.MockStore.EXPECT().
			CreatePost(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.CreatePostParams) (db.CreatePostRow, error) {
				captured = params
				return db.CreatePostRow{
					ID:           postID,
					AuthorID:     userID,
					Content:      pgtype.Text{String: "Howdy from Houston", Valid: true},
					LocationCode: params.LocationCode,
					CountryCode:  params.CountryCode,
					StateCode:    params.StateCode,
					CreatedAt:    time.Now(),
				}, nil
			})
		ts.MockStore.EXPECT().
			CreateIncidentResponseSettings(gomock.Any(), gomock.Any()).
			Return(db.IncidentResponseSetting{
				ID:         RandomULID(),
				SourceType: db.IncidentSourceType("post"),
				SourceID:   postID,
				AuthorID:   userID,
			}, nil)
		ts.MockStore.EXPECT().
			GetUserByID(gomock.Any(), gomock.Any()).
			Return(db.User{ID: userID, Name: pgtype.Text{String: "Test User", Valid: true}}, nil)

		deps := ts.GetDeps()
		deps.Geocoder = texasViewer
		handler := posts.NewHandler(deps)
		ts.App.Post("/posts", ts.AuthMiddlewareForTest(), handler.CreatePostHandler)

		token := ts.CreateToken(userID)
		body := map[string]interface{}{
			"content": "Howdy from Houston",
			// Client claims New York, but the coordinates are in Texas.
			"locationCode": "US-NY",
			"latitude":     29.7604,
			"longitude":    -95.3698,
		}
		resp := ts.MakeAuthenticatedRequest("POST", "/posts", body, token)

		require.Equal(t, http.StatusCreated, resp.Code)
		require.Equal(t, "US-TX", captured.LocationCode, "post must be bucketed by the state its coordinates fall in")
		require.Equal(t, "US", captured.CountryCode)
		require.Equal(t, "US-TX", captured.StateCode)
	})

	t.Run("falls back to the client code when coordinates cannot be resolved", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		userID := RandomULID()
		postID := RandomULID()

		var captured db.CreatePostParams
		ts.MockStore.EXPECT().
			CreatePost(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.CreatePostParams) (db.CreatePostRow, error) {
				captured = params
				return db.CreatePostRow{
					ID:           postID,
					AuthorID:     userID,
					Content:      pgtype.Text{String: "Post from a boat", Valid: true},
					LocationCode: params.LocationCode,
					CountryCode:  params.CountryCode,
					StateCode:    params.StateCode,
					CreatedAt:    time.Now(),
				}, nil
			})
		ts.MockStore.EXPECT().
			CreateIncidentResponseSettings(gomock.Any(), gomock.Any()).
			Return(db.IncidentResponseSetting{
				ID:         RandomULID(),
				SourceType: db.IncidentSourceType("post"),
				SourceID:   postID,
				AuthorID:   userID,
			}, nil)
		ts.MockStore.EXPECT().
			GetUserByID(gomock.Any(), gomock.Any()).
			Return(db.User{ID: userID, Name: pgtype.Text{String: "Test User", Valid: true}}, nil)

		deps := ts.GetDeps()
		deps.Geocoder = stubGeocoder{err: geo.ErrLocationNotFound}
		handler := posts.NewHandler(deps)
		ts.App.Post("/posts", ts.AuthMiddlewareForTest(), handler.CreatePostHandler)

		token := ts.CreateToken(userID)
		body := map[string]interface{}{
			"content":      "Post from a boat",
			"locationCode": "US-NY",
			"latitude":     0,
			"longitude":    -30,
		}
		resp := ts.MakeAuthenticatedRequest("POST", "/posts", body, token)

		require.Equal(t, http.StatusCreated, resp.Code)
		// Codes are derived from the client-supplied location code as a fallback.
		require.Equal(t, "US-NY", captured.LocationCode)
		require.Equal(t, "US", captured.CountryCode)
		require.Equal(t, "US-NY", captured.StateCode)
	})
}
