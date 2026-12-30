package mail

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestConfigValidate(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatalf("DefaultConfig().Validate() error = %v", err)
	}
	valid := Config{
		Host:           "smtp.example.com",
		Port:           587,
		TLSMode:        TLSModeStartTLS,
		Username:       "user",
		Password:       "secret",
		From:           "Skulldo <no-reply@example.com>",
		Timeout:        10 * time.Second,
		PublicResetURL: "https://skulldo.example/reset",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid config error = %v", err)
	}

	invalid := []struct {
		name string
		cfg  Config
	}{
		{"bad port", Config{Port: 0, TLSMode: TLSModeNone, Timeout: time.Second}},
		{"bad tls mode", Config{Port: 587, TLSMode: "bogus", Timeout: time.Second}},
		{"zero timeout", Config{Port: 587, TLSMode: TLSModeNone}},
		{"username without password", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, Username: "user"}},
		{"password without username", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, Password: "secret"}},
		{"host without from", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, Host: "smtp.example.com"}},
		{"from without host", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, From: "no-reply@example.com"}},
		{"invalid from", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, Host: "smtp.example.com", From: "not-an-address"}},
		{"invalid url scheme", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, PublicResetURL: "ftp://example.com/reset"}},
		{"invalid url", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, PublicResetURL: "https://"}},
		{"url with newline", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, PublicResetURL: "https://example.com/\r\nx"}},
		{"credentials without host", Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second, Username: "user", Password: "secret"}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidConfig)
			}
		})
	}

	disabled := Config{Port: 587, TLSMode: TLSModeNone, Timeout: time.Second}
	if disabled.Enabled() {
		t.Fatal("empty SMTP config should be disabled")
	}
	if err := disabled.Validate(); err != nil {
		t.Fatalf("disabled config error = %v", err)
	}
	if _, err := NewSender(Config{Port: 0}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewSender invalid config error = %v", err)
	}
}

func TestSendPasswordResetNotConfigured(t *testing.T) {
	sender, err := NewSender(DefaultConfig())
	if err != nil {
		t.Fatalf("NewSender() error = %v", err)
	}
	if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("SendPasswordReset() error = %v, want %v", err, ErrNotConfigured)
	}
	var nilSender *Sender
	if err := nilSender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err == nil {
		t.Fatal("nil sender should fail")
	}
}

func TestSendPasswordResetArgumentValidation(t *testing.T) {
	sender := newTestSender(t, "127.0.0.1", 1, TLSModeNone)
	sender.cfg.Username = "user"
	sender.cfg.Password = "secret"
	sender.cfg.From = "Skulldo <no-reply@example.com>"
	sender.cfg.Host = "127.0.0.1"
	for _, tc := range []struct {
		name  string
		to    string
		token string
		ttl   time.Duration
	}{
		{"empty token", "alice@example.com", " ", time.Hour},
		{"invalid validity", "alice@example.com", "token", 0},
		{"invalid recipient", "not-an-email", "token", time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := sender.SendPasswordReset(t.Context(), tc.to, tc.token, tc.ttl); err == nil {
				t.Fatal("SendPasswordReset() should fail")
			}
		})
	}
}

func TestSendPasswordResetPlainSMTPWithAuth(t *testing.T) {
	server := startFakeSMTP(t, fakeSMTPOptions{requireAuth: true})
	sender, err := NewSender(Config{
		Host:           server.host,
		Port:           server.port,
		TLSMode:        TLSModeNone,
		Username:       "smtp-user",
		Password:       "smtp-secret",
		From:           "Skulldo <no-reply@example.com>",
		Timeout:        2 * time.Second,
		PublicResetURL: "https://skulldo.example/reset/",
	})
	if err != nil {
		t.Fatalf("NewSender() error = %v", err)
	}
	token := "reset-token-123"
	if err := sender.SendPasswordReset(t.Context(), "Alice <alice@example.com>", token, time.Hour); err != nil {
		t.Fatalf("SendPasswordReset() error = %v", err)
	}
	captured := server.waitMessage(t)
	if captured.from != "no-reply@example.com" || captured.to != "alice@example.com" {
		t.Fatalf("envelope from=%q to=%q", captured.from, captured.to)
	}
	if !strings.Contains(captured.data, "To: alice@example.com") || !strings.Contains(captured.data, "From: Skulldo <no-reply@example.com>") {
		t.Fatalf("message headers missing: %q", captured.data)
	}
	if !strings.Contains(captured.data, token) {
		t.Fatal("message does not contain reset token")
	}
	if !strings.Contains(captured.data, "https://skulldo.example/reset?token="+token) {
		t.Fatalf("message does not contain reset link: %q", captured.data)
	}
	if !strings.Contains(captured.data, "1 heure") {
		t.Fatal("message does not contain validity")
	}
	if strings.Contains(captured.data, "smtp-secret") {
		t.Fatal("message leaks SMTP password")
	}
	if !server.authSeen.Load() {
		t.Fatal("SMTP AUTH was not used")
	}
}

