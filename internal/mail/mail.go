package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type TLSMode string

const (
	TLSModeStartTLS TLSMode = "starttls"
	TLSModeTLS      TLSMode = "tls"
	TLSModeNone     TLSMode = "none"
)

type Config struct {
	Host           string
	Port           int
	TLSMode        TLSMode
	Username       string
	Password       string
	From           string
	Timeout        time.Duration
	PublicResetURL string
}

func DefaultConfig() Config {
	return Config{
		Port:    587,
		TLSMode: TLSModeStartTLS,
		Timeout: 10 * time.Second,
	}
}

var (
	ErrInvalidConfig = errors.New("mail: invalid config")
	ErrNotConfigured = errors.New("mail: SMTP is not configured")
)

func (c Config) normalized() Config {
	c.Host = strings.TrimSpace(c.Host)
	c.Username = strings.TrimSpace(c.Username)
	c.From = strings.TrimSpace(c.From)
	c.PublicResetURL = strings.TrimSpace(c.PublicResetURL)
	c.TLSMode = TLSMode(strings.ToLower(strings.TrimSpace(string(c.TLSMode))))
	return c
}

func (c Config) Enabled() bool {
	return strings.TrimSpace(c.Host) != "" || strings.TrimSpace(c.From) != ""
}

func (c Config) Validate() error {
	c = c.normalized()
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("%w: invalid SMTP port %d", ErrInvalidConfig, c.Port)
	}
	switch c.TLSMode {
	case TLSModeStartTLS, TLSModeTLS, TLSModeNone:
	default:
		return fmt.Errorf("%w: invalid SMTP TLS mode %q", ErrInvalidConfig, c.TLSMode)
	}
	if c.Timeout <= 0 {
		return fmt.Errorf("%w: SMTP timeout must be positive", ErrInvalidConfig)
	}
	if (c.Username == "") != (c.Password == "") {
		return fmt.Errorf("%w: SMTP username and password must be set together", ErrInvalidConfig)
	}
	if c.PublicResetURL != "" {
		if strings.ContainsAny(c.PublicResetURL, "\r\n") {
			return fmt.Errorf("%w: invalid public reset URL", ErrInvalidConfig)
		}
		u, err := url.Parse(c.PublicResetURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: invalid public reset URL", ErrInvalidConfig)
		}
	}
	if !c.Enabled() {
		if c.Username != "" || c.Password != "" {
			return fmt.Errorf("%w: SMTP credentials set without host/from", ErrInvalidConfig)
		}
		return nil
	}
	if c.Host == "" {
		return fmt.Errorf("%w: SMTP host is required", ErrInvalidConfig)
	}
	if c.From == "" {
		return fmt.Errorf("%w: SMTP from is required", ErrInvalidConfig)
	}
	if _, err := netmail.ParseAddress(c.From); err != nil {
		return fmt.Errorf("%w: invalid SMTP from address", ErrInvalidConfig)
	}
	return nil
}

type Sender struct {
	cfg       Config
	tlsConfig func(host string) *tls.Config
}

func NewSender(cfg Config) (*Sender, error) {
	cfg = cfg.normalized()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Sender{cfg: cfg}, nil
}

func (s *Sender) SendPasswordReset(ctx context.Context, to, token string, validFor time.Duration) error {
	if s == nil {
		return errors.New("mail: nil sender")
	}
	if !s.cfg.Enabled() {
		return ErrNotConfigured
	}
	if strings.TrimSpace(token) == "" {
		return errors.New("mail: empty reset token")
	}
	if validFor <= 0 {
		return errors.New("mail: invalid reset token validity")
	}
	toAddr, err := netmail.ParseAddress(strings.TrimSpace(to))
	if err != nil || toAddr.Address == "" {
		return errors.New("mail: invalid recipient address")
	}
	fromAddr, err := netmail.ParseAddress(s.cfg.From)
	if err != nil {
		return fmt.Errorf("mail: invalid sender address: %w", err)
	}
	message, err := buildPasswordResetMessage(s.cfg, toAddr.Address, token, validFor)
	if err != nil {
		return err
	}
	return s.send(ctx, fromAddr.Address, toAddr.Address, message)
}

func buildPasswordResetMessage(cfg Config, to, token string, validFor time.Duration) ([]byte, error) {
	subject := mime.BEncoding.Encode("UTF-8", "Réinitialisation de votre mot de passe Skulldo")
	var body strings.Builder
	body.WriteString("Bonjour,\r\n\r\n")
	body.WriteString("Une réinitialisation de mot de passe a été demandée pour votre compte Skulldo.\r\n\r\n")
	body.WriteString("Jeton de réinitialisation : ")
	body.WriteString(token)
	body.WriteString("\r\n\r\n")
	if cfg.PublicResetURL != "" {
		link := strings.TrimRight(cfg.PublicResetURL, "/") + "?token=" + url.QueryEscape(token)
		body.WriteString("Lien de réinitialisation : ")
		body.WriteString(link)
		body.WriteString("\r\n\r\n")
	}
	body.WriteString("Ce jeton est valable ")
	body.WriteString(formatValidity(validFor))
	body.WriteString(" et ne peut être utilisé qu'une seule fois.\r\n")
	body.WriteString("Si vous n'êtes pas à l'origine de cette demande, ignorez cet email.\r\n")

	headers := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n",
		cfg.From,
		to,
		subject,
		time.Now().UTC().Format(time.RFC1123Z),
	)
	return []byte(headers + body.String()), nil
}

func formatValidity(d time.Duration) string {
	switch {
	case d == time.Hour:
		return "1 heure"
	case d%time.Hour == 0 && d >= time.Hour:
		return fmt.Sprintf("%d heures", int(d/time.Hour))
	case d == time.Minute:
		return "1 minute"
	case d%time.Minute == 0 && d >= time.Minute:
		return fmt.Sprintf("%d minutes", int(d/time.Minute))
	default:
		return d.String()
	}
}

func (s *Sender) tlsConfigFor(host string) *tls.Config {
	if s.tlsConfig != nil {
		return s.tlsConfig(host)
	}
	return &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}
}

func (s *Sender) send(ctx context.Context, from, to string, message []byte) error {
	timeout := s.cfg.Timeout
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mail: connect SMTP: %w", err)
	}
	if s.cfg.TLSMode == TLSModeTLS {
		tlsConn := tls.Client(conn, s.tlsConfigFor(s.cfg.Host))
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return fmt.Errorf("mail: TLS handshake: %w", err)
		}
		conn = tlsConn
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return fmt.Errorf("mail: SMTP handshake: %w", err)
	}
	defer func() { _ = client.Close() }()

	if s.cfg.TLSMode == TLSModeStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("mail: SMTP server does not support STARTTLS")
		}
		if err := client.StartTLS(s.tlsConfigFor(s.cfg.Host)); err != nil {
			return fmt.Errorf("mail: STARTTLS: %w", err)
		}
	}
	if s.cfg.Username != "" {
		auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("mail: SMTP authentication: %w", err)
		}
	}
	if err := client.Mail(from); err != nil {
		return fmt.Errorf("mail: SMTP MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("mail: SMTP RCPT TO: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail: SMTP DATA: %w", err)
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return fmt.Errorf("mail: write message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("mail: finish message: %w", err)
	}
	_ = client.Quit()
	return nil
}
