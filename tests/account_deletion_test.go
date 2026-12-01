package tests

import (
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/users"
	"go.uber.org/mock/gomock"
)

func TestDeleteAccount(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()
	ts.RequireRedis()

	userID := RandomULID()
	token := ts.CreateToken(userID)

	ts.MockStore.EXPECT().SoftDeleteUserTx(gomock.Any(), userID).
		Return(db.SoftDeleteUserResult{}, nil).Times(1)

	h := users.NewHandler(ts.GetDeps())
	auth, rejectDeleted := ts.AuthMiddlewareForTest(), middleware.RejectDeletedUsers(ts.RedisClient)
	ts.App.Delete("/users/me", auth, rejectDeleted, h.DeleteAccountHandler)
	ts.App.Get("/ping", auth, rejectDeleted, func(c fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	// The token works before deletion.
	resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/ping", nil, token)
	require.Equal(t, http.StatusOK, resp.Code)

	resp = ts.MakeAuthenticatedRequest(http.MethodDelete, "/users/me", nil, token)
	require.Equal(t, http.StatusOK, resp.Code)

	// An access token issued before the deletion is now rejected.
	resp = ts.MakeAuthenticatedRequest(http.MethodGet, "/ping", nil, token)
	require.Equal(t, http.StatusUnauthorized, resp.Code)
}

func TestDeleteAccountAlreadyDeleted(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()

	userID := RandomULID()
	ts.MockStore.EXPECT().SoftDeleteUserTx(gomock.Any(), userID).
		Return(db.SoftDeleteUserResult{}, db.ErrRecordNotFound)

	h := users.NewHandler(ts.GetDeps())
	ts.App.Delete("/users/me", ts.AuthMiddlewareForTest(), h.DeleteAccountHandler)

	resp := ts.MakeAuthenticatedRequest(http.MethodDelete, "/users/me", nil, ts.CreateToken(userID))
	require.Equal(t, http.StatusNotFound, resp.Code)
}
