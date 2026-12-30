package store

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestValidateSessionSlidingExpiration(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	account, token := mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	ctx := t.Context()

	validated, err := s.ValidateSession(ctx, token)
	if err != nil {
		t.Fatalf("ValidateSession() error = %v", err)
	}
	if validated.ID != account.ID {
		t.Fatalf("validated = %+v", validated)
	}

	clock.Advance(29 * 24 * time.Hour)
	if _, err := s.ValidateSession(ctx, token); err != nil {
		t.Fatalf("ValidateSession() at day 29 error = %v", err)
	}
	clock.Advance(29 * 24 * time.Hour)
	if _, err := s.ValidateSession(ctx, token); err != nil {
		t.Fatalf("ValidateSession() at day 58 error = %v", err)
	}
	var expiresAt int64
	if err := s.db.QueryRowContext(ctx, `SELECT expires_at FROM sessions WHERE account_id = ?`, account.ID).Scan(&expiresAt); err != nil {
		t.Fatal(err)
	}
	if want := clock.Now().Add(DefaultSessionTTL).UnixMilli(); expiresAt != want {
		t.Fatalf("expires_at = %d, want %d", expiresAt, want)
	}

	clock.Advance(31 * 24 * time.Hour)
	if _, err := s.ValidateSession(ctx, token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("ValidateSession() expired error = %v, want %v", err, ErrInvalidSession)
	}
	if _, err := s.ValidateSession(ctx, ""); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("ValidateSession(empty) error = %v", err)
	}
	if _, err := s.ValidateSession(ctx, "unknown-token"); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("ValidateSession(unknown) error = %v", err)
	}
}

func TestLogoutRevokesOnlyCurrentToken(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()

	account, token1 := mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	_, token2, err := s.Login(ctx, "alice", "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Logout(ctx, token1); err != nil {
		t.Fatalf("Logout(token1) error = %v", err)
	}
	if _, err := s.ValidateSession(ctx, token1); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("ValidateSession(token1) error = %v, want %v", err, ErrInvalidSession)
	}
	if _, err := s.ValidateSession(ctx, token2); err != nil {
		t.Fatalf("ValidateSession(token2) error = %v", err)
	}
	if err := s.Logout(ctx, token1); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("Logout(token1) second error = %v", err)
	}
	if err := s.Logout(ctx, ""); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("Logout(empty) error = %v", err)
	}
	if err := s.Logout(ctx, "unknown"); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("Logout(unknown) error = %v", err)
	}

	var revoked int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sessions
		WHERE account_id = ? AND revoked_at IS NOT NULL`, account.ID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if revoked != 1 {
		t.Fatalf("revoked sessions = %d, want 1", revoked)
	}
}

func TestValidateSessionConcurrent(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	account, token := mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	ctx := t.Context()

	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for range 5 {
		wg.Go(func() {
			got, err := s.ValidateSession(ctx, token)
			if err == nil && got.ID != account.ID {
				err = errors.New("wrong account")
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent ValidateSession error = %v", err)
		}
	}
}

func TestCleanupExpiredAndRevokedRows(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()

	_, _ = mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	_, token2 := mustRegister(t, s, "bob", "bob@example.com", "correct-horse-battery")
	if err := s.Logout(ctx, token2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestPasswordReset(ctx, "alice@example.com"); err != nil {
		t.Fatal(err)
	}

	// At day 8: bob's revoked session and alice's expired reset token are older than 7 days.
	clock.Advance(8 * 24 * time.Hour)
	if err := s.Cleanup(ctx); err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	assertCount(t, s, "sessions", 1)
	assertCount(t, s, "password_reset_tokens", 0)

	// At day 39: alice's session expired at day 30 and is now older than 7 days.
	clock.Advance(31 * 24 * time.Hour)
	if err := s.Cleanup(ctx); err != nil {
		t.Fatalf("Cleanup() second error = %v", err)
	}
	assertCount(t, s, "sessions", 0)
}

func TestCleanupUsedResetToken(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()
	_, _ = mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	request, err := s.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResetPassword(ctx, request.Token, "new-password-123"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(8 * 24 * time.Hour)
	if err := s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	assertCount(t, s, "password_reset_tokens", 0)
}

func TestLoginRandomFailure(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	s.random = failingReader{}
	if _, _, err := s.Login(t.Context(), "alice", "correct-horse-battery"); err == nil {
		t.Fatal("Login() should fail when random source fails")
	}
}

func TestCleanupClosedDatabase(t *testing.T) {
	s := openTestAccountStore(t, newManualClock())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Cleanup(t.Context()); err == nil {
		t.Fatal("Cleanup() on closed DB should fail")
	}
}
