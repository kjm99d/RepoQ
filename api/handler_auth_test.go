package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestLoginFailures asserts that POST /login returns the right HTTP status
// for every malformed / unauthenticated case. Each row also sanity-checks the
// JSON error body so a future refactor can't silently swap a JSON 401 for an
// HTML 200 page.
func TestLoginFailures(t *testing.T) {
	api := newAPITestServer(t)

	// Disable a fresh user so we can verify the inactive-user path.
	ctx := context.Background()
	disabled, err := api.store.CreateUser(ctx, "disabled-user", "Disabled", "disabledpw1234", "user")
	if err != nil {
		t.Fatalf("CreateUser disabled: %v", err)
	}
	if err := api.store.gdb.Exec("UPDATE users SET active = 0 WHERE id = ?", disabled.ID).Error; err != nil {
		t.Fatalf("disable user: %v", err)
	}

	cases := []struct {
		name        string
		body        string
		contentType string
		formBody    string
		wantStatus  int
		wantErrSub  string
	}{
		{
			name:        "missing username",
			body:        `{"password":"adminpass1234"}`,
			contentType: "application/json",
			wantStatus:  http.StatusUnauthorized,
			wantErrSub:  "invalid",
		},
		{
			name:        "missing password",
			body:        `{"username":"admin"}`,
			contentType: "application/json",
			wantStatus:  http.StatusUnauthorized,
			wantErrSub:  "invalid",
		},
		{
			name:        "wrong password",
			body:        `{"username":"admin","password":"definitely-not-it"}`,
			contentType: "application/json",
			wantStatus:  http.StatusUnauthorized,
			wantErrSub:  "invalid",
		},
		{
			name:        "unknown username (timing-safe)",
			body:        `{"username":"ghost","password":"whatever"}`,
			contentType: "application/json",
			wantStatus:  http.StatusUnauthorized,
			wantErrSub:  "invalid",
		},
		{
			name:        "disabled user (Active=0)",
			body:        `{"username":"disabled-user","password":"disabledpw1234"}`,
			contentType: "application/json",
			wantStatus:  http.StatusUnauthorized,
			wantErrSub:  "invalid",
		},
		{
			name:        "malformed JSON",
			body:        `{"username":`,
			contentType: "application/json",
			wantStatus:  http.StatusBadRequest,
		},
		{
			// Form-encoded login is the legacy path; today the handler treats
			// any non-JSON body as form-values. Empty form means empty
			// credentials, which the auth path treats as "invalid".
			name:        "form body with no fields",
			contentType: "application/x-www-form-urlencoded",
			formBody:    "",
			wantStatus:  http.StatusUnauthorized,
		},
		{
			name:        "form body with valid creds works without JSON Content-Type",
			contentType: "application/x-www-form-urlencoded",
			formBody:    "username=admin&password=adminpass1234",
			wantStatus:  http.StatusOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body io.Reader
			if tc.formBody != "" {
				body = strings.NewReader(tc.formBody)
			} else if tc.body != "" {
				body = strings.NewReader(tc.body)
			}
			req, err := http.NewRequest(http.MethodPost, api.server.URL+"/login", body)
			if err != nil {
				t.Fatalf("NewRequest: %v", err)
			}
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			res, err := api.client.Do(req)
			if err != nil {
				t.Fatalf("Do: %v", err)
			}
			t.Cleanup(func() { _ = res.Body.Close() })
			if res.StatusCode != tc.wantStatus {
				raw, _ := io.ReadAll(res.Body)
				t.Fatalf("status=%d want=%d body=%s", res.StatusCode, tc.wantStatus, raw)
			}
			if tc.wantErrSub != "" {
				var payload map[string]string
				if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
					t.Fatalf("decode error body: %v", err)
				}
				if !strings.Contains(strings.ToLower(payload["error"]), tc.wantErrSub) {
					t.Fatalf("error body=%q does not contain %q", payload["error"], tc.wantErrSub)
				}
			}
		})
	}
}

// TestLoginRejectsOversizedBody confirms maxJSONBodyBytes (1 MiB) is enforced
// on /login. The handler wraps r.Body with http.MaxBytesReader, so a body just
// above the cap should fail with 400 from the JSON decoder.
func TestLoginRejectsOversizedBody(t *testing.T) {
	api := newAPITestServer(t)
	huge := strings.Repeat("a", maxJSONBodyBytes+1024)
	body := `{"username":"admin","password":"` + huge + `"}`
	req, err := http.NewRequest(http.MethodPost, api.server.URL+"/login", strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d want=400 (MaxBytesReader trip)", res.StatusCode)
	}
}

