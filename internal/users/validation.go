package users

import (
	"github.com/gofiber/fiber/v2"
	"github.com/oklog/ulid"
	"github.com/witpeek/internal/helpers/validations"
	"github.com/witpeek/internal/helpers/validator"
)

func ValidateEmail(v *validator.Validator, email string) {
	v.Check(email != "", "please enter a valid email")
	v.Check(validator.Matches(email, validator.EmailRegex), "please enter a valid email address")

}

type CreateUserRequest struct {
	PhoneNumber     string `json:"phoneNumber"`
	CountryDialCode string `json:"countryDialCode"`
	Country         string `json:"country"`
}

func validateCreateUserRequest(v *validator.Validator, user *CreateUserRequest) {
	v.Check(user.Country != "", "country must be provided")
	v.Check(user.PhoneNumber != "", "phone number must be provided")
	v.Check(user.CountryDialCode != "", "country dial code must be provided")
	validations.ValidatePhoneNumber(v, user.PhoneNumber, user.CountryDialCode)
}

type UpdateUserRequest struct {
	Name     *string `json:"name" example:"John Doe"`
	ImageUrl *string `json:"imageUrl" example:"https://example.com/image.jpg"`
	Email    *string `json:"email" example:"john.doe@example.com"`
}

func validateUpdateUserRequest(v *validator.Validator, user *UpdateUserRequest) {
	if user.Name != nil {
		v.Check(*user.Name != "", "name must not be empty")
		v.Check(len(*user.Name) <= 50, "name must not exceed 50 characters")
	}
	if user.ImageUrl != nil {
		v.Check(*user.ImageUrl != "", "image URL must not be empty")
		v.Check(validations.IsValidURL(*user.ImageUrl), "image URL is not valid, e.g https://www.example.com")
	}
	if user.Email != nil {
		ValidateEmail(v, *user.Email)
	}
}

type UpdateUserLocationRequest struct {
	Latitude  float64 `json:"latitude" example:"37.7749"`
	Longitude float64 `json:"longitude" example:"-122.4194"`
}

type UpdateUserLocationResponse struct {
	Message string `json:"message" example:"User location updated successfully"`
}

func validateUpdateUserLocationRequest(v *validator.Validator, user *UpdateUserLocationRequest) {
	v.Check(user.Latitude != 0, "latitude must not be empty")
	v.Check(user.Longitude != 0, "longitude must not be empty")
	v.Check(user.Latitude >= -90 && user.Latitude <= 90, "latitude must be between -90 and 90")
	v.Check(user.Longitude >= -180 && user.Longitude <= 180, "longitude must be between -180 and 180")
}

type GetNearbyUsersQuery struct {
	Latitude  float64 `query:"latitude"`
	Longitude float64 `query:"longitude"`
	Limit     int32   `query:"limit"`
	Page      int32   `query:"page"`
}

func validateGetUsersByLocationQuery(v *validator.Validator, query *GetNearbyUsersQuery) {
	v.Check(query.Latitude != 0, "latitude must not be empty")
	v.Check(query.Longitude != 0, "longitude must not be empty")
	v.Check(query.Latitude >= -90 && query.Latitude <= 90, "latitude must be between -90 and 90")
	v.Check(query.Longitude >= -180 && query.Longitude <= 180, "longitude must be between -180 and 180")
	v.Check(query.Limit > 0, "limit must be a positive integer")
	v.Check(query.Page > 0, "page must be a positive integer")
	if query.Limit > 100 {
		v.Check(false, "limit cannot exceed 100")
	}
	if query.Page > 100 {
		v.Check(false, "page cannot exceed 100")
	}
	if query.Limit < 1 || query.Page < 1 {
		v.Check(false, "limit and page must be greater than 0")
	}
}

func validateUserIDParam(v *validator.Validator, c *fiber.Ctx) {
	id := c.Params("id")
	v.Check(id != "", "id must be provided")
	_, err := ulid.Parse(id)
	v.Check(err == nil, "invalid id provided, id must be a ULID")
}
