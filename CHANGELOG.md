# Changelog

All notable changes to repoq are documented here.
See [CLEANCODE_BACKEND.md](CLEANCODE_BACKEND.md) and [CLEANCODE_FRONTEND.md](CLEANCODE_FRONTEND.md) for full audit detail per phase.

## Phase 12 — Final cleanup (2026-04-30)
- Extracted `deleteAllowGlobal` helper to gate `AllowGlobalUpdate` to `ClearSourceCatalog` tx only.
- Added explicit `PasswordHash = ""` clearing in `handleMe` as defense-in-depth.
- Removed redundant `/ask` branch from `wantsJSON`; stamped `responseFormatKey` on ctx in `requireAuth` so `requireAdmin` does not recompute format.
- Fixed `MaxAge` cookie computation to use TTL duration directly, avoiding clock-drift from `time.Until(expires)`.
- Extended `secretPattern` with JWT, AWS access key (`AKIA…`), and PEM private-key block patterns; added `TestSecretPatternMasksAdditionalShapes`.
- Added synchronous-SSE backpressure doc comment to `AskService.Answer`.
- Added `textProbeBytes = 4096` const in workspace.go; documented feedback-truncation UX choice in store_runs.go.
- Added `t.Parallel` guard comment to `TestFilteredCodexEnvProtectsSecrets`.
- Added `mod-why` Makefile target and README documentation.

## Phase 11 — Concurrency & idiomatic-Go verification (2026-04-29)
- Verified: no goroutines/mutexes outside the session-janitor (established in phase 7); SSE writer lifetime constraint documented; `defaultWebFS` replaced by constructor param; package-level vars confirmed read-only after init.

## Phase 10 — Time-column migration & numeric-boolean cleanup (2026-04-28)
- Migrated all GORM model time columns from RFC3339Nano `string` to `time.Time`; removed `nowText`/`parseTime`/`parseTimePtr` (≈30 call-sites simplified).
- Replaced `Active int` / `Enabled int` / `Blocked int` numeric booleans with Go `bool`.

## Phase 9 — Config, logging, and idiomatic-Go polish (2026-04-27)
- Made cookie TTL configurable (`SessionTTL`, `AdminSessionTTL`); added `base64url` token encoding option; documented `subtle.ConstantTimeCompare` for session lookup.
- Added guard NFC-normalization and zero-width-char stripping; expanded guard i18n; added question length cap.
- Added SSE encoder-error logging; fixed `store.go` schema-reset `%w` wrapping.
- Added fuzz tests for `parseIDPath`, `parseGitHubNextLink`, `meaningfulTerms`, `cleanBranch`.
- Promoted `MaxFeedbackCommentLen`, `WorkspaceFileMaxBytes`, `MaxListPages` to config constants.
- Added `api/version.go` + Makefile `-ldflags`; added Dockerfile (multi-stage, distroless).

## Phase 8 — Integration-test hardening (2026-04-26)
- Added `TestAutoMigrateDestructiveBranchRunsWhenDevAndMigrateFails`; removed data-destructive auto-migrate drop branch.
- Verified interface placement (consumer-side), error-type naming convention, and `init()` absence.

## Phase 7 — Security hardening, HTTP layer, and structured logging (2026-04-25)
- `parseIDPath` returns typed errors (`ErrPathMissingID` / `ErrPathMalformedID`) mapped to 404/400.
- `handleRunsAPI` / `handleRunsPageAPI` use `parseNonNegativeInt`; non-numeric inputs return 400.
- `realIP` trusts XFF/XRI only when `RemoteAddr` is in `cfg.TrustedProxies` CIDR list.
- Session janitor goroutine (`runSessionJanitor`) added; fires every 15 min with ctx cancellation.
- `wantsJSON` path-prefix decision replaces Accept-header heuristic (fixes admin XHR 302 bug).
- Migrated stdlib `log` to `log/slog`; added `requestIDMiddleware` for correlated logs across SSE pipeline.
- `SetWebFS` removed; replaced by `RunWithWebFS(ctx, cfg, fs.FS)` constructor parameter.
- Added comprehensive test coverage: login failures, requireAuth/requireAdmin, SSE, guard, password change, realIP.

## Phase 6 — External integrations & workspace hardening (2026-04-24)
- PAT redaction extended to base64/URL-encoded variants in `redactSecret`.
- `materializeGit` verifies remote URL matches configured repo before reuse.
- `runGitWithPAT` prepends `core.autocrlf=false core.symlinks=false`.
- Azure/GitHub clients gained exponential-backoff retry for 5xx/429 and streaming JSON decoder.
- `parseGitHubNextLink` covered by table-driven tests; `guard.go` expanded with path-traversal and command-injection patterns.

## Phase 5 — SQL/GORM, build, and security foundations (2026-04-23)
- Replaced raw SQL in `store_catalog.go` / `store_groups.go` with GORM `Joins` and typed view structs.
- Added explicit numbered migrations; removed data-destructive auto-migrate drop branch.
- Added `Makefile`, `.golangci.yml`, GitHub Actions CI (`go test -race`, `golangci-lint`, `go mod tidy -diff`).
- Added security middleware: CSP, `X-Content-Type-Options`, `Referrer-Policy`, structured access-log.
- Constant-time dummy-hash for missing-user bcrypt path; bcrypt 72-byte cap enforced.

## Phase 4 — Makefile & lint config bootstrap (2026-04-22)
- Created `repoq/Makefile` with build/test/test-race/lint/vet/dev/run/tidy/fmt targets.
- Added `.golangci.yml` enabling errcheck, staticcheck, gosec, revive, gocritic, bodyclose, errorlint.

## Phase 3 — Context propagation (2026-04-21)
- `UpsertProviderConnection`, `EnsureBootstrapAdmin`, `SetConnectionStatus` all accept `ctx`.
- Workspace `os.MkdirAll` / `os.RemoveAll` / `os.WriteFile` loops check `ctx.Done()` between phases.
- Dropped `http.Client.Timeout` from Azure/GitHub clients (callers control deadline via `NewRequestWithContext`).

## Phase 2 — Error handling, auth, N+1 queries (2026-04-20)
- Wrapped all `fmt.Errorf` sites with `%w`; replaced string-match unique detection with `gorm.ErrDuplicatedKey`.
- Defined `ErrInvalidCredentials`, `ErrUserNotFound`, `ErrGroupNotFound`, `ErrUsernameTaken` sentinels.
- Added per-IP/per-username login rate limiting and session rotation on login/password-change.
- Bcrypt cost raised to 12; PAT encrypted at rest via AES-GCM.
- Fixed N+1 in `ListGroups` and `ListUsers` with joins + in-memory grouping.
- Wired audit log writes for login, logout, password change, user/group mutations, connection upsert.

## Phase 1 — Critical security fixes (2026-04-19)
- Removed plaintext bootstrap password log; bootstrap generates a random password.
- Added `http.Server` timeouts, graceful shutdown, `MaxHeaderBytes`.
- Added `http.MaxBytesReader` to all JSON decode sites (1 MiB cap; 4 MiB for `/ask`).
- Auth cookie: `Secure` gated by `cfg.CookieSecure`, `SameSite=Strict`, CSRF double-submit token.
- Ran `go mod tidy`; corrected `// indirect` markers; removed unused `google/uuid`.