func TestSendPasswordResetPlainSMTPWithoutAuth(t *testing.T) {
	server := startFakeSMTP(t, fakeSMTPOptions{})
	sender := newTestSender(t, server.host, server.port, TLSModeNone)
	if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", 2*time.Hour); err != nil {
		t.Fatalf("SendPasswordReset() error = %v", err)
	}
	captured := server.waitMessage(t)
	if !strings.Contains(captured.data, "2 heures") {
		t.Fatalf("message validity missing: %q", captured.data)
	}
	if server.authSeen.Load() {
		t.Fatal("SMTP AUTH should not be used without credentials")
	}
}

func TestSendPasswordResetStartTLS(t *testing.T) {
	cert := testTLSCertificate(t)
	server := startFakeSMTP(t, fakeSMTPOptions{startTLS: true, tlsConfig: &tls.Config{Certificates: []tls.Certificate{cert}}})
	sender := newTestSender(t, server.host, server.port, TLSModeStartTLS)
	sender.tlsConfig = testTLSClientConfig(t, cert)
	if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err != nil {
		t.Fatalf("SendPasswordReset() error = %v", err)
	}
	_ = server.waitMessage(t)
	if !server.tlsUsed.Load() {
		t.Fatal("STARTTLS was not negotiated")
	}
}

func TestSendPasswordResetImplicitTLS(t *testing.T) {
	cert := testTLSCertificate(t)
	server := startFakeSMTP(t, fakeSMTPOptions{implicitTLS: true, tlsConfig: &tls.Config{Certificates: []tls.Certificate{cert}}})
	sender := newTestSender(t, server.host, server.port, TLSModeTLS)
	sender.tlsConfig = testTLSClientConfig(t, cert)
	if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err != nil {
		t.Fatalf("SendPasswordReset() error = %v", err)
	}
	_ = server.waitMessage(t)
	if !server.tlsUsed.Load() {
		t.Fatal("implicit TLS was not used")
	}
}

