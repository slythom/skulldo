package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateUsername(t *testing.T) {
	for _, valid := range []string{"abc", "Alice_01-2", "a23456789012345678901234"} {
		if err := validateUsername(valid); err != nil {
			t.Errorf("validateUsername(%q) error = %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "ab", "a234567890123456789012345", "alice bob", "alice!", "ééé", "a'b"} {
		if err := validateUsername(invalid); !errors.Is(err, ErrInvalidUsername) {
			t.Errorf("validateUsername(%q) error = %v, want %v", invalid, err, ErrInvalidUsername)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	got, err := normalizeEmail("  Alice@Example.COM ")
	if err != nil {
		t.Fatalf("normalizeEmail() error = %v", err)
	}
	if got != "alice@example.com" {
		t.Fatalf("normalizeEmail() = %q", got)
	}
	if _, err := normalizeEmail("o'brien@example.com"); err != nil {
		t.Fatalf("apostrophe email error = %v", err)
	}
	for _, invalid := range []string{"", "no-at", "alice@", "@example.com", "alice@localhost", "alice @example.com", strings.Repeat("a", 250) + "@x.com"} {
		if _, err := normalizeEmail(invalid); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("normalizeEmail(%q) error = %v, want %v", invalid, err, ErrInvalidEmail)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	for _, valid := range []string{"12345678", strings.Repeat("a", 128), "éééééééé"} {
		if err := validatePassword(valid); err != nil {
			t.Errorf("validatePassword(%q) error = %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "1234567", strings.Repeat("a", 129)} {
		if err := validatePassword(invalid); !errors.Is(err, ErrInvalidPassword) {
			t.Errorf("validatePassword(%q) error = %v, want %v", invalid, err, ErrInvalidPassword)
		}
	}
}

func TestHashAndVerifyPassword(t *testing.T) {
	s := &Store{random: strings.NewReader(strings.Repeat("s", 16)), argon2: fastArgon2Config()}
	encoded, err := s.hashPassword("correct-horse-battery")
	if err != nil {
		t.Fatalf("hashPassword() error = %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Fatalf("PHC = %q", encoded)
	}
	if strings.Contains(encoded, "correct-horse-battery") {
		t.Fatal("hash contains plaintext password")
	}
	if !verifyPassword("correct-horse-battery", encoded) {
		t.Fatal("verifyPassword() = false for valid password")
	}
	if verifyPassword("wrong-password", encoded) {
		t.Fatal("verifyPassword() = true for wrong password")
	}

	parts := strings.Split(encoded, "$")
	malformed := []string{
		"",
		"$argon2id$v=19$m=1024,t=1,p=1$onlyfive",
		"$argon2i$v=19$m=1024,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=1024,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1024,t=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$x=1024,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1024,t=0,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1024,t=1,p=0$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1024,t=1,p=256$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=1024,t=1,p=1$!!!$aGFzaA",
		"$argon2id$v=19$m=1024,t=1,p=1$c2FsdA$!!!",
		"$argon2id$v=19$m=1024,t=1,p=1$$aGFzaA",
		"$argon2id$v=19$m=1024,t=1,p=1$c2FsdA$",
		strings.Join(parts[:4], "$") + "$" + parts[4] + "$" + parts[5] + "$extra",
	}
	for _, bad := range malformed {
		if verifyPassword("correct-horse-battery", bad) {
			t.Errorf("verifyPassword() accepted malformed hash %q", bad)
		}
	}
}

func TestHashPasswordRandomFailure(t *testing.T) {
	s := &Store{random: failingReader{}, argon2: fastArgon2Config()}
	if _, err := s.hashPassword("correct-horse-battery"); err == nil {
		t.Fatal("hashPassword() should fail when random source fails")
	}
}

func TestArgon2ConfigNormalizeAndValidation(t *testing.T) {
	cfg, err := (Argon2Config{}).normalize()
	if err != nil {
		t.Fatalf("normalize() error = %v", err)
	}
	if cfg != DefaultArgon2Config() {
		t.Fatalf("normalize() = %+v, want %+v", cfg, DefaultArgon2Config())
	}
	if _, err := (Argon2Config{MemoryKiB: 1, Parallelism: 2}).normalize(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("invalid argon2 config error = %v", err)
	}
}

func TestConfigDefaultsExtended(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.SessionTTL != DefaultSessionTTL || cfg.PasswordResetTTL != DefaultPasswordResetTTL {
		t.Fatalf("TTL defaults = %v / %v", cfg.SessionTTL, cfg.PasswordResetTTL)
	}
	if cfg.Argon2 != DefaultArgon2Config() {
		t.Fatalf("Argon2 defaults = %+v", cfg.Argon2)
	}
	if cfg.Clock == nil || cfg.Random == nil {
		t.Fatal("Clock/Random defaults must be set")
	}
	if cfg.Clock.Now().IsZero() {
		t.Fatal("default clock returned zero time")
	}

	normalized, err := normalizeConfig(Config{Path: "x"})
	if err != nil {
		t.Fatalf("normalizeConfig() error = %v", err)
	}
	if normalized.SessionTTL != DefaultSessionTTL || normalized.PasswordResetTTL != DefaultPasswordResetTTL ||
		normalized.Argon2 != DefaultArgon2Config() || normalized.Clock == nil || normalized.Random == nil {
		t.Fatalf("normalized config = %+v", normalized)
	}
	if _, err := normalizeConfig(Config{Path: "x", Argon2: Argon2Config{MemoryKiB: 1, Parallelism: 2}}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("invalid argon2 config error = %v", err)
	}
}

func TestCustomConfigTTLsAndClock(t *testing.T) {
	clock := newManualClock()
	cfg := testAccountConfig(filepath.Join(t.TempDir(), "custom.db"), clock)
	cfg.SessionTTL = 2 * time.Hour
	cfg.PasswordResetTTL = 30 * time.Minute
	s, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	_, token := mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	var expiresAt int64
	if err := s.db.QueryRowContext(t.Context(), `SELECT expires_at FROM sessions WHERE token_hash = ?`, hashToken(token)).Scan(&expiresAt); err != nil {
		t.Fatal(err)
	}
	if want := clock.Now().Add(2 * time.Hour).UnixMilli(); expiresAt != want {
		t.Fatalf("session expires_at = %d, want %d", expiresAt, want)
	}
	request, err := s.RequestPasswordReset(t.Context(), "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if want := clock.Now().Add(30 * time.Minute); !request.ExpiresAt.Equal(want) {
		t.Fatalf("reset expires = %v, want %v", request.ExpiresAt, want)
	}
}
