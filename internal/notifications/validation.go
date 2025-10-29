package notifications

import (
	"github.com/oklog/ulid"
	"github.com/witpeek/helpers/validator"
	db "github.com/witpeek/internal/db/sqlc"
)

func validateRegisterDeviceRequest(v *validator.Validator, req *RegisterDeviceRequest) {
	v.Check(req.UserID != "", "user ID must be provided")

	_, err := ulid.Parse(req.UserID)
	if err != nil {
		v.Check(false, "userId must be a valid ULID")
	}

	v.Check(req.DeviceToken != "", "device token must be provided")
	v.Check(req.DeviceType != "", "device type must be provided")
	v.Check(req.DeviceName != "", "device name must be provided")
	v.Check(req.AppVersion != "", "app version must be provided")
	v.Check(req.OSVersion != "", "OS version must be provided")

	if req.DeviceType != db.DeviceTypeIos && req.DeviceType != db.DeviceTypeAndroid && req.DeviceType != db.DeviceTypeWeb {
		v.Check(false, "device type must be one of: ios, android, web")
	}
}
