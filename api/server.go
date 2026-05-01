// Package api implements the RepoQ HTTP server, persistence layer, and
// integrations (Azure DevOps, GitHub, Codex). The package exposes Run(ctx,
// cfg) for cmd/repoq/main.go to drive boot and graceful shutdown.
//
// SQLite is provided via glebarez/sqlite (pure Go, no CGO) — chosen for
// Windows-friendly cross-compile. See store.go for connection pool rationale.
package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"
)

// LoadAppConfigFromFlags parses command-line flags and environment variables
// into an AppConfig. Callers in cmd/repoq wire signal handling and call Run.
func LoadAppConfigFromFlags() (AppConfig, error) {
	return loadAppConfigFromFlags()
}

func loadAppConfigFromFlags() (AppConfig, error) {
	addr := flag.String("addr", ":8080", "listen address")
	dev := flag.Bool("dev", false, "enable insecure local-development conveniences (allows admin/admin bootstrap)")
	insecureCookie := flag.Bool("insecure-cookie", false, "disable Secure flag on auth cookie (only for local development behind plain HTTP)")
	appName := flag.String("name", envOr("APP_NAME", "RepoQ"), "display name")
	dbPath := flag.String("db", envOr("REPOQ_DB_PATH", "repoq.db"), "SQLite database path")
	azdoOrg := flag.String("azdo-org", os.Getenv("AZDO_ORG"), "Azure DevOps organization")
	azdoPAT := flag.String("azdo-pat", os.Getenv("AZDO_PAT"), "Azure DevOps PAT")
	codexModel := flag.String("codex-model", envOr("CODEX_MODEL", "gpt-5.5"), "Codex model")
	codexReasoningEffort := flag.String("codex-reasoning-effort", envOr("CODEX_REASONING_EFFORT", "xhigh"), "Codex model reasoning effort")
	codexTimeout := flag.Duration("codex-timeout", envDuration("CODEX_TIMEOUT", 2*time.Minute), "Codex timeout")
	maxSnippets := flag.Int("max-snippets", envInt("REPOQ_MAX_SNIPPETS", 10), "maximum snippets per answer")
	maxContextChars := flag.Int("max-context-chars", envInt("REPOQ_MAX_CONTEXT_CHARS", 90000), "maximum context characters")
	workspaceCacheDir := flag.String("workspace-cache-dir", envOr("REPOQ_WORKSPACE_CACHE_DIR", ".repoq-workspaces"), "local repository/branch workspace cache directory")
	maxWorkspaceFiles := flag.Int("workspace-max-files", envInt("REPOQ_WORKSPACE_MAX_FILES", 800), "maximum files to materialize per repository workspace")
	maxWorkspaceBytes := flag.Int("workspace-max-mb", envInt("REPOQ_WORKSPACE_MAX_MB", 80), "maximum total megabytes to materialize per repository workspace")
	maxWorkspaceFileKB := flag.Int("workspace-max-file-kb", envInt("REPOQ_WORKSPACE_MAX_FILE_KB", 512), "maximum single file size in KB to materialize")
	flag.Parse()

	cookieSecure := !(*dev || *insecureCookie)

	return AppConfig{
		AppName:               *appName,
		DBPath:                *dbPath,
		Addr:                  *addr,
		CodexModel:            *codexModel,
		CodexReasoningEffort:  *codexReasoningEffort,
		CodexTimeout:          *codexTimeout,
		MaxSnippets:           *maxSnippets,
		MaxContextChars:       *maxContextChars,
		WorkspaceCacheDir:     *workspaceCacheDir,
		MaxWorkspaceFiles:     *maxWorkspaceFiles,
		MaxWorkspaceBytes:     int64(*maxWorkspaceBytes) * 1024 * 1024,
		MaxWorkspaceFileBytes: int64(*maxWorkspaceFileKB) * 1024,
		Dev:                   *dev,
		CookieSecure:          cookieSecure,
		AdminUsername:         envOr("ADMIN_USERNAME", "admin"),
		AdminPassword:         os.Getenv("ADMIN_PASSWORD"),
		SeedAzureOrg:          *azdoOrg,
		SeedAzurePAT:          *azdoPAT,
	}, nil
}

// Run starts the repoq HTTP server with the supplied config and the
// package-level defaultWebFS (os.DirFS("web/dist")). For production the
// main package should call RunWithWebFS so the embedded FS is injected
// explicitly; Run remains as a convenience for tests/dev.
func Run(ctx context.Context, cfg AppConfig) error {
	return RunWithWebFS(ctx, cfg, nil)
}

