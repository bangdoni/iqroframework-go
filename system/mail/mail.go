// Package mail provides SMTP and log-based mail transport.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"iqroframework/system/log"
)

// Attachment is a file sent with a message.
type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// Message is an outbound email.
type Message struct {
	From        string
	To          []string
	CC          []string
	BCC         []string
	Subject     string
	HTML        string
	Text        string
	Attachments []Attachment
	Headers     map[string]string
}

// Mailer sends messages.
type Mailer interface {
	Send(ctx context.Context, message Message) error
}

// SMTPOptions configures the SMTP mailer.
type SMTPOptions struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLS      bool
}

// SMTPMailer sends mail through an SMTP server.
type SMTPMailer struct {
	options SMTPOptions
}

// NewSMTP creates an SMTP mailer.
func NewSMTP(options SMTPOptions) *SMTPMailer {
	if options.Port == 0 {
		options.Port = 587
	}
	return &SMTPMailer{options: options}
}

// Send delivers a message.
func (m *SMTPMailer) Send(ctx context.Context, message Message) error {
	if message.From == "" {
		message.From = m.options.From
	}
	if len(message.To) == 0 {
		return fmt.Errorf("mail: no recipients")
	}
	payload := buildMessage(message)
	address := net.JoinHostPort(m.options.Host, fmt.Sprint(m.options.Port))
	var auth smtp.Auth
	if m.options.Username != "" {
		auth = smtp.PlainAuth("", m.options.Username, m.options.Password, m.options.Host)
	}
	recipients := append(append([]string{}, message.To...), message.CC...)
	recipients = append(recipients, message.BCC...)
	if m.options.TLS {
		return m.sendTLS(address, auth, message.From, recipients, payload)
	}
	return smtp.SendMail(address, auth, message.From, recipients, payload)
}

func (m *SMTPMailer) sendTLS(address string, auth smtp.Auth, from string, to []string, payload []byte) error {
	connection, err := tls.Dial("tcp", address, &tls.Config{ServerName: m.options.Host})
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, m.options.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(payload); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// LogMailer writes messages to the application log.
type LogMailer struct {
	logger *log.Logger
}

// NewLog creates a log mailer.
func NewLog(logger *log.Logger) *LogMailer { return &LogMailer{logger: logger} }

// Send logs the message instead of delivering it.
func (m *LogMailer) Send(ctx context.Context, message Message) error {
	if m.logger == nil {
		return nil
	}
	m.logger.Info("mail", map[string]any{
		"to":      strings.Join(message.To, ", "),
		"subject": message.Subject,
	})
	return nil
}

func buildMessage(message Message) []byte {
	var buffer bytes.Buffer
	write := func(key, value string) {
		if value != "" {
			buffer.WriteString(key + ": " + value + "\r\n")
		}
	}
	write("From", message.From)
	write("To", strings.Join(message.To, ", "))
	write("Cc", strings.Join(message.CC, ", "))
	write("Subject", mime.QEncoding.Encode("utf-8", message.Subject))
	write("Date", time.Now().Format(time.RFC1123Z))
	write("MIME-Version", "1.0")
	for key, value := range message.Headers {
		write(key, value)
	}
	if len(message.Attachments) == 0 {
		if message.HTML != "" && message.Text != "" {
			boundary := "iqro-alt-boundary"
			write("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
			buffer.WriteString("\r\n--" + boundary + "\r\n")
			buffer.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n" + message.Text + "\r\n")
			buffer.WriteString("--" + boundary + "\r\n")
			buffer.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n" + message.HTML + "\r\n")
			buffer.WriteString("--" + boundary + "--\r\n")
		} else if message.HTML != "" {
			write("Content-Type", "text/html; charset=utf-8")
			buffer.WriteString("\r\n" + message.HTML)
		} else {
			write("Content-Type", "text/plain; charset=utf-8")
			buffer.WriteString("\r\n" + message.Text)
		}
		return buffer.Bytes()
	}

	boundary := "iqro-mixed-boundary"
	write("Content-Type", `multipart/mixed; boundary="`+boundary+`"`)
	buffer.WriteString("\r\n--" + boundary + "\r\n")
	if message.HTML != "" {
		buffer.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n" + message.HTML + "\r\n")
	} else {
		buffer.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n" + message.Text + "\r\n")
	}
	for _, attachment := range message.Attachments {
		contentType := attachment.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		buffer.WriteString("--" + boundary + "\r\n")
		buffer.WriteString(fmt.Sprintf("Content-Type: %s\r\n", contentType))
		buffer.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=%q\r\n", attachment.Filename))
		buffer.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		buffer.WriteString(base64Encode(attachment.Data))
		buffer.WriteString("\r\n")
	}
	buffer.WriteString("--" + boundary + "--\r\n")
	return buffer.Bytes()
}
