package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) newToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := io.ReadFull(s.random, raw); err != nil {
		return "", "", fmt.Errorf("store: generate token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, hashToken(token), nil
}

func (s *Store) ValidateSession(ctx context.Context, token string) (Account, error) {
	if token == "" {
		return Account{}, ErrInvalidSession
	}
	now := s.now()
	nowMs := now.UnixMilli()
	expiresMs := now.Add(s.sessionTTL).UnixMilli()

	var accountID int64
	err := s.db.QueryRowContext(ctx, `
		UPDATE sessions SET last_used_at = ?, expires_at = ?
		WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?
		RETURNING account_id`,
		nowMs, expiresMs, hashToken(token), nowMs,
	).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrInvalidSession
	}
	if err != nil {
		return Account{}, fmt.Errorf("store: extend session: %w", err)
	}

	account, err := scanAccount(s.db.QueryRowContext(ctx, `
		SELECT id, username, email, created_at, updated_at
		FROM accounts WHERE id = ?`,
		accountID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrInvalidSession
	}
	if err != nil {
		return Account{}, fmt.Errorf("store: load session account: %w", err)
	}
	return account, nil
}
func (s *Store) Logout(ctx context.Context, token string) error {
	if token == "" {
		return ErrInvalidSession
	}
	nowMs := s.now().UnixMilli()
	result, err := s.db.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = ?
		WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
		nowMs, hashToken(token), nowMs)
	if err != nil {
		return fmt.Errorf("store: revoke session: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: revoke session rows: %w", err)
	}
	if affected == 0 {
		return ErrInvalidSession
	}
	return nil
}

func (s *Store) Cleanup(ctx context.Context) error {
	cutoff := s.now().Add(-cleanupRetention).UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin cleanup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM sessions
		WHERE expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		cutoff, cutoff); err != nil {
		return fmt.Errorf("store: cleanup sessions: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM password_reset_tokens
		WHERE expires_at < ?
		   OR (used_at IS NOT NULL AND used_at < ?)
		   OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		cutoff, cutoff, cutoff); err != nil {
		return fmt.Errorf("store: cleanup reset tokens: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit cleanup: %w", err)
	}
	return nil
}
