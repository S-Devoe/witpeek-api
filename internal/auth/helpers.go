package auth

import "strings"

// maskEmail hides most of the local part of an email address so responses
// can confirm which account they refer to without echoing the full address.
func maskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" {
		return "your email"
	}
	return local[:1] + strings.Repeat("*", max(len(local)-1, 3)) + "@" + domain
}
