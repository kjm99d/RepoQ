package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseIDPath(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		prefix   string
		wantID   int64
		wantTail string
		wantErr  error
	}{
		{
			name:     "id only",
			path:     "/admin/api/users/42",
			prefix:   "/admin/api/users/",
			wantID:   42,
			wantTail: "",
			wantErr:  nil,
		},
		{
			name:     "id with sub-resource",
			path:     "/admin/api/users/42/groups",
			prefix:   "/admin/api/users/",
			wantID:   42,
			wantTail: "/groups",
			wantErr:  nil,
		},
		{
			name:    "missing id (just prefix)",
			path:    "/admin/api/users/",
			prefix:  "/admin/api/users/",
			wantErr: ErrPathMissingID,
		},
		{
			name:    "missing prefix entirely",
			path:    "/different/path/42",
			prefix:  "/admin/api/users/",
			wantErr: ErrPathMissingID,
		},
		{
			name:    "non-int segment",
			path:    "/admin/api/users/abc",
			prefix:  "/admin/api/users/",
			wantErr: ErrPathMalformedID,
		},
		{
			name:    "non-int segment with tail",
			path:    "/admin/api/users/notanid/groups",
			prefix:  "/admin/api/users/",
			wantErr: ErrPathMalformedID,
		},
		{
			name:    "negative id is valid (parses)",
			path:    "/admin/api/users/-5",
			prefix:  "/admin/api/users/",
			wantID:  -5,
			wantErr: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, tail, err := parseIDPath(tc.path, tc.prefix)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err=%v want=%v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if id != tc.wantID {
				t.Fatalf("id=%d want=%d", id, tc.wantID)
			}
			if tail != tc.wantTail {
				t.Fatalf("tail=%q want=%q", tail, tc.wantTail)
			}
		})
	}
}

// TestParseIDPathHTTPMapping documents the 400/404 contract that handlers rely
// on: malformed id → 400, missing id (or wrong prefix) → 404. If you change
// writePathIDError, this is the test that breaks.
func TestParseIDPathHTTPMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"missing", ErrPathMissingID, http.StatusNotFound},
		{"malformed", ErrPathMalformedID, http.StatusBadRequest},
		{"unexpected", errors.New("boom"), http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/some/path", nil)
			writePathIDError(rec, req, tc.err)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d want=%d body=%q", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestParseNonNegativeInt(t *testing.T) {
	cases := []struct {
		raw     string
		want    int
		wantErr bool
	}{
		{"", 0, false},
		{"0", 0, false},
		{"50", 50, false},
		{"-1", 0, true},
		{"abc", 0, true},
		{"3.5", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := parseNonNegativeInt(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got=%d want=%d", got, tc.want)
			}
		})
	}
}

// TestHandleRunsAPIBadInput exercises Atoi validation: a non-numeric or
// negative limit must produce 400, not silently coerce to default 0.
func TestHandleRunsAPIBadInput(t *testing.T) {
	api := newAPITestServer(t)
	session := api.login(t, "admin", "adminpass1234")

	cases := []struct {
		name  string
		query string
		path  string
	}{
		{"runs limit non-numeric", "limit=abc", "/api/logs"},
		{"runs limit negative", "limit=-5", "/api/logs"},
		{"runs page limit non-numeric", "limit=xyz", "/admin/api/runs"},
		{"runs page offset negative", "offset=-1", "/admin/api/runs"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := api.requestJSON(t, http.MethodGet, tc.path+"?"+tc.query, session, nil, nil)
			if status != http.StatusBadRequest {
				t.Fatalf("status=%d want=400", status)
			}
		})
	}
}

// TestHandleRunsAPIValidLimit confirms a well-formed numeric limit still works
// end-to-end after the validation refactor.
func TestHandleRunsAPIValidLimit(t *testing.T) {
	api := newAPITestServer(t)
	session := api.login(t, "admin", "adminpass1234")
	var runs []QARun
	status := api.requestJSON(t, http.MethodGet, "/api/logs?limit=10", session, nil, &runs)
	if status != http.StatusOK {
		t.Fatalf("status=%d want=200", status)
	}
}

