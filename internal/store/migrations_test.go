package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func openRawTestDB(t *testing.T, path string) *Store {
	t.Helper()
	db, err := openDatabase(t.Context(), Config{Path: path})
	if err != nil {
		t.Fatalf("openDatabase() error = %v", err)
	}
	s := &Store{db: db}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return s
}

func TestLoadMigrations(t *testing.T) {
	fsys := fstest.MapFS{
		"README.txt":      &fstest.MapFile{Data: []byte("ignored")},
		"0002_second.sql": &fstest.MapFile{Data: []byte("SELECT 2;")},
		"0001_first.sql":  &fstest.MapFile{Data: []byte("SELECT 1;")},
	}
	migrations, err := loadMigrations(fsys)
	if err != nil {
		t.Fatalf("loadMigrations() error = %v", err)
	}
	if len(migrations) != 2 || migrations[0].version != 1 || migrations[1].version != 2 {
		t.Fatalf("migrations = %+v", migrations)
	}

	for name, fsys := range map[string]fstest.MapFS{
		"empty": {
			"README.txt": &fstest.MapFile{Data: []byte("none")},
		},
		"invalid filename": {
			"bad.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
		},
		"zero version": {
			"0000_zero.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
		},
		"duplicate version": {
			"0001_a.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
			"1_b.sql":    &fstest.MapFile{Data: []byte("SELECT 2;")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := loadMigrations(fsys); err == nil {
				t.Fatal("loadMigrations() should fail")
			}
		})
	}
}

func TestApplyMigrationsRollsBackFailedMigration(t *testing.T) {
	ctx := t.Context()
	s := openRawTestDB(t, filepath.Join(t.TempDir(), "rollback.db"))
	now := func() time.Time { return time.UnixMilli(1234) }

	fsys := fstest.MapFS{
		"0001_broken.sql": &fstest.MapFile{Data: []byte(`
			CREATE TABLE should_not_exist (id INTEGER PRIMARY KEY);
			THIS IS NOT VALID SQL;`)},
	}
	if err := applyMigrations(ctx, s.db, fsys, now); err == nil {
		t.Fatal("applyMigrations() should fail on invalid SQL")
	}
	if exists := tableExists(t, s.db, "should_not_exist"); exists {
		t.Fatal("failed migration left a table behind")
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("schema_migrations count = %d, want 0", count)
	}
}

func TestApplyMigrationsContinuesAndStopsOnFailure(t *testing.T) {
	ctx := t.Context()
	s := openRawTestDB(t, filepath.Join(t.TempDir(), "partial.db"))
	now := func() time.Time { return time.UnixMilli(42) }

	fsys := fstest.MapFS{
		"0001_one.sql":   &fstest.MapFile{Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
		"0002_break.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE two (id INTEGER PRIMARY KEY); INVALID SQL;`)},
	}
	if err := applyMigrations(ctx, s.db, fsys, now); err == nil {
		t.Fatal("applyMigrations() should fail on second migration")
	}
	if !tableExists(t, s.db, "one") {
		t.Fatal("first migration should be committed")
	}
	if tableExists(t, s.db, "two") {
		t.Fatal("failed second migration should be rolled back")
	}
	var versions []int
	rows, err := s.db.QueryContext(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate applied migrations: %v", err)
	}
	if len(versions) != 1 || versions[0] != 1 {
		t.Fatalf("applied versions = %v, want [1]", versions)
	}

	// Fix 0002 and re-run: only 0002 is applied.
	fixed := fstest.MapFS{
		"0001_one.sql":   &fstest.MapFile{Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
		"0002_fixed.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE two (id INTEGER PRIMARY KEY);`)},
	}
	if err := applyMigrations(ctx, s.db, fixed, now); err != nil {
		t.Fatalf("applyMigrations() after fix error = %v", err)
	}
	if !tableExists(t, s.db, "two") {
		t.Fatal("second migration should be applied after fix")
	}
}

func TestApplyMigrationsRejectsUnknownAppliedVersion(t *testing.T) {
	ctx := t.Context()
	s := openRawTestDB(t, filepath.Join(t.TempDir(), "newer.db"))
	now := func() time.Time { return time.UnixMilli(1) }

	both := fstest.MapFS{
		"0001_one.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
		"0002_two.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE two (id INTEGER PRIMARY KEY);`)},
	}
	if err := applyMigrations(ctx, s.db, both, now); err != nil {
		t.Fatalf("applyMigrations() error = %v", err)
	}
	older := fstest.MapFS{
		"0001_one.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
	}
	err := applyMigrations(ctx, s.db, older, now)
	if err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("applyMigrations() older binary error = %v", err)
	}
}

func TestApplyMigrationsErrors(t *testing.T) {
	ctx := t.Context()
	s := openRawTestDB(t, filepath.Join(t.TempDir(), "errors.db"))
	now := func() time.Time { return time.UnixMilli(1) }

	if err := applyMigrations(ctx, s.db, fstest.MapFS{}, now); err == nil {
		t.Fatal("empty migrations should fail")
	}
	closed := openRawTestDB(t, filepath.Join(t.TempDir(), "closed.db"))
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	valid := fstest.MapFS{
		"0001_one.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
	}
	if err := applyMigrations(ctx, closed.db, valid, now); err == nil {
		t.Fatal("applyMigrations on closed DB should fail")
	}
}

func TestEmbeddedMigrationsApplied(t *testing.T) {
	s := openTestStore(t, filepath.Join(t.TempDir(), "embedded.db"))
	ctx := t.Context()
	if version, err := s.SchemaVersion(ctx); err != nil || version != 1 {
		t.Fatalf("SchemaVersion() = %d, %v", version, err)
	}
	if !tableExists(t, s.db, "accounts") || !tableExists(t, s.db, "sessions") || !tableExists(t, s.db, "password_reset_tokens") {
		t.Fatal("embedded migration did not create all tables")
	}
}

func tableExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&count); err != nil {
		t.Fatalf("tableExists(%q): %v", name, err)
	}
	return count > 0
}
