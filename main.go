// Package main is the release entrypoint. It lives at the repository root so
// the embed build can include web/dist with the repo-root //go:embed directive.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"repoq/api"
)

func main() {
	cfg, err := api.LoadAppConfigFromFlags()
	if err != nil {
		fmt.Fprintf(os.Stderr, "repoq: %v\n", err)
		os.Exit(1)
	}
	cfg.SessionTTL = api.EnvDuration("REPOQ_SESSION_TTL", cfg.SessionTTL)
	cfg.MinPasswordLength = api.EnvInt("REPOQ_MIN_PASSWORD_LENGTH", cfg.MinPasswordLength)
	cfg.WorkspaceMarkerTTL = api.EnvDuration("REPOQ_WORKSPACE_MARKER_TTL", cfg.WorkspaceMarkerTTL)
	cfg.SnippetMaxChars = api.EnvInt("REPOQ_SNIPPET_MAX_CHARS", cfg.SnippetMaxChars)
	cfg.AdminReset = api.EnvBool("ADMIN_RESET", cfg.AdminReset)

	api.SetMinPasswordLength(cfg.MinPasswordLength)
	api.EnableAdminReset(cfg.AdminReset)
	if cfg.AdminReset {
		slog.Warn("admin_reset_requested",
			"hint", "ADMIN_RESET=1 detected — bootstrap admin will be re-seeded; unset before next boot",
		)
	}
	configureLogger(cfg.Dev)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := api.RunWithWebFS(ctx, cfg, webDistFS); err != nil {
		fmt.Fprintf(os.Stderr, "repoq: %v\n", err)
		os.Exit(1)
	}
}

func configureLogger(dev bool) {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	var h slog.Handler
	if dev {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(h))
}
