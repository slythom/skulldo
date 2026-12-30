package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/slythom/skulldo/internal/mail"
)

var ErrInvalidConfig = errors.New("config: invalid configuration")

type RateLimit struct {
	Rate   int
	Period time.Duration
	Burst  int
}

func (r RateLimit) validate() error {
	if r.Rate <= 0 || r.Period <= 0 || r.Burst <= 0 {
		return fmt.Errorf("%w: rate limit must have positive rate, period and burst", ErrInvalidConfig)
	}
	return nil
}

func ParseRateLimit(value string) (RateLimit, error) {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) != 1 && len(fields) != 3 {
		return RateLimit{}, fmt.Errorf("%w: invalid rate limit %q", ErrInvalidConfig, value)
	}
	rateText, periodText, ok := strings.Cut(fields[0], "/")
	if !ok || rateText == "" || periodText == "" {
		return RateLimit{}, fmt.Errorf("%w: invalid rate limit %q", ErrInvalidConfig, value)
	}
	rate, err := strconv.Atoi(rateText)
	if err != nil || rate <= 0 {
		return RateLimit{}, fmt.Errorf("%w: invalid rate limit %q", ErrInvalidConfig, value)
	}
	period, err := parseRatePeriod(periodText)
	if err != nil {
		return RateLimit{}, fmt.Errorf("%w: invalid rate limit %q", ErrInvalidConfig, value)
	}
	burst := rate
	if len(fields) == 3 {
		if fields[1] != "burst" {
			return RateLimit{}, fmt.Errorf("%w: invalid rate limit %q", ErrInvalidConfig, value)
		}
		burst, err = strconv.Atoi(fields[2])
		if err != nil || burst <= 0 {
			return RateLimit{}, fmt.Errorf("%w: invalid rate limit %q", ErrInvalidConfig, value)
		}
	}
	return RateLimit{Rate: rate, Period: period, Burst: burst}, nil
}

func parseRatePeriod(value string) (time.Duration, error) {
	switch value {
	case "ms":
		return time.Millisecond, nil
	case "s":
		return time.Second, nil
	case "m", "min":
		return time.Minute, nil
	case "h":
		return time.Hour, nil
	default:
		return 0, fmt.Errorf("unknown period %q", value)
	}
}

type Config struct {
	ListenAddr              string
	AdminAddr               string
	DBPath                  string
	LogLevel                string
	DisconnectGrace         time.Duration
	RoomIdleTTL             time.Duration
	MaxRooms                int
	MessageRateLimit        RateLimit
	AuthRateLimit           RateLimit
	HeartbeatInterval       time.Duration
	HeartbeatTimeout        time.Duration
	MaxMessageBytes         int
	GracefulShutdownTimeout time.Duration
	SessionTTL              time.Duration
	PasswordResetTTL        time.Duration
	Argon2MemoryKiB         uint32
	Argon2Iterations        uint32
	Argon2Parallelism       uint8
	SMTP                    mail.Config
	ImageTag                string
}

func Default() Config {
	return Config{
		ListenAddr:              "0.0.0.0:8080",
		AdminAddr:               "0.0.0.0:9090",
		DBPath:                  "/data/skulldo.db",
		LogLevel:                "info",
		DisconnectGrace:         60 * time.Second,
		RoomIdleTTL:             30 * time.Minute,
		MaxRooms:                500,
		MessageRateLimit:        RateLimit{Rate: 20, Period: time.Second, Burst: 40},
		AuthRateLimit:           RateLimit{Rate: 5, Period: time.Minute, Burst: 5},
		HeartbeatInterval:       20 * time.Second,
		HeartbeatTimeout:        60 * time.Second,
		MaxMessageBytes:         16384,
		GracefulShutdownTimeout: 5 * time.Second,
		SessionTTL:              30 * 24 * time.Hour,
		PasswordResetTTL:        time.Hour,
		Argon2MemoryKiB:         65536,
		Argon2Iterations:        3,
		Argon2Parallelism:       2,
		SMTP:                    mail.DefaultConfig(),
		ImageTag:                "dev",
	}
}

