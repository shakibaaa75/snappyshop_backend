// Package mailer sends transactional emails over SMTP.
package mailer

import (
	"context"
	"fmt"
	"strings"
)

type Config struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

func SendPasswordReset(cfg Config, toEmail, code string) error {
	if cfg.Host == "" {
		return fmt.Errorf("mailer: SMTP_HOST not configured")
	}

	subject := "Reset your Snapyshops password"
	body := fmt.Sprintf(
		"Hello,\r\n\r\n"+
			"Your password reset code is: %s\r\n\r\n"+
			"This code expires in 5 minutes. If you didn't request this, you can ignore this email.\r\n\r\n"+
			"— Snapyshops",
		code,
	)

	return NewSender(cfg).Send(context.Background(), toEmail, subject, "", body)
}

func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
