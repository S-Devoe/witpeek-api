package tests

import (
	"context"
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
// they don't need to load the real boundary dataset.
type stubGeocoder struct {
	loc geo.Location
	err error
}

func (s stubGeocoder) ReverseGeocode(latitude, longitude float64) (geo.Location, error) {
	return s.loc, s.err
}

// Houston, Texas — the viewer location used across these tests.
const (
	houstonLat = "29.7604"
	houstonLng = "-95.3698"
)

var texasViewer = stubGeocoder{loc: geo.Location{CountryCode: "US", StateCode: "US-TX", StateName: "Texas"}}

// TestFeedStateBasedFiltering verifies that the feed endpoint derives the
// viewer's state/country from coordinates and passes them to the queries:
// local = viewer's state, national = viewer's country + not their state,
// international = outside the viewer's country.
func TestFeedStateBasedFiltering(t *testing.T) {
	t.Run("local feed queries by the viewer's state", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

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
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=local&latitude="+houstonLat+"&longitude="+houstonLng+"&countryCode=US", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "US-TX", captured.StateCode, "local feed must filter by the viewer's derived state")
	})

	t.Run("national feed queries same country excluding the viewer's state", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		var captured db.GetNationalPostsParams
		ts.MockStore.EXPECT().
			GetNationalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetNationalPostsParams) ([]db.GetNationalPostsRow, error) {
				captured = params
				return []db.GetNationalPostsRow{}, nil
			})

		deps := ts.GetDeps()
		deps.Geocoder = texasViewer
		handler := posts.NewHandler(deps)
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=national&latitude="+houstonLat+"&longitude="+houstonLng+"&countryCode=US", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "US", captured.CountryCode)
		require.Equal(t, "US-TX", captured.StateCode, "national feed must exclude the viewer's state")
	})

	t.Run("international feed uses the derived country over the client-sent one", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		var captured db.GetInternationalPostsParams
		ts.MockStore.EXPECT().
			GetInternationalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetInternationalPostsParams) ([]db.GetInternationalPostsRow, error) {
				captured = params
				return []db.GetInternationalPostsRow{}, nil
			})

		deps := ts.GetDeps()
		deps.Geocoder = texasViewer
		handler := posts.NewHandler(deps)
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		// Client claims NG, but the coordinates are in the US — the derived
		// country must win so the sections stay consistent with each other.
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=international&latitude="+houstonLat+"&longitude="+houstonLng+"&countryCode=NG", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "US", captured.CountryCode)
	})

	t.Run("falls back to radius search when the state cannot be resolved", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		var captured db.GetLocalPostsParams
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetLocalPostsParams) ([]db.GetLocalPostsRow, error) {
				captured = params
				return []db.GetLocalPostsRow{}, nil
			})

		deps := ts.GetDeps()
		deps.Geocoder = stubGeocoder{err: geo.ErrLocationNotFound}
		handler := posts.NewHandler(deps)
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=local&latitude=0&longitude=-30&countryCode=US", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Empty(t, captured.StateCode, "unresolvable coordinates must trigger the radius fallback")
		require.Equal(t, posts.LocalRadius("US"), captured.Radius)
	})

	t.Run("nil geocoder keeps the endpoint working via radius fallback", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		var captured db.GetLocalPostsParams
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.GetLocalPostsParams) ([]db.GetLocalPostsRow, error) {
				captured = params
				return []db.GetLocalPostsRow{}, nil
			})

		handler := posts.NewHandler(ts.GetDeps()) // Geocoder is nil here
		ts.App.Get("/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		token := ts.CreateToken(RandomVerifiedUser().ID)
		resp := ts.MakeAuthenticatedRequest("GET", "/posts?postType=local&latitude="+houstonLat+"&longitude="+houstonLng+"&countryCode=US", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Empty(t, captured.StateCode)
	})
}

// TestCreatePostDerivesLocationCode verifies that a new post is bucketed by
// the state its coordinates fall in, not by whatever the client sends.
func TestCreatePostDerivesLocationCode(t *testing.T) {
	t.Run("location code comes from the post coordinates", func(t *testing.T) {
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
	})

	t.Run("keeps the client location code when coordinates cannot be resolved", func(t *testing.T) {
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
		require.Equal(t, "US-NY", captured.LocationCode)
	})
}
