package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AzureDevOpsClient talks to Azure DevOps Services or Server REST APIs.
// All requests are context-bounded; doWithRetry honours ctx cancellation, so
// no per-client http.Client.Timeout is configured.
type AzureDevOpsClient struct {
	org string
	pat string
	// baseURL overrides the default https://dev.azure.com host. When empty
	// the public-cloud host is used; on-prem Azure DevOps Server installs
	// can supply e.g. https://tfs.example.com/tfs/{collection}.
	baseURL      string
	searchHost   string
	client       *http.Client
	maxListPages int
}

// WithMaxListPages sets the maximum number of pages fetched in list loops.
// Zero means use DefaultMaxListPages.
func (c *AzureDevOpsClient) WithMaxListPages(n int) *AzureDevOpsClient {
	c.maxListPages = n
	return c
}

func (c *AzureDevOpsClient) maxListPagesOrDefault() int {
	if c.maxListPages > 0 {
		return c.maxListPages
	}
	return DefaultMaxListPages
}

// NewAzureDevOpsClient returns a client configured with the given organization
// and PAT. Per-call deadlines come from the caller's context, not a global
// http.Client.Timeout, so cancellations propagate cleanly.
func NewAzureDevOpsClient(org, pat string) *AzureDevOpsClient {
	return &AzureDevOpsClient{
		org:    strings.TrimSpace(org),
		pat:    strings.TrimSpace(pat),
		client: &http.Client{},
	}
}

// WithBaseURL returns the same client configured to talk to a non-default
// Azure DevOps host. The returned URL is trimmed of any trailing slash so
// callers can append `/_apis/...` directly.
func (c *AzureDevOpsClient) WithBaseURL(base string) *AzureDevOpsClient {
	c.baseURL = strings.TrimRight(strings.TrimSpace(base), "/")
	return c
}

func (c *AzureDevOpsClient) hostBase() string {
	if c.baseURL != "" {
		return c.baseURL
	}
	return "https://dev.azure.com"
}

func (c *AzureDevOpsClient) searchHostBase() string {
	if c.searchHost != "" {
		return c.searchHost
	}
	if c.baseURL != "" {
		// On-prem deployments expose code search at the same root host as the
		// REST API; preserve the operator-supplied base unchanged.
		return c.baseURL
	}
	return "https://almsearch.dev.azure.com"
}

func (c *AzureDevOpsClient) ready() error {
	if c.org == "" {
		return fmt.Errorf("Azure DevOps organization is not configured")
	}
	if c.pat == "" {
		return fmt.Errorf("Azure DevOps PAT is not configured")
	}
	return nil
}

func (c *AzureDevOpsClient) do(ctx context.Context, method, rawURL string, body any, out any) error {
	_, err := c.doJSON(ctx, method, rawURL, body, out)
	return err
}

func (c *AzureDevOpsClient) doJSON(ctx context.Context, method, rawURL string, body any, out any) (http.Header, error) {
	if err := c.ready(); err != nil {
		return nil, err
	}
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, r)
	if err != nil {
		return nil, err
	}
	token := base64.StdEncoding.EncodeToString([]byte(":" + c.pat))
	req.Header.Set("Authorization", "Basic "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.doWithRetry(ctx, req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	limited := io.LimitReader(res.Body, azureMaxResponseBytes)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		data, _ := io.ReadAll(limited)
		body := redactAuthHeader(strings.TrimSpace(string(data)))
		return nil, fmt.Errorf("Azure DevOps %s %s failed: %s: %s", method, sanitizeURLForError(rawURL), res.Status, body)
	}
	if out == nil {
		return res.Header.Clone(), nil
	}
	if err := json.NewDecoder(limited).Decode(out); err != nil {
		return nil, fmt.Errorf("decode Azure DevOps response: %w", err)
	}
	return res.Header.Clone(), nil
}

// azureMaxResponseBytes caps the upstream JSON payload buffered/decoded per
// request. The 12 MiB ceiling matches GitHub's default and protects the
// process from runaway responses while still accommodating large project
// catalogs and tree listings.
const azureMaxResponseBytes = 12 * 1024 * 1024