// TestRequireAuthAndRequireAdmin walks the auth-middleware decision tree:
// no cookie / expired cookie / non-admin / admin against routes from each
// protection family. The expired-cookie row directly UPDATEs auth_sessions to
// backdate expires_at, which is the only way to test the SQL "expires_at > now"
// branch without sleeping for hours.
func TestRequireAuthAndRequireAdmin(t *testing.T) {
	api := newAPITestServer(t)
	ctx := context.Background()

	if _, err := api.store.CreateUser(ctx, "viewer", "Viewer", "viewerpw1234", "user"); err != nil {
		t.Fatalf("CreateUser viewer: %v", err)
	}

	adminSession := api.login(t, "admin", "adminpass1234")
	userSession := api.login(t, "viewer", "viewerpw1234")

	// Manually expire userSession's auth cookie by backdating the row.
	expiredToken := userSession.auth
	if err := api.store.gdb.Exec(
		"UPDATE auth_sessions SET expires_at = ? WHERE id = ?",
		time.Now().UTC().Add(-time.Hour),
		expiredToken,
	).Error; err != nil {
		t.Fatalf("backdate session: %v", err)
	}
	// Re-login as viewer for the "valid non-admin" cases (we burned that
	// session above).
	freshUserSession := api.login(t, "viewer", "viewerpw1234")

	// Routes representative of each family. /api/me is requireAuth-only;
	// /admin/api/users is requireAdmin.
	type wantStatus int
	cases := []struct {
		name       string
		method     string
		path       string
		session    sessionTokens
		wantStatus int
	}{
		{
			name:       "no cookie on /api/me -> 401 JSON",
			method:     http.MethodGet,
			path:       "/api/me",
			session:    sessionTokens{},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "expired cookie on /api/me -> 401",
			method:     http.MethodGet,
			path:       "/api/me",
			session:    sessionTokens{auth: expiredToken},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "no cookie on /admin/api/users -> 401",
			method:     http.MethodGet,
			path:       "/admin/api/users",
			session:    sessionTokens{},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "expired cookie on /admin/api/users -> 401",
			method:     http.MethodGet,
			path:       "/admin/api/users",
			session:    sessionTokens{auth: expiredToken},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "valid non-admin cookie on /api/me -> 200",
			method:     http.MethodGet,
			path:       "/api/me",
			session:    freshUserSession,
			wantStatus: http.StatusOK,
		},
		{
			name:       "valid non-admin cookie on /admin/api/users -> 403",
			method:     http.MethodGet,
			path:       "/admin/api/users",
			session:    freshUserSession,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "valid non-admin cookie on /admin/api/groups -> 403",
			method:     http.MethodGet,
			path:       "/admin/api/groups",
			session:    freshUserSession,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "valid admin cookie on /admin/api/users -> 200",
			method:     http.MethodGet,
			path:       "/admin/api/users",
			session:    adminSession,
			wantStatus: http.StatusOK,
		},
		{
			name:       "valid admin cookie on /admin/api/groups -> 200",
			method:     http.MethodGet,
			path:       "/admin/api/groups",
			session:    adminSession,
			wantStatus: http.StatusOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, api.server.URL+tc.path, nil)
			if err != nil {
				t.Fatalf("NewRequest: %v", err)
			}
			if tc.session.auth != "" {
				req.AddCookie(&http.Cookie{Name: authCookieName, Value: tc.session.auth})
			}
			if tc.session.csrf != "" {
				req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: tc.session.csrf})
			}
			res, err := api.client.Do(req)
			if err != nil {
				t.Fatalf("Do: %v", err)
			}
			t.Cleanup(func() { _ = res.Body.Close() })
			if res.StatusCode != tc.wantStatus {
				raw, _ := io.ReadAll(res.Body)
				t.Fatalf("status=%d want=%d body=%s", res.StatusCode, tc.wantStatus, raw)
			}
		})
	}
}

// TestRequireAuthRedirectsHTMLClients confirms wantsJSON-aware behaviour:
// a non-JSON, non-API path (the SPA root /) without a cookie redirects to
// /login (302) rather than returning JSON 401. This matches the path-prefix
// rule in handler_helpers.go.
func TestRequireAuthRedirectsHTMLClients(t *testing.T) {
	api := newAPITestServer(t)
	req, err := http.NewRequest(http.MethodGet, api.server.URL+"/", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	// Don't follow redirects so we can observe the 302.
	noRedirect := *api.client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := noRedirect.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("status=%d want=302; body=%s", res.StatusCode, raw)
	}
	if got := res.Header.Get("Location"); got != "/login" {
		t.Fatalf("Location=%q want=/login", got)
	}
}

// TestRequireAuthAPIPathReturnsJSON401 verifies the wantsJSON path-prefix rule:
// /api/* always returns JSON 401 on missing cookie, never a redirect, even
// when the client sends Accept: text/html.
func TestRequireAuthAPIPathReturnsJSON401(t *testing.T) {
	api := newAPITestServer(t)
	req, err := http.NewRequest(http.MethodGet, api.server.URL+"/api/me", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Accept", "text/html")
	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want=401", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type=%q want json", ct)
	}
}
