package twiliosender

import (
	"github.com/twilio/twilio-go"
)

type Client struct {
	twilioClient *twilio.RestClient
	fromNumber   string
}

func NewClient(accountSid, authToken, fromNumber string) *Client {
	return &Client{
		twilioClient: twilio.NewRestClientWithParams(twilio.ClientParams{
			Username: accountSid,
			Password: authToken,
		}),
		fromNumber: fromNumber,
	}
}
