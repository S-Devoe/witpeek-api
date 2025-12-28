package twiliosender

import (
	"fmt"

	twilioApi "github.com/twilio/twilio-go/rest/api/v2010"
)

type CodeType string

const (
	CodeTypeVerification CodeType = "verification"
	CodeTypeLogin        CodeType = "login"
)

func (c *Client) SendOTP(toPhone string, otp string, codeType CodeType) error {
	params := &twilioApi.CreateMessageParams{}
	params.SetTo(toPhone)
	params.SetFrom(c.fromNumber)

	var body string
	switch codeType {
	case CodeTypeVerification:
		body = fmt.Sprintf("Your NexPeek verification code is %s. This code will expire in 2 minutes. Do not share this code with anyone.", otp)
	case CodeTypeLogin:
		body = fmt.Sprintf("Your NexPeek login code is %s. This code will expire in 2 minutes. Do not share this code with anyone.", otp)
	default:
		body = fmt.Sprintf("Your NexPeek OTP code is: %s", otp)
	}
	params.SetBody(body)

	_, err := c.twilioClient.Api.CreateMessage(params)
	if err != nil {
		return err
	}

	return nil
}
