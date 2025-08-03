package twiliosender

import (
	"fmt"

	twilioApi "github.com/twilio/twilio-go/rest/api/v2010"
)

func (c *Client) SendOTP(toPhone string, otp string) error {
	params := &twilioApi.CreateMessageParams{}
	params.SetTo(toPhone)
	params.SetFrom(c.fromNumber)
	params.SetBody(fmt.Sprintf("Your WitPeek OTP code is: %s", otp))

	_, err := c.twilioClient.Api.CreateMessage(params)
	if err != nil {
		return err
	}

	return nil
}
