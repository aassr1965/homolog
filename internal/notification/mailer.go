package notification

import (
	"crypto/tls"
	"fmt"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
)

func sanitizeSMTPHeader(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(s))
}

func resolveSMTPAuthEnv() (user, pass string) {
	user = strings.TrimSpace(os.Getenv("SMTP_USERNAME"))
	if user == "" {
		user = strings.TrimSpace(os.Getenv("SMTP_USER"))
	}
	pass = strings.TrimSpace(os.Getenv("SMTP_PASSWORD"))
	if pass == "" {
		pass = strings.TrimSpace(os.Getenv("SMTP_PASS"))
	}
	return user, pass
}

// SendOptionalEmail envoie un email via SMTP uniquement si SMTP_HOST et SMTP_FROM sont configurés.
// Supporte STARTTLS (port 587) et SMTPS implicite TLS (port 465), ainsi que SMTP_USERNAME/SMTP_PASSWORD (et repli SMTP_USER/SMTP_PASS).
// Retourne (true, nil) si envoyé, (false, nil) si SMTP non configuré.
func SendOptionalEmail(to, subject, body string) (bool, error) {
	host := sanitizeSMTPHeader(os.Getenv("SMTP_HOST"))
	port := sanitizeSMTPHeader(os.Getenv("SMTP_PORT"))
	from := sanitizeSMTPHeader(os.Getenv("SMTP_FROM"))
	user, pass := resolveSMTPAuthEnv()
	cleanTo := sanitizeSMTPHeader(to)
	cleanSubject := sanitizeSMTPHeader(subject)

	if host == "" || from == "" || cleanTo == "" {
		return false, nil
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return false, fmt.Errorf("adresse SMTP_FROM invalide: %w", err)
	}
	parsedTo, err := mail.ParseAddress(cleanTo)
	if err != nil {
		return false, fmt.Errorf("adresse destinataire invalide: %w", err)
	}
	if port == "" {
		port = "587"
	}
	addr := host + ":" + port

	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"utf-8\"\r\n\r\n%s\r\n",
		from, parsedTo.Address, cleanSubject, body)

	var auth smtp.Auth
	if user != "" && pass != "" {
		auth = smtp.PlainAuth("", user, pass, host)
	}

	if port == "465" {
		if err := sendMailImplicitTLS(addr, host, auth, from, parsedTo.Address, []byte(msg)); err != nil {
			return false, err
		}
		return true, nil
	}

	if err := smtp.SendMail(addr, auth, from, []string{parsedTo.Address}, []byte(msg)); err != nil {
		return false, err
	}
	return true, nil
}

func sendMailImplicitTLS(addr, host string, auth smtp.Auth, from, to string, msg []byte) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	defer conn.Close()

	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()

	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
