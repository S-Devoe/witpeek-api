package notifications

import db "github.com/witpeek/internal/db/sqlc"

type RegisterDeviceRequest struct {
	UserID      string        `json:"userId"`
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
