package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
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
		ID:                  user.ID,
		Name:                helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:         user.PhoneNumber,
		CountryDialCode:     user.CountryDialCode,
		Country:             user.Country,
		IsAccountVerified:   user.IsAccountVerified,
		IsSuspended:         user.IsSuspended,
		ImageUrl:            helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:     user.FullPhoneNumber,
		Email:               helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:           user.CreatedAt,
		UpdatedAt:           user.UpdatedAt,
		LocationEnabled:     user.LocationEnabled,
		Latitude:            user.Latitude,
		Longitude:           user.Longitude,
		FirstName:           helpers.PGTextToStringOrNil(user.FirstName),
		LastName:            helpers.PGTextToStringOrNil(user.LastName),
		Username:            helpers.PGTextToStringOrNil(user.Username),
		ProfileType:         user.ProfileType,
		ResponseCount:       user.ResponseCount,
		TrustedContactCount: user.TrustedContactCount,
		PostCount:           user.PostCount,
		LikesCount:          user.LikesCount,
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
		ID:                  user.ID,
		Name:                helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:         user.PhoneNumber,
		CountryDialCode:     user.CountryDialCode,
		Country:             user.Country,
		IsAccountVerified:   user.IsAccountVerified,
		IsSuspended:         user.IsSuspended,
		ImageUrl:            helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:     user.FullPhoneNumber,
		Email:               helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:           user.CreatedAt,
		UpdatedAt:           user.UpdatedAt,
		LocationEnabled:     user.LocationEnabled,
		Latitude:            user.Latitude,
		Longitude:           user.Longitude,
		FirstName:           helpers.PGTextToStringOrNil(user.FirstName),
		LastName:            helpers.PGTextToStringOrNil(user.LastName),
		Username:            helpers.PGTextToStringOrNil(user.Username),
		ProfileType:         user.ProfileType,
		ResponseCount:       user.ResponseCount,
		TrustedContactCount: user.TrustedContactCount,
		PostCount:           user.PostCount,
		LikesCount:          user.LikesCount,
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
		ID:                  user.ID,
		Name:                helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:         user.PhoneNumber,
		CountryDialCode:     user.CountryDialCode,
		Country:             user.Country,
		IsAccountVerified:   user.IsAccountVerified,
		IsSuspended:         user.IsSuspended,
		ImageUrl:            helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:     user.FullPhoneNumber,
		Email:               helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:           user.CreatedAt,
		UpdatedAt:           user.UpdatedAt,
		LocationEnabled:     user.LocationEnabled,
		Latitude:            user.Latitude,
		Longitude:           user.Longitude,
		FirstName:           helpers.PGTextToStringOrNil(user.FirstName),
		LastName:            helpers.PGTextToStringOrNil(user.LastName),
		Username:            helpers.PGTextToStringOrNil(user.Username),
		ProfileType:         user.ProfileType,
		ResponseCount:       user.ResponseCount,
		TrustedContactCount: user.TrustedContactCount,
		PostCount:           user.PostCount,
		LikesCount:          user.LikesCount,
	}, nil
}

// GetUserByIDCached retrieves a user by ID with Redis caching.
// It checks Redis first; on a cache miss it queries the DB and caches the result.
func GetUserByIDCached(d *deps.Dependencies, userID string) (UserResponseWithLocation, error) {
	if userID == "" {
		return UserResponseWithLocation{}, fmt.Errorf("user ID is required")
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Try Redis cache first
	if d.RedisClient != nil {
		cacheKey := redisx.UserProfileKey(userID)
		cachedData, err := d.RedisClient.Client.Get(goCtx, cacheKey).Result()
		if err == nil {
			var user UserResponseWithLocation
			if json.Unmarshal([]byte(cachedData), &user) == nil {
				return user, nil
			}
		}
	}

	// Cache miss — query the DB
	user, err := d.Store.GetUserByIdOrEmailorFullPhoneNumber(goCtx, db.GetUserByIdOrEmailorFullPhoneNumberParams{
		ID: userID,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return UserResponseWithLocation{}, fmt.Errorf("%s", UserNotFoundConst)
		}
		return UserResponseWithLocation{}, err
	}

	result := UserResponseWithLocation{
		ID:                  user.ID,
		Name:                helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:         user.PhoneNumber,
		CountryDialCode:     user.CountryDialCode,
		Country:             user.Country,
		IsAccountVerified:   user.IsAccountVerified,
		IsSuspended:         user.IsSuspended,
		ImageUrl:            helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:     user.FullPhoneNumber,
		Email:               helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:           user.CreatedAt,
		UpdatedAt:           user.UpdatedAt,
		LocationEnabled:     user.LocationEnabled,
		Latitude:            user.Latitude,
		Longitude:           user.Longitude,
		FirstName:           helpers.PGTextToStringOrNil(user.FirstName),
		LastName:            helpers.PGTextToStringOrNil(user.LastName),
		Username:            helpers.PGTextToStringOrNil(user.Username),
		ProfileType:         user.ProfileType,
		ResponseCount:       user.ResponseCount,
		TrustedContactCount: user.TrustedContactCount,
		PostCount:           user.PostCount,
		LikesCount:          user.LikesCount,
	}

	// Cache the result
	if d.RedisClient != nil {
		cacheKey := redisx.UserProfileKey(userID)
		if jsonData, err := json.Marshal(result); err == nil {
			if err := d.RedisClient.Client.Set(goCtx, cacheKey, jsonData, redisx.OneHourCacheTTL).Err(); err != nil {
				d.Logger.PrintError(err, map[string]string{
					"action":  "cache_user_by_id",
					"user_id": userID,
				})
			}
		}
	}

	return result, nil
}
