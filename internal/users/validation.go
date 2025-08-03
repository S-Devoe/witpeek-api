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
