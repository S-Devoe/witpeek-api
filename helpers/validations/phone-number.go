package validations

import (
	"errors"
	"strconv"
	"strings"
	"sync"

	"github.com/nyaruka/phonenumbers"
	"github.com/witpeek/helpers/validator"
)

var (
	dialCodeToRegions map[int][]string
	once              sync.Once
)

func initDialCodeMap() {
	dialCodeToRegions = make(map[int][]string)
	for region := range phonenumbers.GetSupportedRegions() {
		code := phonenumbers.GetCountryCodeForRegion(region)
		dialCodeToRegions[code] = append(dialCodeToRegions[code], region)
	}
}

// getRegionFromDialCode returns a slice of region codes for a given dial code (e.g. "+1" -> ["US", "CA"])
func getRegionFromDialCode(dialCode string) ([]string, error) {
	codeStr := strings.TrimPrefix(dialCode, "+")
	codeInt, err := strconv.Atoi(codeStr)
	if err != nil {
		return nil, errors.New("invalid dial code format")
	}

	regions, exists := dialCodeToRegions[codeInt]
	if !exists || len(regions) == 0 {
		return nil, errors.New("invalid dial code")
	}
	return regions, nil
}

func ValidatePhoneNumber(v *validator.Validator, phoneNumber, countryDialCode string) {
	if phoneNumber == "" {
		v.AddError("phone number is required")
		return
	}

	if countryDialCode == "" {
		v.AddError("country dial code is required for phone validation")
		return
	}

	once.Do(initDialCodeMap)

	regions, err := getRegionFromDialCode(countryDialCode)
	if err != nil {
		v.AddError("invalid country dial code")
		return
	}

	var valid bool
	for _, region := range regions {
		num, err := phonenumbers.Parse(phoneNumber, region)
		if err == nil && phonenumbers.IsValidNumber(num) {
			valid = true
			break
		}
	}

	if !valid {
		v.AddError("phone number is invalid for the given country dial code")
	}
}
