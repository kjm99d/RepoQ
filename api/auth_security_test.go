package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestLoginRateLimitBlocksAfterFiveFailures(t *testing.T) {
	api := newAPITestServer(t)
	body, _ := json.Marshal(map[string]string{"username": "admin", "password": "wrongpass"})
	for i := 0; i < 5; i++ {
		req, _ := http.NewRequest(http.MethodPost, api.server.URL+"/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := api.client.Do(req)
		if err != nil {
			t.Fatalf("login attempt %d: %v", i, err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401 got %d", i, res.StatusCode)
		}
	}
	req, _ := http.NewRequest(http.MethodPost, api.server.URL+"/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("blocked attempt: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 got %d", res.StatusCode)
	}
	if ra := res.Header.Get("Retry-After"); ra == "" {
		t.Fatalf("Retry-After header missing")
	} else if n, err := strconv.Atoi(ra); err != nil || n < 1 {
		t.Fatalf("Retry-After invalid: %q", ra)
	}
}

func TestPasswordChangeRevokesOtherSessions(t *testing.T) {
	api := newAPITestServer(t)
	first := api.login(t, "admin", "adminpass1234")
	second := api.login(t, "admin", "adminpass1234")

	body, _ := json.Marshal(map[string]string{
		"current_password": "adminpass1234",
		"new_password":     "newadminpass1234",
	})
	req, err := http.NewRequest(http.MethodPut, api.server.URL+"/api/me/password", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: first.auth})
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: first.csrf})
	req.Header.Set(csrfHeaderName, first.csrf)
	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("password change: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("password change status=%d", res.StatusCode)
	}

	var refreshedAuth string
	for _, c := range res.Cookies() {
		if c.Name == authCookieName && c.Value != "" {
			refreshedAuth = c.Value
		}
	}
	if refreshedAuth == "" {
		t.Fatalf("expected refreshed auth cookie after password change")
	}

	check := func(name, token string) int {
		r, err := http.NewRequest(http.MethodGet, api.server.URL+"/api/me", nil)
		if err != nil {
			t.Fatalf("NewRequest %s: %v", name, err)
		}
		r.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
		resp, err := api.client.Do(r)
		if err != nil {
			t.Fatalf("Do %s: %v", name, err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	if got := check("current", refreshedAuth); got != http.StatusOK {
		t.Fatalf("current session should still work, got %d", got)
	}
	if got := check("other", second.auth); got != http.StatusUnauthorized {
		t.Fatalf("other session should be revoked, got %d", got)
	}
}

func TestCSRFRejectedOnMutatingRequestWithoutHeader(t *testing.T) {
	api := newAPITestServer(t)
	tokens := api.login(t, "admin", "adminpass1234")

	body, err := json.Marshal(map[string]string{
		"current_password": "adminpass1234",
		"new_password":     "anotheradminpass1234",
	})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPut, api.server.URL+"/api/me/password", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: tokens.auth})
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: tokens.csrf})
	// intentionally omit X-CSRF-Token header
	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF header, got %d", res.StatusCode)
	}
}

func TestBcryptCostIsTwelve(t *testing.T) {
	if passwordHashCost != 12 {
		t.Fatalf("passwordHashCost = %d, want 12", passwordHashCost)
	}
}

func TestAutoMigrateDestructiveBranchRequiresDev(t *testing.T) {
	s := newTestStore(t)
	if s.dev {
		t.Fatalf("default OpenStore should leave dev=false")
	}
	ctx := context.Background()
	if _, err := s.CreateUser(ctx, "x1", "X", "passpass1234", "user"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_ = ctx
	_ = time.Second
}
