package services

import (
	"crypto/tls"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type InvitationEmailSender interface {
	SendInvitation(email, organizationName, token string) error
}

type SMTPInvitationEmailSender struct {
	host     string
	port     int
	username string
	password string
	from     string
	appURL   string
}

func NewSMTPInvitationEmailSender(host string, port int, username, password, from, appURL string) *SMTPInvitationEmailSender {
	return &SMTPInvitationEmailSender{
		host:     host,
		port:     port,
		username: username,
		password: password,
		from:     from,
		appURL:   strings.TrimRight(appURL, "/"),
	}
}

func (s *SMTPInvitationEmailSender) SendInvitation(email, organizationName, token string) error {
	if s.host == "" || s.port < 1 || s.username == "" || s.password == "" || s.from == "" || s.appURL == "" {
		return fmt.Errorf("invitation email configuration is incomplete")
	}
	if token == "" {
		return fmt.Errorf("invitation token is required")
	}
	link, err := s.invitationURL(token)
	if err != nil {
		return err
	}

	body := strings.Join([]string{
		fmt.Sprintf("You have been invited to administer %s on Tenantly.", organizationName),
		"",
		"Create your account and choose a password using this one-time link:",
		link,
		"",
		"This invitation expires in 7 days. If you did not expect this message, you can ignore it.",
		"",
	}, "\r\n")
	return s.send(email, "Tenantly organization invitation", body)
}

// PasswordResetEmailSender delivers account recovery messages without exposing tokens to logs.
type PasswordResetEmailSender interface {
	SendPasswordReset(email, token string) error
}

func (s *SMTPInvitationEmailSender) SendPasswordReset(email, token string) error {
	if token == "" {
		return fmt.Errorf("password reset token is required")
	}
	link, err := s.applicationURL("/reset-password", token)
	if err != nil {
		return err
	}
	body := "Reset your Tenantly password using this one-time link:\r\n\r\n" + link +
		"\r\n\r\nThis link expires in one hour. If you did not request a password reset, ignore this email.\r\n"
	return s.send(email, "Reset your Tenantly password", body)
}

func (s *SMTPInvitationEmailSender) SendSalesInquiry(email string, units int, intent, plan, source, name, phone, topic, message string) error {
	body := fmt.Sprintf("Reply to: %s\r\nName: %s\r\nPhone: %s\r\nRental units: %d\r\nInquiry: %s\r\nTopic: %s\r\nPlan: %s\r\nVisitor source: %s\r\n\r\nMessage:\r\n%s\r\n",
		email, name, phone, units, intent, topic, plan, source, message)
	return s.send("hello@tenantly.com", "New Tenantly sales inquiry", body)
}

func (s *SMTPInvitationEmailSender) send(recipient, subject, body string) error {
	if s.host == "" || s.port < 1 || s.username == "" || s.password == "" || s.from == "" {
		return fmt.Errorf("email configuration is incomplete")
	}
	from, err := mail.ParseAddress(s.from)
	if err != nil {
		return fmt.Errorf("invalid sender address")
	}
	to, err := mail.ParseAddress(recipient)
	if err != nil {
		return fmt.Errorf("invalid recipient address")
	}

	var encodedBody strings.Builder
	encoder := quotedprintable.NewWriter(&encodedBody)
	if _, err := io.WriteString(encoder, body); err != nil {
		return fmt.Errorf("encode email: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("finish encoding email: %w", err)
	}

	message := strings.Join([]string{
		"From: " + from.String(),
		"To: " + to.String(),
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
	}, "\r\n") + encodedBody.String()

	address := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	connection, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer func() { _ = connection.Close() }()
	_ = connection.SetDeadline(time.Now().Add(20 * time.Second))

	client, err := smtp.NewClient(connection, s.host)
	if err != nil {
		return fmt.Errorf("initialize SMTP client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if ok, _ := client.Extension("STARTTLS"); !ok {
		return fmt.Errorf("SMTP server does not support STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}); err != nil {
		return fmt.Errorf("start SMTP TLS: %w", err)
	}
	if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
		return fmt.Errorf("authenticate with SMTP server: %w", err)
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	if _, err := io.WriteString(writer, message); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("send SMTP message: %w", err)
	}
	return nil
}

func (s *SMTPInvitationEmailSender) invitationURL(token string) (string, error) {
	return s.applicationURL("/accept-invitation", token)
}

func (s *SMTPInvitationEmailSender) applicationURL(path, token string) (string, error) {
	base, err := url.Parse(s.appURL)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" {
		return "", fmt.Errorf("invalid invitation application URL")
	}
	base.Path = strings.TrimRight(base.Path, "/") + path
	base.RawQuery = ""
	base.Fragment = ""
	query := base.Query()
	query.Set("token", token)
	base.RawQuery = query.Encode()
	return base.String(), nil
}
