package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// TestPasswordChangeReportsSessionsRevoked extends the existing
// TestPasswordChangeRevokesOtherSessions coverage by asserting the JSON
// response body includes `sessions_revoked` and that the count equals the
// number of *other* devices that were forced to re-authenticate.
//
// Setup: log in as the same user 3 times (sessions A, B, C). Change the
// password from session B. Expect:
//   - 200 OK with body {"ok":true,"sessions_revoked":2}
//   - session B's cookie is rotated to a new auth token (still valid)
//   - sessions A and C return 401 on subsequent /api/me requests.
func TestPasswordChangeReportsSessionsRevoked(t *testing.T) {
	api := newAPITestServer(t)

	sessionA := api.login(t, "admin", "adminpass1234")
	sessionB := api.login(t, "admin", "adminpass1234")
	sessionC := api.login(t, "admin", "adminpass1234")

	body, err := json.Marshal(map[string]string{
		"current_password": "adminpass1234",
		"new_password":     "anotherStrongP4ss!",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPut, api.server.URL+"/api/me/password", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: sessionB.auth})
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: sessionB.csrf})
	req.Header.Set(csrfHeaderName, sessionB.csrf)

	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("status=%d want=200; body=%s", res.StatusCode, raw)
	}

	var payload struct {
		OK              bool `json:"ok"`
		SessionsRevoked *int `json:"sessions_revoked"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !payload.OK {
		t.Fatalf("ok=false in response payload")
	}
	if payload.SessionsRevoked == nil {
		t.Fatalf("sessions_revoked field missing from response (W1-3 contract)")
	}
	// The caller's old cookie is excluded from the count by handlePasswordChange,
	// so with 3 sessions (A, B-self, C) we expect 2 *other* devices revoked.
	if *payload.SessionsRevoked != 2 {
		t.Fatalf("sessions_revoked=%d want=2 (sessions A and C)", *payload.SessionsRevoked)
	}

	// Pull the rotated auth cookie that handlePasswordChange minted.
	var rotatedAuth string
	for _, c := range res.Cookies() {
		if c.Name == authCookieName && c.Value != "" {
			rotatedAuth = c.Value
		}
	}
	if rotatedAuth == "" {
		t.Fatalf("expected rotated auth cookie in response")
	}
	if rotatedAuth == sessionB.auth {
		t.Fatalf("auth cookie was not rotated; old token still in use")
	}

	checkAuth := func(label, token string) int {
		t.Helper()
		r, err := http.NewRequest(http.MethodGet, api.server.URL+"/api/me", nil)
		if err != nil {
			t.Fatalf("NewRequest %s: %v", label, err)
		}
		r.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
		resp, err := api.client.Do(r)
		if err != nil {
			t.Fatalf("Do %s: %v", label, err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if got := checkAuth("rotated", rotatedAuth); got != http.StatusOK {
		t.Fatalf("rotated session should still work, got %d", got)
	}
	if got := checkAuth("A", sessionA.auth); got != http.StatusUnauthorized {
		t.Fatalf("session A should be revoked, got %d", got)
	}
	if got := checkAuth("C", sessionC.auth); got != http.StatusUnauthorized {
		t.Fatalf("session C should be revoked, got %d", got)
	}
	// The original B cookie pre-rotation must no longer authenticate.
	if got := checkAuth("B-old", sessionB.auth); got != http.StatusUnauthorized {
		t.Fatalf("old session B token should be revoked, got %d", got)
	}
}

// TestPasswordChangeWrongCurrentPasswordReturns401 asserts the re-auth gate:
// supplying the wrong current_password returns 401, not 400, so the SPA can
// distinguish "you typed your current password wrong" from "your new
// password is too weak" and prompt accordingly. Also asserts no session
// rotation happens on the failed path.
func TestPasswordChangeWrongCurrentPasswordReturns401(t *testing.T) {
	api := newAPITestServer(t)
	session := api.login(t, "admin", "adminpass1234")

	body, _ := json.Marshal(map[string]string{
		"current_password": "definitely-not-it",
		"new_password":     "newStrongP4ssWord!",
	})
	req, err := http.NewRequest(http.MethodPut, api.server.URL+"/api/me/password", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: session.auth})
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: session.csrf})
	req.Header.Set(csrfHeaderName, session.csrf)
	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want=401 (re-auth gate)", res.StatusCode)
	}
	// Original session must still authenticate after the failed change.
	r, err := http.NewRequest(http.MethodGet, api.server.URL+"/api/me", nil)
	if err != nil {
		t.Fatalf("NewRequest /api/me: %v", err)
	}
	r.AddCookie(&http.Cookie{Name: authCookieName, Value: session.auth})
	resp, err := api.client.Do(r)
	if err != nil {
		t.Fatalf("Do /api/me: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session lost on failed password change: status=%d want=200", resp.StatusCode)
	}
}
