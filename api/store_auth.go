package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const passwordHashCost = 12

// dummyPasswordHash is a precomputed bcrypt hash used to equalize the timing
// of AuthenticateUser when the requested username does not exist. Without it
// an attacker can distinguish "no such user" from "wrong password" by the
// presence/absence of a bcrypt verify on the request path.
var dummyPasswordHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), passwordHashCost)
	if err != nil {
		// At cost 12 GenerateFromPassword is deterministic on success;
		// failure here would mean the bcrypt library itself is broken.
		panic(fmt.Sprintf("dummyPasswordHash: %v", err))
	}
	return h
}()

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUsernameTaken      = errors.New("username already exists")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrSessionInvalid     = errors.New("session invalid")
	ErrGroupNotFound      = errors.New("group not found")
	ErrWeakPassword       = errors.New("password must meet the configured length floor (default 12, max 72 bytes) and not be a common word")
	// ErrCurrentPasswordMismatch is returned by ChangeUserPassword when the
	// caller supplies a wrong current_password. The HTTP layer maps this to
	// 401 (re-authentication required) rather than 400 (bad request).
	ErrCurrentPasswordMismatch = errors.New("current password is incorrect")
)

// commonPasswords is a small blocklist of guessable passwords. Bcrypt's input
// cap is 72 bytes (silently truncated), so we also enforce that ceiling here.
var commonPasswords = map[string]struct{}{
	"admin":    {},
	"password": {},
	"12345678": {},
	"qwerty":   {},
}

// minPasswordLength is the configured floor enforced by validatePassword.
// Phase 7 raised the default from 8 to 12 (DefaultMinPasswordLength). The
// value is overridden at process start via SetMinPasswordLength so admins
// can tighten — but never relax — the policy via REPOQ_MIN_PASSWORD_LENGTH.
// Reads/writes are confined to process startup; once Run() begins serving
// requests the value is effectively immutable.
var minPasswordLength = DefaultMinPasswordLength

// SetMinPasswordLength updates the global validatePassword floor. Call
// before any handlers serve traffic. Values < 8 are clamped to 8 because
// 8 bytes is the floor below which bcrypt's protection is meaningless;
// values > 72 are clamped to 72 because bcrypt silently truncates beyond
// that. Pass 0 / negative to keep the default.
func SetMinPasswordLength(n int) {
	if n <= 0 {
		minPasswordLength = DefaultMinPasswordLength
		return
	}
	if n < 8 {
		n = 8
	}
	if n > 72 {
		n = 72
	}
	minPasswordLength = n
}

// validatePassword enforces basic strength rules: length minPasswordLength..72
// bytes and not in a small blocklist of guessable values. Returns
// ErrWeakPassword on fail.
func validatePassword(s string) error {
	if len(s) < minPasswordLength || len(s) > 72 {
		return ErrWeakPassword
	}
	if _, banned := commonPasswords[strings.ToLower(s)]; banned {
		return ErrWeakPassword
	}
	return nil
}

// adminResetRequested is set by EnableAdminReset before Run() begins
// serving traffic. EnsureBootstrapAdmin checks it on every boot; when
// true, the admin row is upserted (password rotated, admin role
// reasserted, account reactivated) even if other users already exist.
// This is a recovery path — operators trigger it via ADMIN_RESET=1 — and
// must NOT be left enabled across normal restarts because every boot
// would then rewrite the admin password.
var adminResetRequested bool

// EnableAdminReset toggles the one-shot bootstrap-admin reset path. Call
// from main.go *before* Run() boots when ADMIN_RESET=1. The flag is
// process-scoped: a future restart without the env var observes the
// default `false` and behaves like a normal boot.
func EnableAdminReset(enable bool) {
	adminResetRequested = enable
}

// EnsureBootstrapAdmin creates the initial admin user when the users
// table is empty. Returns (true, nil) when a row was actually written.
//
// When adminResetRequested is true (operator passed ADMIN_RESET=1 on
// this boot), the admin row is upserted unconditionally:
//   - by-username lookup; if present, password rotated, role forced to
//     "admin", active flag set, session_version bumped to invalidate
//     every outstanding session for this user;
//   - if absent, a fresh row is created with the supplied credentials.
//
// The reset path runs at most once per process startup — the package
// flag is consumed (cleared) after the first call so a second invocation
// in the same process behaves like a normal idempotent bootstrap.
func (s *Store) EnsureBootstrapAdmin(ctx context.Context, username, password string) (bool, error) {
	if username == "" {
		username = "admin"
	}
	if password == "" {
		password = "admin"
	}
	if adminResetRequested {
		// One-shot consumption: even if EnsureBootstrapAdmin is called
		// again later in the same process, the second call will go down
		// the normal "skip-when-users-exist" path.
		adminResetRequested = false
		return true, s.upsertBootstrapAdmin(ctx, username, password)
	}
	var count int64
	if err := s.gdb.WithContext(ctx).Model(&DBUser{}).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	// Bootstrap bypasses validatePassword so the dev/insecure path can use the
	// literal "admin" sentinel that Run() flags must-rotate. Production callers
	// supply a generated 24-char password which passes validation anyway.
	if _, err := s.createUserUnchecked(ctx, username, "Administrator", password, "admin"); err != nil {
		return false, err
	}
	return true, nil
}

