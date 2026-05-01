package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// ErrPathMissingID indicates the URL path lacked an ID segment after the prefix.
// Callers respond 404: the route did not address a resource (e.g. "/admin/api/users/").
var ErrPathMissingID = errors.New("path: missing id segment")

// ErrPathMalformedID indicates the ID segment was present but not a valid int64.
// Callers respond 400: the request is syntactically invalid (e.g. "/admin/api/users/abc").
var ErrPathMalformedID = errors.New("path: malformed id segment")

const (
	maxJSONBodyBytes    = 1 << 20
	maxAskJSONBodyBytes = 4 << 20
)

const (
	authCookieName  = "repoq_session"
	csrfCookieName  = "qa_csrf"
	csrfHeaderName  = "X-CSRF-Token"
	csrfTokenLength = 32
)

type authedHandler func(http.ResponseWriter, *http.Request, User)

func newCSRFToken() (string, error) {
	var b [csrfTokenLength]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (h *handler) requireCSRF(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			next(w, r)
			return
		}
		cookie, err := r.Cookie(csrfCookieName)
		if err != nil || cookie.Value == "" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "csrf token missing"})
			return
		}
		header := r.Header.Get(csrfHeaderName)
		if header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) != 1 {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "csrf token mismatch"})
			return
		}
		next(w, r)
	}
}

// currentUser resolves the auth cookie to a User. The session-expiry check
// itself happens in Store.GetUserBySession via SQL `expires_at > ?` with a
// time.Time argument (glebarez handles serialization to/from the SQLite TEXT
// column).
func (h *handler) currentUser(r *http.Request) (User, bool) {
	cookie, err := r.Cookie(authCookieName)
	if err != nil {
		return User{}, false
	}
	user, ok, err := h.store.GetUserBySession(r.Context(), cookie.Value)
	if err != nil || !ok {
		return User{}, false
	}
	return user, true
}

func (h *handler) requireAuth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Evaluate response format once and stamp it on the context so
		// downstream middleware (requireAdmin) does not recompute it.
		wantsJSONResp := wantsJSON(r)
		ctx := context.WithValue(r.Context(), responseFormatKey, wantsJSONResp)
		r = r.WithContext(ctx)
		user, ok := h.currentUser(r)
		if !ok {
			if wantsJSONResp {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login required"})
				return
			}
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next(w, r, user)
	}
}

func (h *handler) requireAdmin(next authedHandler) http.HandlerFunc {
	return h.requireAuth(func(w http.ResponseWriter, r *http.Request, user User) {
		if user.Role != "admin" {
			// Read the format decision stamped by requireAuth rather than
			// recomputing wantsJSON for the same request.
			if v, _ := r.Context().Value(responseFormatKey).(bool); v {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin required"})
				return
			}
			http.Error(w, "admin required", http.StatusForbidden)
			return
		}
		next(w, r, user)
	})
}

// wantsJSON decides whether an unauthenticated request should receive a JSON
// 401/403 instead of a 302 redirect to /login. Decision is path-prefix first:
// every JSON endpoint lives under /api/ or /admin/api/, so a client hitting
// those paths always wants a JSON error regardless of what its Accept header
// advertises (browsers send `Accept: text/html` even for fetch() calls into
// /admin/api). Content-Type remains as a secondary fallback for non-prefixed
// JSON consumers; we deliberately do NOT consult Accept because that produced
// the bug where admin XHRs with a default Accept got a 302 to /login instead
// of a JSON 401. The /ask path is registered POST-only and sits behind
// requireAuth, so it is reached only when the path-prefix check already
// returned true via the /api/ prefix — no separate /ask branch is needed.
func wantsJSON(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/api/") ||
		strings.HasPrefix(r.URL.Path, "/admin/api/") {
		return true
	}
	return strings.Contains(r.Header.Get("Content-Type"), "application/json")
}

// parseIDPath splits "<prefix><id>[/tail]" into id and the trailing path.
// Returns ErrPathMissingID when there is no id segment after the prefix
// (callers should respond 404), and ErrPathMalformedID when the id segment is
// not a valid int64 (callers should respond 400). A non-matching prefix is a
// programmer error and also returns ErrPathMissingID.
func parseIDPath(p, prefix string) (int64, string, error) {
	if !strings.HasPrefix(p, prefix) {
		return 0, "", ErrPathMissingID
	}
	rest := strings.TrimPrefix(p, prefix)
	parts := strings.SplitN(rest, "/", 2)
	if parts[0] == "" {
		return 0, "", ErrPathMissingID
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, "", ErrPathMalformedID
	}
	tail := ""
	if len(parts) == 2 {
		tail = "/" + parts[1]
	}
	return id, tail, nil
}

