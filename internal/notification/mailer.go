package notification

import (
	"fmt"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
)

func sanitizeSMTPHeader(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(s))
}

// SendOptionalEmail envoie un email via SMTP uniquement si SMTP_HOST et SMTP_FROM sont configurés.
// Retourne (true, nil) si envoyé, (false, nil) si SMTP non configuré.
func SendOptionalEmail(to, subject, body string) (bool, error) {
	host := sanitizeSMTPHeader(os.Getenv("SMTP_HOST"))
	port := sanitizeSMTPHeader(os.Getenv("SMTP_PORT"))
	from := sanitizeSMTPHeader(os.Getenv("SMTP_FROM"))
	user := strings.TrimSpace(os.Getenv("SMTP_USER"))
	pass := strings.TrimSpace(os.Getenv("SMTP_PASS"))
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
	if err := smtp.SendMail(addr, auth, from, []string{parsedTo.Address}, []byte(msg)); err != nil {
		return false, err
	}
	return true, nil
}
