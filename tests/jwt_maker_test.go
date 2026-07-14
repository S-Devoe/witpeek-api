package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	tokenizer "github.com/witpeek/internal/auth_token"
)

func TestNewJWTMaker(t *testing.T) {
	t.Run("success - create JWT maker with valid secret", func(t *testing.T) {
		secret := "12345678901234567890123456789012" // 32 characters
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)
		require.NotNil(t, maker)
	})

	t.Run("fail - create JWT maker with short secret", func(t *testing.T) {
		secret := "short"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.Error(t, err)
		require.Nil(t, maker)
		require.Contains(t, err.Error(), "at least")
	})

	t.Run("fail - create JWT maker with empty secret", func(t *testing.T) {
		secret := ""
		maker, err := tokenizer.NewJWTMaker(secret)
		require.Error(t, err)
		require.Nil(t, maker)
	})
}

func TestCreateToken(t *testing.T) {
	t.Run("success - create token", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		duration := time.Hour

		token, payload, err := maker.CreateToken(userID, duration)
		require.NoError(t, err)
		require.NotEmpty(t, token)
		require.NotNil(t, payload)
		require.Equal(t, userID, payload.Sub)
		require.WithinDuration(t, time.Now(), payload.IssuedAt, time.Second)
		require.WithinDuration(t, time.Now().Add(duration), payload.ExpiredAt, time.Second)
	})

	t.Run("success - create token with different duration", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		duration := 24 * time.Hour

		token, payload, err := maker.CreateToken(userID, duration)
		require.NoError(t, err)
		require.NotEmpty(t, token)
		require.NotNil(t, payload)
		require.WithinDuration(t, time.Now().Add(duration), payload.ExpiredAt, time.Second)
	})
}

func TestVerifyToken(t *testing.T) {
	t.Run("success - verify valid token", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		duration := time.Hour

		token, _, err := maker.CreateToken(userID, duration)
		require.NoError(t, err)

		payload, err := maker.VerifyToken(token)
		require.NoError(t, err)
		require.NotNil(t, payload)
		require.Equal(t, userID, payload.Sub)
	})

	t.Run("fail - verify expired token", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		duration := -time.Hour // Negative duration = already expired

		token, _, err := maker.CreateToken(userID, duration)
		require.NoError(t, err)

		payload, err := maker.VerifyToken(token)
		require.Error(t, err)
		require.Nil(t, payload)
		require.ErrorIs(t, err, tokenizer.ErrExpiredToken)
	})

	t.Run("fail - verify invalid token", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		invalidToken := "invalid.token.string"

		payload, err := maker.VerifyToken(invalidToken)
		require.Error(t, err)
		require.Nil(t, payload)
	})

	t.Run("fail - verify token with wrong secret", func(t *testing.T) {
		secret1 := "12345678901234567890123456789012"
		secret2 := "abcdefghijklmnopqrstuvwxyz123456"

		maker1, err := tokenizer.NewJWTMaker(secret1)
		require.NoError(t, err)

		maker2, err := tokenizer.NewJWTMaker(secret2)
		require.NoError(t, err)

		userID := RandomULID()
		duration := time.Hour

		token, _, err := maker1.CreateToken(userID, duration)
		require.NoError(t, err)

		// Verify with different maker (different secret)
		payload, err := maker2.VerifyToken(token)
		require.Error(t, err)
		require.Nil(t, payload)
	})

	t.Run("fail - verify empty token", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		payload, err := maker.VerifyToken("")
		require.Error(t, err)
		require.Nil(t, payload)
	})
}

func TestPayloadValid(t *testing.T) {
	t.Run("success - valid payload", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		duration := time.Hour

		_, payload, err := maker.CreateToken(userID, duration)
		require.NoError(t, err)

		err = payload.Valid()
		require.NoError(t, err)
	})

	t.Run("fail - expired payload", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		duration := -time.Hour // Already expired

		_, payload, err := maker.CreateToken(userID, duration)
		require.NoError(t, err)

		err = payload.Valid()
		require.Error(t, err)
		require.ErrorIs(t, err, tokenizer.ErrExpiredToken)
	})
}

func TestVerifyTokenIgnoringExpiry(t *testing.T) {
	const secret = "12345678901234567890123456789012"

	t.Run("returns payload for an expired token (used by refresh flow)", func(t *testing.T) {
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()

		// Expired access token, exactly the case the refresh endpoint must handle.
		token, _, err := maker.CreateToken(userID, -time.Hour)
		require.NoError(t, err)

		// VerifyToken (strict) must still reject it...
		_, err = maker.VerifyToken(token)
		require.ErrorIs(t, err, tokenizer.ErrExpiredToken)

		// ...but the refresh path recovers the user id anyway.
		payload, err := maker.VerifyTokenIgnoringExpiry(token)
		require.NoError(t, err)
		require.NotNil(t, payload)
		require.Equal(t, userID, payload.Sub)
	})

	t.Run("also works for a still-valid token", func(t *testing.T) {
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		token, _, err := maker.CreateToken(userID, time.Hour)
		require.NoError(t, err)

		payload, err := maker.VerifyTokenIgnoringExpiry(token)
		require.NoError(t, err)
		require.Equal(t, userID, payload.Sub)
	})

	t.Run("rejects a token signed with a different secret", func(t *testing.T) {
		maker1, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)
		maker2, err := tokenizer.NewJWTMaker("abcdefghijklmnopqrstuvwxyz123456")
		require.NoError(t, err)

		token, _, err := maker1.CreateToken(RandomULID(), -time.Hour)
		require.NoError(t, err)

		// Signature is still enforced even though expiry is ignored.
		payload, err := maker2.VerifyTokenIgnoringExpiry(token)
		require.Error(t, err)
		require.Nil(t, payload)
	})

	t.Run("rejects a malformed token", func(t *testing.T) {
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		payload, err := maker.VerifyTokenIgnoringExpiry("not.a.jwt")
		require.Error(t, err)
		require.Nil(t, payload)
	})
}

func TestTokenRoundTrip(t *testing.T) {
	t.Run("success - token round trip", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		userID := RandomULID()
		duration := time.Hour

		// Create token
		token, originalPayload, err := maker.CreateToken(userID, duration)
		require.NoError(t, err)

		// Verify token
		verifiedPayload, err := maker.VerifyToken(token)
		require.NoError(t, err)

		// Compare payloads
		require.Equal(t, originalPayload.Sub, verifiedPayload.Sub)
		require.Equal(t, originalPayload.ID, verifiedPayload.ID)
		require.WithinDuration(t, originalPayload.IssuedAt, verifiedPayload.IssuedAt, time.Second)
		require.WithinDuration(t, originalPayload.ExpiredAt, verifiedPayload.ExpiredAt, time.Second)
	})
}