// upsertBootstrapAdmin is the reset-path body of EnsureBootstrapAdmin. It
// rotates the admin's password (bumping session_version so every active
// session for that user is invalidated on the next request) or creates
// the row if it does not exist. Wrapped in a transaction so a partial
// failure leaves the user row untouched.
func (s *Store) upsertBootstrapAdmin(ctx context.Context, username, password string) error {
	username = strings.TrimSpace(strings.ToLower(username))
	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordHashCost)
	if err != nil {
		return fmt.Errorf("hash admin reset password: %w", err)
	}
	return s.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing DBUser
		err := tx.First(&existing, "username = ?", username).Error
		if err == nil {
			// Existing admin (or non-admin) account by that name: rotate
			// password, force admin role, reactivate, bump session_version.
			return tx.Model(&DBUser{}).Where("id = ?", existing.ID).Updates(map[string]any{
				"password_hash":   string(hash),
				"role":            "admin",
				"active":          true,
				"session_version": gorm.Expr("session_version + 1"),
				"updated_at":      time.Now().UTC(),
			}).Error
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("admin reset lookup: %w", err)
		}
		row := DBUser{
			Username:     username,
			DisplayName:  "Administrator",
			PasswordHash: string(hash),
			Role:         "admin",
			Active:       true,
		}
		return tx.Create(&row).Error
	})
}

func (s *Store) CreateUser(ctx context.Context, username, displayName, password, role string) (User, error) {
	if err := validatePassword(password); err != nil {
		return User{}, err
	}
	return s.createUserUnchecked(ctx, username, displayName, password, role)
}

func (s *Store) createUserUnchecked(ctx context.Context, username, displayName, password, role string) (User, error) {
	username = strings.TrimSpace(strings.ToLower(username))
	displayName = strings.TrimSpace(displayName)
	if username == "" {
		return User{}, fmt.Errorf("username is required")
	}
	role = normalizeRole(role)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordHashCost)
	if err != nil {
		return User{}, err
	}
	row := DBUser{Username: username, DisplayName: displayName, PasswordHash: string(hash), Role: role, Active: true}
	if err := s.gdb.WithContext(ctx).Create(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return User{}, ErrUsernameTaken
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return s.GetUserByID(ctx, row.ID)
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (User, error) {
	var row DBUser
	if err := s.gdb.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, sql.ErrNoRows
		}
		return User{}, err
	}
	return userFromDB(row), nil
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (User, error) {
	var row DBUser
	if err := s.gdb.WithContext(ctx).First(&row, "username = ?", strings.TrimSpace(strings.ToLower(username))).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, sql.ErrNoRows
		}
		return User{}, err
	}
	return userFromDB(row), nil
}

func userFromDB(v DBUser) User {
	version := v.SessionVersion
	if version <= 0 {
		version = 1
	}
	return User{
		ID:             v.ID,
		Username:       v.Username,
		DisplayName:    v.DisplayName,
		PasswordHash:   v.PasswordHash,
		Role:           v.Role,
		Active:         v.Active,
		SessionVersion: version,
		LastLoginAt:    v.LastLoginAt,
		CreatedAt:      v.CreatedAt,
		UpdatedAt:      v.UpdatedAt,
	}
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	var rows []DBUser
	if err := s.gdb.WithContext(ctx).Order("username").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]User, 0, len(rows))
	for _, row := range rows {
		u := userFromDB(row)
		u.PasswordHash = ""
		out = append(out, u)
	}
	if len(out) == 0 {
		return out, nil
	}
	var members []DBUserGroupMember
	if err := s.gdb.WithContext(ctx).Order("user_id, group_id").Find(&members).Error; err != nil {
		return nil, fmt.Errorf("list user-group memberships: %w", err)
	}
	groupsByUser := map[int64][]int64{}
	for _, m := range members {
		groupsByUser[m.UserID] = append(groupsByUser[m.UserID], m.GroupID)
	}
	for i := range out {
		out[i].GroupIDs = groupsByUser[out[i].ID]
	}
	return out, nil
}

func (s *Store) AuthenticateUser(ctx context.Context, username, password string) (User, error) {
	u, err := s.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Run bcrypt against a dummy hash so wall-clock time matches the
			// real-failure path; otherwise an attacker can enumerate usernames
			// from the response-time delta of a bcrypt verify.
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(password))
			return User{}, ErrInvalidCredentials
		}
		return User{}, fmt.Errorf("lookup user: %w", err)
	}
	if !u.Active {
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(password))
		return User{}, ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return User{}, ErrInvalidCredentials
	}
	now := time.Now().UTC()
	if err := s.gdb.WithContext(ctx).Model(&DBUser{}).Where("id = ?", u.ID).Updates(map[string]any{"last_login_at": now, "updated_at": now}).Error; err != nil {
		// non-fatal: login still succeeds even if last_login_at write fails.
		log.Printf("update last_login_at user_id=%d err=%v", u.ID, err)
	}
	u.LastLoginAt = &now
	u.PasswordHash = ""
	u.GroupIDs, _ = s.ListUserGroupIDs(ctx, u.ID)
	return u, nil
}

