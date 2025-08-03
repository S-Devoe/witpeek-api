package auth

import (
	"github.com/witpeek/internal/helpers/validations"
	"github.com/witpeek/internal/helpers/validator"
)

type ResendActivationTokenRequest struct {
	PhoneNumber     string `json:"phoneNumber" example:"8234567890"`
	CountryDialCode string `json:"countryDialCode" example:"+234"`
}

func validateResendActivationTokenRequest(v *validator.Validator, req *ResendActivationTokenRequest) {
	v.Check(req.PhoneNumber != "", "phone number must be provided")
	v.Check(req.CountryDialCode != "", "country dial code must be provided")
	validations.ValidatePhoneNumber(v, req.PhoneNumber, req.CountryDialCode)
}
