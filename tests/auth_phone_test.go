package tests

import (
	"crypto/sha256"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/auth"
	db "github.com/witpeek/internal/db/sqlc"
	"go.uber.org/mock/gomock"
)

func phoneLookup(full string) db.GetUserByIdOrEmailorFullPhoneNumberParams {
	return db.GetUserByIdOrEmailorFullPhoneNumberParams{FullPhoneNumber: full}
}

func TestRequestLoginOtpByPhone(t *testing.T) {
	t.Run("looks the user up by dial code + phone number", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), phoneLookup("+2348031234567")).
			Times(1).Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
		ts.MockStore.EXPECT().GetUserByEmail(gomock.Any(), gomock.Any()).Times(0)

		handler := auth.NewHandler(ts.GetDeps())
		ts.App.Post("/auth/request-login-otp", handler.RequestLoginOtpHandler)
		resp := ts.MakeRequest(http.MethodPost, "/auth/request-login-otp", map[string]any{
			"phoneNumber": "8031234567", "countryDialCode": "+234",
		})
		require.Equal(t, http.StatusNotFound, resp.Code)
	})

	t.Run("falls back to a normalised number", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		gomock.InOrder(
			ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), phoneLookup("+234803 123 4567")).
				Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound),
			ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), phoneLookup("+2348031234567")).
				Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound),
		)

		handler := auth.NewHandler(ts.GetDeps())
		ts.App.Post("/auth/request-login-otp", handler.RequestLoginOtpHandler)
		resp := ts.MakeRequest(http.MethodPost, "/auth/request-login-otp", map[string]any{
			"phoneNumber": "803 123 4567", "countryDialCode": "+234",
		})
		require.Equal(t, http.StatusNotFound, resp.Code)
	})

	t.Run("phone wins over a legacy email", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), phoneLookup("+2348031234567")).
			Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
		ts.MockStore.EXPECT().GetUserByEmail(gomock.Any(), gomock.Any()).Times(0)

		handler := auth.NewHandler(ts.GetDeps())
		ts.App.Post("/auth/request-login-otp", handler.RequestLoginOtpHandler)
		resp := ts.MakeRequest(http.MethodPost, "/auth/request-login-otp", map[string]any{
			"phoneNumber": "8031234567", "countryDialCode": "+234", "email": "old@example.com",
		})
		require.Equal(t, http.StatusNotFound, resp.Code)
	})

	for name, body := range map[string]map[string]any{
		"invalid phone for dial code": {"phoneNumber": "12", "countryDialCode": "+234"},
		"missing dial code":           {"phoneNumber": "8031234567"},
		"empty body":                  {},
	} {
		t.Run(name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()
			handler := auth.NewHandler(ts.GetDeps())
			ts.App.Post("/auth/request-login-otp", handler.RequestLoginOtpHandler)
			resp := ts.MakeRequest(http.MethodPost, "/auth/request-login-otp", body)
			require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
		})
	}
}

func TestVerifyAccountByPhone(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()

	userID := RandomULID()
	hash := sha256.Sum256([]byte("1234"))

	ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), phoneLookup("+2348031234567")).
		Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: userID, FullPhoneNumber: "+2348031234567"}, nil)
	ts.MockStore.EXPECT().GetLatestTokenByUserID(gomock.Any(), gomock.Any()).
		Return(db.Token{UserID: userID, Hash: hash[:], ExpirationDate: time.Now().Add(time.Minute)}, nil)
	ts.MockStore.EXPECT().DeleteTokenByUserId(gomock.Any(), userID).AnyTimes().Return(nil)
	// Verification is by user ID, so it works for users who signed up without an email.
	ts.MockStore.EXPECT().VerifyUserByID(gomock.Any(), userID).
		Return(db.VerifyUserByIDRow{ID: userID, IsAccountVerified: true}, nil)
	ts.MockStore.EXPECT().VerifyUserByEmail(gomock.Any(), gomock.Any()).Times(0)

	handler := auth.NewHandler(ts.GetDeps())
	ts.App.Post("/auth/verify", handler.VerifyUserByEmailHandler)
	resp := ts.MakeRequest(http.MethodPost, "/auth/verify", map[string]any{
		"phoneNumber": "8031234567", "countryDialCode": "+234", "otp": "1234",
	})
	require.Equal(t, http.StatusOK, resp.Code)
}

func TestVerifyAccountWrongOtpDoesNotPanic(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()

	userID := RandomULID()
	hash := sha256.Sum256([]byte("9999"))
	ts.MockStore.EXPECT().GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
		Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: userID}, nil)
	ts.MockStore.EXPECT().GetLatestTokenByUserID(gomock.Any(), gomock.Any()).
		Return(db.Token{UserID: userID, Hash: hash[:], ExpirationDate: time.Now().Add(time.Minute)}, nil)

	handler := auth.NewHandler(ts.GetDeps())
	ts.App.Post("/auth/verify", handler.VerifyUserByEmailHandler)
	resp := ts.MakeRequest(http.MethodPost, "/auth/verify", map[string]any{
		"phoneNumber": "8031234567", "countryDialCode": "+234", "otp": "1234",
	})
	require.Equal(t, http.StatusBadRequest, resp.Code)
}
