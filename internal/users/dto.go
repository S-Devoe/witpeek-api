package users

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/helpers"
)

// Struct shown to the user themselves
type UserResponse struct {
	ID                    string    `json:"id"`
	Name                  *string   `json:"name"`
	PhoneNumber           string    `json:"phoneNumber"`
	CountryDialCode       string    `json:"countryDialCode"`
	Country               string    `json:"country"`
	IsPhoneNumberVerified bool      `json:"isPhoneNumberVerified"`
	IsSuspended           bool      `json:"isSuspended"`
	ImageUrl              *string   `json:"imageUrl"`
	FullPhoneNumber       string    `json:"fullPhoneNumber"`
	Email                 *string   `json:"email"`
	LocationEnabled       bool      `json:"locationEnabled"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type UserResponseWithLocation struct {
	ID                    string    `json:"id"`
	Name                  *string   `json:"name"`
	PhoneNumber           string    `json:"phoneNumber"`
	CountryDialCode       string    `json:"countryDialCode"`
	Country               string    `json:"country"`
	IsPhoneNumberVerified bool      `json:"isPhoneNumberVerified"`
	IsSuspended           bool      `json:"isSuspended"`
	ImageUrl              *string   `json:"imageUrl"`
	FullPhoneNumber       string    `json:"fullPhoneNumber"`
	Email                 *string   `json:"email"`
	LocationEnabled       bool      `json:"locationEnabled"`
	Latitude              float64   `json:"latitude"`
	Longitude             float64   `json:"longitude"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

// Struct shown to other users — phone number info is removed
type PublicUserResponse struct {
	ID          string    `json:"id"`
	Name        *string   `json:"name"`
	Country     string    `json:"country"`
	IsSuspended bool      `json:"isSuspended"`
	ImageUrl    *string   `json:"imageUrl"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func ToUserResponse(u db.User) UserResponse {
	return UserResponse{
		ID:                    u.ID,
		Name:                  helpers.PGTextToStringOrNil(u.Name),
		PhoneNumber:           u.PhoneNumber,
		CountryDialCode:       u.CountryDialCode,
		Country:               u.Country,
		IsPhoneNumberVerified: u.IsPhoneNumberVerified,
		IsSuspended:           u.IsSuspended,
		ImageUrl:              helpers.PGTextToStringOrNil(u.ImageUrl),
		FullPhoneNumber:       u.FullPhoneNumber,
		Email:                 helpers.PGTextToStringOrNil(u.Email),
		LocationEnabled:       u.LocationEnabled,

		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

func ToPublicUserResponse(u db.User) PublicUserResponse {
	return PublicUserResponse{
		ID:          u.ID,
		Name:        helpers.PGTextToStringOrNil(u.Name),
		Country:     u.Country,
		IsSuspended: u.IsSuspended,
		ImageUrl:    helpers.PGTextToStringOrNil(u.ImageUrl),
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func ToLoggedInUserResponse(u db.GetUserByIdOrEmailorFullPhoneNumberRow) UserResponseWithLocation {
	return UserResponseWithLocation{
		ID:                    u.ID,
		Name:                  helpers.PGTextToStringOrNil(u.Name),
		PhoneNumber:           u.PhoneNumber,
		CountryDialCode:       u.CountryDialCode,
		Country:               u.Country,
		IsPhoneNumberVerified: u.IsPhoneNumberVerified,
		IsSuspended:           u.IsSuspended,
		ImageUrl:              helpers.PGTextToStringOrNil(u.ImageUrl),
		FullPhoneNumber:       u.FullPhoneNumber,
		Email:                 helpers.PGTextToStringOrNil(u.Email),
		CreatedAt:             u.CreatedAt,
		UpdatedAt:             u.UpdatedAt,
		LocationEnabled:       u.LocationEnabled,
		Latitude:              u.Latitude,
		Longitude:             u.Longitude,
	}
}

func ToUserResponseList(users []db.User) []UserResponse {
	responses := make([]UserResponse, 0, len(users))
	for _, u := range users {
		responses = append(responses, ToUserResponse(u))
	}
	return responses
}

func ToPublicUserResponseList(users []db.User) []PublicUserResponse {
	responses := make([]PublicUserResponse, 0, len(users))
	for _, u := range users {
		responses = append(responses, ToPublicUserResponse(u))
	}
	return responses
}
