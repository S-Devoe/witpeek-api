package notifications

import (
	"github.com/oklog/ulid/v2"
	"github.com/witpeek/helpers/validator"
	db "github.com/witpeek/internal/db/sqlc"
)

func validateRegisterDeviceRequest(v *validator.Validator, req *RegisterDeviceRequest) {
	v.Check(req.UserID != "", "userId must be provided")

	_, err := ulid.Parse(req.UserID)
	if err != nil {
		v.Check(false, "userId must be a valid ULID")
	}

	v.Check(req.DeviceToken != "", "deviceToken must be provided")
	v.Check(req.DeviceType != "", "deviceType must be provided")
	v.Check(req.DeviceName != "", "deviceName must be provided")
	v.Check(req.AppVersion != "", "appVersion must be provided")
	v.Check(req.OSVersion != "", "osVersion must be provided")
	v.Check(req.DeviceID != "", "deviceId must be provided")

	if req.DeviceType != db.DeviceTypeIos && req.DeviceType != db.DeviceTypeAndroid && req.DeviceType != db.DeviceTypeWeb {
		v.Check(false, "device type must be one of: ios, android, web")
	}
}

func ValidateRegisterDeviceRequestWithNoUserID(v *validator.Validator, req *RegisterDeviceRequestNoUserID) {

	v.Check(req.DeviceToken != "", "deviceToken must be provided")
	v.Check(req.DeviceType != "", "deviceType must be provided")
	v.Check(req.DeviceName != "", "deviceName must be provided")
	v.Check(req.AppVersion != "", "appVersion must be provided")
	v.Check(req.OSVersion != "", "osVersion must be provided")
	v.Check(req.DeviceID != "", "deviceId must be provided")

	if req.DeviceType != db.DeviceTypeIos && req.DeviceType != db.DeviceTypeAndroid && req.DeviceType != db.DeviceTypeWeb {
		v.Check(false, "device type must be one of: ios, android, web")
	}
}
