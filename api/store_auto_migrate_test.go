package api

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// openRawGORM opens a bare GORM connection without running migrate, so tests
// can pre-populate the schema before openStore is called.
func openRawGORM(t *testing.T, path string) *gorm.DB {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatalf("openRawGORM: %v", err)
	}
	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA journal_mode = WAL`,
	} {
		if err := gdb.Exec(stmt).Error; err != nil {
			t.Fatalf("pragma: %v", err)
		}
	}
	return gdb
}

// TestAutoMigrateDestructiveBranchRunsWhenDevAndMigrateFails verifies that
// when a pre-existing schema conflicts with a GORM unique index, openStore
// returns an error rather than silently dropping data. The old destructive
// drop-everything path has been removed; operators must reset manually.
func TestAutoMigrateDestructiveBranchRunsWhenDevAndMigrateFails(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "conflict.db")

	// Pre-populate the DB with a `users` table whose `username` column is
	// declared WITHOUT UNIQUE, then insert two rows with the same username.
	// When GORM AutoMigrate later tries to add the unique index it will fail
	// because the existing rows violate it.
	raw := openRawGORM(t, dbPath)
	rawDB, err := raw.DB()
	if err != nil {
		t.Fatalf("raw.DB(): %v", err)
	}
	_, err = rawDB.Exec(`CREATE TABLE users (
		id            INTEGER PRIMARY KEY,
		username      TEXT    NOT NULL,
		display_name  TEXT    NOT NULL DEFAULT '',
		password_hash TEXT    NOT NULL DEFAULT '',
		role          TEXT    NOT NULL DEFAULT 'user',
		active        INTEGER NOT NULL DEFAULT 1,
		session_version INTEGER NOT NULL DEFAULT 1,
		last_login_at TEXT,
		created_at    TEXT    NOT NULL DEFAULT '',
		updated_at    TEXT    NOT NULL DEFAULT ''
	)`)
	if err != nil {
		t.Fatalf("CREATE TABLE users: %v", err)
	}
	// Two rows with the same username will block the unique index GORM tries
	// to CREATE on (username).
	_, err = rawDB.Exec(`INSERT INTO users(id, username, display_name, password_hash, created_at, updated_at) VALUES
		(1, 'duplicate', 'A', 'h', '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z'),
		(2, 'duplicate', 'B', 'h', '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatalf("INSERT duplicate usernames: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw: %v", err)
	}

	// openStore (dev=true) must return an error — the destructive fallback was
	// removed, so the schema conflict propagates to the caller rather than
	// silently wiping data.
	s, err := OpenStoreDev(dbPath)
	if err == nil {
		_ = s.Close()
		t.Fatal("expected openStore to return an error on schema conflict, got nil")
	}

	// The conflicting rows must still be present — nothing was dropped.
	raw2 := openRawGORM(t, dbPath)
	rawDB2, err := raw2.DB()
	if err != nil {
		t.Fatalf("raw2.DB(): %v", err)
	}
	defer rawDB2.Close()
	var count int
	if err := rawDB2.QueryRow(`SELECT COUNT(*) FROM users WHERE username='duplicate'`).Scan(&count); err != nil {
		t.Fatalf("count duplicate rows: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 duplicate rows to survive (no drop), got %d", count)
	}
}

// TestAutoMigrateReadsLegacyRFC3339TextTimestamps verifies that pre-existing
// rows whose CreatedAt/UpdatedAt columns contain RFC3339Nano TEXT (the format
// produced by the old nowText() helper) are still parseable into time.Time
// after the schema migration to typed time columns. SQLite columns are TEXT
// at the storage layer regardless of the Go-side type; glebarez handles the
// serialisation in both directions.
func TestAutoMigrateReadsLegacyRFC3339TextTimestamps(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "legacy.db")

	raw := openRawGORM(t, dbPath)
	rawDB, err := raw.DB()
	if err != nil {
		t.Fatalf("raw.DB(): %v", err)
	}
	if _, err := rawDB.Exec(`CREATE TABLE users (
		id              INTEGER PRIMARY KEY,
		username        TEXT NOT NULL UNIQUE,
		display_name    TEXT NOT NULL DEFAULT '',
		password_hash   TEXT NOT NULL DEFAULT '',
		role            TEXT NOT NULL DEFAULT 'user',
		active          INTEGER NOT NULL DEFAULT 1,
		session_version INTEGER NOT NULL DEFAULT 1,
		last_login_at   TEXT,
		created_at      TEXT NOT NULL DEFAULT '',
		updated_at      TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		t.Fatalf("create legacy users: %v", err)
	}
	if _, err := rawDB.Exec(`INSERT INTO users(username, password_hash, created_at, updated_at) VALUES
		('legacy', 'h', '2026-01-15T10:00:00Z', '2026-01-15T10:00:00Z')`); err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw: %v", err)
	}

	s, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer s.Close()

	u, err := s.GetUserByUsername(context.Background(), "legacy")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if got := u.CreatedAt.Year(); got != 2026 {
		t.Fatalf("CreatedAt.Year()=%d want 2026 (raw text was %q)", got, "2026-01-15T10:00:00Z")
	}
}

// TestAutoMigrateDestructiveBranchPreservesDataWhenMigrateOk verifies that
// the drop path is NOT taken on a clean database — existing data survives a
// normal openStore call.
func TestAutoMigrateDestructiveBranchPreservesDataWhenMigrateOk(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "clean.db")

	// First open: creates all tables and seeds one user.
	s1, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("first OpenStore: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("close s1: %v", err)
	}

	// Verify the user_groups table (created by ensureRootGroup) exists and
	// has the root row so we know the first migration ran to completion.
	raw := openRawGORM(t, dbPath)
	rawDB, err := raw.DB()
	if err != nil {
		t.Fatalf("raw.DB(): %v", err)
	}
	var groupCount int
	if err := rawDB.QueryRow(`SELECT COUNT(*) FROM user_groups`).Scan(&groupCount); err != nil {
		t.Fatalf("count user_groups: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw: %v", err)
	}
	if groupCount == 0 {
		t.Fatal("expected root group to exist after first OpenStore")
	}

	// Second open: must succeed and the root group must still be there.
	s2, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("second OpenStore: %v", err)
	}
	defer s2.Close()

	raw2 := openRawGORM(t, dbPath)
	rawDB2, err := raw2.DB()
	if err != nil {
		t.Fatalf("raw2.DB(): %v", err)
	}
	defer rawDB2.Close()
	var groupCount2 int
	if err := rawDB2.QueryRow(`SELECT COUNT(*) FROM user_groups`).Scan(&groupCount2); err != nil {
		t.Fatalf("count user_groups after second open: %v", err)
	}
	if groupCount2 != groupCount {
		t.Fatalf("expected %d groups after re-open, got %d (data was wiped)", groupCount, groupCount2)
	}
}
