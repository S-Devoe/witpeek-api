package auth

import (
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/internal/notifications"
)

type ResendActivationTokenRequest struct {
	Email string `json:"email" example:"user@example.com"`
}

func validateResendActivationTokenRequest(v *validator.Validator, req *ResendActivationTokenRequest) {
	validations.ValidateEmail(v, req.Email)
}

type VerifyUserByEmailRequest struct {
	Email string `json:"email" example:"user@example.com"`
	Otp   string `json:"otp" example:"1234" validate:"required"`
}

func validateVerifyUserByEmailRequest(v *validator.Validator, req *VerifyUserByEmailRequest) {
	validations.ValidateEmail(v, req.Email)
	v.Check(req.Otp != "", "otp must be provided")
	v.Check(len(req.Otp) == 4, "otp must be 4 digits long")
}

type LoginOtpRequest struct {
	Email string `json:"email" example:"user@example.com"`
}

func validateLoginOtpRequest(v *validator.Validator, req *LoginOtpRequest) {
	validations.ValidateEmail(v, req.Email)
}

type VerifyLoginOtpRequest struct {
	Email      string                                       `json:"email" example:"user@example.com"`
	Otp        string                                       `json:"otp" example:"1234" validate:"required"`
	DeviceInfo *notifications.RegisterDeviceRequestNoUserID `json:"deviceInfo,omitempty"`
}

func validateVerifyLoginOtpRequest(v *validator.Validator, req *VerifyLoginOtpRequest) {
	validations.ValidateEmail(v, req.Email)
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