// TestHandlePathID400vs404 verifies the 400/404 distinction at the HTTP layer
// for parseIDPath callsites: malformed id returns 400, malformed-or-missing
// returns 404 only when the segment is missing.
func TestHandlePathID400vs404(t *testing.T) {
	api := newAPITestServer(t)
	session := api.login(t, "admin", "adminpass1234")

	cases := []struct {
		name       string
		method     string
		path       string
		body       any
		wantStatus int
	}{
		{
			name:       "groups patch malformed id -> 400",
			method:     http.MethodPatch,
			path:       "/admin/api/groups/notanid",
			body:       map[string]any{"name": "x"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "groups delete malformed id -> 400",
			method:     http.MethodDelete,
			path:       "/admin/api/groups/notanid",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "users groups put malformed id -> 400",
			method:     http.MethodPut,
			path:       "/admin/api/users/notanid/groups",
			body:       map[string]any{"group_ids": []int64{}},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "repositories patch malformed id -> 400",
			method:     http.MethodPatch,
			path:       "/admin/api/repositories/notanid",
			body:       map[string]any{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "repositories branches malformed id -> 400",
			method:     http.MethodGet,
			path:       "/admin/api/repositories/notanid/branches",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "feedback malformed id -> 400",
			method:     http.MethodPatch,
			path:       "/api/runs/notanid/feedback",
			body:       map[string]any{"rating": 5},
			wantStatus: http.StatusBadRequest,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := api.requestJSON(t, tc.method, tc.path, session, tc.body, nil)
			if status != tc.wantStatus {
				t.Fatalf("status=%d want=%d", status, tc.wantStatus)
			}
		})
	}
}

// TestRealIPHeaderBlindByDefault asserts the header-blind contract: when no
// trusted proxies are configured, X-Forwarded-For and X-Real-IP are ignored
// regardless of who sends them. This is the spoofing-mitigation core.
func TestRealIPHeaderBlindByDefault(t *testing.T) {
	h := &handler{cfg: AppConfig{}}
	cases := []struct {
		name   string
		remote string
		xff    string
		xri    string
		want   string
	}{
		{"plain remote, no headers", "10.0.0.1:1234", "", "", "10.0.0.1"},
		{"xff ignored when no trusted proxies", "10.0.0.1:1234", "203.0.113.5", "", "10.0.0.1"},
		{"xri ignored when no trusted proxies", "10.0.0.1:1234", "", "203.0.113.7", "10.0.0.1"},
		{"both ignored", "10.0.0.1:1234", "203.0.113.5", "203.0.113.7", "10.0.0.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.xri != "" {
				req.Header.Set("X-Real-IP", tc.xri)
			}
			got := h.realIP(req)
			if got != tc.want {
				t.Fatalf("realIP=%q want=%q", got, tc.want)
			}
		})
	}
}

// TestRealIPTrustsConfiguredProxies asserts that XFF/XRI is honoured when the
// immediate RemoteAddr matches a configured trusted-proxy CIDR.
func TestRealIPTrustsConfiguredProxies(t *testing.T) {
	h := &handler{cfg: AppConfig{TrustedProxies: []string{"10.0.0.0/8", "127.0.0.1/32"}}}
	cases := []struct {
		name   string
		remote string
		xff    string
		xri    string
		want   string
	}{
		{
			name:   "trusted proxy, xff first hop",
			remote: "10.1.2.3:1234",
			xff:    "203.0.113.5, 10.1.2.3",
			want:   "203.0.113.5",
		},
		{
			name:   "trusted proxy, xri",
			remote: "127.0.0.1:1234",
			xri:    "203.0.113.7",
			want:   "203.0.113.7",
		},
		{
			name:   "untrusted source, xff ignored",
			remote: "203.0.113.99:1234",
			xff:    "203.0.113.5",
			want:   "203.0.113.99",
		},
		{
			name:   "trusted but xff empty falls back to remote",
			remote: "10.1.2.3:1234",
			xff:    "",
			want:   "10.1.2.3",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.xri != "" {
				req.Header.Set("X-Real-IP", tc.xri)
			}
			got := h.realIP(req)
			if got != tc.want {
				t.Fatalf("realIP=%q want=%q", got, tc.want)
			}
		})
	}
}

