package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	db "github.com/witpeek/internal/db/sqlc"
)

const UserNotFoundConst = "not-found"

func GetUserByFullPhoneNumberHelper(store db.Store, fullPhoneNumber string) (UserResponseWithLocation, error) {
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	user, err := store.GetUserByIdOrEmailorFullPhoneNumber(goCtx, db.GetUserByIdOrEmailorFullPhoneNumberParams{
		FullPhoneNumber: fullPhoneNumber,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return UserResponseWithLocation{}, fmt.Errorf("%s", UserNotFoundConst)
		}
		return UserResponseWithLocation{}, err
	}

	return UserResponseWithLocation{
		ID:                user.ID,
		Name:              helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:       user.PhoneNumber,
		CountryDialCode:   user.CountryDialCode,
		Country:           user.Country,
		IsAccountVerified: user.IsAccountVerified,
		IsSuspended:       user.IsSuspended,
		ImageUrl:          helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:   user.FullPhoneNumber,
		Email:             helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
		LocationEnabled:   user.LocationEnabled,
		Latitude:          user.Latitude,
		Longitude:         user.Longitude,
		FirstName:         helpers.PGTextToStringOrNil(user.FirstName),
		LastName:          helpers.PGTextToStringOrNil(user.LastName),
		Username:          helpers.PGTextToStringOrNil(user.Username),
		ProfileType:       user.ProfileType,
	}, nil
}

func GetUserByIdOrEmailHelper(store db.Store, id string, email *string) (UserResponseWithLocation, error) {
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	arg := db.GetUserByIdOrEmailorFullPhoneNumberParams{
		ID:    id,
		Email: helpers.StringOrNilToPGText(email),
	}

	user, err := store.GetUserByIdOrEmailorFullPhoneNumber(goCtx, arg)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return UserResponseWithLocation{}, fmt.Errorf("%s", UserNotFoundConst)
		}
		return UserResponseWithLocation{}, err
	}
	return UserResponseWithLocation{
		ID:                user.ID,
		Name:              helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:       user.PhoneNumber,
		CountryDialCode:   user.CountryDialCode,
		Country:           user.Country,
		IsAccountVerified: user.IsAccountVerified,
		IsSuspended:       user.IsSuspended,
		ImageUrl:          helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:   user.FullPhoneNumber,
		Email:             helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
		LocationEnabled:   user.LocationEnabled,
		Latitude:          user.Latitude,
		Longitude:         user.Longitude,
		FirstName:         helpers.PGTextToStringOrNil(user.FirstName),
		LastName:          helpers.PGTextToStringOrNil(user.LastName),
		Username:          helpers.PGTextToStringOrNil(user.Username),
		ProfileType:       user.ProfileType,
	}, nil
}

func GetUserByEmailHelper(store db.Store, email string) (UserResponseWithLocation, error) {
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	userEmail := helpers.StringToPGText(email)

	user, err := store.GetUserByEmail(goCtx, userEmail)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return UserResponseWithLocation{}, fmt.Errorf("%s", UserNotFoundConst)
		}
		return UserResponseWithLocation{}, err
	}
	return UserResponseWithLocation{
		ID:                user.ID,
		Name:              helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:       user.PhoneNumber,
		CountryDialCode:   user.CountryDialCode,
		Country:           user.Country,
		IsAccountVerified: user.IsAccountVerified,
		IsSuspended:       user.IsSuspended,
		ImageUrl:          helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:   user.FullPhoneNumber,
		Email:             helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
		LocationEnabled:   user.LocationEnabled,
		Latitude:          user.Latitude,
		Longitude:         user.Longitude,
		FirstName:         helpers.PGTextToStringOrNil(user.FirstName),
		LastName:          helpers.PGTextToStringOrNil(user.LastName),
		Username:          helpers.PGTextToStringOrNil(user.Username),
		ProfileType:       user.ProfileType,
	}, nil
}