// sanitizeURLForError strips query string and fragment so a PAT-bearing or
// search-text-bearing URL is not echoed to user-visible error messages. The
// host+path is sufficient for diagnosing endpoint failures.
func sanitizeURLForError(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		// On parse failure fall back to the substring before '?' to avoid
		// leaking query parameters even if the URL is otherwise malformed.
		if i := strings.IndexByte(raw, '?'); i >= 0 {
			return raw[:i]
		}
		return raw
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

// authHeaderPattern matches `Authorization: Basic <token>` and
// `Authorization: Bearer <token>` (case-insensitive on the scheme name).
// Azure DevOps occasionally echoes the inbound Authorization header back in
// 401 error bodies, and GitHub Enterprise has been observed to do the same on
// rate-limit responses; in either case the token must never reach the caller.
var authHeaderPattern = regexp.MustCompile(`(?i)(authorization\s*:\s*(?:basic|bearer)\s+)\S+`)

// redactAuthHeader scrubs `Authorization: Basic ...` / `Authorization: Bearer
// ...` occurrences from an upstream response body before it is embedded in a
// user-visible error. The scheme name is preserved (so log readers can still
// tell what kind of auth was attempted) but every token byte is replaced with
// a fixed placeholder.
func redactAuthHeader(s string) string {
	if s == "" {
		return s
	}
	return authHeaderPattern.ReplaceAllString(s, "${1}[REDACTED]")
}

// doWithRetry runs req against the underlying HTTP client with bounded retry:
// 429 honours Retry-After (capped at 30s) for one extra attempt; 5xx uses
// exponential backoff (500ms -> 2s) up to 3 total attempts. Other 4xx and
// transport errors return immediately so callers fail fast on auth issues.
func (c *AzureDevOpsClient) doWithRetry(ctx context.Context, req *http.Request) (*http.Response, error) {
	const maxAttempts = 3
	var lastResp *http.Response
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if lastResp != nil {
				_ = lastResp.Body.Close()
				lastResp = nil
			}
		}
		resp, err := c.client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return resp, nil
		}
		lastResp = resp
		lastErr = fmt.Errorf("upstream status %d", resp.StatusCode)
		wait := backoffDelay(attempt, resp)
		select {
		case <-ctx.Done():
			_ = resp.Body.Close()
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	if lastResp != nil {
		return lastResp, nil
	}
	return nil, lastErr
}

// backoffDelay derives the next sleep interval. 429 honours Retry-After (with
// a 30s ceiling); 5xx falls back to exponential 500ms -> 1s -> 2s.
func backoffDelay(attempt int, resp *http.Response) time.Duration {
	if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
		if ra := strings.TrimSpace(resp.Header.Get("Retry-After")); ra != "" {
			if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
				if secs > 30 {
					secs = 30
				}
				return time.Duration(secs) * time.Second
			}
		}
	}
	switch attempt {
	case 0:
		return 500 * time.Millisecond
	case 1:
		return time.Second
	default:
		return 2 * time.Second
	}
}

func (c *AzureDevOpsClient) ListProjects(ctx context.Context) ([]AzureProject, error) {
	u := fmt.Sprintf("%s/%s/_apis/projects?api-version=7.1", c.hostBase(), url.PathEscape(c.org))
	var res struct {
		Value []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			State      string `json:"state"`
			Visibility string `json:"visibility"`
		} `json:"value"`
	}
	if err := c.do(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	out := make([]AzureProject, 0, len(res.Value))
	for _, p := range res.Value {
		out = append(out, AzureProject{
			AzureProjectID: p.ID,
			Name:           p.Name,
			State:          p.State,
			Visibility:     p.Visibility,
		})
	}
	return out, nil
}

