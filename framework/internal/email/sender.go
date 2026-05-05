package email

import (
	"context"
	"errors"
	"log/slog"

	"github.com/brick/gin-ai-starter/framework/internal/config"
)

// Message is a minimal transactional email payload (extend when adding HTML, headers, etc.).
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers email. In dev (config.EnvDev) the implementation only logs and does not send.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// NewSender returns a Sender for the current environment. Dev uses log-only; other envs use a
// real transport once wired (today they return ErrNoTransport).
func NewSender(logger *slog.Logger, cfg config.Config) Sender {
	if cfg.MailLogOnly() {
		return &logSender{log: logger}
	}
	return realTransportPending{}
}

// ErrNoTransport means APP_ENV is not dev but no SMTP/provider integration is configured yet.
var ErrNoTransport = errors.New("email: no outbound transport configured for this environment")

type logSender struct {
	log *slog.Logger
}

func (s *logSender) Send(ctx context.Context, msg Message) error {
	s.log.InfoContext(ctx, "email (dev: not sent, log only)",
		"to", msg.To,
		"subject", msg.Subject,
		"body", msg.Body,
	)
	return nil
}

type realTransportPending struct{}

func (realTransportPending) Send(_ context.Context, _ Message) error {
	return ErrNoTransport
}
