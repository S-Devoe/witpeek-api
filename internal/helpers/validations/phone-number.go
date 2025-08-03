package validations

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nyaruka/phonenumbers"
	"github.com/witpeek/internal/helpers/validator"
)

func ValidatePhoneNumber(v *validator.Validator, phoneNumber, countryDialCode string) {
	if phoneNumber == "" {
		v.AddError("Phone number is required")
		return
	}

	if countryDialCode == "" {
		v.AddError("Country dial code is required for phone validation")
		return
	}

	// Parse the number using dial code as region hint
	regionCode, err := getRegionFromDialCode(countryDialCode)
	if err != nil {
		v.AddError("Invalid country dial code")
		return
	}

	num, err := phonenumbers.Parse(phoneNumber, regionCode)
	if err != nil || !phonenumbers.IsValidNumber(num) {
		v.AddError("Phone number is invalid for the given country dial code")
	}
}

// Helper: Convert "+1" to "US", "+234" to "NG", etc.
func getRegionFromDialCode(dialCode string) (string, error) {
	code := strings.TrimPrefix(dialCode, "+")

	for region := range phonenumbers.GetSupportedRegions() {
		regionCode := fmt.Sprintf("%d", phonenumbers.GetCountryCodeForRegion(region))
		if regionCode == code {
			return region, nil
		}
	}
	return "", errors.New("invalid dial code")
}