func (c *AzureDevOpsClient) ListRepositories(ctx context.Context, project string) ([]AzureRepository, error) {
	u := fmt.Sprintf("%s/%s/%s/_apis/git/repositories?api-version=7.1",
		c.hostBase(), url.PathEscape(c.org), url.PathEscape(project))
	var res struct {
		Value []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			DefaultBranch string `json:"defaultBranch"`
			WebURL        string `json:"webUrl"`
			IsDisabled    bool   `json:"isDisabled"`
		} `json:"value"`
	}
	if err := c.do(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	out := make([]AzureRepository, 0, len(res.Value))
	for _, r := range res.Value {
		if r.IsDisabled {
			continue
		}
		out = append(out, AzureRepository{
			AzureRepoID:   r.ID,
			Name:          r.Name,
			DefaultBranch: cleanBranch(r.DefaultBranch),
			WebURL:        r.WebURL,
		})
	}
	return out, nil
}

func (c *AzureDevOpsClient) ListBranches(ctx context.Context, project, repoID string) ([]RepositoryBranch, error) {
	const branchPageSize = "1000"
	var out []RepositoryBranch
	seen := map[string]struct{}{}
	continuationToken := ""
	maxPages := c.maxListPagesOrDefault()
	for page := 0; ; page++ {
		if page >= maxPages {
			return nil, fmt.Errorf("Azure DevOps branch list exceeded %d pages for repository %s", maxPages, repoID)
		}
		q := url.Values{}
		q.Set("filter", "heads/")
		q.Set("$top", branchPageSize)
		if continuationToken != "" {
			q.Set("continuationToken", continuationToken)
		}
		q.Set("api-version", "7.1")
		u := fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/refs?%s",
			c.hostBase(), url.PathEscape(c.org), url.PathEscape(project), url.PathEscape(repoID), q.Encode())
		var res struct {
			Value []struct {
				Name     string `json:"name"`
				ObjectID string `json:"objectId"`
			} `json:"value"`
		}
		headers, err := c.doJSON(ctx, http.MethodGet, u, nil, &res)
		if err != nil {
			return nil, err
		}
		for _, b := range res.Value {
			name := cleanBranch(b.Name)
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			out = append(out, RepositoryBranch{Name: name, ObjectID: b.ObjectID})
		}
		next := strings.TrimSpace(headers.Get("x-ms-continuationtoken"))
		if next == "" || next == continuationToken {
			break
		}
		continuationToken = next
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

type CodeSearchResult struct {
	ProjectName string
	RepoName    string
	RepoID      string
	Path        string
	FileName    string
	Branch      string
}

type GitItem struct {
	Path     string
	IsFolder bool
}

func (c *AzureDevOpsClient) SearchCode(ctx context.Context, repo AzureRepository, query string, top int) ([]CodeSearchResult, error) {
	if top <= 0 {
		top = 5
	}
	branch := cleanBranch(repo.DefaultBranch)
	filters := map[string][]string{
		"Project":    {repo.ProjectName},
		"Repository": {repo.Name},
		"Branch":     {branch},
	}
	if include := splitCSV(repo.IncludePaths); len(include) > 0 {
		filters["Path"] = include
	}
	body := map[string]any{
		"searchText":     query,
		"$top":           top,
		"$skip":          0,
		"includeSnippet": true,
		"filters":        filters,
	}
	u := fmt.Sprintf("%s/%s/%s/_apis/search/codesearchresults?api-version=7.1",
		c.searchHostBase(), url.PathEscape(c.org), url.PathEscape(repo.ProjectName))
	var res struct {
		Value []struct {
			FileName string `json:"fileName"`
			Path     string `json:"path"`
			Project  struct {
				Name string `json:"name"`
			} `json:"project"`
			Repository struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"repository"`
			Versions []struct {
				BranchName string `json:"branchName"`
			} `json:"versions"`
		} `json:"value"`
	}
	if err := c.do(ctx, http.MethodPost, u, body, &res); err != nil {
		return nil, err
	}
	var out []CodeSearchResult
	excludes := splitCSV(repo.ExcludePaths)
	for _, item := range res.Value {
		filePath := item.Path
		if filePath == "" {
			filePath = "/" + item.FileName
		}
		if pathExcluded(filePath, excludes) || looksBinary(filePath) {
			continue
		}
		b := branch
		if len(item.Versions) > 0 && item.Versions[0].BranchName != "" {
			b = cleanBranch(item.Versions[0].BranchName)
		}
		out = append(out, CodeSearchResult{
			ProjectName: cmp.Or(item.Project.Name, repo.ProjectName),
			RepoName:    cmp.Or(item.Repository.Name, repo.Name),
			RepoID:      cmp.Or(item.Repository.ID, repo.AzureRepoID),
			Path:        filePath,
			FileName:    item.FileName,
			Branch:      b,
		})
	}
	return out, nil
}

func (c *AzureDevOpsClient) ListRepositoryItems(ctx context.Context, repo AzureRepository, branch string) ([]GitItem, error) {
	q := url.Values{}
	q.Set("recursionLevel", "Full")
	q.Set("versionDescriptor.version", cleanBranch(cmp.Or(branch, repo.DefaultBranch)))
	q.Set("versionDescriptor.versionType", "branch")
	q.Set("api-version", "7.1")
	u := fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/items?%s",
		c.hostBase(), url.PathEscape(c.org), url.PathEscape(repo.ProjectName), url.PathEscape(repo.AzureRepoID), q.Encode())
	var res struct {
		Value []struct {
			Path     string `json:"path"`
			IsFolder bool   `json:"isFolder"`
		} `json:"value"`
	}
	if err := c.do(ctx, http.MethodGet, u, nil, &res); err != nil {
		return nil, err
	}
	out := make([]GitItem, 0, len(res.Value))
	for _, item := range res.Value {
		out = append(out, GitItem{Path: item.Path, IsFolder: item.IsFolder})
	}
	return out, nil
}

func (c *AzureDevOpsClient) FetchItemContent(ctx context.Context, project, repoID, filePath, branch string) (string, error) {
	q := url.Values{}
	q.Set("path", filePath)
	q.Set("includeContent", "true")
	q.Set("versionDescriptor.version", cleanBranch(branch))
	q.Set("versionDescriptor.versionType", "branch")
	q.Set("api-version", "7.1")
	u := fmt.Sprintf("%s/%s/%s/_apis/git/repositories/%s/items?%s",
		c.hostBase(), url.PathEscape(c.org), url.PathEscape(project), url.PathEscape(repoID), q.Encode())
	var res struct {
		Content string `json:"content"`
		Path    string `json:"path"`
	}
	if err := c.do(ctx, http.MethodGet, u, nil, &res); err != nil {
		return "", err
	}
	return res.Content, nil
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func pathIncluded(filePath string, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	filePath = strings.TrimPrefix(strings.ReplaceAll(filePath, "\\", "/"), "/")
	for _, p := range patterns {
		p = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
		if p == "" {
			continue
		}
		if strings.HasSuffix(p, "/") && strings.HasPrefix(filePath, strings.TrimSuffix(p, "/")+"/") {
			return true
		}
		if strings.Contains(p, "*") {
			if ok, _ := path.Match(p, filePath); ok {
				return true
			}
			continue
		}
		if filePath == p || strings.HasPrefix(filePath, p+"/") || strings.Contains(filePath, "/"+p+"/") {
			return true
		}
	}
	return false
}

func pathExcluded(filePath string, patterns []string) bool {
	filePath = strings.TrimPrefix(strings.ReplaceAll(filePath, "\\", "/"), "/")
	for _, p := range patterns {
		p = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
		if p == "" {
			continue
		}
		if strings.HasSuffix(p, "/") && strings.HasPrefix(filePath, strings.TrimSuffix(p, "/")+"/") {
			return true
		}
		if strings.Contains(p, "*") {
			if ok, _ := path.Match(p, filePath); ok {
				return true
			}
			continue
		}
		if filePath == p || strings.HasPrefix(filePath, p+"/") || strings.Contains(filePath, "/"+p+"/") {
			return true
		}
	}
	return false
}

func looksBinary(filePath string) bool {
	ext := strings.ToLower(path.Ext(filePath))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip", ".gz", ".tar", ".7z", ".exe", ".dll", ".so", ".dylib", ".class", ".jar", ".lock":
		return true
	default:
		return false
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
