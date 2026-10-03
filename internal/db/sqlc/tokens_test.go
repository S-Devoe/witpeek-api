package db

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func createTokenForUser(t *testing.T) Token {
	user := CreateRandomUserWithoutName(t)
	require.NotEmpty(t, user)
	tokenId, err := helpers.GenerateULID()
	require.NoError(t, err)

	token, err := helpers.GenerateToken(user.ID, helpers.DefaultTokenTTL, helpers.TokenScopeActivation)
	require.NoError(t, err)

	arg := CreateTokenParams{
		ID:             tokenId.String(),
		Scope:          token.Scope,
		ExpirationDate: token.Expiry,
		Hash:           token.Hash,
		UserID:         token.UserId,
	}

	createdToken, err := testStore.CreateToken(context.Background(), arg)

	require.NoError(t, err)
	require.Equal(t, user.ID, createdToken.UserID)
	require.NotEmpty(t, createdToken.ID)
	require.Equal(t, arg.Scope, createdToken.Scope)
	require.Equal(t, arg.Hash, createdToken.Hash)
	require.Equal(t, arg.ExpirationDate.Round(time.Millisecond), createdToken.ExpirationDate.Round(time.Millisecond))
	require.Equal(t, arg.UserID, createdToken.UserID)

	return createdToken

}

func TestCreateToken(t *testing.T) {
	token := createTokenForUser(t)
	require.NotEmpty(t, token.ID)
	require.True(t, token.ExpirationDate.After(time.Now()))
}

func TestDeleteTokenByUserId(t *testing.T) {
	token := createTokenForUser(t)
	require.NotEmpty(t, token.ID)

	err := testStore.DeleteTokenByUserId(context.Background(), token.UserID)
	require.NoError(t, err)

	deletedToken, err := testStore.GetLatestTokenByUserID(context.Background(), GetLatestTokenByUserIDParams{
		Scope:  token.Scope,
		UserID: token.UserID,
	})

	require.Error(t, err)
	require.Empty(t, deletedToken.ID)

}

func TestGetLatestTokenForUser(t *testing.T) {
	token := createTokenForUser(t)

	retrievedToken, err := testStore.GetLatestTokenByUserID(context.Background(), GetLatestTokenByUserIDParams{
		Scope:  token.Scope,
		UserID: token.UserID,
	})

	require.NoError(t, err)
	require.NotEmpty(t, retrievedToken.ID)
	require.Equal(t, token.ID, retrievedToken.ID)
	require.Equal(t, token.CreatedAt.Round(time.Millisecond), retrievedToken.CreatedAt.Round(time.Millisecond))
}
