package users

import (
	"github.com/witpeek/internal/helpers/validations"
	"github.com/witpeek/internal/helpers/validator"
)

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
}

func validateUpdateUserRequest(v *validator.Validator, user *UpdateUserRequest) {

	v.Check(*user.Name != "", "name must not be empty")
	v.Check(len(*user.Name) <= 50, "name must not exceed 50 characters")

	if user.ImageUrl != nil {
		v.Check(*user.ImageUrl != "", "image URL must not be empty")
		v.Check(validations.IsValidURL(*user.ImageUrl), "image URL is not valid, e.g https://www.example.com")
	}
}
