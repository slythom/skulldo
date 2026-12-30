package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type manualClock struct {
	now time.Time
}

func (c *manualClock) Now() time.Time {
	return c.now
}

func (c *manualClock) Advance(d time.Duration) {
	c.now = c.now.Add(d)
}

func newManualClock() *manualClock {
	return &manualClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
}

func fastArgon2Config() Argon2Config {
	return Argon2Config{
		MemoryKiB:   1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
}

func testAccountConfig(path string, clock *manualClock) Config {
	cfg := DefaultConfig()
	cfg.Path = path
	cfg.Clock = clock
	cfg.Argon2 = fastArgon2Config()
	return cfg
}

func openTestAccountStore(t *testing.T, clock *manualClock) *Store {
	t.Helper()
	return openTestAccountStoreAt(t, filepath.Join(t.TempDir(), "accounts.db"), clock)
}

func openTestAccountStoreAt(t *testing.T, path string, clock *manualClock) *Store {
	t.Helper()
	s, err := Open(t.Context(), testAccountConfig(path, clock))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return s
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("random failure")
}

func mustRegister(t *testing.T, s *Store, username, email, password string) (Account, string) {
	t.Helper()
	account, token, err := s.Register(t.Context(), username, email, password)
	if err != nil {
		t.Fatalf("Register(%q, %q) error = %v", username, email, err)
	}
	return account, token
}
