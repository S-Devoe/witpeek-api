package termiisender

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
)

func (c *Client) SendSmsOTP(toPhone string, otp string) error {

	url := fmt.Sprintf("%s/api/sms/send", c.termiiBaseUrl)
	sms := fmt.Sprintf("Your WitPeek OTP code is: %s", otp)
	to := normalizePhone(toPhone)

	requestData := TermiiRequest{
		To:       to,
		Sms:      sms,
		ApiKey:   c.termiiApiKey,
		Type:     "plain",
		Channel:  "dnd",
		SenderID: "WITPEEK",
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

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	fmt.Println("Response Status:", resp.Status)
	fmt.Println("Response Body:", string(body))

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to send OTP, status code: %d", resp.StatusCode)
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
