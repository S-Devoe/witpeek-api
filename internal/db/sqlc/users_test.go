package db

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func TestCreateUser(t *testing.T) {
	user := CreateRandomUserWithoutName(t)

	require.NotEmpty(t, user)
}

func CreateRandomUserWithoutName(t *testing.T) User {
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
	user := CreateRandomUserWithoutName(t)

	require.NotEmpty(t, user)

	fullPhoneNumber := fmt.Sprintf("%s%s", user.CountryDialCode, user.PhoneNumber)

	arg := GetUserByIdOrEmailorFullPhoneNumberParams{
		ID:              "",
		Email:           helpers.StringOrNilToPGText(nil),
		FullPhoneNumber: fullPhoneNumber,
	}

	retrievedUser, err := testStore.GetUserByIdOrEmailorFullPhoneNumber(context.Background(), arg)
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

func TestGetUserById(t *testing.T) {
	user := CreateRandomUserWithoutName(t)

	require.NotEmpty(t, user)

	arg := GetUserByIdOrEmailorFullPhoneNumberParams{
		ID:              user.ID,
		Email:           helpers.StringOrNilToPGText(nil),
		FullPhoneNumber: "",
	}

	retrievedUser, err := testStore.GetUserByIdOrEmailorFullPhoneNumber(context.Background(), arg)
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

func TestGetUserByEmail(t *testing.T) {
	user := CreateRandomUserWithoutName(t)
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	require.NotEmpty(t, user)

	update_arg := UpdateUserProfileParams{
		ID:        user.ID,
		FirstName: helpers.StringToPGText(helpers.GenerateRandomFirstName()),
		LastName:  helpers.StringToPGText(helpers.GenerateRandomLastName()),
		Username:  helpers.StringToPGText(helpers.GenerateRandomUserName() + id.String()[:8]),
		ImageUrl:  helpers.StringToPGText(helpers.GenerateRandomString(10)),
		Email:     helpers.StringToPGText(helpers.GenerateRandomEmail()),
	}

	updatedUser, err := testStore.UpdateUserProfile(context.Background(), update_arg)

	arg := GetUserByIdOrEmailorFullPhoneNumberParams{
		ID:              "",
		Email:           helpers.StringOrNilToPGText(&updatedUser.Email.String),
		FullPhoneNumber: "",
	}

	retrievedUser, err := testStore.GetUserByIdOrEmailorFullPhoneNumber(context.Background(), arg)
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
	require.Equal(t, updatedUser.UpdatedAt, retrievedUser.UpdatedAt)
	require.NotEmpty(t, retrievedUser.Name)
	require.NotEmpty(t, retrievedUser.ImageUrl)
	require.NotEmpty(t, retrievedUser.ID)
	require.NotEmpty(t, retrievedUser.FullPhoneNumber)
}

func CreateRandomUser(t *testing.T) User {
	user := CreateRandomUserWithoutName(t)
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	update_arg := UpdateUserProfileParams{
		ID:        user.ID,
		FirstName: helpers.StringToPGText(helpers.GenerateRandomFirstName()),
		LastName:  helpers.StringToPGText(helpers.GenerateRandomLastName()),
		Username:  helpers.StringToPGText(helpers.GenerateRandomUserName() + id.String()),
		ImageUrl:  helpers.StringToPGText(helpers.GenerateRandomString(10)),
		ProfileType: NullUserProfileType{
			UserProfileType: UserProfileTypeCivilian,
			Valid:           true,
		},
		Email: helpers.StringToPGText(helpers.GenerateRandomEmail()),
	}

	updatedUser, err := testStore.UpdateUserProfile(context.Background(), update_arg)
	require.NoError(t, err)
	require.NotEmpty(t, updatedUser)
	require.Equal(t, user.ID, updatedUser.ID)
	require.Equal(t, user.PhoneNumber, updatedUser.PhoneNumber)
	require.Equal(t, user.CountryDialCode, updatedUser.CountryDialCode)
	require.Equal(t, user.Country, updatedUser.Country)
	require.Equal(t, user.FullPhoneNumber, updatedUser.FullPhoneNumber)
	require.Equal(t, user.IsPhoneNumberVerified, updatedUser.IsPhoneNumberVerified)
	require.Equal(t, user.IsSuspended, updatedUser.IsSuspended)
	require.Equal(t, user.CreatedAt, updatedUser.CreatedAt)
	require.NotEmpty(t, updatedUser.Name)
	require.NotEmpty(t, updatedUser.ImageUrl)
	require.Equal(t, update_arg.Email.String, updatedUser.Email.String)
	require.NotEmpty(t, updatedUser.ID)
	require.NotEmpty(t, updatedUser.FullPhoneNumber)

	return User{
		ID:                    updatedUser.ID,
		PhoneNumber:           updatedUser.PhoneNumber,
		CountryDialCode:       updatedUser.CountryDialCode,
		Country:               updatedUser.Country,
		FullPhoneNumber:       updatedUser.FullPhoneNumber,
		IsPhoneNumberVerified: updatedUser.IsPhoneNumberVerified,
		IsSuspended:           updatedUser.IsSuspended,
		CreatedAt:             updatedUser.CreatedAt,
		UpdatedAt:             updatedUser.UpdatedAt,
		Name:                  updatedUser.Name,
		ImageUrl:              updatedUser.ImageUrl,
		Email:                 updatedUser.Email,
	}
}

func TestCreateUserWithName(t *testing.T) {
	user := CreateRandomUser(t)

	require.NotEmpty(t, user)
}
