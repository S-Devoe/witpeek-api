package termiisender

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSendSmsOTPRequest(t *testing.T) {
	var got TermiiRequest
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.Write([]byte(`{"code":"ok","message_id":"301","message":"Successfully Sent"}`))
	}))
	defer srv.Close()

	c := NewClient("key", srv.URL+"/", "Witpeek")
	require.NoError(t, c.SendSmsOTP("+234 803-000-0001", "123456", 2*time.Minute))

	require.Equal(t, "/api/sms/send", gotPath)
	require.Equal(t, TermiiRequest{
		To: "2348030000001", Sms: OtpMessage("123456", 2*time.Minute), ApiKey: "key",
		SenderID: "Witpeek", Channel: "dnd", Type: "plain",
	}, got)
}

func TestSendSmsOTPRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Termii can report a rejection with a 200 status.
		w.Write([]byte(`{"code":"error","message":"Sender ID not approved"}`))
	}))
	defer srv.Close()

	err := NewClient("key", srv.URL, "").SendSmsOTP("2348030000001", "1", time.Minute)
	require.ErrorContains(t, err, "Sender ID not approved")
}

func TestDefaultBaseURLIsV4(t *testing.T) {
	require.Equal(t, "https://v4.api.termii.com", defaultBaseURL)
}
