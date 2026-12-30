package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	sqlite "modernc.org/sqlite"
)

type Account struct {
	ID        int64
	Username  string
	Email     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

const sqliteConstraintUnique = 2067

func mapAccountConstraintError(err error) error {
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqliteConstraintUnique {
		message := err.Error()
		switch {
		case strings.Contains(message, "accounts.username"):
			return ErrUsernameTaken
		case strings.Contains(message, "accounts.email"):
			return ErrEmailTaken
		}
	}
	message := err.Error()
	switch {
	case strings.Contains(message, "UNIQUE constraint failed: accounts.username"):
		return ErrUsernameTaken
	case strings.Contains(message, "UNIQUE constraint failed: accounts.email"):
		return ErrEmailTaken
	}
	return err
}

func scanAccount(scanner interface{ Scan(...any) error }) (Account, error) {
	var (
		account              Account
		createdAt, updatedAt int64
	)
	if err := scanner.Scan(&account.ID, &account.Username, &account.Email, &createdAt, &updatedAt); err != nil {
		return Account{}, err
	}
	account.CreatedAt = time.UnixMilli(createdAt)
	account.UpdatedAt = time.UnixMilli(updatedAt)
	return account, nil
}

func (s *Store) Register(ctx context.Context, username, email, password string) (Account, string, error) {
	if err := validateUsername(username); err != nil {
		return Account{}, "", err
	}
	normalizedEmail, err := normalizeEmail(email)
	if err != nil {
		return Account{}, "", err
	}
	if err := validatePassword(password); err != nil {
		return Account{}, "", err
	}

	passwordHash, err := s.hashPassword(password)
	if err != nil {
		return Account{}, "", err
	}
	token, tokenHash, err := s.newToken()
	if err != nil {
		return Account{}, "", err
	}

	now := s.now()
	nowMs := now.UnixMilli()
	expiresMs := now.Add(s.sessionTTL).UnixMilli()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, "", fmt.Errorf("store: begin register: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO accounts (username, email, password_hash, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`,
		username, normalizedEmail, passwordHash, nowMs, nowMs)
	if err != nil {
		return Account{}, "", mapAccountConstraintError(err)
	}
	accountID, err := result.LastInsertId()
	if err != nil {
		return Account{}, "", fmt.Errorf("store: read account id: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (account_id, token_hash, created_at, last_used_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`,
		accountID, tokenHash, nowMs, nowMs, expiresMs); err != nil {
		return Account{}, "", fmt.Errorf("store: create session: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Account{}, "", fmt.Errorf("store: commit register: %w", err)
	}

	account := Account{
		ID:        accountID,
		Username:  username,
		Email:     normalizedEmail,
		CreatedAt: now,
		UpdatedAt: now,
	}
	return account, token, nil
}

func (s *Store) Login(ctx context.Context, identifier, password string) (Account, string, error) {
	normalizedIdentifier := strings.ToLower(strings.TrimSpace(identifier))
	if normalizedIdentifier == "" || password == "" {
		return Account{}, "", ErrInvalidCredentials
	}

	var (
		account              Account
		passwordHash         string
		createdAt, updatedAt int64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, username, email, password_hash, created_at, updated_at
		FROM accounts
		WHERE username = ? COLLATE NOCASE OR email = ?`,
		normalizedIdentifier, normalizedIdentifier,
	).Scan(&account.ID, &account.Username, &account.Email, &passwordHash, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return Account{}, "", fmt.Errorf("store: find account: %w", err)
	}
	if !verifyPassword(password, passwordHash) {
		return Account{}, "", ErrInvalidCredentials
	}

	token, tokenHash, err := s.newToken()
	if err != nil {
		return Account{}, "", err
	}
	now := s.now()
	nowMs := now.UnixMilli()
	expiresMs := now.Add(s.sessionTTL).UnixMilli()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (account_id, token_hash, created_at, last_used_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`,
		account.ID, tokenHash, nowMs, nowMs, expiresMs); err != nil {
		return Account{}, "", fmt.Errorf("store: create session: %w", err)
	}

	account.CreatedAt = time.UnixMilli(createdAt)
	account.UpdatedAt = time.UnixMilli(updatedAt)
	return account, token, nil
}
