package auth

import "strings"

// maskPhone hides all but the last four digits of a phone number so the
// request-OTP response can confirm where the code went without disclosing the
// full number to an unauthenticated caller.
func maskPhone(phone string) string {
	if len(phone) <= 4 {
		return phone
	}
	return strings.Repeat("*", len(phone)-4) + phone[len(phone)-4:]
}
