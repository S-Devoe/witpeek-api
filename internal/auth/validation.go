package auth

import (
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/internal/notifications"
)

// PhoneIdentity identifies a user by the same phone fields used at sign-up.
// Email is still accepted from older app versions but is deprecated: send
// phoneNumber and countryDialCode instead.
type PhoneIdentity struct {
	PhoneNumber     string `json:"phoneNumber" example:"8031234567" validate:"required"`
	CountryDialCode string `json:"countryDialCode" example:"+234" validate:"required"`
	// Deprecated: accepted only for older app versions; hidden from the docs.
	Email string `json:"email,omitempty" swaggerignore:"true"`
}

// usesPhone reports whether the request identifies the user by phone. Phone
// takes precedence whenever any phone field is sent.
func (p PhoneIdentity) usesPhone() bool {
	return p.PhoneNumber != "" || p.CountryDialCode != "" || p.Email == ""
}

func validatePhoneIdentity(v *validator.Validator, p PhoneIdentity) {
	if p.usesPhone() {
		validations.ValidatePhoneNumber(v, p.PhoneNumber, p.CountryDialCode)
		return
	}
	validations.ValidateEmail(v, p.Email)
}

type ResendActivationTokenRequest struct {
	PhoneIdentity
}

func validateResendActivationTokenRequest(v *validator.Validator, req *ResendActivationTokenRequest) {
	validatePhoneIdentity(v, req.PhoneIdentity)
}

type VerifyUserByEmailRequest struct {
	PhoneIdentity
	Otp string `json:"otp" example:"1234" validate:"required"`
}

func validateVerifyUserByEmailRequest(v *validator.Validator, req *VerifyUserByEmailRequest) {
	validatePhoneIdentity(v, req.PhoneIdentity)
	v.Check(req.Otp != "", "otp must be provided")
	v.Check(len(req.Otp) == 4, "otp must be 4 digits long")
}

type LoginOtpRequest struct {
	PhoneIdentity
}

func validateLoginOtpRequest(v *validator.Validator, req *LoginOtpRequest) {
	validatePhoneIdentity(v, req.PhoneIdentity)
}

type VerifyLoginOtpRequest struct {
	PhoneIdentity
	Otp        string                                       `json:"otp" example:"1234" validate:"required"`
	DeviceInfo *notifications.RegisterDeviceRequestNoUserID `json:"deviceInfo,omitempty"`
}

func validateVerifyLoginOtpRequest(v *validator.Validator, req *VerifyLoginOtpRequest) {
	validatePhoneIdentity(v, req.PhoneIdentity)
	v.Check(req.Otp != "", "otp must be provided")
	v.Check(len(req.Otp) == 4, "otp must be 4 digits long")

	if req.DeviceInfo != nil {
		notifications.ValidateRegisterDeviceRequestWithNoUserID(v, req.DeviceInfo)
	}
}

func validateRefreshTokenRequest(v *validator.Validator, req *RefreshTokenRequest) {
	v.Check(req.AccessToken != "", "accessToken must be provided")
	validations.ValidateIdParam(v, req.RefreshToken, "refreshToken must be a valid ULID")
}
