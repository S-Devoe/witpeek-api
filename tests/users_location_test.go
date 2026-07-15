package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
	"go.uber.org/mock/gomock"
)

// TestUpdateUserLocationDerivesCodes verifies that updating a user's location
// geocodes the coordinates server-side and stores country/state codes, which
// the posts feed later reads.
func TestUpdateUserLocationDerivesCodes(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()

	userID := RandomULID()

	ts.MockStore.EXPECT().
		GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
		Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: userID, PhoneNumber: "8012345678"}, nil)

	var captured db.UpdateUserLocationParams
	ts.MockStore.EXPECT().
		UpdateUserLocation(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, params db.UpdateUserLocationParams) error {
			captured = params
			return nil
		})

	deps := ts.GetDeps()
	deps.Geocoder = texasViewer // stub from posts_feed_test.go -> US / US-TX
	handler := users.NewHandler(deps)
	ts.App.Patch("/users/location", ts.AuthMiddlewareForTest(), handler.UpdateUserLocationHandler)

	token := ts.CreateToken(userID)
	body := map[string]interface{}{
		"latitude":  29.7604,
		"longitude": -95.3698,
	}
	resp := ts.MakeAuthenticatedRequest(http.MethodPatch, "/users/location", body, token)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "US", captured.CountryCode)
	require.Equal(t, "US-TX", captured.StateCode)
	require.Equal(t, 29.7604, captured.Latitude)
	require.Equal(t, -95.3698, captured.Longitude)
}