func (c Config) Validate() error {
	var errs []error
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: %s", ErrInvalidConfig, fmt.Sprintf(format, args...)))
	}

	if err := validateListenAddr(c.ListenAddr); err != nil {
		add("listen_addr: %v", err)
	}
	if err := validateListenAddr(c.AdminAddr); err != nil {
		add("admin_addr: %v", err)
	}
	if strings.TrimSpace(c.DBPath) == "" {
		add("db_path must not be empty")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		add("log_level must be debug, info, warn or error")
	}
	if c.DisconnectGrace <= 0 {
		add("disconnect_grace must be positive")
	}
	if c.RoomIdleTTL <= 0 {
		add("room_idle_ttl must be positive")
	}
	if c.MaxRooms <= 0 {
		add("max_rooms must be positive")
	}
	if err := c.MessageRateLimit.validate(); err != nil {
		add("message_rate_limit: %v", err)
	}
	if err := c.AuthRateLimit.validate(); err != nil {
		add("auth_rate_limit: %v", err)
	}
	if c.HeartbeatInterval <= 0 {
		add("heartbeat_interval must be positive")
	}
	if c.HeartbeatTimeout <= 0 {
		add("heartbeat_timeout must be positive")
	}
	if c.HeartbeatTimeout < c.HeartbeatInterval {
		add("heartbeat_timeout must be greater than or equal to heartbeat_interval")
	}
	if c.MaxMessageBytes <= 0 {
		add("max_message_bytes must be positive")
	}
	if c.GracefulShutdownTimeout <= 0 {
		add("graceful_shutdown_timeout must be positive")
	}
	if c.SessionTTL <= 0 {
		add("session_ttl must be positive")
	}
	if c.PasswordResetTTL <= 0 {
		add("password_reset_ttl must be positive")
	}
	if c.Argon2Parallelism == 0 {
		add("argon2_parallelism must be positive")
	} else if c.Argon2MemoryKiB < 8*uint32(c.Argon2Parallelism) {
		add("argon2_memory_kib must be at least 8 KiB per parallelism lane")
	}
	if c.Argon2Iterations == 0 {
		add("argon2_iterations must be positive")
	}
	if err := c.SMTP.Validate(); err != nil {
		add("smtp: %v", err)
	}
	if len(errs) == 0 {
		return nil
	}
	return errors.Join(errs...)
}

func validateListenAddr(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("address must not be empty")
	}
	_, portText, err := net.SplitHostPort(value)
	if err != nil {
		return fmt.Errorf("invalid address %q: %w", value, err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port in address %q", value)
	}
	return nil
}

func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