// writePathIDError translates parseIDPath errors into HTTP responses:
// ErrPathMissingID → 404, ErrPathMalformedID → 400. Any other error reaches
// the 400 branch defensively. Centralised so handlers don't repeat the mapping.
func writePathIDError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrPathMissingID):
		http.NotFound(w, r)
	default:
		writeError(w, http.StatusBadRequest, err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("json_encode_failed", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// realIP returns the originating client IP. By default it ignores
// X-Forwarded-For / X-Real-IP because both are user-supplied headers and
// trusting them blindly lets any client spoof their source IP for audit logs
// and rate limiting. Callers configure trusted reverse proxies via
// AppConfig.TrustedProxies (CIDRs), and the headers are only honoured when
// the immediate r.RemoteAddr falls inside one of those CIDRs. When a request
// arrives from outside that set with XFF/XRI headers set, we record a warn
// log so spoofing attempts are visible.
//
// The receiver is exposed as h.realIP so callers can pass cfg in. The free
// function below is kept for the few callers (login rate limiter today) that
// need a header-blind value.
func (h *handler) realIP(r *http.Request) string {
	remote := remoteHost(r)
	xff := r.Header.Get("X-Forwarded-For")
	xri := r.Header.Get("X-Real-IP")
	if xff == "" && xri == "" {
		return remote
	}
	if h == nil || !h.remoteAddrTrusted(remote) {
		if xff != "" || xri != "" {
			slog.Warn("untrusted forwarded headers ignored",
				"remote", remote, "x_forwarded_for", xff, "x_real_ip", xri)
		}
		return remote
	}
	if xff != "" {
		// X-Forwarded-For is "client, proxy1, proxy2"; the first entry is the
		// original client. Trim and validate so we don't echo back arbitrary
		// strings as identifiers.
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	if xri != "" {
		return strings.TrimSpace(xri)
	}
	return remote
}

// remoteAddrTrusted returns true if r.RemoteAddr falls inside any configured
// trusted-proxy CIDR. Parsing happens per-call (the list is tiny in practice
// and reparsing avoids leaking parsed state into the package).
func (h *handler) remoteAddrTrusted(remote string) bool {
	if h == nil || len(h.cfg.TrustedProxies) == 0 {
		return false
	}
	addr := net.ParseIP(remote)
	if addr == nil {
		return false
	}
	for _, cidr := range h.cfg.TrustedProxies {
		_, network, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err != nil {
			continue
		}
		if network.Contains(addr) {
			return true
		}
	}
	return false
}

// remoteHost extracts the host portion of r.RemoteAddr. Falls back to the raw
// value if SplitHostPort fails (Unix socket transports, malformed addresses).
func remoteHost(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

// realIP is the legacy header-blind helper for code paths that do not have a
// handler reference. It returns r.RemoteAddr's host; never trusts XFF/XRI.
func realIP(r *http.Request) string {
	return remoteHost(r)
}

// ctxKey is the unexported context-key type for values stamped onto the
// request context by middleware. Using a private type avoids collisions with
// other packages that might use the same string key on the same context.
type ctxKey string

const (
	requestIDKey      ctxKey = "request-id"
	loggerKey         ctxKey = "logger"
	responseFormatKey ctxKey = "response-format"
)

// requestIDHeaderName is the canonical X-Request-Id header used both for
// inbound trust (when the upstream sets one) and for outbound echo.
const requestIDHeaderName = "X-Request-Id"

// requestIDMaxLen caps the accepted inbound X-Request-Id length. 64 is enough
// for UUIDs (36) and most opaque IDs while small enough to keep log lines
// bounded if a client sends garbage.
const requestIDMaxLen = 64

// requestIDValid reports whether s is a printable ASCII id within bounds.
// Anything else (control chars, empty, too long) is rejected and we mint a
// fresh id instead — we never echo arbitrary bytes back into headers/logs.
func requestIDValid(s string) bool {
	if s == "" || len(s) > requestIDMaxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

// newRequestID returns a 32-char lowercase hex string seeded from crypto/rand.
// On the (extremely unlikely) random read failure we fall back to a fixed
// "norand" sentinel so the log pipeline still has something stable to key on.
func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "norand"
	}
	return hex.EncodeToString(b[:])
}

// requestIDMiddleware stamps a request id onto every request. Inbound
// X-Request-Id is honoured if printable and ≤64 chars; otherwise a fresh
// 16-byte hex id is generated. The id is bound to ctx for downstream code,
// echoed back via the response header, and a slog.Logger pre-bound with the
// id is also placed in ctx so handlers can do LoggerFromContext(ctx).Info(...)
// and get correlated logs without threading the id manually.
func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeaderName)
		if !requestIDValid(id) {
			id = newRequestID()
		}
		// Normalise the request header so downstream middleware (access log,
		// handlers) can read it without re-running validation.
		r.Header.Set(requestIDHeaderName, id)
		w.Header().Set(requestIDHeaderName, id)
		ctx := r.Context()
		ctx = contextWithRequestID(ctx, id)
		ctx = contextWithLogger(ctx, slog.Default().With("request_id", id))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func contextWithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func contextWithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, logger)
}

// RequestIDFromContext returns the request id stamped by requestIDMiddleware,
// or "" if no middleware ran (e.g. background goroutines). Callers that need
// to thread a stable id into spans/audit rows should use this.
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

// LoggerFromContext returns the request-scoped *slog.Logger pre-bound with
// the request id, or slog.Default() when ctx has no logger (background work,
// tests, init paths). This is the preferred way to log inside HTTP-served
// code paths so events get correlated automatically.
func LoggerFromContext(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return slog.Default()
	}
	if v, ok := ctx.Value(loggerKey).(*slog.Logger); ok && v != nil {
		return v
	}
	return slog.Default()
}
