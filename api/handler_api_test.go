package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type apiTestServer struct {
	store  *Store
	server *httptest.Server
	client *http.Client
}

func newAPITestServer(t *testing.T) apiTestServer {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "api.db")
	s, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	seedQuestionData(t, s)
	h := newHandler(testConfig(dbPath), s, nil)
	mux := http.NewServeMux()
	h.routes(mux)
	ts := httptest.NewServer(mux)
	t.Cleanup(func() {
		ts.Close()
		_ = s.Close()
	})
	return apiTestServer{store: s, server: ts, client: ts.Client()}
}

type sessionTokens struct {
	auth string
	csrf string
}

func (a apiTestServer) login(t *testing.T, username, password string) sessionTokens {
	t.Helper()
	data, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		t.Fatalf("Marshal login: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, a.server.URL+"/login", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("NewRequest login: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := a.client.Do(req)
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login status=%d", res.StatusCode)
	}
	var tokens sessionTokens
	for _, c := range res.Cookies() {
		switch c.Name {
		case authCookieName:
			tokens.auth = c.Value
		case csrfCookieName:
			tokens.csrf = c.Value
		}
	}
	if tokens.auth == "" {
		t.Fatalf("auth cookie not set")
	}
	if tokens.csrf == "" {
		t.Fatalf("csrf cookie not set")
	}
	return tokens
}

func (a apiTestServer) requestJSON(t *testing.T, method, path string, session sessionTokens, body any, out any) int {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("Marshal body: %v", err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, a.server.URL+path, reader)
	if err != nil {
		t.Fatalf("NewRequest %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if session.auth != "" {
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: session.auth})
	}
	if session.csrf != "" {
		req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: session.csrf})
		switch method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			req.Header.Set(csrfHeaderName, session.csrf)
		}
	}
	res, err := a.client.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("Decode %s %s status=%d: %v", method, path, res.StatusCode, err)
		}
	}
	return res.StatusCode
}

func TestHealthAPIIncludesCodexConnectionStatus(t *testing.T) {
	api := newAPITestServer(t)
	var health map[string]any
	status := api.requestJSON(t, http.MethodGet, "/health", sessionTokens{}, nil, &health)
	if status != http.StatusOK {
		t.Fatalf("health status=%d", status)
	}
	if health["codex_model"] != "test-codex" {
		t.Fatalf("codex_model missing: %#v", health)
	}
	if health["codex_reasoning_effort"] != "xhigh" {
		t.Fatalf("codex_reasoning_effort missing: %#v", health)
	}
	if _, ok := health["codex_available"].(bool); !ok {
		t.Fatalf("codex_available bool missing: %#v", health)
	}
	if _, ok := health["codex_timeout_secs"].(float64); !ok {
		t.Fatalf("codex_timeout_secs number missing: %#v", health)
	}
	if _, ok := health["codex_path"].(string); !ok {
		t.Fatalf("codex_path string missing: %#v", health)
	}
}

func TestAdminGroupRepositoryBranchAccessAPI(t *testing.T) {
	api := newAPITestServer(t)
	session := api.login(t, "admin", "adminpass1234")

	var repos []AzureRepository
	if status := api.requestJSON(t, http.MethodGet, "/admin/api/repositories", session, nil, &repos); status != http.StatusOK {
		t.Fatalf("repositories status=%d", status)
	}
	if len(repos) < 2 {
		t.Fatalf("expected seeded repositories")
	}

	var groups []UserGroup
	if status := api.requestJSON(t, http.MethodGet, "/admin/api/groups", session, nil, &groups); status != http.StatusOK {
		t.Fatalf("groups status=%d", status)
	}
	if len(groups) == 0 {
		t.Fatalf("expected seeded group")
	}

	var updated UserGroup
	status := api.requestJSON(t, http.MethodPut, "/admin/api/groups/"+itoa(groups[0].ID)+"/repository-branches", session, map[string]any{
		"accesses": []map[string]any{{"repository_id": repos[0].ID, "branch_name": "release/1.0"}},
	}, &updated)
	if status != http.StatusOK {
		t.Fatalf("put group repository branches status=%d", status)
	}
	if updated.BranchAccessCount != 1 || len(updated.BranchAccesses) != 1 || updated.BranchAccesses[0].BranchName != "release/1.0" {
		t.Fatalf("unexpected updated group: %#v", updated)
	}
}

func TestQuestionAnswerScopeMessagesAreDiagnostic(t *testing.T) {
	refs := []RepositoryRef{
		{Repository: AzureRepository{ProjectName: "RepoQ", Name: "RepoQ", DefaultBranch: "release/1.0.0.1"}, BranchName: "release/1.0.0.1"},
	}
	if got := selectedBranchLabel(refs); got != "release/1.0.0.1" {
		t.Fatalf("selectedBranchLabel=%q", got)
	}
	if got := selectedRepositoryScopeLabel(refs); got != "RepoQ / RepoQ" {
		t.Fatalf("selectedRepositoryScopeLabel=%q", got)
	}
	answer := noSourcesAnswer(selectedBranchLabel(refs), selectedRepositoryScopeLabel(refs), len(refs))
	for _, want := range []string{"release/1.0.0.1", "RepoQ / RepoQ", "저장소 1개", "Azure Repos Code Search 결과가 0건"} {
		if !strings.Contains(answer, want) {
			t.Fatalf("answer should contain %q: %s", want, answer)
		}
	}
}

func TestQuestionAccessAPIHandlesEmptyAccessAsArrays(t *testing.T) {
	api := newAPITestServer(t)
	_, err := api.store.CreateUser(context.Background(), "noaccess", "No Access", "passpass1234", "user")
	if err != nil {
		t.Fatalf("CreateUser noaccess: %v", err)
	}
	session := api.login(t, "noaccess", "passpass1234")
	var raw map[string]json.RawMessage
	status := api.requestJSON(t, http.MethodGet, "/api/question-access", session, nil, &raw)
	if status != http.StatusOK {
		t.Fatalf("question-access status=%d", status)
	}
	projectsRaw, ok := raw["projects"]
	if !ok || !strings.HasPrefix(string(projectsRaw), "[") {
		t.Fatalf("projects should be a JSON array, got %s", string(projectsRaw))
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
