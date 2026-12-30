package store

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRegisterAndLogin(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()

	account, token := mustRegister(t, s, "Alice", " Alice@Example.COM ", "correct-horse-battery")
	if account.ID <= 0 || account.Username != "Alice" || account.Email != "alice@example.com" {
		t.Fatalf("account = %+v", account)
	}
	if !account.CreatedAt.Equal(clock.Now()) || !account.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("timestamps = %v / %v, clock = %v", account.CreatedAt, account.UpdatedAt, clock.Now())
	}
	if len(token) != 43 || strings.Contains(token, "=") {
		t.Fatalf("token = %q (len %d)", token, len(token))
	}

	var passwordHash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM accounts WHERE id = ?`, account.ID).Scan(&passwordHash); err != nil {
		t.Fatalf("read password hash: %v", err)
	}
	if !strings.HasPrefix(passwordHash, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Fatalf("password hash = %q", passwordHash)
	}
	if strings.Contains(passwordHash, "correct-horse-battery") {
		t.Fatal("password hash contains plaintext")
	}

	var (
		tokenHash                    string
		createdAt, lastUsed, expires int64
	)
	if err := s.db.QueryRowContext(ctx, `
		SELECT token_hash, created_at, last_used_at, expires_at
		FROM sessions WHERE account_id = ?`, account.ID,
	).Scan(&tokenHash, &createdAt, &lastUsed, &expires); err != nil {
		t.Fatalf("read session: %v", err)
	}
	if tokenHash != hashToken(token) || tokenHash == token {
		t.Fatalf("stored token hash = %q, token = %q", tokenHash, token)
	}
	nowMs := clock.Now().UnixMilli()
	if createdAt != nowMs || lastUsed != nowMs || expires != clock.Now().Add(DefaultSessionTTL).UnixMilli() {
		t.Fatalf("session timestamps = %d/%d/%d, now = %d", createdAt, lastUsed, expires, nowMs)
	}

	for _, identifier := range []string{"alice", "ALICE", "alice@example.com", "ALICE@EXAMPLE.COM", "  alice@example.com  "} {
		logged, loginToken, err := s.Login(ctx, identifier, "correct-horse-battery")
		if err != nil {
			t.Errorf("Login(%q) error = %v", identifier, err)
			continue
		}
		if logged.ID != account.ID || logged.Username != "Alice" || logged.Email != "alice@example.com" {
			t.Errorf("Login(%q) account = %+v", identifier, logged)
		}
		if len(loginToken) != 43 {
			t.Errorf("Login(%q) token = %q", identifier, loginToken)
		}
	}

	for _, tc := range []struct {
		name       string
		identifier string
		password   string
	}{
		{"wrong password", "alice", "wrong-password"},
		{"unknown identifier", "nobody", "correct-horse-battery"},
		{"empty identifier", "", "correct-horse-battery"},
		{"empty password", "alice", ""},
		{"sql injection identifier", "' OR 1=1 --", "correct-horse-battery"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := s.Login(ctx, tc.identifier, tc.password); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("Login() error = %v, want %v", err, ErrInvalidCredentials)
			}
		})
	}
}

func TestRegisterValidationAndUniqueness(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()

	invalid := []struct {
		name     string
		username string
		email    string
		password string
		want     error
	}{
		{"invalid username", "ab", "alice@example.com", "correct-horse-battery", ErrInvalidUsername},
		{"invalid email", "alice", "not-an-email", "correct-horse-battery", ErrInvalidEmail},
		{"invalid password", "alice", "alice@example.com", "short", ErrInvalidPassword},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := s.Register(ctx, tc.username, tc.email, tc.password); !errors.Is(err, tc.want) {
				t.Fatalf("Register() error = %v, want %v", err, tc.want)
			}
		})
	}
	assertCount(t, s, "accounts", 0)
	assertCount(t, s, "sessions", 0)

	account, _ := mustRegister(t, s, "Alice", "alice@example.com", "correct-horse-battery")
	if _, _, err := s.Register(ctx, "ALICE", "other@example.com", "correct-horse-battery"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("duplicate username error = %v, want %v", err, ErrUsernameTaken)
	}
	if _, _, err := s.Register(ctx, "bob", "ALICE@example.com", "correct-horse-battery"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate email error = %v, want %v", err, ErrEmailTaken)
	}
	assertCount(t, s, "accounts", 1)
	assertCount(t, s, "sessions", 1)

	quoted, _ := mustRegister(t, s, "obrien", "o'brien@example.com", "correct-horse-battery")
	if quoted.ID == account.ID {
		t.Fatal("second account should have a different id")
	}
	if _, _, err := s.Login(ctx, "o'brien@example.com", "correct-horse-battery"); err != nil {
		t.Fatalf("login with apostrophe email error = %v", err)
	}
}

func TestLoginCorruptedHash(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	account, _ := mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	if _, err := s.db.ExecContext(t.Context(), `UPDATE accounts SET password_hash = 'garbage' WHERE id = ?`, account.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(t.Context(), "alice", "correct-horse-battery"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want %v", err, ErrInvalidCredentials)
	}
}

func TestRegisterRandomFailure(t *testing.T) {
	cfg := testAccountConfig(filepath.Join(t.TempDir(), "random.db"), newManualClock())
	cfg.Random = failingReader{}
	s, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, _, err := s.Register(t.Context(), "alice", "alice@example.com", "correct-horse-battery"); err == nil {
		t.Fatal("Register() should fail when random source fails")
	}
	assertCount(t, s, "accounts", 0)
}

func TestRegisterConcurrent(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()

	t.Run("same username and email", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Go(func() {
				_, _, errs[i] = s.Register(ctx, "alice", "alice@example.com", "correct-horse-battery")
			})
		}
		wg.Wait()
		successes, conflicts := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrUsernameTaken) || errors.Is(err, ErrEmailTaken):
				conflicts++
			default:
				t.Fatalf("unexpected concurrent register error: %v", err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("successes=%d conflicts=%d errs=%v", successes, conflicts, errs)
		}
	})

	t.Run("same username different email", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Go(func() {
				_, _, errs[i] = s.Register(ctx, "bob", "bob"+string(rune('a'+i))+"@example.com", "correct-horse-battery")
			})
		}
		wg.Wait()
		successes := 0
		for _, err := range errs {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrUsernameTaken):
			default:
				t.Fatalf("unexpected error: %v", err)
			}
		}
		if successes != 1 {
			t.Fatalf("successes=%d errs=%v", successes, errs)
		}
	})

	t.Run("same email different username", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Go(func() {
				_, _, errs[i] = s.Register(ctx, "carol"+string(rune('a'+i)), "carol@example.com", "correct-horse-battery")
			})
		}
		wg.Wait()
		successes := 0
		for _, err := range errs {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrEmailTaken):
			default:
				t.Fatalf("unexpected error: %v", err)
			}
		}
		if successes != 1 {
			t.Fatalf("successes=%d errs=%v", successes, errs)
		}
	})
}

func TestRegisterLoginPersistenceAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "persist.db")
	clock := newManualClock()
	s1, err := Open(t.Context(), testAccountConfig(path, clock))
	if err != nil {
		t.Fatal(err)
	}
	account, token := mustRegister(t, s1, "alice", "alice@example.com", "correct-horse-battery")
	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}

	s2 := openTestAccountStoreAt(t, path, clock)
	if _, _, err := s2.Login(t.Context(), "alice", "correct-horse-battery"); err != nil {
		t.Fatalf("Login after reopen error = %v", err)
	}
	validated, err := s2.ValidateSession(t.Context(), token)
	if err != nil {
		t.Fatalf("ValidateSession after reopen error = %v", err)
	}
	if validated.ID != account.ID {
		t.Fatalf("validated account = %+v, want %+v", validated, account)
	}
}

func assertCount(t *testing.T, s *Store, table string, want int) {
	t.Helper()
	var count int
	if err := s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	if count != want {
		t.Fatalf("%s count = %d, want %d", table, count, want)
	}
}
