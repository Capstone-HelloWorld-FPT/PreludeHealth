// Package mailer sends transactional emails via Resend HTTP API (production) or slog (local).
package mailer

import (
	"bytes"
	"context"
	"encoding/json"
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

// SendVerificationOTP emails a 6-digit verification code.
// In local/non-production without RESEND_API_KEY, logs to stderr for local development.
func (s *Sender) SendVerificationOTP(ctx context.Context, toEmail, code string, ttl time.Duration) error {
	if s.ResendAPIKey == "" {
		if s.IsProduction {
			return fmt.Errorf("mailer: RESEND_API_KEY is required in production")
		}
		slog.InfoContext(ctx, "dev email OTP", "to", toEmail, "code", code, "ttl", ttl.String())
		return nil
	}

	payload := map[string]any{
		"from":    s.From,
		"to":      []string{toEmail},
		"subject": "Xác minh địa chỉ email của bạn",
		"text":    fmt.Sprintf("Mã xác minh của bạn là %s. Mã có hiệu lực trong %d phút.", code, int(ttl.Minutes())),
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

	client := s.HTTP
	if client == nil {
		client = defaultHTTPClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("mailer: resend request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mailer: resend returned status %d", resp.StatusCode)
	}
	return nil
}