// TestRealIPInvalidCIDRSkipped confirms an unparseable CIDR is silently skipped
// (we do not panic) so a misconfigured AppConfig.TrustedProxies entry just
// means "trust no one" rather than crashing the server.
func TestRealIPInvalidCIDRSkipped(t *testing.T) {
	h := &handler{cfg: AppConfig{TrustedProxies: []string{"not-a-cidr", "10.0.0.0/8"}}}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.5:9000"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	if got := h.realIP(req); got != "203.0.113.5" {
		t.Fatalf("realIP=%q want=203.0.113.5 (good CIDR after bad one)", got)
	}
}

// TestRealIPLegacyFunc verifies the package-level realIP() helper used by
// callers without a handler reference returns the remote host only.
func TestRealIPLegacyFunc(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.1:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	if got := realIP(req); got != "192.168.1.1" {
		t.Fatalf("realIP=%q want=192.168.1.1 (legacy must be header-blind)", got)
	}
}

// TestRealIPMultiHopXFF checks the leftmost-wins rule on a trusted proxy
// chain. XFF prepends each new hop, so the original client is always first.
func TestRealIPMultiHopXFF(t *testing.T) {
	h := &handler{cfg: AppConfig{TrustedProxies: []string{"10.0.0.0/8"}}}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.5.5.5:1234"
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2, 10.5.5.5")
	if got := h.realIP(req); got != "1.1.1.1" {
		t.Fatalf("realIP=%q want=1.1.1.1 (leftmost XFF)", got)
	}
}

// TestRealIPMalformedXFFFallback pins the current behaviour: a malformed XFF
// token still surfaces as the "client" because realIP returns the first
// non-empty XFF entry verbatim. Callers must validate before using the value
// for security decisions; this test guards against an accidental change to
// the contract.
func TestRealIPMalformedXFFFallback(t *testing.T) {
	h := &handler{cfg: AppConfig{TrustedProxies: []string{"10.0.0.0/8"}}}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.5.5.5:1234"
	req.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := h.realIP(req); got != "not-an-ip" {
		t.Fatalf("realIP=%q want=%q (current contract: first XFF token verbatim)", got, "not-an-ip")
	}
}

// TestRealIPRemoteAddrWithoutPort covers Unix-socket / non-TCP transports
// where r.RemoteAddr lacks host:port. The fallback must still return a
// usable identifier rather than emptying.
func TestRealIPRemoteAddrWithoutPort(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "/var/run/repoq.sock"
	if got := realIP(req); got != "/var/run/repoq.sock" {
		t.Fatalf("realIP=%q want=/var/run/repoq.sock (passthrough)", got)
	}
}

// TestRealIPMultipleTrustedHops verifies the request can come from a chain
// of trusted proxies (e.g. ELB → nginx → app) and still expose the original
// client. We only check the immediate remote against the trusted list; once
// trusted, the leftmost XFF wins regardless of whether intermediaries are
// also in the trusted list.
func TestRealIPMultipleTrustedHops(t *testing.T) {
	h := &handler{cfg: AppConfig{TrustedProxies: []string{"10.0.0.0/8", "192.168.0.0/16"}}}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.10:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.99, 10.0.0.5, 192.168.1.10")
	if got := h.realIP(req); got != "203.0.113.99" {
		t.Fatalf("realIP=%q want=203.0.113.99 (deep proxy chain)", got)
	}
}
