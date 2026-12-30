package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/slythom/skulldo/internal/mail"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.ListenAddr != "0.0.0.0:8080" || cfg.AdminAddr != "0.0.0.0:9090" || cfg.DBPath != "/data/skulldo.db" {
		t.Fatalf("addresses/db = %q %q %q", cfg.ListenAddr, cfg.AdminAddr, cfg.DBPath)
	}
	if cfg.LogLevel != "info" || cfg.DisconnectGrace != 60*time.Second || cfg.RoomIdleTTL != 30*time.Minute {
		t.Fatalf("base defaults = %+v", cfg)
	}
	if cfg.MaxRooms != 500 || cfg.MaxMessageBytes != 16384 || cfg.GracefulShutdownTimeout != 5*time.Second {
		t.Fatalf("limits defaults = %+v", cfg)
	}
	if cfg.MessageRateLimit != (RateLimit{Rate: 20, Period: time.Second, Burst: 40}) ||
		cfg.AuthRateLimit != (RateLimit{Rate: 5, Period: time.Minute, Burst: 5}) {
		t.Fatalf("rate limits = %+v / %+v", cfg.MessageRateLimit, cfg.AuthRateLimit)
	}
	if cfg.HeartbeatInterval != 20*time.Second || cfg.HeartbeatTimeout != 60*time.Second {
		t.Fatalf("heartbeat defaults = %+v", cfg)
	}
	if cfg.SessionTTL != 30*24*time.Hour || cfg.PasswordResetTTL != time.Hour {
		t.Fatalf("TTL defaults = %v / %v", cfg.SessionTTL, cfg.PasswordResetTTL)
	}
	if cfg.Argon2MemoryKiB != 65536 || cfg.Argon2Iterations != 3 || cfg.Argon2Parallelism != 2 {
		t.Fatalf("argon2 defaults = %+v", cfg)
	}
	if cfg.SMTP != mail.DefaultConfig() || cfg.ImageTag != "dev" {
		t.Fatalf("SMTP/image defaults = %+v / %q", cfg.SMTP, cfg.ImageTag)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() error = %v", err)
	}
}

func TestParseRateLimit(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  RateLimit
	}{
		{"20/s burst 40", RateLimit{Rate: 20, Period: time.Second, Burst: 40}},
		{"5/min", RateLimit{Rate: 5, Period: time.Minute, Burst: 5}},
		{"10/ms", RateLimit{Rate: 10, Period: time.Millisecond, Burst: 10}},
		{"2/h burst 3", RateLimit{Rate: 2, Period: time.Hour, Burst: 3}},
	} {
		got, err := ParseRateLimit(tc.input)
		if err != nil {
			t.Errorf("ParseRateLimit(%q) error = %v", tc.input, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseRateLimit(%q) = %+v, want %+v", tc.input, got, tc.want)
		}
	}
	for _, invalid := range []string{"", "20", "20/", "0/s", "abc/s", "20/foo", "20/s burst", "20/s burst 0", "20/s other 4"} {
		if _, err := ParseRateLimit(invalid); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("ParseRateLimit(%q) error = %v, want %v", invalid, err, ErrInvalidConfig)
		}
	}
}

