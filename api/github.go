package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// GitHubClient talks to GitHub.com or GitHub Enterprise Server REST APIs.
// Per-request deadlines come from the caller's context — see doWithRetry.
type GitHubClient struct {
	owner string
	token string
	// baseURL overrides the default https://api.github.com host. GitHub
	// Enterprise Server installs supply e.g. https://github.example.com/api/v3.
	baseURL      string
	client       *http.Client
	maxListPages int
}

// WithMaxListPages sets the maximum number of pages fetched in list loops.
// Zero means use DefaultMaxListPages.
func (c *GitHubClient) WithMaxListPages(n int) *GitHubClient {
	c.maxListPages = n
	return c
}

func (c *GitHubClient) maxListPagesOrDefault() int {
	if c.maxListPages > 0 {
		return c.maxListPages
	}
	return DefaultMaxListPages
}

// NewGitHubClient returns a client for the given owner (org or user) and PAT.
// Cancellation flows through context; no http.Client.Timeout is set so callers
// keep full control of deadlines.
func NewGitHubClient(owner, token string) *GitHubClient {
	return &GitHubClient{
		owner:  strings.TrimSpace(owner),
		token:  strings.TrimSpace(token),
		client: &http.Client{},
	}
}

// WithBaseURL configures the client to talk to a non-default GitHub host.
// Trailing slashes are trimmed so callers can append `/repos/...` directly.
func (c *GitHubClient) WithBaseURL(base string) *GitHubClient {
	c.baseURL = strings.TrimRight(strings.TrimSpace(base), "/")
	return c
}

func (c *GitHubClient) hostBase() string {
	if c.baseURL != "" {
		return c.baseURL
	}
	return "https://api.github.com"
}

func (c *GitHubClient) ready() error {
	if c.owner == "" {
		return fmt.Errorf("GitHub owner/organization is not configured")
	}
	if c.token == "" {
		return fmt.Errorf("GitHub token is not configured")
	}
	return nil
}

func (c *GitHubClient) do(ctx context.Context, rawURL string, out any) (http.Header, error) {
	if err := c.ready(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := c.doWithRetry(ctx, req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	limited := io.LimitReader(res.Body, azureMaxResponseBytes)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		data, _ := io.ReadAll(limited)
		body := redactAuthHeader(strings.TrimSpace(string(data)))
		return nil, fmt.Errorf("GitHub GET %s failed: %s: %s", sanitizeURLForError(rawURL), res.Status, body)
	}
	if out != nil {
		if err := json.NewDecoder(limited).Decode(out); err != nil {
			return nil, fmt.Errorf("decode GitHub response: %w", err)
		}
	}
	return res.Header.Clone(), nil
}

func (c *GitHubClient) SyntheticProject(connectionID int64) AzureProject {
	return AzureProject{
		ConnectionID:   connectionID,
		AzureProjectID: "github:" + c.owner,
		Name:           c.owner,
		State:          "active",
		Visibility:     "mixed",
	}
}

func (c *GitHubClient) ListRepositories(ctx context.Context) ([]AzureRepository, error) {
	repos, err := c.listRepos(ctx, fmt.Sprintf("%s/orgs/%s/repos?type=all&per_page=100", c.hostBase(), url.PathEscape(c.owner)))
	if err == nil {
		return repos, nil
	}
	userRepos, userErr := c.listRepos(ctx, fmt.Sprintf("%s/users/%s/repos?type=all&per_page=100", c.hostBase(), url.PathEscape(c.owner)))
	if userErr == nil {
		return userRepos, nil
	}
	return nil, fmt.Errorf("GitHub organization/user repository sync failed: %w", errors.Join(err, userErr))
}

func (c *GitHubClient) listRepos(ctx context.Context, firstURL string) ([]AzureRepository, error) {
	out := []AzureRepository{}
	nextURL := firstURL
	maxPages := c.maxListPagesOrDefault()
	for page := 0; nextURL != ""; page++ {
		if page >= maxPages {
			return nil, fmt.Errorf("GitHub repo list exceeded %d pages", maxPages)
		}
		var res []struct {
			ID            int64  `json:"id"`
			Name          string `json:"name"`
			FullName      string `json:"full_name"`
			CloneURL      string `json:"clone_url"`
			HTMLURL       string `json:"html_url"`
			DefaultBranch string `json:"default_branch"`
			Archived      bool   `json:"archived"`
			Disabled      bool   `json:"disabled"`
		}
		headers, err := c.do(ctx, nextURL, &res)
		if err != nil {
			return nil, err
		}
		for _, r := range res {
			if r.Archived || r.Disabled {
				continue
			}
			repoID := firstNonEmpty(r.FullName, strconv.FormatInt(r.ID, 10))
			out = append(out, AzureRepository{
				AzureRepoID:   repoID,
				Name:          firstNonEmpty(r.Name, r.FullName),
				DefaultBranch: cleanBranch(r.DefaultBranch),
				WebURL:        firstNonEmpty(r.CloneURL, r.HTMLURL),
			})
		}
		nextURL = parseGitHubNextLink(headers.Get("Link"))
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (c *GitHubClient) ListBranches(ctx context.Context, fullName string) ([]RepositoryBranch, error) {
	fullName = strings.TrimSpace(fullName)
	if fullName == "" {
		return nil, fmt.Errorf("GitHub repository full_name is empty")
	}
	out := []RepositoryBranch{}
	nextURL := fmt.Sprintf("%s/repos/%s/branches?per_page=100", c.hostBase(), url.PathEscape(fullName))
	// GitHub full_name contains slash and url.PathEscape escapes it; undo the
	// slash escape because the repos API expects /repos/{owner}/{repo}.
	nextURL = strings.ReplaceAll(nextURL, "%2F", "/")
	seen := map[string]struct{}{}
	maxPages := c.maxListPagesOrDefault()
	for page := 0; nextURL != ""; page++ {
		if page >= maxPages {
			return nil, fmt.Errorf("GitHub branch list exceeded %d pages for %s", maxPages, fullName)
		}
		var res []struct {
			Name   string `json:"name"`
			Commit struct {
				SHA string `json:"sha"`
			} `json:"commit"`
		}
		headers, err := c.do(ctx, nextURL, &res)
		if err != nil {
			return nil, err
		}
		for _, b := range res {
			name := cleanBranch(b.Name)
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			out = append(out, RepositoryBranch{Name: name, ObjectID: b.Commit.SHA})
		}
		nextURL = parseGitHubNextLink(headers.Get("Link"))
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// doWithRetry runs req with the same retry policy as the Azure client: 429
// honours Retry-After up to 30s for one extra attempt; 5xx uses exponential
// backoff up to 3 attempts; other 4xx and transport errors return at once.
func (c *GitHubClient) doWithRetry(ctx context.Context, req *http.Request) (*http.Response, error) {
	const maxAttempts = 3
	var lastResp *http.Response
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 && lastResp != nil {
			_ = lastResp.Body.Close()
			lastResp = nil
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
		select {
		case <-ctx.Done():
			_ = resp.Body.Close()
			return nil, ctx.Err()
		case <-time.After(backoffDelay(attempt, resp)):
		}
	}
	if lastResp != nil {
		return lastResp, nil
	}
	return nil, lastErr
}

func parseGitHubNextLink(linkHeader string) string {
	for _, part := range strings.Split(linkHeader, ",") {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		start := strings.Index(part, "<")
		end := strings.Index(part, ">")
		if start >= 0 && end > start {
			return part[start+1 : end]
		}
	}
	return ""
}
