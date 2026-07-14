package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
	"go.uber.org/mock/gomock"
)

func TestSearchUsersHandler(t *testing.T) {
	t.Run("returns matching users with follow status and mapped fields", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		viewer := RandomVerifiedUser()
		matchID := RandomULID()

		var capturedSearch db.SearchUsersParams
		ts.MockStore.EXPECT().
			SearchUsersCount(gomock.Any(), gomock.Any()).
			Return(int64(1), nil)
		ts.MockStore.EXPECT().
			SearchUsers(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.SearchUsersParams) ([]db.SearchUsersRow, error) {
				capturedSearch = params
				return []db.SearchUsersRow{
					{
						ID:          matchID,
						Name:        pgtype.Text{String: "Jane Doe", Valid: true},
						Username:    pgtype.Text{String: "janedoe", Valid: true},
						ImageUrl:    pgtype.Text{String: "https://example.com/jane.jpg", Valid: true},
						ProfileType: db.UserProfileTypeCivilian,
						Country:     "US",
						IsFollowing: true,
					},
				}, nil
			})

		handler := users.NewHandler(ts.GetDeps())
		ts.App.Get("/users/search", ts.AuthMiddlewareForTest(), handler.SearchUsersHandler)

		token := ts.CreateToken(viewer.ID)
		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/users/search?q=jane", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)

		// The store must be scoped to the current viewer and receive the term.
		require.Equal(t, viewer.ID, capturedSearch.CurrentUserID)
		require.Equal(t, "jane", capturedSearch.Query.String)

		var body struct {
			Data struct {
				Results []users.SearchUserResponse `json:"results"`
			} `json:"data"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Len(t, body.Data.Results, 1)

		got := body.Data.Results[0]
		require.Equal(t, matchID, got.ID)
		require.Equal(t, "janedoe", *got.Username)
		require.Equal(t, "Jane Doe", *got.Name)
		require.Equal(t, "https://example.com/jane.jpg", *got.ImageUrl)
		require.True(t, got.IsFollowing)
		require.False(t, got.IsLive)
	})

	t.Run("trims whitespace around the search term", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		viewer := RandomVerifiedUser()

		var capturedCount db.SearchUsersCountParams
		ts.MockStore.EXPECT().
			SearchUsersCount(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, params db.SearchUsersCountParams) (int64, error) {
				capturedCount = params
				return 0, nil
			})
		ts.MockStore.EXPECT().
			SearchUsers(gomock.Any(), gomock.Any()).
			Return([]db.SearchUsersRow{}, nil)

		handler := users.NewHandler(ts.GetDeps())
		ts.App.Get("/users/search", ts.AuthMiddlewareForTest(), handler.SearchUsersHandler)

		token := ts.CreateToken(viewer.ID)
		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/users/search?q=%20%20jane%20%20", nil, token)

		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, "jane", capturedCount.Query.String, "search term must be trimmed before hitting the store")
	})

	t.Run("rejects a missing search term", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		viewer := RandomVerifiedUser()

		// No store calls expected when validation fails.
		handler := users.NewHandler(ts.GetDeps())
		ts.App.Get("/users/search", ts.AuthMiddlewareForTest(), handler.SearchUsersHandler)

		token := ts.CreateToken(viewer.ID)
		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/users/search?q=", nil, token)

		require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
	})
}
