package store

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRequestPasswordResetUnknownAndInvalid(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()

	if _, err := s.RequestPasswordReset(ctx, "not-an-email"); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("invalid email error = %v, want %v", err, ErrInvalidEmail)
	}
	request, err := s.RequestPasswordReset(ctx, "unknown@example.com")
	if err != nil {
		t.Fatalf("unknown email error = %v", err)
	}
	if request.Account != nil || request.Token != "" || !request.ExpiresAt.IsZero() {
		t.Fatalf("unknown email request = %+v", request)
	}
	assertCount(t, s, "password_reset_tokens", 0)
}

func TestRequestPasswordResetCreatesTokenAndRevokesPrevious(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()
	account, _ := mustRegister(t, s, "alice", "Alice@Example.COM", "correct-horse-battery")

	request1, err := s.RequestPasswordReset(ctx, " ALICE@example.com ")
	if err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if request1.Account == nil || request1.Account.ID != account.ID || request1.Token == "" {
		t.Fatalf("request1 = %+v", request1)
	}
	if len(request1.Token) != 43 || request1.Token == hashToken(request1.Token) {
		t.Fatalf("token = %q", request1.Token)
	}
	if want := clock.Now().Add(DefaultPasswordResetTTL); !request1.ExpiresAt.Equal(want) {
		t.Fatalf("expires = %v, want %v", request1.ExpiresAt, want)
	}
	var storedHash string
	var expiresAt int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT token_hash, expires_at FROM password_reset_tokens
		WHERE account_id = ? AND revoked_at IS NULL`, account.ID,
	).Scan(&storedHash, &expiresAt); err != nil {
		t.Fatal(err)
	}
	if storedHash != hashToken(request1.Token) || expiresAt != request1.ExpiresAt.UnixMilli() {
		t.Fatalf("stored reset token hash=%q expires=%d", storedHash, expiresAt)
	}

	clock.Advance(time.Minute)
	request2, err := s.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("second RequestPasswordReset() error = %v", err)
	}
	if request2.Token == request1.Token {
		t.Fatal("second reset token should be different")
	}
	if _, err := s.ResetPassword(ctx, request1.Token, "new-password-123"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("old reset token error = %v, want %v", err, ErrInvalidResetToken)
	}
	if _, err := s.ResetPassword(ctx, request2.Token, "new-password-123"); err != nil {
		t.Fatalf("new reset token error = %v", err)
	}
}

func TestResetPasswordFlow(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()

	account, session1 := mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	_, session2, err := s.Login(ctx, "alice", "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	request, err := s.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)

	resetAccount, err := s.ResetPassword(ctx, request.Token, "new-password-123")
	if err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if resetAccount.ID != account.ID || resetAccount.Username != "alice" {
		t.Fatalf("reset account = %+v", resetAccount)
	}
	if !resetAccount.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("UpdatedAt = %v, want %v", resetAccount.UpdatedAt, clock.Now())
	}

	for _, token := range []string{session1, session2} {
		if _, err := s.ValidateSession(ctx, token); !errors.Is(err, ErrInvalidSession) {
			t.Fatalf("session token still valid after reset: %v", err)
		}
	}
	if _, err := s.ResetPassword(ctx, request.Token, "another-password-123"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("used reset token error = %v, want %v", err, ErrInvalidResetToken)
	}
	if _, _, err := s.Login(ctx, "alice", "correct-horse-battery"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password login error = %v, want %v", err, ErrInvalidCredentials)
	}
	if _, _, err := s.Login(ctx, "alice", "new-password-123"); err != nil {
		t.Fatalf("new password login error = %v", err)
	}
}

func TestResetPasswordErrorsAndExpiry(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()
	_, _ = mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")

	request, err := s.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResetPassword(ctx, request.Token, "short"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("short password error = %v, want %v", err, ErrInvalidPassword)
	}
	if _, err := s.ResetPassword(ctx, "", "new-password-123"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("empty token error = %v, want %v", err, ErrInvalidResetToken)
	}
	if _, err := s.ResetPassword(ctx, "unknown-token", "new-password-123"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("unknown token error = %v, want %v", err, ErrInvalidResetToken)
	}

	clock.Advance(time.Hour)
	if _, err := s.ResetPassword(ctx, request.Token, "new-password-123"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("expired token error = %v, want %v", err, ErrInvalidResetToken)
	}
}

func TestResetPasswordRevokesOtherTokensAndSessions(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()
	alice, session := mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	_, _ = mustRegister(t, s, "bob", "bob@example.com", "correct-horse-battery")

	bobRequest, err := s.RequestPasswordReset(ctx, "bob@example.com")
	if err != nil {
		t.Fatal(err)
	}
	aliceRequest, err := s.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	extraHash := hashToken("extra-reset-token")
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO password_reset_tokens (account_id, token_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?)`,
		alice.ID, extraHash, clock.Now().UnixMilli(), clock.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ResetPassword(ctx, aliceRequest.Token, "new-password-123"); err != nil {
		t.Fatal(err)
	}
	var extraRevoked, bobRevoked int
	if err := s.db.QueryRowContext(ctx, `SELECT revoked_at FROM password_reset_tokens WHERE token_hash = ?`, extraHash).Scan(&extraRevoked); err != nil {
		t.Fatal(err)
	}
	if extraRevoked == 0 {
		t.Fatal("other active reset token should be revoked")
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(revoked_at, 0) FROM password_reset_tokens WHERE token_hash = ?`, hashToken(bobRequest.Token)).Scan(&bobRevoked); err != nil {
		t.Fatal(err)
	}
	if bobRevoked != 0 {
		t.Fatal("other account reset token should not be revoked")
	}
	if _, err := s.ValidateSession(ctx, session); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("alice session still valid: %v", err)
	}
}

func TestResetPasswordConcurrent(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()
	_, _ = mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	request, err := s.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}

	passwords := []string{"first-password-123", "second-password-123"}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = s.ResetPassword(ctx, request.Token, passwords[i])
		})
	}
	wg.Wait()

	successes := 0
	winningPassword := ""
	for i, err := range errs {
		switch {
		case err == nil:
			successes++
			winningPassword = passwords[i]
		case errors.Is(err, ErrInvalidResetToken):
		default:
			t.Fatalf("unexpected concurrent reset error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successes = %d, errs = %v", successes, errs)
	}
	if _, _, err := s.Login(ctx, "alice", winningPassword); err != nil {
		t.Fatalf("login with winning password error = %v", err)
	}
}

func TestResetPasswordPersistenceAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reset-persist.db")
	clock := newManualClock()
	s1, err := Open(t.Context(), testAccountConfig(path, clock))
	if err != nil {
		t.Fatal(err)
	}
	mustRegister(t, s1, "alice", "alice@example.com", "correct-horse-battery")
	request, err := s1.RequestPasswordReset(t.Context(), "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}

	s2 := openTestAccountStoreAt(t, path, clock)
	if _, err := s2.ResetPassword(t.Context(), request.Token, "new-password-123"); err != nil {
		t.Fatalf("ResetPassword after reopen error = %v", err)
	}
	if _, _, err := s2.Login(t.Context(), "alice", "new-password-123"); err != nil {
		t.Fatalf("Login after reopen error = %v", err)
	}
}

func TestPasswordResetRandomFailure(t *testing.T) {
	clock := newManualClock()
	s := openTestAccountStore(t, clock)
	ctx := t.Context()
	mustRegister(t, s, "alice", "alice@example.com", "correct-horse-battery")
	s.random = failingReader{}
	if _, err := s.RequestPasswordReset(ctx, "alice@example.com"); err == nil {
		t.Fatal("RequestPasswordReset() should fail when random source fails")
	}
	// Restore a working reader to obtain a token, then fail during hashing.
	s.random = clockReader("01234567890123456789012345678901")
	request, err := s.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	s.random = failingReader{}
	if _, err := s.ResetPassword(ctx, request.Token, "new-password-123"); err == nil {
		t.Fatal("ResetPassword() should fail when random source fails")
	}
}

type clockReader string

func (r clockReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return copy(p, []byte(r)), nil
}
