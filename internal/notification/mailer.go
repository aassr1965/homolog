package notification

import (
	"fmt"
	"net/smtp"
	"os"
	"strings"
)

// SendOptionalEmail envoie un email via SMTP uniquement si SMTP_HOST et SMTP_FROM sont configurés.
// Retourne (true, nil) si envoyé, (false, nil) si SMTP non configuré.
func SendOptionalEmail(to, subject, body string) (bool, error) {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	user := strings.TrimSpace(os.Getenv("SMTP_USER"))
	pass := strings.TrimSpace(os.Getenv("SMTP_PASS"))

	if host == "" || from == "" || strings.TrimSpace(to) == "" {
		return false, nil
	}
	if port == "" {
		port = "587"
	}
	addr := host + ":" + port

	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"utf-8\"\r\n\r\n%s\r\n",
		from, to, subject, body)

	var auth smtp.Auth
	if user != "" && pass != "" {
		auth = smtp.PlainAuth("", user, pass, host)
	}
	if err := smtp.SendMail(addr, auth, from, []string{to}, []byte(msg)); err != nil {
		return false, err
	}
	return true, nil
}
