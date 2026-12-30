package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openTestStore(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(t.Context(), Config{Path: path})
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

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Path != DefaultPath || cfg.BusyTimeout != DefaultBusyTimeout ||
		cfg.MaxOpenConns != DefaultMaxOpenConns || cfg.MaxIdleConns != DefaultMaxIdleConns {
		t.Fatalf("DefaultConfig() = %+v", cfg)
	}
}

func TestNormalizeConfig(t *testing.T) {
	cfg, err := normalizeConfig(Config{Path: "x"})
	if err != nil {
		t.Fatalf("normalizeConfig() error = %v", err)
	}
	if cfg.BusyTimeout != DefaultBusyTimeout || cfg.MaxOpenConns != DefaultMaxOpenConns || cfg.MaxIdleConns != DefaultMaxIdleConns {
		t.Fatalf("defaults not applied: %+v", cfg)
	}

	cfg, err = normalizeConfig(Config{Path: "x", BusyTimeout: -1, MaxOpenConns: 2, MaxIdleConns: 10})
	if err != nil {
		t.Fatalf("normalizeConfig() error = %v", err)
	}
	if cfg.BusyTimeout != DefaultBusyTimeout || cfg.MaxOpenConns != 2 || cfg.MaxIdleConns != 2 {
		t.Fatalf("normalization = %+v", cfg)
	}

	if _, err := normalizeConfig(Config{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("empty path error = %v, want %v", err, ErrInvalidConfig)
	}
	if _, err := normalizeConfig(Config{Path: "  "}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("blank path error = %v, want %v", err, ErrInvalidConfig)
	}
}

func TestOpenCreatesDatabaseWithPragmasAndPermissions(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "nested", "skulldo.db")
	s := openTestStore(t, path)
	ctx := t.Context()

	if err := s.PingContext(ctx); err != nil {
		t.Fatalf("PingContext() error = %v", err)
	}
	if version, err := s.SchemaVersion(ctx); err != nil || version != 1 {
		t.Fatalf("SchemaVersion() = %d, %v; want 1, nil", version, err)
	}

	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat parent dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("parent dir permissions = %o, want 700", perm)
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat database file: %v", err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("database file permissions = %o, want 600", perm)
	}

	var journal string
	if err := s.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if !strings.EqualFold(journal, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journal)
	}
	var foreignKeys int
	if err := s.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}
	var busyTimeout int
	if err := s.db.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("PRAGMA busy_timeout: %v", err)
	}
	if busyTimeout != int(DefaultBusyTimeout.Milliseconds()) {
		t.Fatalf("busy_timeout = %d, want %d", busyTimeout, DefaultBusyTimeout.Milliseconds())
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT name FROM sqlite_master
		WHERE type = 'table' AND name IN ('accounts', 'sessions', 'password_reset_tokens', 'schema_migrations')
		ORDER BY name`)
	if err != nil {
		t.Fatalf("query tables: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tables: %v", err)
	}
	wantTables := []string{"accounts", "password_reset_tokens", "schema_migrations", "sessions"}
	if strings.Join(tables, ",") != strings.Join(wantTables, ",") {
		t.Fatalf("tables = %v, want %v", tables, wantTables)
	}

	indexRows, err := s.db.QueryContext(ctx, `
		SELECT name FROM sqlite_master
		WHERE type = 'index' AND name IN ('idx_sessions_account', 'idx_sessions_expires', 'idx_reset_account', 'idx_reset_expires')
		ORDER BY name`)
	if err != nil {
		t.Fatalf("query indexes: %v", err)
	}
	defer func() { _ = indexRows.Close() }()
	var indexes []string
	for indexRows.Next() {
		var name string
		if err := indexRows.Scan(&name); err != nil {
			t.Fatalf("scan index: %v", err)
		}
		indexes = append(indexes, name)
	}
	if err := indexRows.Err(); err != nil {
		t.Fatalf("iterate indexes: %v", err)
	}
	if len(indexes) != 4 {
		t.Fatalf("indexes = %v, want 4", indexes)
	}
}

func TestOpenRuntimeDefaultsAndPathWithSpaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dir with spaces", "db file.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	s := openTestStore(t, path)
	ctx := t.Context()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("existing database permissions = %o, want 600", perm)
	}
	var busyTimeout int
	if err := s.db.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatal(err)
	}
	if busyTimeout != int(DefaultBusyTimeout.Milliseconds()) {
		t.Fatalf("busy_timeout = %d, want default", busyTimeout)
	}
	if stats := s.db.Stats(); stats.MaxOpenConnections != DefaultMaxOpenConns {
		t.Fatalf("MaxOpenConnections = %d, want %d", stats.MaxOpenConnections, DefaultMaxOpenConns)
	}
	if version, err := s.SchemaVersion(ctx); err != nil || version != 1 {
		t.Fatalf("SchemaVersion() = %d, %v", version, err)
	}
}

func TestOpenErrorsAndNilStore(t *testing.T) {
	if _, err := Open(t.Context(), Config{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("Open empty path error = %v", err)
	}
	if _, err := Open(t.Context(), Config{Path: t.TempDir()}); err == nil {
		t.Fatal("Open on a directory should fail")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	path := filepath.Join(t.TempDir(), "canceled.db")
	if _, err := Open(ctx, Config{Path: path}); err == nil {
		t.Fatal("Open with canceled context should fail")
	}

	var nilStore *Store
	if err := nilStore.Close(); err != nil {
		t.Fatalf("nil Close() error = %v", err)
	}
	if err := nilStore.PingContext(t.Context()); err == nil {
		t.Fatal("nil PingContext should fail")
	}
	if _, err := nilStore.SchemaVersion(t.Context()); err == nil {
		t.Fatal("nil SchemaVersion should fail")
	}
}

func TestSchemaConstraintsAndCascade(t *testing.T) {
	s := openTestStore(t, filepath.Join(t.TempDir(), "constraints.db"))
	ctx := t.Context()

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (username, email, password_hash, created_at, updated_at)
		VALUES ('alice', 'alice@example.com', 'hash', 1, 1)`); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (username, email, password_hash, created_at, updated_at)
		VALUES ('ALICE', 'other@example.com', 'hash', 1, 1)`); err == nil {
		t.Fatal("duplicate username with different case should fail")
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (username, email, password_hash, created_at, updated_at)
		VALUES ('bob', 'alice@example.com', 'hash', 1, 1)`); err == nil {
		t.Fatal("duplicate email should fail")
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (username, email, password_hash, created_at, updated_at)
		VALUES ('ab', 'short@example.com', 'hash', 1, 1)`); err == nil {
		t.Fatal("username shorter than 3 should fail")
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (username, email, password_hash, created_at, updated_at)
		VALUES ('valid', ?, 'hash', 1, 1)`, strings.Repeat("a", 255)+"@x"); err == nil {
		t.Fatal("email longer than 254 should fail")
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (account_id, token_hash, created_at, last_used_at, expires_at)
		VALUES (999, 'token', 1, 1, 2)`); err == nil {
		t.Fatal("session with unknown account should fail (foreign keys)")
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (account_id, token_hash, created_at, last_used_at, expires_at)
		VALUES (1, 'token', 1, 1, 2)`); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO password_reset_tokens (account_id, token_hash, created_at, expires_at)
		VALUES (1, 'reset', 1, 2)`); err != nil {
		t.Fatalf("insert reset token: %v", err)
	}

	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = 1`); err != nil {
		t.Fatalf("delete account: %v", err)
	}
	for _, table := range []string{"sessions", "password_reset_tokens"} {
		var count int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("%s rows after cascade = %d, want 0", table, count)
		}
	}
}

func TestOpenPersistsDataAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "persistent.db")
	ctx := t.Context()

	s1, err := Open(ctx, Config{Path: path})
	if err != nil {
		t.Fatalf("first Open() error = %v", err)
	}
	if _, err := s1.db.ExecContext(ctx, `
		INSERT INTO accounts (username, email, password_hash, created_at, updated_at)
		VALUES ('alice', 'alice@example.com', 'hash', 1, 1)`); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	s2 := openTestStore(t, path)
	var count int
	if err := s2.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("accounts after reopen = %d, want 1", count)
	}
	var migrations int
	if err := s2.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if migrations != 1 {
		t.Fatalf("schema_migrations after reopen = %d, want 1", migrations)
	}
	var appliedAt int64
	if err := s2.db.QueryRowContext(ctx, `SELECT applied_at FROM schema_migrations WHERE version = 1`).Scan(&appliedAt); err != nil {
		t.Fatal(err)
	}
	if appliedAt <= 0 {
		t.Fatalf("applied_at = %d, want positive Unix ms", appliedAt)
	}
}

func TestOpenDefaultRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	s, err := Open(t.Context(), DefaultConfig())
	if err != nil {
		t.Fatalf("Open(DefaultConfig()) error = %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	if _, err := os.Stat(filepath.Join("data", "skulldo.db")); err != nil {
		t.Fatalf("default database file not created: %v", err)
	}
	if version, err := s.SchemaVersion(t.Context()); err != nil || version != 1 {
		t.Fatalf("SchemaVersion() = %d, %v", version, err)
	}
}

func TestBuildDSN(t *testing.T) {
	dsn := buildDSN("/tmp/a b/skulldo.db", 2*time.Second)
	if !strings.HasPrefix(dsn, "file:///tmp/a%20b/skulldo.db?") {
		t.Fatalf("dsn = %q", dsn)
	}
	if !strings.Contains(dsn, "busy_timeout%282000%29") {
		t.Fatalf("dsn missing busy_timeout: %q", dsn)
	}
	if !strings.Contains(dsn, "journal_mode%28WAL%29") || !strings.Contains(dsn, "foreign_keys%281%29") {
		t.Fatalf("dsn missing pragmas: %q", dsn)
	}
	if !strings.Contains(dsn, "_txlock=immediate") {
		t.Fatalf("dsn missing _txlock=immediate: %q", dsn)
	}

	relative := buildDSN("./data/skulldo.db", DefaultBusyTimeout)
	if !strings.HasPrefix(relative, "file:./data/skulldo.db?") {
		t.Fatalf("relative dsn = %q", relative)
	}
}
