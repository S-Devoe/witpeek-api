package notifications

import db "github.com/witpeek/internal/db/sqlc"

// this struct is used when registering a device without a user ID, such as during login with OTP before the user is verified.
// Once the user is verified, we can associate the device with the user ID.
type RegisterDeviceRequestNoUserID struct {
	DeviceID    string        `json:"deviceId"`
	DeviceToken string        `json:"deviceToken"`
	DeviceType  db.DeviceType `json:"deviceType" validate:"required,oneof=ios android web"`
	DeviceName  string        `json:"deviceName"`
	AppVersion  string        `json:"appVersion"`
	OSVersion   string        `json:"osVersion"`
}
type RegisterDeviceRequest struct {
	// UserID is ignored: the device is always registered to the authenticated
	// user. Kept so existing clients that still send it are not rejected.
	UserID      string        `json:"userId"`
	DeviceID    string        `json:"deviceId"`
	DeviceToken string        `json:"deviceToken"`
	DeviceType  db.DeviceType `json:"deviceType" validate:"required,oneof=ios android web"`
	DeviceName  string        `json:"deviceName"`
	AppVersion  string        `json:"appVersion"`
	OSVersion   string        `json:"osVersion"`
}

type RegisterDeviceResponse struct {
	Message string `json:"message"`
}

type DeleteDeviceTokenResponse struct {
	Message string `json:"message"`
}