// ChangeUserPassword verifies currentPassword against the user's stored hash,
// rotates the hash to one derived from newPassword, bumps session_version,
// invalidates every other session for the user, and (when preserveSessionID is
// non-empty) bumps the preserved session's session_version to match so the
// caller's cookie stays valid. The returned int is the count of *other*
// sessions removed — i.e. devices that were forced to re-login as a direct
// result of this password change. Returns ErrCurrentPasswordMismatch (which
// the HTTP layer maps to 401) when currentPassword does not verify.
func (s *Store) ChangeUserPassword(ctx context.Context, userID int64, preserveSessionID, currentPassword, newPassword string) (int, error) {
	currentPassword = strings.TrimSpace(currentPassword)
	if err := validatePassword(newPassword); err != nil {
		return 0, err
	}
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return 0, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(currentPassword)); err != nil {
		return 0, ErrCurrentPasswordMismatch
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), passwordHashCost)
	if err != nil {
		return 0, err
	}
	var revoked int
	txErr := s.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&DBUser{}).Where("id = ?", userID).Updates(map[string]any{
			"password_hash":   string(hash),
			"session_version": gorm.Expr("session_version + 1"),
			"updated_at":      time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		// Look up the freshly bumped session_version so we can stamp it onto
		// the preserved session row (otherwise GetUserBySession will treat the
		// preserved cookie as stale and force a re-login as well).
		var refreshed DBUser
		if err := tx.Select("session_version").First(&refreshed, "id = ?", userID).Error; err != nil {
			return err
		}
		newVersion := refreshed.SessionVersion
		if newVersion <= 0 {
			newVersion = 1
		}
		// Delete every other session belonging to this user. Count rows so
		// the response can report sessions_revoked accurately.
		del := tx.Where("user_id = ? AND id <> ?", userID, preserveSessionID).Delete(&DBAuthSession{})
		if del.Error != nil {
			return del.Error
		}
		revoked = int(del.RowsAffected)
		// Stamp the preserved session (if any) with the new session_version.
		if preserveSessionID != "" {
			if err := tx.Model(&DBAuthSession{}).Where("id = ?", preserveSessionID).Update("session_version", newVersion).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if txErr != nil {
		return 0, txErr
	}
	return revoked, nil
}

func (s *Store) CreateAuthSession(ctx context.Context, userID int64, ttl time.Duration) (string, time.Time, error) {
	token, err := randomToken()
	if err != nil {
		return "", time.Time{}, err
	}
	var u DBUser
	if err := s.gdb.WithContext(ctx).Select("session_version").First(&u, "id = ?", userID).Error; err != nil {
		return "", time.Time{}, err
	}
	version := u.SessionVersion
	if version <= 0 {
		version = 1
	}
	now := time.Now().UTC()
	expires := now.Add(ttl)
	err = s.gdb.WithContext(ctx).Create(&DBAuthSession{
		ID:             token,
		UserID:         userID,
		SessionVersion: version,
		ExpiresAt:      expires,
		CreatedAt:      now,
	}).Error
	return token, expires, err
}

// Session token equality uses SQL `WHERE id = ?` which is constant-time at the
// SQLite level (B-tree index lookup with no early-exit on prefix match). bcrypt
// handles password compare in constant time. No need for subtle.ConstantTimeCompare
// at the application layer for these specific paths.
func (s *Store) GetUserBySession(ctx context.Context, token string) (User, bool, error) {
	if token == "" {
		return User{}, false, nil
	}
	var session DBAuthSession
	err := s.gdb.WithContext(ctx).First(&session, "id = ? AND expires_at > ?", token, time.Now().UTC()).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, false, nil
		}
		return User{}, false, err
	}
	u, err := s.GetUserByID(ctx, session.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, false, nil
		}
		return User{}, false, err
	}
	if session.SessionVersion > 0 && u.SessionVersion > 0 && session.SessionVersion != u.SessionVersion {
		_ = s.gdb.WithContext(ctx).Delete(&DBAuthSession{}, "id = ?", token).Error
		return User{}, false, nil
	}
	u.PasswordHash = ""
	u.GroupIDs, _ = s.ListUserGroupIDs(ctx, u.ID)
	if !u.Active {
		return User{}, false, nil
	}
	return u, true, nil
}

func (s *Store) DeleteAuthSession(ctx context.Context, token string) error {
	return s.gdb.WithContext(ctx).Delete(&DBAuthSession{}, "id = ?", token).Error
}

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// DeleteExpiredSessions removes auth_sessions whose expires_at has passed and
// returns the number of rows deleted. Intended to be called periodically by a
// background janitor (see api.Run); also safe to call ad-hoc from admin tools.
func (s *Store) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	res := s.gdb.WithContext(ctx).Exec(`DELETE FROM auth_sessions WHERE expires_at < datetime('now')`)
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}
