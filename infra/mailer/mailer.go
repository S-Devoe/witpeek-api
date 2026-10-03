package mailer

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"

	"github.com/mailgun/mailgun-go/v5"
	"github.com/witpeek/helpers/constants"
)

//go:embed templates/*.html
var emailTemplates embed.FS

type Mailer struct {
	mg     *mailgun.Client
	domain string
	sender string
}

func NewMailer(apiKey, domain, sender string) *Mailer {
	return &Mailer{
		mg:     mailgun.NewMailgun(apiKey),
		domain: domain,
		sender: sender,
	}
}

func (m *Mailer) SendEmail(recipient, subject, templateName string, data any, plainText string, optionalSender ...string) error {

	tmpl, err := template.ParseFS(emailTemplates, "templates/"+templateName)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, data); err != nil {
		return err
	}

	from := m.sender
	if len(optionalSender) > 0 && optionalSender[0] != "" {
		from = optionalSender[0]
	}

	msg := mailgun.NewMessage(
		m.domain,
		fmt.Sprintf("NexPeek <%s>", from),
		subject,
		plainText,
		recipient,
	)

	msg.SetHTML(body.String())

	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	_, err = m.mg.Send(ctx, msg)
	return err
}
