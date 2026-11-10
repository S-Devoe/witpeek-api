package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/config"
	"github.com/witpeek/internal/deps"
)

func signApple(t *testing.T, key *rsa.PrivateKey, kid, iss, aud string, exp time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": iss, "aud": aud, "sub": "apple-sub", "exp": exp.Unix(),
		"email": "user@example.com", "email_verified": "true",
	})
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	require.NoError(t, err)
	return s
}

func TestVerifyAppleToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	appleKeys.keys = map[string]*rsa.PublicKey{"k1": &key.PublicKey}
	appleKeys.fetchedAt = time.Now()

	h := &Handler{Deps: &deps.Dependencies{Config: config.Config{AppleClientIDs: "com.witpeek.ios, com.witpeek.web"}}}
	ctx := context.Background()
	future := time.Now().Add(time.Hour)

	for _, aud := range []string{"com.witpeek.ios", "com.witpeek.web"} {
		info, err := h.verifyAppleToken(ctx, signApple(t, key, "k1", appleIssuer, aud, future))
		require.NoError(t, err, aud)
		require.Equal(t, "user@example.com", info.Email)
		require.True(t, info.EmailVerified)
	}

	_, err = h.verifyAppleToken(ctx, signApple(t, key, "k1", appleIssuer, "com.other.app", future))
	require.Error(t, err, "foreign audience")
	_, err = h.verifyAppleToken(ctx, signApple(t, key, "k1", "https://evil.example", "com.witpeek.ios", future))
	require.Error(t, err, "wrong issuer")
	_, err = h.verifyAppleToken(ctx, signApple(t, key, "k1", appleIssuer, "com.witpeek.ios", time.Now().Add(-time.Hour)))
	require.Error(t, err, "expired")

	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, err = h.verifyAppleToken(ctx, signApple(t, other, "k1", appleIssuer, "com.witpeek.ios", future))
	require.Error(t, err, "bad signature")
}

func TestClientIDs(t *testing.T) {
	require.Equal(t, []string{"a", "b"}, clientIDs(" a, ,b ,"))
	require.Nil(t, clientIDs(""))
}
