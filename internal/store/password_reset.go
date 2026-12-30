package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type PasswordResetRequest struct {
	Account   *Account
	Token     string
	ExpiresAt time.Time
}

func (s *Store) RequestPasswordReset(ctx context.Context, email string) (PasswordResetRequest, error) {
	normalizedEmail, err := normalizeEmail(email)
	if err != nil {
		return PasswordResetRequest{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PasswordResetRequest{}, fmt.Errorf("store: begin password reset request: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	account, err := scanAccount(tx.QueryRowContext(ctx, `
		SELECT id, username, email, created_at, updated_at
		FROM accounts WHERE email = ?`,
		normalizedEmail,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return PasswordResetRequest{}, nil
	}
	if err != nil {
		return PasswordResetRequest{}, fmt.Errorf("store: find account for reset: %w", err)
	}

	now := s.now()
	nowMs := now.UnixMilli()
	expiresAt := now.Add(s.passwordResetTTL)
	token, tokenHash, err := s.newToken()
	if err != nil {
		return PasswordResetRequest{}, err
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE password_reset_tokens SET revoked_at = ?
		WHERE account_id = ? AND used_at IS NULL AND revoked_at IS NULL`,
		nowMs, account.ID); err != nil {
		return PasswordResetRequest{}, fmt.Errorf("store: revoke previous reset tokens: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO password_reset_tokens (account_id, token_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?)`,
		account.ID, tokenHash, nowMs, expiresAt.UnixMilli()); err != nil {
		return PasswordResetRequest{}, fmt.Errorf("store: create reset token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return PasswordResetRequest{}, fmt.Errorf("store: commit password reset request: %w", err)
	}

	return PasswordResetRequest{Account: &account, Token: token, ExpiresAt: expiresAt}, nil
}

func (s *Store) ResetPassword(ctx context.Context, token, newPassword string) (Account, error) {
	if err := validatePassword(newPassword); err != nil {
		return Account{}, err
	}
	if token == "" {
		return Account{}, ErrInvalidResetToken
	}

	passwordHash, err := s.hashPassword(newPassword)
	if err != nil {
		return Account{}, err
	}
	tokenHash := hashToken(token)
	now := s.now()
	nowMs := now.UnixMilli()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, fmt.Errorf("store: begin reset password: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var tokenID, accountID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id, account_id FROM password_reset_tokens
		WHERE token_hash = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?`,
		tokenHash, nowMs,
	).Scan(&tokenID, &accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrInvalidResetToken
	}
	if err != nil {
		return Account{}, fmt.Errorf("store: find reset token: %w", err)
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE password_reset_tokens SET used_at = ?
		WHERE id = ? AND used_at IS NULL`,
		nowMs, tokenID)
	if err != nil {
		return Account{}, fmt.Errorf("store: use reset token: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Account{}, fmt.Errorf("store: use reset token rows: %w", err)
	}
	if affected != 1 {
		return Account{}, ErrInvalidResetToken
	}

	result, err = tx.ExecContext(ctx, `
		UPDATE accounts SET password_hash = ?, updated_at = ?
		WHERE id = ?`,
		passwordHash, nowMs, accountID)
	if err != nil {
		return Account{}, fmt.Errorf("store: update account password: %w", err)
	}
	affected, err = result.RowsAffected()
	if err != nil {
		return Account{}, fmt.Errorf("store: update account password rows: %w", err)
	}
	if affected != 1 {
		return Account{}, fmt.Errorf("store: update account password: account %d not found", accountID)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE password_reset_tokens SET revoked_at = ?
		WHERE account_id = ? AND id <> ? AND used_at IS NULL AND revoked_at IS NULL`,
		nowMs, accountID, tokenID); err != nil {
		return Account{}, fmt.Errorf("store: revoke other reset tokens: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE sessions SET revoked_at = ?
		WHERE account_id = ? AND revoked_at IS NULL`,
		nowMs, accountID); err != nil {
		return Account{}, fmt.Errorf("store: revoke sessions: %w", err)
	}

	account, err := scanAccount(tx.QueryRowContext(ctx, `
		SELECT id, username, email, created_at, updated_at
		FROM accounts WHERE id = ?`,
		accountID,
	))
	if err != nil {
		return Account{}, fmt.Errorf("store: load reset account: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Account{}, fmt.Errorf("store: commit reset password: %w", err)
	}

	return account, nil
}
