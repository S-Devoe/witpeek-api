package db

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/helpers"
)

func TestCreateUser(t *testing.T) {
	user := createRandomUserWithoutName(t)

	require.NotEmpty(t, user)
}

func createRandomUserWithoutName(t *testing.T) User {
	userId, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg := CreateUserPartialParams{
		ID:              userId.String(),
		PhoneNumber:     helpers.GenerateRandomPhoneNumber(),
		CountryDialCode: "+1",
		Country:         "United States of America",
	}

	user, err := testStore.CreateUserPartial(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, user)
	require.Equal(t, userId.String(), user.ID)
	require.Equal(t, arg.Country, user.Country)
	require.Equal(t, arg.PhoneNumber, user.PhoneNumber)
	require.Equal(t, arg.CountryDialCode, user.CountryDialCode)
	require.Empty(t, user.Name)
	require.Equal(t, arg.CountryDialCode, user.CountryDialCode)
	require.False(t, user.IsPhoneNumberVerified)
	require.False(t, user.IsSuspended)
	require.NotEmpty(t, user.CreatedAt)
	require.NotEmpty(t, user.UpdatedAt)
	require.NotEmpty(t, user.ID)
	require.NotEmpty(t, user.FullPhoneNumber)

	return user
}

func TestGetUserByFullPhoneNumber(t *testing.T) {
	user := createRandomUserWithoutName(t)

	require.NotEmpty(t, user)

	fullPhoneNumber := fmt.Sprintf("%s%s", user.CountryDialCode, user.PhoneNumber)

	retrievedUser, err := testStore.GetUserByFullPhoneNumber(context.Background(), fullPhoneNumber)
	require.NoError(t, err)
	require.NotEmpty(t, retrievedUser)
	require.Equal(t, user.ID, retrievedUser.ID)
	require.Equal(t, user.PhoneNumber, retrievedUser.PhoneNumber)
	require.Equal(t, user.CountryDialCode, retrievedUser.CountryDialCode)
	require.Equal(t, user.Country, retrievedUser.Country)
	require.Equal(t, user.FullPhoneNumber, retrievedUser.FullPhoneNumber)
	require.Equal(t, user.IsPhoneNumberVerified, retrievedUser.IsPhoneNumberVerified)
	require.Equal(t, user.IsSuspended, retrievedUser.IsSuspended)
	require.Equal(t, user.CreatedAt, retrievedUser.CreatedAt)
	require.Equal(t, user.UpdatedAt, retrievedUser.UpdatedAt)
	require.Empty(t, retrievedUser.Name)
	require.Empty(t, retrievedUser.ImageUrl)
	require.NotEmpty(t, retrievedUser.ID)
	require.NotEmpty(t, retrievedUser.FullPhoneNumber)
}
