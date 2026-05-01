package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (h *handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	} else {
		req.Username = r.FormValue("username")
		req.Password = r.FormValue("password")
	}
	ip := realIP(r)
	if h.loginRate != nil {
		if ok, retryAfter := h.loginRate.Allow(ip, req.Username); !ok {
			secs := int(retryAfter.Seconds())
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many login attempts, try again later"})
			return
		}
	}
	user, err := h.store.AuthenticateUser(r.Context(), req.Username, req.Password)
	if err != nil {
		if h.loginRate != nil {
			h.loginRate.RecordFailure(ip, req.Username)
		}
		writeAudit(r.Context(), h.store, req.Username, "auth.login_failed", "user", "", map[string]any{"ip": ip, "reason": err.Error()})
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	if h.loginRate != nil {
		h.loginRate.Reset(ip, req.Username)
	}
	writeAudit(r.Context(), h.store, user.Username, "auth.login", "user", strconv.FormatInt(user.ID, 10), map[string]any{"ip": ip})
	// Admin sessions use a shorter TTL to limit exposure if an admin cookie is
	// compromised; regular user sessions get the longer default.
	sessionTTL := h.cfg.SessionTTLOrDefault()
	if normalizeRole(user.Role) == "admin" {
		sessionTTL = h.cfg.AdminSessionTTLOrDefault()
	}
	token, expires, err := h.store.CreateAuthSession(r.Context(), user.ID, sessionTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	csrf, err := newCSRFToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrf,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: false,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": user})
}

func (h *handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	actor := "anonymous"
	if user, ok := h.currentUser(r); ok {
		actor = user.Username
	}
	if cookie, err := r.Cookie(authCookieName); err == nil {
		_ = h.store.DeleteAuthSession(r.Context(), cookie.Value)
	}
	writeAudit(r.Context(), h.store, actor, "auth.logout", "user", "", nil)
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) servePublicApp(w http.ResponseWriter, r *http.Request) {
	h.sendApp(w, r)
}

func (h *handler) serveApp(w http.ResponseWriter, r *http.Request, user User) {
	h.sendApp(w, r)
}

func (h *handler) sendApp(w http.ResponseWriter, r *http.Request) {
	indexHTML, err := fs.ReadFile(h.webFS, "index.html")
	if err != nil {
		http.Error(w, "React app is not embedded. Run npm install && npm run build in web/ before go build.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(indexHTML))
}

func (h *handler) handleMe(w http.ResponseWriter, r *http.Request, user User) {
	user.PasswordHash = "" // defense-in-depth: json:"-" already suppresses it, but be explicit
	writeJSON(w, http.StatusOK, user)
}

func (h *handler) handlePasswordChange(w http.ResponseWriter, r *http.Request, user User) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Mint a fresh session up front so the password-change transaction can
	// keep exactly that token alive while wiping every other session for
	// this user. Rotating the cookie on password change is a deliberate
	// security choice (an attacker who briefly observed the old cookie no
	// longer has any session at all once this returns).
	pwChangeTTL := h.cfg.SessionTTLOrDefault()
	if normalizeRole(user.Role) == "admin" {
		pwChangeTTL = h.cfg.AdminSessionTTLOrDefault()
	}
	newToken, expires, err := h.store.CreateAuthSession(r.Context(), user.ID, pwChangeTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	revoked, err := h.store.ChangeUserPassword(r.Context(), user.ID, newToken, req.CurrentPassword, req.NewPassword)
	if err != nil {
		// On error tear down the just-minted session so we do not leave a
		// stranded row in auth_sessions. Best-effort: a DB failure here is
		// covered on the next call to GetUserBySession (session_version
		// mismatch) and ultimately by the periodic janitor.
		_ = h.store.DeleteAuthSession(r.Context(), newToken)
		// Distinguish "you typed the wrong current password" (re-auth, 401)
		// from "your new password is too weak" (400) and other store
		// failures (500). The 401 path is what the SPA shows as a re-auth
		// prompt; 400 surfaces a field-level validation message.
		if errors.Is(err, ErrCurrentPasswordMismatch) {
			writeError(w, http.StatusUnauthorized, err)
			return
		}
		if errors.Is(err, ErrWeakPassword) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// ChangeUserPassword counts the *new* token as a "revoked other"
	// because the SQL `DELETE WHERE id <> preserve` is evaluated against
	// the auth_sessions snapshot that includes the new token. The new
	// token is itself preserved (excluded from the DELETE) but other rows
	// minted by the same userID — including the OLD cookie the caller
	// arrived with — are removed. Subtract 1 only when the caller had a
	// pre-existing session that was actually revoked.
	if cookie, cerr := r.Cookie(authCookieName); cerr == nil && cookie.Value != "" && cookie.Value != newToken && revoked > 0 {
		// The caller's old cookie was one of the revoked rows; do not
		// count it against "other devices" since rotating the caller's
		// own session is internal bookkeeping, not a foreign session.
		revoked--
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    newToken,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(pwChangeTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	writeAudit(r.Context(), h.store, user.Username, "auth.password_change", "user", strconv.FormatInt(user.ID, 10), map[string]any{"sessions_revoked": revoked})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sessions_revoked": revoked})
}
