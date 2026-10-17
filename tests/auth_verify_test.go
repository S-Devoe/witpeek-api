package tests

import (
	"crypto/sha256"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
	"github.com/witpeek/internal/auth"
	db "github.com/witpeek/internal/db/sqlc"
	"go.uber.org/mock/gomock"
)

func TestVerifyAccountByEmail(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()

	userID := RandomULID()
	hash := sha256.Sum256([]byte("1234"))

	ts.MockStore.EXPECT().GetUserByEmail(gomock.Any(), helpers.StringToPGText("user@example.com")).
		Return(db.GetUserByEmailRow{ID: userID}, nil)
	ts.MockStore.EXPECT().GetLatestTokenByUserID(gomock.Any(), gomock.Any()).
		Return(db.Token{UserID: userID, Hash: hash[:], ExpirationDate: time.Now().Add(time.Minute)}, nil)
	ts.MockStore.EXPECT().DeleteTokenByUserId(gomock.Any(), userID).AnyTimes().Return(nil)
	ts.MockStore.EXPECT().VerifyUserByID(gomock.Any(), userID).
		Return(db.VerifyUserByIDRow{ID: userID, IsAccountVerified: true}, nil)
	ts.MockStore.EXPECT().VerifyUserByEmail(gomock.Any(), gomock.Any()).Times(0)

	handler := auth.NewHandler(ts.GetDeps())
	ts.App.Post("/auth/verify", handler.VerifyUserByEmailHandler)
	resp := ts.MakeRequest(http.MethodPost, "/auth/verify", map[string]any{
		"email": "user@example.com", "otp": "1234",
	})
	require.Equal(t, http.StatusOK, resp.Code)
}

func TestVerifyAccountWrongOtpDoesNotPanic(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()

	userID := RandomULID()
	hash := sha256.Sum256([]byte("9999"))
	ts.MockStore.EXPECT().GetUserByEmail(gomock.Any(), gomock.Any()).
		Return(db.GetUserByEmailRow{ID: userID}, nil)
	ts.MockStore.EXPECT().GetLatestTokenByUserID(gomock.Any(), gomock.Any()).
		Return(db.Token{UserID: userID, Hash: hash[:], ExpirationDate: time.Now().Add(time.Minute)}, nil)

	handler := auth.NewHandler(ts.GetDeps())
	ts.App.Post("/auth/verify", handler.VerifyUserByEmailHandler)
	resp := ts.MakeRequest(http.MethodPost, "/auth/verify", map[string]any{
		"email": "user@example.com", "otp": "1234",
	})
	require.Equal(t, http.StatusBadRequest, resp.Code)
}
