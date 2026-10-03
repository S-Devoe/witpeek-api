package mailer

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSendEmailRequest(t *testing.T) {
	var gotPath, gotFrom, gotTo, gotSubject, gotHTML string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		require.NoError(t, r.ParseMultipartForm(1<<20))
		gotFrom, gotTo = r.FormValue("from"), r.FormValue("to")
		gotSubject, gotHTML = r.FormValue("subject"), r.FormValue("html")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"<id@example.com>","message":"Queued. Thank you."}`))
	}))
	defer srv.Close()

	m := NewMailer("key-test", "mg.example.com", "noreply@example.com")
	require.NoError(t, m.mg.SetAPIBase(srv.URL))

	err := m.SendEmail("user@example.com", "Your code", "login_otp.html",
		map[string]any{"Email": "user@example.com", "OTP": "123456", "Year": 2026}, "Your code is 123456")
	require.NoError(t, err)

	require.Equal(t, "/v3/mg.example.com/messages", gotPath)
	require.Equal(t, "NexPeek <noreply@example.com>", gotFrom)
	require.Equal(t, "user@example.com", gotTo)
	require.Equal(t, "Your code", gotSubject)
	require.True(t, strings.Contains(gotHTML, "123456"), "rendered template should contain the OTP")
}