func LoadFrom(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	cfg := Default()
	var errs []error
	add := func(key string, err error) {
		errs = append(errs, fmt.Errorf("%s: %w", key, err))
	}

	cfg.ListenAddr = stringEnv(getenv, "SKULLDO_LISTEN_ADDR", cfg.ListenAddr)
	cfg.AdminAddr = stringEnv(getenv, "SKULLDO_ADMIN_ADDR", cfg.AdminAddr)
	cfg.DBPath = stringEnv(getenv, "SKULLDO_DB_PATH", cfg.DBPath)
	cfg.LogLevel = strings.ToLower(stringEnv(getenv, "SKULLDO_LOG_LEVEL", cfg.LogLevel))

	readDurationMS := func(key string, dst *time.Duration) {
		value := strings.TrimSpace(getenv(key))
		if value == "" {
			return
		}
		ms, err := strconv.Atoi(value)
		if err != nil || ms <= 0 {
			add(key, fmt.Errorf("must be a positive integer number of milliseconds"))
			return
		}
		*dst = time.Duration(ms) * time.Millisecond
	}
	readDurationMS("SKULLDO_DISCONNECT_GRACE_MS", &cfg.DisconnectGrace)
	readDurationMS("SKULLDO_ROOM_IDLE_TTL_MS", &cfg.RoomIdleTTL)
	readDurationMS("SKULLDO_HEARTBEAT_INTERVAL_MS", &cfg.HeartbeatInterval)
	readDurationMS("SKULLDO_HEARTBEAT_TIMEOUT_MS", &cfg.HeartbeatTimeout)
	readDurationMS("SKULLDO_GRACEFUL_SHUTDOWN_TIMEOUT_MS", &cfg.GracefulShutdownTimeout)
	readDurationMS("SKULLDO_SESSION_TTL_MS", &cfg.SessionTTL)
	readDurationMS("SKULLDO_PASSWORD_RESET_TTL_MS", &cfg.PasswordResetTTL)
	readDurationMS("SKULLDO_SMTP_TIMEOUT_MS", &cfg.SMTP.Timeout)

	readInt := func(key string, dst *int, minValue, maxValue int) {
		value := strings.TrimSpace(getenv(key))
		if value == "" {
			return
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < minValue || (maxValue > 0 && parsed > maxValue) {
			if maxValue > 0 {
				add(key, fmt.Errorf("must be an integer between %d and %d", minValue, maxValue))
			} else {
				add(key, fmt.Errorf("must be an integer greater than or equal to %d", minValue))
			}
			return
		}
		*dst = parsed
	}
	readInt("SKULLDO_MAX_ROOMS", &cfg.MaxRooms, 1, 0)
	readInt("SKULLDO_MAX_MESSAGE_BYTES", &cfg.MaxMessageBytes, 1, 0)
	readInt("SKULLDO_SMTP_PORT", &cfg.SMTP.Port, 1, 65535)

	readUint32 := func(key string, dst *uint32) {
		value := strings.TrimSpace(getenv(key))
		if value == "" {
			return
		}
		parsed, err := strconv.ParseUint(value, 10, 32)
		if err != nil || parsed == 0 {
			add(key, fmt.Errorf("must be a positive 32-bit integer"))
			return
		}
		*dst = uint32(parsed)
	}
	readUint32("SKULLDO_ARGON2_MEMORY_KIB", &cfg.Argon2MemoryKiB)
	readUint32("SKULLDO_ARGON2_ITERATIONS", &cfg.Argon2Iterations)

	if value := strings.TrimSpace(getenv("SKULLDO_ARGON2_PARALLELISM")); value != "" {
		parsed, err := strconv.ParseUint(value, 10, 8)
		if err != nil || parsed == 0 {
			add("SKULLDO_ARGON2_PARALLELISM", fmt.Errorf("must be an integer between 1 and 255"))
		} else {
			cfg.Argon2Parallelism = uint8(parsed)
		}
	}

	if value := strings.TrimSpace(getenv("SKULLDO_MESSAGE_RATE_LIMIT")); value != "" {
		parsed, err := ParseRateLimit(value)
		if err != nil {
			add("SKULLDO_MESSAGE_RATE_LIMIT", err)
		} else {
			cfg.MessageRateLimit = parsed
		}
	}
	if value := strings.TrimSpace(getenv("SKULLDO_AUTH_RATE_LIMIT")); value != "" {
		parsed, err := ParseRateLimit(value)
		if err != nil {
			add("SKULLDO_AUTH_RATE_LIMIT", err)
		} else {
			cfg.AuthRateLimit = parsed
		}
	}

	cfg.SMTP.Host = strings.TrimSpace(getenv("SKULLDO_SMTP_HOST"))
	cfg.SMTP.TLSMode = mail.TLSMode(strings.ToLower(strings.TrimSpace(stringEnv(getenv, "SKULLDO_SMTP_TLS_MODE", string(cfg.SMTP.TLSMode)))))
	cfg.SMTP.Username = strings.TrimSpace(getenv("SKULLDO_SMTP_USERNAME"))
	cfg.SMTP.Password = getenv("SKULLDO_SMTP_PASSWORD")
	cfg.SMTP.From = strings.TrimSpace(getenv("SKULLDO_SMTP_FROM"))
	cfg.SMTP.PublicResetURL = strings.TrimSpace(getenv("SKULLDO_PUBLIC_RESET_URL"))
	cfg.ImageTag = stringEnv(getenv, "SKULLDO_IMAGE_TAG", cfg.ImageTag)

	if err := cfg.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) == 0 {
		return cfg, nil
	}
	return Config{}, errors.Join(errs...)
}

func stringEnv(getenv func(string) string, key, fallback string) string {
	if value := strings.TrimSpace(getenv(key)); value != "" {
		return value
	}
	return fallback
}
