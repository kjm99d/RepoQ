package api

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// AppConfig holds all runtime configuration for the RepoQ server, populated from flags and environment variables by LoadAppConfigFromFlags.
type AppConfig struct {
	AppName               string
	DBPath                string
	Addr                  string
	CodexModel            string
	CodexReasoningEffort  string
	CodexTimeout          time.Duration
	MaxSnippets           int
	MaxContextChars       int
	WorkspaceCacheDir     string
	MaxWorkspaceFiles     int
	MaxWorkspaceBytes     int64
	MaxWorkspaceFileBytes int64
	Dev                   bool
	CookieSecure          bool
	AdminUsername         string
	AdminPassword         string
	SeedAzureOrg          string
	SeedAzurePAT          string
	TrustedProxies        []string
	// SessionTTL controls how long an /login session cookie stays valid.
	// Zero falls back to the package default (12h) so old callers that do
	// not populate this field still behave the same as before.
	SessionTTL time.Duration
	// MinPasswordLength is the byte-length floor enforced by
	// validatePassword. Zero falls back to the package default. Bcrypt
	// silently truncates beyond 72 bytes, so the upper cap (72) is fixed.
	MinPasswordLength int
	// WorkspaceMarkerTTL bounds how long a freshly synced workspace can be
	// reused before re-materialization. Zero falls back to the default.
	WorkspaceMarkerTTL time.Duration
	// SnippetMaxChars caps the byte-window selectSnippet returns from any
	// single retrieved file. Zero falls back to the default (9000).
	SnippetMaxChars int
	// AdminReset, when true, allows EnsureBootstrapAdmin to upsert the
	// bootstrap admin even if users already exist. Read once from the
	// ADMIN_RESET=1 environment variable on boot; documented in
	// EnsureBootstrapAdmin so the destructive path is explicit.
	AdminReset bool
	// AdminSessionTTL is the cookie lifetime for admin-role sessions.
	// Admin sessions default to a shorter window (4h) than regular sessions
	// (12h) to reduce the blast radius if an admin cookie is compromised.
	// Zero falls back to DefaultAdminSessionTTL.
	AdminSessionTTL time.Duration
	// MaxListPages caps the number of pages fetched in Azure DevOps and GitHub
	// list loops. Zero falls back to DefaultMaxListPages.
	MaxListPages int
	// WorkspaceFileMaxBytes caps the byte size of a single file materialized
	// into a workspace snapshot. Zero falls back to DefaultWorkspaceFileMaxBytes.
	WorkspaceFileMaxBytes int64
}

// ConfigDefaults are the fallback values applied when a caller leaves a
// (zero-valued) field on AppConfig. They live next to the struct so the
// magic-number cleanup is reviewable in one place; consumers must call
// the corresponding `cfg.XxxOr...` accessor below to pick them up.
const (
	DefaultSessionTTL            = 12 * time.Hour
	DefaultAdminSessionTTL       = 4 * time.Hour
	DefaultMinPasswordLength     = 12
	DefaultWorkspaceMarkerTTL    = 5 * time.Minute
	DefaultSnippetMaxChars       = 9000
	DefaultMaxListPages          = 100
	DefaultWorkspaceFileMaxBytes = 512 * 1024
)

// SessionTTLOrDefault returns cfg.SessionTTL when set, otherwise
// DefaultSessionTTL. Used by the login handler to compute cookie expiry.
func (cfg AppConfig) SessionTTLOrDefault() time.Duration {
	if cfg.SessionTTL > 0 {
		return cfg.SessionTTL
	}
	return DefaultSessionTTL
}

// MinPasswordLengthOrDefault returns the configured floor, falling back to
// DefaultMinPasswordLength when unset. Bcrypt's 72-byte hard cap remains.
func (cfg AppConfig) MinPasswordLengthOrDefault() int {
	if cfg.MinPasswordLength > 0 {
		return cfg.MinPasswordLength
	}
	return DefaultMinPasswordLength
}

// WorkspaceMarkerTTLOrDefault returns the configured marker freshness
// window, falling back to DefaultWorkspaceMarkerTTL when unset.
func (cfg AppConfig) WorkspaceMarkerTTLOrDefault() time.Duration {
	if cfg.WorkspaceMarkerTTL > 0 {
		return cfg.WorkspaceMarkerTTL
	}
	return DefaultWorkspaceMarkerTTL
}

// SnippetMaxCharsOrDefault returns the configured snippet window cap,
// falling back to DefaultSnippetMaxChars when unset.
func (cfg AppConfig) SnippetMaxCharsOrDefault() int {
	if cfg.SnippetMaxChars > 0 {
		return cfg.SnippetMaxChars
	}
	return DefaultSnippetMaxChars
}

// AdminSessionTTLOrDefault returns the configured admin session lifetime,
// falling back to DefaultAdminSessionTTL when unset.
func (cfg AppConfig) AdminSessionTTLOrDefault() time.Duration {
	if cfg.AdminSessionTTL > 0 {
		return cfg.AdminSessionTTL
	}
	return DefaultAdminSessionTTL
}

// MaxListPagesOrDefault returns the configured page cap for Azure/GitHub list
// loops, falling back to DefaultMaxListPages when unset.
func (cfg AppConfig) MaxListPagesOrDefault() int {
	if cfg.MaxListPages > 0 {
		return cfg.MaxListPages
	}
	return DefaultMaxListPages
}

// WorkspaceFileMaxBytesOrDefault returns the configured single-file byte cap
// for workspace materialization, falling back to DefaultWorkspaceFileMaxBytes
// when unset.
func (cfg AppConfig) WorkspaceFileMaxBytesOrDefault() int64 {
	if cfg.WorkspaceFileMaxBytes > 0 {
		return cfg.WorkspaceFileMaxBytes
	}
	return DefaultWorkspaceFileMaxBytes
}

// envBool reads an environment variable as a boolean. Recognises "1",
// "true", "yes", "y", "on" (case-insensitive) as true; everything else
// (including empty) falls back to the supplied default. Used for opt-in
// flags like ADMIN_RESET=1 where false-by-default is the safe choice.
func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	}
	return fallback
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Second
		}
	}
	return fallback
}

// EnvInt is the exported alias for envInt so cmd/repoq/main.go can layer
// env-driven overrides onto an already-built AppConfig without re-deriving
// the parser.
func EnvInt(key string, fallback int) int { return envInt(key, fallback) }

// EnvDuration is the exported alias for envDuration. See EnvInt.
func EnvDuration(key string, fallback time.Duration) time.Duration {
	return envDuration(key, fallback)
}

// EnvBool is the exported alias for envBool. See EnvInt.
func EnvBool(key string, fallback bool) bool { return envBool(key, fallback) }

func normalizeUILanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "en", "en-us", "en-gb":
		return "en"
	case "ja", "jp", "ja-jp":
		return "ja"
	default:
		return "ko"
	}
}
