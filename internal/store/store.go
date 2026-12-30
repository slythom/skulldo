package store

import (
	"context"
	cryptorand "crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	DefaultPath             = "./data/skulldo.db"
	DefaultBusyTimeout      = 5 * time.Second
	DefaultMaxOpenConns     = 4
	DefaultMaxIdleConns     = 4
	DefaultSessionTTL       = 30 * 24 * time.Hour
	DefaultPasswordResetTTL = time.Hour
	cleanupRetention        = 7 * 24 * time.Hour
)

type Clock interface {
	Now() time.Time
}

type ClockFunc func() time.Time

func (f ClockFunc) Now() time.Time {
	return f()
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}

type Argon2Config struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

func DefaultArgon2Config() Argon2Config {
	return Argon2Config{
		MemoryKiB:   65536,
		Iterations:  3,
		Parallelism: 2,
		SaltLength:  16,
		KeyLength:   32,
	}
}

func (c Argon2Config) normalize() (Argon2Config, error) {
	if c.MemoryKiB == 0 {
		c.MemoryKiB = 65536
	}
	if c.Iterations == 0 {
		c.Iterations = 3
	}
	if c.Parallelism == 0 {
		c.Parallelism = 2
	}
	if c.SaltLength == 0 {
		c.SaltLength = 16
	}
	if c.KeyLength == 0 {
		c.KeyLength = 32
	}
	if c.MemoryKiB < 8*uint32(c.Parallelism) {
		return c, fmt.Errorf("%w: argon2 memory must be at least 8 KiB per parallelism lane", ErrInvalidConfig)
	}
	return c, nil
}

type Config struct {
	Path             string
	BusyTimeout      time.Duration
	MaxOpenConns     int
	MaxIdleConns     int
	Clock            Clock
	Random           io.Reader
	Argon2           Argon2Config
	SessionTTL       time.Duration
	PasswordResetTTL time.Duration
}

func DefaultConfig() Config {
	return Config{
		Path:             DefaultPath,
		BusyTimeout:      DefaultBusyTimeout,
		MaxOpenConns:     DefaultMaxOpenConns,
		MaxIdleConns:     DefaultMaxIdleConns,
		Clock:            systemClock{},
		Random:           cryptorand.Reader,
		Argon2:           DefaultArgon2Config(),
		SessionTTL:       DefaultSessionTTL,
		PasswordResetTTL: DefaultPasswordResetTTL,
	}
}

var ErrInvalidConfig = errors.New("store: invalid config")

type Store struct {
	db               *sql.DB
	now              func() time.Time
	random           io.Reader
	argon2           Argon2Config
	sessionTTL       time.Duration
	passwordResetTTL time.Duration
}

func Open(ctx context.Context, cfg Config) (*Store, error) {
	cfg, err := normalizeConfig(cfg)
	if err != nil {
		return nil, err
	}
	db, err := openDatabase(ctx, cfg)
	if err != nil {
		return nil, err
	}
	s := &Store{
		db:               db,
		now:              cfg.Clock.Now,
		random:           cfg.Random,
		argon2:           cfg.Argon2,
		sessionTTL:       cfg.SessionTTL,
		passwordResetTTL: cfg.PasswordResetTTL,
	}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func openDatabase(ctx context.Context, cfg Config) (*sql.DB, error) {
	cfg, err := normalizeConfig(cfg)
	if err != nil {
		return nil, err
	}
	if err := prepareDatabaseFile(cfg.Path); err != nil {
		return nil, fmt.Errorf("store: prepare database file: %w", err)
	}
	db, err := sql.Open("sqlite", buildDSN(cfg.Path, cfg.BusyTimeout))
	if err != nil {
		return nil, fmt.Errorf("store: open database: %w", err)
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: ping database: %w", err)
	}
	return db, nil
}

func normalizeConfig(cfg Config) (Config, error) {
	if strings.TrimSpace(cfg.Path) == "" {
		return cfg, fmt.Errorf("%w: database path is required", ErrInvalidConfig)
	}
	if cfg.BusyTimeout <= 0 {
		cfg.BusyTimeout = DefaultBusyTimeout
	}
	if cfg.MaxOpenConns <= 0 {
		cfg.MaxOpenConns = DefaultMaxOpenConns
	}
	if cfg.MaxIdleConns <= 0 {
		cfg.MaxIdleConns = DefaultMaxIdleConns
	}
	if cfg.MaxIdleConns > cfg.MaxOpenConns {
		cfg.MaxIdleConns = cfg.MaxOpenConns
	}
	if cfg.Clock == nil {
		cfg.Clock = systemClock{}
	}
	if cfg.Random == nil {
		cfg.Random = cryptorand.Reader
	}
	argon2Cfg, err := cfg.Argon2.normalize()
	if err != nil {
		return cfg, err
	}
	cfg.Argon2 = argon2Cfg
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = DefaultSessionTTL
	}
	if cfg.PasswordResetTTL <= 0 {
		cfg.PasswordResetTTL = DefaultPasswordResetTTL
	}
	return cfg, nil
}

func prepareDatabaseFile(path string) error {
	dir := filepath.Dir(path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func buildDSN(path string, busyTimeout time.Duration) string {
	slashPath := filepath.ToSlash(path)
	escapedPath := (&url.URL{Path: slashPath}).EscapedPath()
	base := "file:" + escapedPath
	if strings.HasPrefix(slashPath, "/") {
		base = "file://" + escapedPath
	}
	q := url.Values{}
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeout.Milliseconds()))
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Set("_txlock", "immediate")
	return base + "?" + q.Encode()
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) PingContext(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("store: database is not open")
	}
	return s.db.PingContext(ctx)
}

func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, errors.New("store: database is not open")
	}
	var version int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return 0, fmt.Errorf("store: read schema version: %w", err)
	}
	return version, nil
}
