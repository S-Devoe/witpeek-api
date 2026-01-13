package mailer

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"text/template"
	"time"

	mail "github.com/wneessen/go-mail"
)

//go:embed templates/*.html
var emailTemplates embed.FS

type Mailer struct {
	client *mail.Client
	sender string
}

func NewMailer(host string, port int, username, password, sender string) (*Mailer, error) {
	client, err := mail.NewClient(host,
		mail.WithPort(port),
		mail.WithUsername(username),
		mail.WithPassword(password),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithTLSPolicy(mail.TLSMandatory),
	)
	if err != nil {
		return nil, err
	}
	return &Mailer{
		client: client,
		sender: sender,
	}, nil
}

func (m *Mailer) SendMailTemplate(to, subject, templateName string, data any, plainText string, optionalSender ...string) error {
	tmpl, err := template.ParseFS(emailTemplates, "templates/"+templateName)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, data); err != nil {
		return err
	}

	msg := mail.NewMsg()

	// Use optional 'from' if provided, else default
	senderAddress := m.sender
	senderName := "NexPeek"

	if len(optionalSender) > 0 && optionalSender[0] != "" {
		senderAddress = optionalSender[0]
	}

	msg.From(fmt.Sprintf("%s <%s>", senderName, senderAddress))
	msg.To(to)
	msg.Subject(subject)
	msg.SetBodyString(mail.TypeTextHTML, body.String())
	msg.SetBodyString(mail.TypeTextPlain, plainText)
	// Add HTML alternative body
	msg.AddAlternativeString(mail.TypeTextHTML, body.String())

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return m.client.DialAndSendWithContext(ctx, msg)
}
