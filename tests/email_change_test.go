package tests

import (
	"context"
	"crypto/sha256"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
	"go.uber.org/mock/gomock"
)

func TestVerifyEmailChange(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()
	ts.RequireRedis()

	userID := RandomULID()
	newEmail := "new_" + userID + "@example.com"
	require.NoError(t, ts.RedisClient.Client.Set(context.Background(), redisx.PendingEmailChangeKey(userID), newEmail, time.Minute).Err())

	hash := sha256.Sum256([]byte("1234"))
	ts.MockStore.EXPECT().GetLatestTokenByUserID(gomock.Any(), db.GetLatestTokenByUserIDParams{
		Scope: string(helpers.TokenScopeEmailChange), UserID: userID,
	}).Return(db.Token{ID: "t", UserID: userID, Hash: hash[:], ExpirationDate: time.Now().Add(time.Minute)}, nil)
	ts.MockStore.EXPECT().IncrementTokenAttempts(gomock.Any(), "t").Return(int32(1), nil)
	ts.MockStore.EXPECT().DeleteTokenByUserId(gomock.Any(), userID).Return(nil)
	ts.MockStore.EXPECT().UpdateUserEmail(gomock.Any(), db.UpdateUserEmailParams{
		ID: userID, Email: helpers.StringToPGText(newEmail),
	}).Return(nil)
	ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
		Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: userID, Email: helpers.StringToPGText(newEmail)}, nil)

	h := users.NewHandler(ts.GetDeps())
	ts.App.Post("/users/me/email/verify", ts.AuthMiddlewareForTest(), h.VerifyEmailChangeHandler)
	resp := ts.MakeAuthenticatedRequest(http.MethodPost, "/users/me/email/verify", map[string]any{"otp": "1234"}, ts.CreateToken(userID))
	require.Equal(t, http.StatusOK, resp.Code)

	// The pending change is consumed.
	n, err := ts.RedisClient.Client.Exists(context.Background(), redisx.PendingEmailChangeKey(userID)).Result()
	require.NoError(t, err)
	require.Zero(t, n)
}

func TestVerifyEmailChangeWithoutPending(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()
	ts.RequireRedis()

	ts.MockStore.EXPECT().UpdateUserEmail(gomock.Any(), gomock.Any()).Times(0)
	h := users.NewHandler(ts.GetDeps())
	ts.App.Post("/users/me/email/verify", ts.AuthMiddlewareForTest(), h.VerifyEmailChangeHandler)
	resp := ts.MakeAuthenticatedRequest(http.MethodPost, "/users/me/email/verify", map[string]any{"otp": "1234"}, ts.CreateToken(RandomULID()))
	require.Equal(t, http.StatusBadRequest, resp.Code)
}

func TestUpdateProfileWithTakenEmailIsRejected(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()
	ts.RequireRedis()

	userID := RandomULID()
	current := "me_" + userID + "@example.com"
	ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
		Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: userID, Email: helpers.StringToPGText(current)}, nil)
	ts.MockStore.EXPECT().GetUserByEmail(gomock.Any(), gomock.Any()).
		Return(db.GetUserByEmailRow{ID: RandomULID()}, nil)
	// Nothing is updated and no code is issued.
	ts.MockStore.EXPECT().UpdateUserProfile(gomock.Any(), gomock.Any()).Times(0)
	ts.MockStore.EXPECT().CreateToken(gomock.Any(), gomock.Any()).Times(0)

	h := users.NewHandler(ts.GetDeps())
	ts.App.Patch("/users/me", ts.AuthMiddlewareForTest(), h.UpdateUserHandler)
	resp := ts.MakeAuthenticatedRequest(http.MethodPatch, "/users/me", map[string]any{"email": "taken@example.com"}, ts.CreateToken(userID))
	require.Equal(t, http.StatusConflict, resp.Code)
}