func TestValidateErrors(t *testing.T) {
	base := Default()
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"listen address", func(c *Config) { c.ListenAddr = "bad" }},
		{"admin port", func(c *Config) { c.AdminAddr = "127.0.0.1:99999" }},
		{"empty db path", func(c *Config) { c.DBPath = " " }},
		{"log level", func(c *Config) { c.LogLevel = "verbose" }},
		{"disconnect grace", func(c *Config) { c.DisconnectGrace = 0 }},
		{"room ttl", func(c *Config) { c.RoomIdleTTL = 0 }},
		{"max rooms", func(c *Config) { c.MaxRooms = 0 }},
		{"message rate", func(c *Config) { c.MessageRateLimit = RateLimit{} }},
		{"auth rate", func(c *Config) { c.AuthRateLimit = RateLimit{} }},
		{"heartbeat interval", func(c *Config) { c.HeartbeatInterval = 0 }},
		{"heartbeat timeout", func(c *Config) { c.HeartbeatTimeout = 0 }},
		{"heartbeat ordering", func(c *Config) { c.HeartbeatInterval = 2 * time.Minute; c.HeartbeatTimeout = time.Minute }},
		{"max message bytes", func(c *Config) { c.MaxMessageBytes = 0 }},
		{"shutdown timeout", func(c *Config) { c.GracefulShutdownTimeout = 0 }},
		{"session ttl", func(c *Config) { c.SessionTTL = 0 }},
		{"reset ttl", func(c *Config) { c.PasswordResetTTL = 0 }},
		{"argon2 parallelism", func(c *Config) { c.Argon2Parallelism = 0 }},
		{"argon2 memory", func(c *Config) { c.Argon2Parallelism = 2; c.Argon2MemoryKiB = 1 }},
		{"argon2 iterations", func(c *Config) { c.Argon2Iterations = 0 }},
		{"smtp", func(c *Config) { c.SMTP.TLSMode = "invalid" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mutate(&cfg)
			if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidConfig)
			}
		})
	}

	cfg := base
	cfg.ListenAddr = "bad"
	cfg.MaxRooms = 0
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "listen_addr") || !strings.Contains(err.Error(), "max_rooms") {
		t.Fatalf("multiple errors = %v", err)
	}
}

func TestLoadFromDefaults(t *testing.T) {
	cfg, err := LoadFrom(func(string) string { return "" })
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("LoadFrom() = %+v, want defaults %+v", cfg, Default())
	}
}

