package store

import "errors"

var (
	ErrInvalidUsername    = errors.New("store: invalid username")
	ErrInvalidEmail       = errors.New("store: invalid email")
	ErrInvalidPassword    = errors.New("store: invalid password")
	ErrUsernameTaken      = errors.New("store: username already taken")
	ErrEmailTaken         = errors.New("store: email already taken")
	ErrInvalidCredentials = errors.New("store: invalid credentials")
	ErrInvalidSession     = errors.New("store: invalid session")
	ErrInvalidResetToken  = errors.New("store: invalid reset token")
)