func TestSendPasswordResetSMTPFailures(t *testing.T) {
	t.Run("starttls unsupported", func(t *testing.T) {
		server := startFakeSMTP(t, fakeSMTPOptions{})
		sender := newTestSender(t, server.host, server.port, TLSModeStartTLS)
		if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("auth failure", func(t *testing.T) {
		server := startFakeSMTP(t, fakeSMTPOptions{requireAuth: true, failAuth: true})
		sender := newTestSender(t, server.host, server.port, TLSModeNone)
		sender.cfg.Username = "user"
		sender.cfg.Password = "wrong"
		if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err == nil || !strings.Contains(err.Error(), "authentication") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("rcpt failure", func(t *testing.T) {
		server := startFakeSMTP(t, fakeSMTPOptions{failRcpt: true})
		sender := newTestSender(t, server.host, server.port, TLSModeNone)
		if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err == nil || !strings.Contains(err.Error(), "RCPT") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("data failure", func(t *testing.T) {
		server := startFakeSMTP(t, fakeSMTPOptions{failData: true})
		sender := newTestSender(t, server.host, server.port, TLSModeNone)
		if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err == nil || !strings.Contains(err.Error(), "DATA") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("connection refused", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := listener.Addr().(*net.TCPAddr).Port
		_ = listener.Close()
		sender := newTestSender(t, "127.0.0.1", port, TLSModeNone)
		if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err == nil || !strings.Contains(err.Error(), "connect") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		server := startFakeSMTP(t, fakeSMTPOptions{silent: true})
		sender := newTestSender(t, server.host, server.port, TLSModeNone)
		sender.cfg.Timeout = 50 * time.Millisecond
		if err := sender.SendPasswordReset(t.Context(), "alice@example.com", "token", time.Hour); err == nil {
			t.Fatal("expected timeout error")
		}
	})
}

func TestBuildPasswordResetMessageVariants(t *testing.T) {
	cfg := Config{From: "no-reply@example.com"}
	msg, err := buildPasswordResetMessage(cfg, "alice@example.com", "tok", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(msg), "Lien de réinitialisation") || !strings.Contains(string(msg), "1 minute") {
		t.Fatalf("message = %q", msg)
	}
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{time.Hour, "1 heure"},
		{2 * time.Hour, "2 heures"},
		{time.Minute, "1 minute"},
		{30 * time.Minute, "30 minutes"},
		{90 * time.Second, "1m30s"},
	} {
		if got := formatValidity(tc.d); got != tc.want {
			t.Errorf("formatValidity(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func newTestSender(t *testing.T, host string, port int, mode TLSMode) *Sender {
	t.Helper()
	cfg := Config{
		Host:    host,
		Port:    port,
		TLSMode: mode,
		From:    "Skulldo <no-reply@example.com>",
		Timeout: 2 * time.Second,
	}
	sender, err := NewSender(cfg)
	if err != nil {
		t.Fatalf("NewSender() error = %v", err)
	}
	return sender
}

func testTLSCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func testTLSClientConfig(t *testing.T, cert tls.Certificate) func(string) *tls.Config {
	t.Helper()
	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return func(host string) *tls.Config {
		return &tls.Config{
			ServerName: host,
			RootCAs:    pool,
			MinVersion: tls.VersionTLS12,
		}
	}
}

type fakeSMTPOptions struct {
	startTLS    bool
	implicitTLS bool
	requireAuth bool
	failAuth    bool
	failRcpt    bool
	failData    bool
	silent      bool
	tlsConfig   *tls.Config
}

type capturedMail struct {
	from string
	to   string
	data string
}

type fakeSMTPServer struct {
	host     string
	port     int
	listener net.Listener
	messages chan capturedMail
	authSeen *atomic.Bool
	tlsUsed  *atomic.Bool
}

func startFakeSMTP(t *testing.T, opts fakeSMTPOptions) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().(*net.TCPAddr)
	server := &fakeSMTPServer{
		host:     "127.0.0.1",
		port:     addr.Port,
		listener: listener,
		messages: make(chan capturedMail, 1),
		authSeen: &atomic.Bool{},
		tlsUsed:  &atomic.Bool{},
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if opts.implicitTLS {
			tlsConn := tls.Server(conn, opts.tlsConfig)
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			server.tlsUsed.Store(true)
			conn = tlsConn
		}
		handleFakeSMTP(conn, opts, server)
	}()
	return server
}

func (s *fakeSMTPServer) waitMessage(t *testing.T) capturedMail {
	t.Helper()
	select {
	case msg := <-s.messages:
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SMTP message")
		return capturedMail{}
	}
}

func handleFakeSMTP(conn net.Conn, opts fakeSMTPOptions, server *fakeSMTPServer) {
	if opts.silent {
		time.Sleep(200 * time.Millisecond)
		return
	}
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	send := func(line string) error {
		if _, err := writer.WriteString(line + "\r\n"); err != nil {
			return err
		}
		return writer.Flush()
	}
	if err := send("220 localhost ESMTP"); err != nil {
		return
	}
	inData := false
	tlsActive := false
	var data strings.Builder
	var from, to string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				inData = false
				server.messages <- capturedMail{from: from, to: to, data: data.String()}
				data.Reset()
				if err := send("250 OK"); err != nil {
					return
				}
				continue
			}
			data.WriteString(line)
			data.WriteString("\r\n")
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"):
			if opts.startTLS && !tlsActive {
				if err := send("250-localhost"); err != nil {
					return
				}
				if err := send("250 STARTTLS"); err != nil {
					return
				}
			} else if opts.requireAuth {
				if err := send("250-localhost"); err != nil {
					return
				}
				if err := send("250 AUTH PLAIN"); err != nil {
					return
				}
			} else if err := send("250 localhost"); err != nil {
				return
			}
		case strings.HasPrefix(upper, "HELO"):
			if err := send("250 localhost"); err != nil {
				return
			}
		case upper == "STARTTLS":
			if err := send("220 Ready"); err != nil {
				return
			}
			tlsConn := tls.Server(conn, opts.tlsConfig)
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			server.tlsUsed.Store(true)
			conn = tlsConn
			reader = bufio.NewReader(conn)
			writer = bufio.NewWriter(conn)
			tlsActive = true
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			server.authSeen.Store(true)
			if opts.failAuth {
				_ = send("535 Authentication failed")
				return
			}
			if err := send("235 Authentication successful"); err != nil {
				return
			}
		case strings.HasPrefix(upper, "MAIL FROM:"):
			from = strings.Trim(strings.TrimSpace(line[len("MAIL FROM:"):]), "<>")
			if err := send("250 OK"); err != nil {
				return
			}
		case strings.HasPrefix(upper, "RCPT TO:"):
			to = strings.Trim(strings.TrimSpace(line[len("RCPT TO:"):]), "<>")
			if opts.failRcpt {
				if err := send("550 No such user"); err != nil {
					return
				}
				continue
			}
			if err := send("250 OK"); err != nil {
				return
			}
		case upper == "DATA":
			if opts.failData {
				if err := send("554 Transaction failed"); err != nil {
					return
				}
				continue
			}
			inData = true
			if err := send("354 End data with <CR><LF>.<CR><LF>"); err != nil {
				return
			}
		case upper == "QUIT":
			_ = send("221 Bye")
			return
		default:
			if err := send("250 OK"); err != nil {
				return
			}
		}
	}
}
