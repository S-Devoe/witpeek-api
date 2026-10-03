package validations

import (
	"net/url"

	"github.com/oklog/ulid/v2"
	"github.com/witpeek/helpers/validator"
)

func IsValidURL(s string) bool {
	parsedURL, err := url.ParseRequestURI(s)
	if err != nil {
		return false
	}
	// ensure URL has a valid scheme like http or https
	if parsedURL.Scheme != "https" {
		return false
	}
	//  ensure URL has a host
	if parsedURL.Host == "" {
		return false
	}
	return true
}

func ValidateIdParam(v *validator.Validator, Id string, message ...string) {
	defaultMessage := "id must be a valid ULID"
	if len(message) > 0 && message[0] != "" {
		defaultMessage = message[0]
	}
	_, err := ulid.Parse(Id)
	if err != nil {
		v.Check(false, defaultMessage)
	}
}

func IsValidULID(s string) bool {
	_, err := ulid.Parse(s)
	return err == nil
}
