// Package mailer sends transactional emails via Resend HTTP API (production) or slog (local).
package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

var defaultHTTPClient = &http.Client{Timeout: 10 * time.Second}

type Sender struct {
	From         string
	ResendAPIKey string
	IsProduction bool
	HTTP         *http.Client
}

// ErrRejected: sending the same message again would be refused again, such as for an address that can't exist.
var ErrRejected = errors.New("mailer: resend refused the message")

type Message struct {
	To      string
	Subject string
	Text    string
	// Key makes sending the same message again within 24 hours do nothing. Empty sends it every time.
	Key string
}

// SendVerificationOTP emails a 6-digit verification code.
func (s *Sender) SendVerificationOTP(ctx context.Context, toEmail, code string, ttl time.Duration) error {
	return s.Send(ctx, Message{
		To: toEmail, Subject: "Xác minh địa chỉ email của bạn",
		Text: fmt.Sprintf("Mã xác minh của bạn là %s. Mã có hiệu lực trong %d phút.", code, int(ttl.Minutes())),
	})
}

// SendPasswordResetOTP emails the 6-digit code that lets somebody choose a new password.
func (s *Sender) SendPasswordResetOTP(ctx context.Context, toEmail, code string, ttl time.Duration) error {
	return s.Send(ctx, Message{
		To: toEmail, Subject: "Mã đặt lại mật khẩu",
		Text: fmt.Sprintf("Mã đặt lại mật khẩu của bạn là %s. Mã có hiệu lực trong %d phút.\n\n"+
			"Không đưa mã này cho ai. Nếu bạn không yêu cầu, hãy bỏ qua email này.", code, int(ttl.Minutes())),
	})
}

// Send emails one message. In local/non-production without RESEND_API_KEY, it logs to stderr for local development.
func (s *Sender) Send(ctx context.Context, m Message) error {
	if s.ResendAPIKey == "" {
		if s.IsProduction {
			return fmt.Errorf("mailer: RESEND_API_KEY is required in production")
		}
		slog.InfoContext(ctx, "dev email", "to", m.To, "subject", m.Subject, "text", m.Text)
		return nil
	}

	payload := map[string]any{
		"from":    s.From,
		"to":      []string{m.To},
		"subject": m.Subject,
		"text":    m.Text,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")
	if m.Key != "" {
		req.Header.Set("Idempotency-Key", m.Key)
	}

	client := s.HTTP
	if client == nil {
		client = defaultHTTPClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("mailer: resend request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnprocessableEntity {
		return ErrRejected
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mailer: resend returned status %d", resp.StatusCode)
	}
	return nil
}
