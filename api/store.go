package api

import (
	"fmt"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// Store wraps a glebarez/sqlite (pure-Go, no CGO) GORM database and exposes
// all persistence operations for the RepoQ. A single open connection is used
// (MaxOpenConns=1) because SQLite WAL mode serialises writes internally; the
// glebarez driver was chosen for Windows-friendly cross-compile without CGO.
type Store struct {
	gdb       *gorm.DB
	dev       bool
	secretKey []byte
}

// scanner abstracts *sql.Row / *sql.Rows so helpers like scanUser can be
// reused across raw and prepared-statement call sites. Every caller is
// expected to bind ctx via gdb.WithContext(ctx).Raw(...) before scanning,
// so cancellation/tracing flow through the row scan implicitly.
type scanner interface {
	Scan(dest ...any) error
}

func (s *Store) SetSecretKey(key []byte) {
	s.secretKey = key
}

// OpenStore opens (or creates) the SQLite database at path, runs migrations, and returns a ready Store.
func OpenStore(path string) (*Store, error) {
	return openStore(path, false)
}

func OpenStoreDev(path string) (*Store, error) {
	return openStore(path, true)
}

func openStore(path string, dev bool) (*Store, error) {
	gdb, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	db, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	// SetMaxOpenConns(1) intentional: SQLite WAL allows concurrent readers but
	// only a single writer at a time. Using N>1 with the glebarez driver risks
	// "database is locked" errors under write contention. Read parallelism
	// comes from WAL itself, not extra pool connections.
	db.SetMaxOpenConns(1)
	// Idle connections are recycled after 5 minutes so a long-lived process
	// does not keep a stale fd around indefinitely. Lifetime=0 means the
	// connection itself never expires — fine for embedded SQLite where the
	// "remote endpoint" is the local file system.
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(0)
	s := &Store{gdb: gdb, dev: dev}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the underlying SQLite database connection.
func (s *Store) Close() error {
	if s.gdb != nil {
		if sqlDB, gerr := s.gdb.DB(); gerr == nil {
			return sqlDB.Close()
		}
	}
	return nil
}

func (s *Store) migrate() error {
	if s.gdb == nil {
		return fmt.Errorf("gorm db is not initialized")
	}
	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA journal_mode = WAL`,
		`PRAGMA busy_timeout = 5000`,
	} {
		if err := s.gdb.Exec(stmt).Error; err != nil {
			return err
		}
	}
	if err := s.gormAutoMigrate(); err != nil {
		return err
	}
	if err := s.ensureRootGroup(); err != nil {
		return err
	}
	if err := s.dropLegacyAccessTables(); err != nil {
		return err
	}
	return nil
}

func (s *Store) gormAutoMigrate() error {
	if s.gdb == nil {
		return nil
	}
	if err := s.gdb.AutoMigrate(
		&DBAzureConnection{},
		&DBAzureProject{},
		&DBAzureRepository{},
		&DBRepositoryBranch{},
		&DBUser{},
		&DBAuthSession{},
		&DBUserGroup{},
		&DBUserGroupMember{},
		&DBGroupRepositoryBranchAccess{},
		&DBQARun{},
		&DBQASource{},
		&DBAuditEvent{},
		&DBAppSetting{},
	); err != nil {
		// The previous fallback dropped every table when AutoMigrate failed.
		// That is data-destructive, so it has been removed. Operators should
		// inspect the failure, back up their DB, then delete it manually if a
		// reset is the right answer.
		return fmt.Errorf("AutoMigrate failed: %w. To reset: delete repoq.db and restart", err)
	}
	return nil
}

func (s *Store) dropLegacyAccessTables() error {
	// v1 has not been released: the canonical permission model is now
	// user_groups -> group_repository_branch_access. Older profile/scope tables
	// only make the admin flow harder to reason about, so remove them whenever
	// an existing dev DB still contains them.
	tables := []string{
		"group_question_scope_access",
		"question_scope_repositories",
		"question_scopes",
		"group_branch_profile_access",
		"branch_profile_repositories",
		"branch_profiles",
		"group_repository_access",
	}
	for _, table := range tables {
		if err := s.gdb.Exec("DROP TABLE IF EXISTS " + table).Error; err != nil {
			return err
		}
		if err := s.gdb.Exec("DROP TABLE IF EXISTS " + table + "__temp").Error; err != nil {
			return err
		}
	}
	return nil
}

func normalizeProvider(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "github":
		return "github"
	default:
		return "azure"
	}
}

func providerLabel(v string) string {
	switch normalizeProvider(v) {
	case "github":
		return "GitHub"
	default:
		return "Azure DevOps"
	}
}

func normalizeRole(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "admin":
		return "admin"
	default:
		return "user"
	}
}

func cleanBranch(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "refs/heads/")
	if v == "" {
		return "main"
	}
	return v
}
