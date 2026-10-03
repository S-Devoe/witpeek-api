package termiisender

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/witpeek/helpers/constants"
)

const (
	// defaultSenderID is the fallback when TERMII_SENDER_ID is not configured.
	// It must match a sender ID approved on the Termii account the API key
	// belongs to, so set TERMII_SENDER_ID per environment rather than relying
	// on this.
	defaultSenderID = "Witpeek"

	// defaultBaseURL is used when TERMII_BASE_URL is not set. Termii accounts
	// are served from a versioned host; v4 is current.
	defaultBaseURL = "https://v4.api.termii.com"

	// channelDND routes through Termii's DND channel so the OTP still lands on
	// numbers registered on the do-not-disturb list.
	channelDND = "dnd"

	messageTypePlain = "plain"
)

// OtpMessage builds the SMS body sent for an OTP. Exported so callers can log
// or test the exact copy that goes out.
func OtpMessage(otp string, ttl time.Duration) string {
	return fmt.Sprintf("Your Kulipal OTP is %s, expires in %d minutes", otp, int(ttl.Minutes()))
}

func (c *Client) SendSmsOTP(toPhone string, otp string, ttl time.Duration) error {

	to := normalizePhone(toPhone)
	if to == "" {
		return fmt.Errorf("cannot send OTP: empty phone number")
	}

	senderID := c.termiiSenderID
	if senderID == "" {
		senderID = defaultSenderID
	}

	baseURL := c.termiiBaseUrl
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	url := fmt.Sprintf("%s/api/sms/send", strings.TrimSuffix(baseURL, "/"))

	requestData := TermiiRequest{
		To:       to,
		Sms:      OtpMessage(otp, ttl),
		ApiKey:   c.termiiApiKey,
		Type:     messageTypePlain,
		Channel:  channelDND,
		SenderID: senderID,
	}

	jsonPayload, err := json.Marshal(requestData)
	if err != nil {
		return fmt.Errorf("failed to marshal request data: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonPayload))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: constants.DefaultContextTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("failed to send OTP, status code %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	// Termii can return 200 with a rejection in the body, so the payload is
	// checked as well as the status code.
	var termiiResp TermiiResponse
	if err := json.Unmarshal(body, &termiiResp); err != nil {
		return fmt.Errorf("failed to decode termii response: %w (body: %s)", err, strings.TrimSpace(string(body)))
	}

	if termiiResp.MessageID == "" {
		return fmt.Errorf("termii rejected the OTP: %s", strings.TrimSpace(termiiResp.Message))
	}

	return nil
}

func normalizePhone(phone string) string {

	phone = strings.TrimPrefix(phone, "+")

	var digits strings.Builder
	for _, r := range phone {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		}
	}

	return digits.String()
}