// RunWithWebFS starts the repoq HTTP server with the supplied config and
// frontend filesystem. webFS may be nil, in which case defaultWebFS (the
// `web/dist` directory) is used. It honours ctx cancellation for graceful
// shutdown and returns any fatal startup or listen error. Callers are
// responsible for top-level exit codes.
func RunWithWebFS(ctx context.Context, cfg AppConfig, webFS fs.FS) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if webFS == nil {
		webFS = defaultWebFS
	}

	var store *Store
	var err error
	if cfg.Dev {
		store, err = OpenStoreDev(cfg.DBPath)
	} else {
		store, err = OpenStore(cfg.DBPath)
	}
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer func() {
		if cerr := store.Close(); cerr != nil {
			slog.Error("store_close_failed", "error", cerr)
		}
	}()

	secretKey, err := LoadOrCreateSecretKey()
	if err != nil {
		return fmt.Errorf("load secret key: %w", err)
	}
	store.SetSecretKey(secretKey)
	if err := store.EncryptExistingPATs(ctx); err != nil {
		return fmt.Errorf("encrypt existing PATs: %w", err)
	}

	if cfg.SeedAzureOrg != "" || cfg.SeedAzurePAT != "" {
		if err := store.UpsertProviderConnection(ctx, "azure", cfg.SeedAzureOrg, cfg.SeedAzurePAT); err != nil {
			return fmt.Errorf("seed azure connection: %w", err)
		}
	}

	adminUsername := cfg.AdminUsername
	if adminUsername == "" {
		adminUsername = "admin"
	}
	adminPassword := cfg.AdminPassword
	generated := false
	if cfg.Dev {
		if adminPassword == "" {
			adminPassword = "admin"
		}
	} else {
		if adminPassword == "" || adminPassword == "admin" {
			pw, perr := generateBootstrapPassword()
			if perr != nil {
				return fmt.Errorf("generate bootstrap password: %w", perr)
			}
			adminPassword = pw
			generated = true
		}
	}

	bootstrapped, err := store.EnsureBootstrapAdmin(ctx, adminUsername, adminPassword)
	if err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	if bootstrapped {
		if cfg.Dev {
			slog.Warn("bootstrap_admin_created_dev_insecure", "username", adminUsername)
		} else if generated {
			fmt.Fprintf(os.Stdout, "[BOOTSTRAP] First-run admin password (rotate immediately): %s\n", adminPassword)
			slog.Info("bootstrap_admin_created", "username", adminUsername)
		} else {
			slog.Info("bootstrap_admin_created", "username", adminUsername)
		}
	}

	h := newHandler(cfg, store, webFS)
	mux := http.NewServeMux()
	h.routes(mux)
	// requestIDMiddleware runs FIRST so every downstream middleware/handler
	// (security headers, access log, route handlers) sees the request id in
	// ctx and the response header is set even if a later layer panics.
	rootHandler := requestIDMiddleware(h.withSecurityHeaders(h.withAccessLog(mux)))

	addr := cfg.Addr
	if addr == "" {
		addr = ":8080"
	}
	slog.Info("server_ready",
		"app", cfg.AppName,
		"addr", addr,
		"db", cfg.DBPath,
		"codex_model", cfg.CodexModel,
		"reasoning", cfg.CodexReasoningEffort,
		"version", Version,
	)

	// Session janitor: periodically purge expired auth_sessions rows so the
	// table doesn't grow unbounded across long-running deployments. The
	// goroutine exits cleanly when ctx is cancelled (graceful shutdown).
	go runSessionJanitor(ctx, store)

	srv := &http.Server{
		Addr:              addr,
		Handler:           rootHandler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	serveErr := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("listen: %w", err)
		}
		return nil
	case <-ctx.Done():
		slog.Info("shutdown_signal_received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		return nil
	}
}

func generateBootstrapPassword() (string, error) {
	var raw [18]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:])[:24], nil
}

const sessionJanitorInterval = 15 * time.Minute

// runSessionJanitor blocks until ctx is cancelled, deleting expired sessions
// every sessionJanitorInterval. Errors are logged but never abort the loop —
// a transient DB hiccup should not silently disable cleanup forever.
func runSessionJanitor(ctx context.Context, store *Store) {
	ticker := time.NewTicker(sessionJanitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := store.DeleteExpiredSessions(ctx)
			if err != nil {
				slog.WarnContext(ctx, "session_janitor_error", "err", err)
				continue
			}
			if n > 0 {
				slog.InfoContext(ctx, "session_janitor", "deleted", n)
			}
		}
	}
}
