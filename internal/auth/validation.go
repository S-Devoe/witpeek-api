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

type VerifyUserByPhoneNumberRequest struct {
	PhoneNumber     string `json:"phoneNumber" example:"8234567890"`
	CountryDialCode string `json:"countryDialCode" example:"+234"`
	Otp             string `json:"otp" example:"1234"`
}

func validateVerifyUserByPhoneNumberRequest(v *validator.Validator, req *VerifyUserByPhoneNumberRequest) {
	v.Check(req.PhoneNumber != "", "phone number must be provided")
	v.Check(req.CountryDialCode != "", "country dial code must be provided")
	validations.ValidatePhoneNumber(v, req.PhoneNumber, req.CountryDialCode)
	v.Check(req.Otp != "", "otp must be provided")
	v.Check(len(req.Otp) == 4, "otp must be 4 digits long")
}

type LoginOtpRequest struct {
	PhoneNumber     string `json:"phoneNumber" example:"8234567890"`
	CountryDialCode string `json:"countryDialCode" example:"+234"`
}

func validateLoginOtpRequest(v *validator.Validator, req *LoginOtpRequest) {
	v.Check(req.PhoneNumber != "", "phone number must be provided")
	v.Check(req.CountryDialCode != "", "country dial code must be provided")
	validations.ValidatePhoneNumber(v, req.PhoneNumber, req.CountryDialCode)
}

type VerifyLoginOtpRequest struct {
	PhoneNumber     string `json:"phoneNumber" example:"8234567890"`
	CountryDialCode string `json:"countryDialCode" example:"+234"`
	Otp             string `json:"otp" example:"1234"`
}

func validateVerifyLoginOtpRequest(v *validator.Validator, req *VerifyLoginOtpRequest) {
	v.Check(req.PhoneNumber != "", "phone number must be provided")
	v.Check(req.CountryDialCode != "", "country dial code must be provided")
	validations.ValidatePhoneNumber(v, req.PhoneNumber, req.CountryDialCode)
	v.Check(req.Otp != "", "otp must be provided")
	v.Check(len(req.Otp) == 4, "otp must be 4 digits long")
}
