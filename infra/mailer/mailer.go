package mailer

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"

	"github.com/mailgun/mailgun-go/v4"
	"github.com/witpeek/helpers/constants"
)

//go:embed templates/*.html
var emailTemplates embed.FS

type Mailer struct {
	mg     *mailgun.MailgunImpl
	sender string
}

func NewMailer(apiKey, domain, sender string) *Mailer {
	mg := mailgun.NewMailgun(domain, apiKey)
	return &Mailer{
		mg:     mg,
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
		fmt.Sprintf("Looksyy <%s>", from),
		subject,
		plainText,
		recipient,
	)

	msg.SetHTML(body.String())

	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	_, _, err = m.mg.Send(ctx, msg)
	return err
}
