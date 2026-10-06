package auth

import (
	"fmt"
	"strings"
	"unicode"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
)

// maskPhone hides all but the last four digits of a phone number so the
// request-OTP response can confirm where the code went without disclosing the
// full number to an unauthenticated caller.
func maskPhone(phone string) string {
	if len(phone) <= 4 {
		return phone
	}
	return strings.Repeat("*", len(phone)-4) + phone[len(phone)-4:]
}

// findUser looks a user up by phone (or by email for older app versions). It
// also returns a description of the identifier for user-facing messages.
func findUser(store db.Store, id PhoneIdentity) (users.UserResponseWithLocation, string, error) {
	if !id.usesPhone() {
		user, err := users.GetUserByEmailHelper(store, id.Email)
		return user, fmt.Sprintf("email %s", id.Email), err
	}

	// full_phone_number is stored as country_dial_code || phone_number exactly
	// as sent at sign-up, so try that first, then a normalised form.
	asSent := strings.TrimSpace(id.CountryDialCode) + strings.TrimSpace(id.PhoneNumber)
	label := fmt.Sprintf("phone number %s", maskPhone(asSent))

	user, err := users.GetUserByFullPhoneNumberHelper(store, asSent)
	if err == nil || err.Error() != users.UserNotFoundConst {
		return user, label, err
	}
	if normalised := "+" + digitsOnly(id.CountryDialCode) + digitsOnly(id.PhoneNumber); normalised != asSent {
		user, err = users.GetUserByFullPhoneNumberHelper(store, normalised)
	}
	return user, label, err
}

func digitsOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}
