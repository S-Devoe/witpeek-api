package users

import (
	"errors"
	"fmt"
	"time"

	"github.com/witpeek/helpers"
	"github.com/witpeek/infra/mailer"
	"github.com/witpeek/internal/deps"
)

var ErrNoEmailOnAccount = errors.New("no email address on this account")

// SendActivationOtpEmail emails the account activation OTP to the user.
func SendActivationOtpEmail(d *deps.Dependencies, email *string, otp string) error {
	if email == nil || *email == "" {
		return ErrNoEmailOnAccount
	}

	data := map[string]string{
		"Email": *email,
		"OTP":   otp,
		"Year":  fmt.Sprintf("%d", time.Now().Year()),
	}
	plainText := fmt.Sprintf("Hi %s,\n\nYour OTP for activating your NexPeek account is: %s\n\nThis OTP is valid for %d minutes.\n\nThank you,\nNexPeek Team", *email, otp, int(helpers.DefaultTokenTTL.Minutes()))

	return d.Mailer.SendEmail(*email, "Activate Your NexPeek Account", mailer.TemplateActivateAccountMail, data, plainText)
}

// SendLoginOtpEmail emails the login OTP to the user.
func SendLoginOtpEmail(d *deps.Dependencies, email *string, otp string) error {
	if email == nil || *email == "" {
		return ErrNoEmailOnAccount
	}

	data := map[string]string{
		"Email": *email,
		"OTP":   otp,
		"Year":  fmt.Sprintf("%d", time.Now().Year()),
	}
	plainText := fmt.Sprintf("Hi %s,\n\nYour OTP for logging into your NexPeek account is: %s\n\nThis OTP is valid for %d minutes.\n\nThank you,\nNexPeek Team", *email, otp, int(helpers.DefaultTokenTTL.Minutes()))

	return d.Mailer.SendEmail(*email, "Your NexPeek Login OTP", mailer.TemplateLoginOtpMail, data, plainText)
}

// SendEmailChangeOtpEmail emails the OTP that confirms a new email address.
// It goes to the new address, proving the user controls it.
func SendEmailChangeOtpEmail(d *deps.Dependencies, newEmail string, otp string) error {
	if newEmail == "" {
		return ErrNoEmailOnAccount
	}

	data := map[string]string{
		"Email": newEmail,
		"OTP":   otp,
		"Year":  fmt.Sprintf("%d", time.Now().Year()),
	}
	plainText := fmt.Sprintf("Hi %s,\n\nYour OTP for confirming this email address on your NexPeek account is: %s\n\nThis OTP is valid for %d minutes. If this wasn't you, ignore this email and nothing will change.\n\nThank you,\nNexPeek Team", newEmail, otp, int(helpers.DefaultTokenTTL.Minutes()))

	return d.Mailer.SendEmail(newEmail, "Confirm your new NexPeek email", mailer.TemplateEmailChangeMail, data, plainText)
}