func TestLoadFromOverrides(t *testing.T) {
	env := map[string]string{
		"SKULLDO_LISTEN_ADDR":                  "127.0.0.1:18080",
		"SKULLDO_ADMIN_ADDR":                   "127.0.0.1:19090",
		"SKULLDO_DB_PATH":                      "./tmp/skulldo.db",
		"SKULLDO_LOG_LEVEL":                    "DEBUG",
		"SKULLDO_DISCONNECT_GRACE_MS":          "1234",
		"SKULLDO_ROOM_IDLE_TTL_MS":             "5678",
		"SKULLDO_MAX_ROOMS":                    "42",
		"SKULLDO_MESSAGE_RATE_LIMIT":           "30/s burst 60",
		"SKULLDO_AUTH_RATE_LIMIT":              "7/min",
		"SKULLDO_HEARTBEAT_INTERVAL_MS":        "1000",
		"SKULLDO_HEARTBEAT_TIMEOUT_MS":         "2000",
		"SKULLDO_MAX_MESSAGE_BYTES":            "4096",
		"SKULLDO_GRACEFUL_SHUTDOWN_TIMEOUT_MS": "3000",
		"SKULLDO_SESSION_TTL_MS":               "60000",
		"SKULLDO_PASSWORD_RESET_TTL_MS":        "120000",
		"SKULLDO_ARGON2_MEMORY_KIB":            "2048",
		"SKULLDO_ARGON2_ITERATIONS":            "2",
		"SKULLDO_ARGON2_PARALLELISM":           "1",
		"SKULLDO_SMTP_HOST":                    "smtp.example.com",
		"SKULLDO_SMTP_PORT":                    "465",
		"SKULLDO_SMTP_TLS_MODE":                "TLS",
		"SKULLDO_SMTP_USERNAME":                "user",
		"SKULLDO_SMTP_PASSWORD":                "secret",
		"SKULLDO_SMTP_FROM":                    "Skulldo <no-reply@example.com>",
		"SKULLDO_SMTP_TIMEOUT_MS":              "2500",
		"SKULLDO_PUBLIC_RESET_URL":             "https://skulldo.example/reset",
		"SKULLDO_IMAGE_TAG":                    "v1.2.3",
	}
	cfg, err := LoadFrom(func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.ListenAddr != "127.0.0.1:18080" || cfg.AdminAddr != "127.0.0.1:19090" || cfg.DBPath != "./tmp/skulldo.db" {
		t.Fatalf("addresses = %+v", cfg)
	}
	if cfg.LogLevel != "debug" || cfg.DisconnectGrace != 1234*time.Millisecond || cfg.RoomIdleTTL != 5678*time.Millisecond {
		t.Fatalf("durations/log = %+v", cfg)
	}
	if cfg.MaxRooms != 42 || cfg.MaxMessageBytes != 4096 || cfg.GracefulShutdownTimeout != 3*time.Second {
		t.Fatalf("limits = %+v", cfg)
	}
	if cfg.MessageRateLimit != (RateLimit{Rate: 30, Period: time.Second, Burst: 60}) ||
		cfg.AuthRateLimit != (RateLimit{Rate: 7, Period: time.Minute, Burst: 7}) {
		t.Fatalf("rates = %+v / %+v", cfg.MessageRateLimit, cfg.AuthRateLimit)
	}
	if cfg.HeartbeatInterval != time.Second || cfg.HeartbeatTimeout != 2*time.Second {
		t.Fatalf("heartbeat = %+v", cfg)
	}
	if cfg.SessionTTL != time.Minute || cfg.PasswordResetTTL != 2*time.Minute {
		t.Fatalf("TTLs = %v / %v", cfg.SessionTTL, cfg.PasswordResetTTL)
	}
	if cfg.Argon2MemoryKiB != 2048 || cfg.Argon2Iterations != 2 || cfg.Argon2Parallelism != 1 {
		t.Fatalf("argon2 = %+v", cfg)
	}
	wantSMTP := mail.Config{
		Host:           "smtp.example.com",
		Port:           465,
		TLSMode:        mail.TLSModeTLS,
		Username:       "user",
		Password:       "secret",
		From:           "Skulldo <no-reply@example.com>",
		Timeout:        2500 * time.Millisecond,
		PublicResetURL: "https://skulldo.example/reset",
	}
	if cfg.SMTP != wantSMTP {
		t.Fatalf("SMTP = %+v, want %+v", cfg.SMTP, wantSMTP)
	}
	if cfg.ImageTag != "v1.2.3" {
		t.Fatalf("ImageTag = %q", cfg.ImageTag)
	}
}

func TestLoadFromErrors(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"duration", map[string]string{"SKULLDO_DISCONNECT_GRACE_MS": "abc"}, []string{"SKULLDO_DISCONNECT_GRACE_MS"}},
		{"int", map[string]string{"SKULLDO_MAX_ROOMS": "0"}, []string{"SKULLDO_MAX_ROOMS"}},
		{"port", map[string]string{"SKULLDO_SMTP_PORT": "70000"}, []string{"SKULLDO_SMTP_PORT"}},
		{"uint32", map[string]string{"SKULLDO_ARGON2_MEMORY_KIB": "0"}, []string{"SKULLDO_ARGON2_MEMORY_KIB"}},
		{"parallelism", map[string]string{"SKULLDO_ARGON2_PARALLELISM": "300"}, []string{"SKULLDO_ARGON2_PARALLELISM"}},
		{"rate", map[string]string{"SKULLDO_MESSAGE_RATE_LIMIT": "bad"}, []string{"SKULLDO_MESSAGE_RATE_LIMIT"}},
		{"listen", map[string]string{"SKULLDO_LISTEN_ADDR": "bad"}, []string{"listen_addr"}},
		{"smtp partial", map[string]string{"SKULLDO_SMTP_HOST": "smtp.example.com"}, []string{"smtp"}},
		{"smtp tls", map[string]string{"SKULLDO_SMTP_TLS_MODE": "bad"}, []string{"smtp"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFrom(func(key string) string { return tc.env[key] })
			if err == nil {
				t.Fatal("LoadFrom() should fail")
			}
			for _, part := range tc.want {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not contain %q", err, part)
				}
			}
		})
	}

	// Multiple errors are joined.
	_, err := LoadFrom(func(key string) string {
		return map[string]string{
			"SKULLDO_MAX_ROOMS":     "0",
			"SKULLDO_LISTEN_ADDR":   "bad",
			"SKULLDO_SMTP_TLS_MODE": "bad",
		}[key]
	})
	if err == nil || !strings.Contains(err.Error(), "SKULLDO_MAX_ROOMS") || !strings.Contains(err.Error(), "listen_addr") || !strings.Contains(err.Error(), "smtp") {
		t.Fatalf("joined error = %v", err)
	}
}

func TestLoadUsesEnvironment(t *testing.T) {
	t.Setenv("SKULLDO_DB_PATH", "./env-test.db")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DBPath != "./env-test.db" {
		t.Fatalf("DBPath = %q", cfg.DBPath)
	}
}
