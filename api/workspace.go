package api

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	dirMode  = 0o755 // standard executable directory permissions
	fileMode = 0o644 // standard read-only file permissions
)

// WorkspaceManager materialises local repository checkouts from Azure DevOps
// or GitHub for use as Codex working directories. Workspaces are cached on
// disk and refreshed via git fetch or REST snapshot fallback.
type WorkspaceManager struct {
	store *Store
	cfg   AppConfig
}

// WorkspaceContext holds the root path and per-repository materialization results for a single sync operation.
type WorkspaceContext struct {
	Root  string
	Repos []WorkspaceRepo
}

// WorkspaceRepo describes a single repository checkout within a WorkspaceContext, including file counts and sync time.
type WorkspaceRepo struct {
	RepositoryID int64
	ProjectName  string
	RepoName     string
	Branch       string
	Path         string
	FileCount    int
	SkippedCount int
	SyncedAt     time.Time
}

type workspaceMarker struct {
	RepositoryID int64     `json:"repository_id"`
	ProjectName  string    `json:"project_name"`
	RepoName     string    `json:"repo_name"`
	Branch       string    `json:"branch"`
	FileCount    int       `json:"file_count"`
	SkippedCount int       `json:"skipped_count"`
	Source       string    `json:"source"`
	SyncedAt     time.Time `json:"synced_at"`
}

// NewWorkspaceManager constructs a WorkspaceManager backed by the given store and configuration.
func NewWorkspaceManager(store *Store, cfg AppConfig) *WorkspaceManager {
	return &WorkspaceManager{store: store, cfg: cfg}
}

func (m *WorkspaceManager) Sync(ctx context.Context, refs []RepositoryRef) (WorkspaceContext, error) {
	conn, ok, err := m.store.GetConnection(ctx)
	if err != nil {
		return WorkspaceContext{}, err
	}
	if !ok || conn.Organization == "" || conn.PATSecret == "" {
		return WorkspaceContext{}, fmt.Errorf("%s connection is not configured", providerLabel(conn.Provider))
	}
	root := strings.TrimSpace(m.cfg.WorkspaceCacheDir)
	if root == "" {
		root = ".repoq-workspaces"
	}
	if err := os.MkdirAll(root, dirMode); err != nil {
		return WorkspaceContext{}, err
	}
	provider := normalizeProvider(conn.Provider)
	client := NewAzureDevOpsClient(conn.Organization, conn.PATSecret).WithBaseURL(conn.BaseURL)
	workspace := WorkspaceContext{Root: root, Repos: make([]WorkspaceRepo, 0, len(refs))}
	for _, ref := range refs {
		repo := ref.Repository
		branch := cleanBranch(firstNonEmpty(ref.BranchName, repo.DefaultBranch))
		if branch == "" {
			branch = "main"
		}
		repo.DefaultBranch = branch
		path := filepath.Join(root, safePathPart(repo.ProjectName), safePathPart(repo.Name), hashPart(repo.AzureRepoID+"@"+branch))
		marker, fresh := readWorkspaceMarker(path, repo.ID, branch, m.cfg.WorkspaceMarkerTTLOrDefault())
		if fresh && marker.Source != "git" && dirExists(filepath.Join(path, ".git")) {
			marker.Source = "git"
		}
		if !fresh || marker.Source != "git" || !dirExists(filepath.Join(path, ".git")) {
			var err error
			marker, err = m.materialize(ctx, provider, client, repo, branch, path, conn.Organization, conn.PATSecret)
			if err != nil {
				return WorkspaceContext{}, err
			}
		}
		workspace.Repos = append(workspace.Repos, WorkspaceRepo{
			RepositoryID: repo.ID,
			ProjectName:  repo.ProjectName,
			RepoName:     repo.Name,
			Branch:       branch,
			Path:         path,
			FileCount:    marker.FileCount,
			SkippedCount: marker.SkippedCount,
			SyncedAt:     marker.SyncedAt,
		})
	}
	if len(workspace.Repos) == 1 {
		workspace.Root = workspace.Repos[0].Path
	}
	return workspace, nil
}

func (m *WorkspaceManager) materialize(ctx context.Context, provider string, client *AzureDevOpsClient, repo AzureRepository, branch, dst, organization, pat string) (workspaceMarker, error) {
	marker, err := m.materializeGit(ctx, provider, repo, branch, dst, organization, pat)
	if err == nil {
		return marker, nil
	}
	if normalizeProvider(provider) == "github" {
		// GitHub workspaces always come from the git remote — there is no
		// REST snapshot fallback — so propagate the failure to the caller.
		return workspaceMarker{}, err
	}
	slog.Warn("workspace_materialize_fallback",
		"provider", provider,
		"project", repo.ProjectName,
		"repo", repo.Name,
		"branch", branch,
		"reason", redactSecret(err.Error(), pat),
	)
	return m.materializeSnapshot(ctx, client, repo, branch, dst)
}

func (m *WorkspaceManager) materializeSnapshot(ctx context.Context, client *AzureDevOpsClient, repo AzureRepository, branch, dst string) (workspaceMarker, error) {
	select {
	case <-ctx.Done():
		return workspaceMarker{}, ctx.Err()
	default:
	}
	tmp := dst + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, dirMode); err != nil {
		return workspaceMarker{}, err
	}
	items, err := client.ListRepositoryItems(ctx, repo, branch)
	if err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	paths := materializePaths(repo, items)
	maxFiles := m.cfg.MaxWorkspaceFiles
	if maxFiles <= 0 {
		maxFiles = 2500
	}
	maxBytes := m.cfg.MaxWorkspaceBytes
	if maxBytes <= 0 {
		maxBytes = 120 * 1024 * 1024
	}
	maxFileBytes := m.cfg.WorkspaceFileMaxBytesOrDefault()
	var fileCount, skipped int
	var used int64
	for _, filePath := range paths {
		select {
		case <-ctx.Done():
			_ = os.RemoveAll(tmp)
			return workspaceMarker{}, ctx.Err()
		default:
		}
		if fileCount >= maxFiles || used >= maxBytes {
			skipped++
			continue
		}
		content, err := client.FetchItemContent(ctx, repo.ProjectName, repo.AzureRepoID, filePath, branch)
		if err != nil {
			skipped++
			continue
		}
		if strings.TrimSpace(content) == "" || int64(len(content)) > maxFileBytes || !looksTextContent(content) {
			skipped++
			continue
		}
		used += int64(len(content))
		local := filepath.Join(tmp, filepath.FromSlash(strings.TrimPrefix(strings.ReplaceAll(filePath, "\\", "/"), "/")))
		if !isWithinDir(tmp, local) {
			skipped++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(local), dirMode); err != nil {
			_ = os.RemoveAll(tmp)
			return workspaceMarker{}, err
		}
		if err := os.WriteFile(local, []byte(content), fileMode); err != nil {
			_ = os.RemoveAll(tmp)
			return workspaceMarker{}, err
		}
		fileCount++
	}
	marker := workspaceMarker{RepositoryID: repo.ID, ProjectName: repo.ProjectName, RepoName: repo.Name, Branch: branch, FileCount: fileCount, SkippedCount: skipped, Source: "api-snapshot", SyncedAt: time.Now().UTC()}
	if err := writeWorkspaceReadme(tmp, marker, repo, len(paths)); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	data, _ := json.MarshalIndent(marker, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, ".qa-workspace.json"), data, fileMode); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	_ = os.RemoveAll(dst)
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	return marker, nil
}

func (m *WorkspaceManager) materializeGit(ctx context.Context, provider string, repo AzureRepository, branch, dst, organization, pat string) (workspaceMarker, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return workspaceMarker{}, err
	}
	repoURL := repositoryGitURL(provider, organization, repo)
	if repoURL == "" {
		return workspaceMarker{}, fmt.Errorf("repository url is empty")
	}
	if dirExists(filepath.Join(dst, ".git")) {
		// Verify the existing checkout points at the same remote we expect.
		// A previous sync with a different connection or repo could otherwise
		// silently feed stale code to the workspace.
		if existing, lookupErr := readGitRemoteURL(ctx, dst); lookupErr == nil && !sameRemoteURL(existing, repoURL) {
			slog.Warn("workspace_git_remote_mismatch",
				"project", repo.ProjectName,
				"repo", repo.Name,
				"branch", branch,
				"existing", redactSecret(existing, pat),
			)
			_ = os.RemoveAll(dst)
		} else {
			marker, err := m.updateGitWorkspace(ctx, repo, branch, dst, pat)
			if err == nil {
				return marker, nil
			}
		}
	}
	select {
	case <-ctx.Done():
		return workspaceMarker{}, ctx.Err()
	default:
	}
	tmp := dst + ".git-tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(filepath.Dir(tmp), dirMode); err != nil {
		return workspaceMarker{}, err
	}
	args := []string{"clone", "--depth", "1", "--single-branch", "--branch", branch, "--no-tags", repoURL, tmp}
	if err := runGitWithPAT(ctx, "", pat, args...); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, fmt.Errorf("git clone failed: %w", err)
	}
	if err := runGitWithPAT(ctx, tmp, pat, "checkout", branch); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, fmt.Errorf("git checkout failed: %w", err)
	}
	fileCount, skipped, err := countWorkspaceFiles(tmp)
	if err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	marker := workspaceMarker{RepositoryID: repo.ID, ProjectName: repo.ProjectName, RepoName: repo.Name, Branch: branch, FileCount: fileCount, SkippedCount: skipped, Source: "git", SyncedAt: time.Now().UTC()}
	if err := writeWorkspaceReadme(tmp, marker, repo, fileCount+skipped); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	data, _ := json.MarshalIndent(marker, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, ".qa-workspace.json"), data, fileMode); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	_ = os.RemoveAll(dst)
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.RemoveAll(tmp)
		return workspaceMarker{}, err
	}
	return marker, nil
}

func (m *WorkspaceManager) updateGitWorkspace(ctx context.Context, repo AzureRepository, branch, dst, pat string) (workspaceMarker, error) {
	if !isWithinDir(strings.TrimSpace(m.cfg.WorkspaceCacheDir), dst) && strings.TrimSpace(m.cfg.WorkspaceCacheDir) != "" {
		return workspaceMarker{}, fmt.Errorf("workspace path is outside cache dir")
	}
	if err := runGitWithPAT(ctx, dst, pat, "fetch", "--depth", "1", "--no-tags", "origin", "refs/heads/"+branch); err != nil {
		return workspaceMarker{}, err
	}
	localBranch := "qa-" + hashPart(fmt.Sprintf("%d-%s", repo.ID, branch))
	if err := runGitWithPAT(ctx, dst, pat, "checkout", "-B", localBranch, "FETCH_HEAD"); err != nil {
		return workspaceMarker{}, err
	}
	if err := runGitWithPAT(ctx, dst, pat, "reset", "--hard", "FETCH_HEAD"); err != nil {
		return workspaceMarker{}, err
	}
	fileCount, skipped, err := countWorkspaceFiles(dst)
	if err != nil {
		return workspaceMarker{}, err
	}
	marker := workspaceMarker{RepositoryID: repo.ID, ProjectName: repo.ProjectName, RepoName: repo.Name, Branch: branch, FileCount: fileCount, SkippedCount: skipped, Source: "git", SyncedAt: time.Now().UTC()}
	if err := writeWorkspaceReadme(dst, marker, repo, fileCount+skipped); err != nil {
		return workspaceMarker{}, err
	}
	data, _ := json.MarshalIndent(marker, "", "  ")
	if err := os.WriteFile(filepath.Join(dst, ".qa-workspace.json"), data, fileMode); err != nil {
		return workspaceMarker{}, err
	}
	return marker, nil
}

func repositoryGitURL(provider, organization string, repo AzureRepository) string {
	if strings.TrimSpace(repo.WebURL) != "" {
		return strings.TrimSpace(repo.WebURL)
	}
	if normalizeProvider(provider) == "github" {
		if strings.TrimSpace(repo.AzureRepoID) != "" {
			return fmt.Sprintf("https://github.com/%s.git", strings.TrimSpace(repo.AzureRepoID))
		}
		if strings.TrimSpace(organization) != "" && strings.TrimSpace(repo.Name) != "" {
			return fmt.Sprintf("https://github.com/%s/%s.git", url.PathEscape(organization), url.PathEscape(repo.Name))
		}
		return ""
	}
	if strings.TrimSpace(organization) == "" || strings.TrimSpace(repo.ProjectName) == "" || strings.TrimSpace(repo.Name) == "" {
		return ""
	}
	return fmt.Sprintf("https://dev.azure.com/%s/%s/_git/%s", url.PathEscape(organization), url.PathEscape(repo.ProjectName), url.PathEscape(repo.Name))
}

func runGitWithPAT(ctx context.Context, dir, pat string, args ...string) error {
	// Prepend defensive config flags so global git settings (line endings,
	// symlinks) cannot bleed into a workspace clone. Insert before the
	// subcommand so they apply to every invocation; e.g.
	// `git -c core.autocrlf=false clone ...`.
	defensive := []string{"-c", "core.autocrlf=false", "-c", "core.symlinks=false"}
	full := append(defensive, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	if dir != "" {
		cmd.Dir = dir
	}
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cleanup := func() {}
	if strings.TrimSpace(pat) != "" {
		askpass, c, err := writeGitAskpassScript()
		if err != nil {
			return fmt.Errorf("create git askpass: %w", err)
		}
		cleanup = c
		env = append(env,
			"GIT_TOKEN="+pat,
			"GIT_ASKPASS="+askpass,
			"GIT_USERNAME=repoq",
		)
	}
	defer cleanup()
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", redactSecret(msg, pat))
	}
	return nil
}

func writeGitAskpassScript() (string, func(), error) {
	dir, err := os.MkdirTemp("", "qa-askpass-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	var path, content string
	if runtime.GOOS == "windows" {
		path = filepath.Join(dir, "askpass.bat")
		// %~1 strips outer quotes; "Username" prompts return GIT_USERNAME.
		content = "@echo off\r\nif /I \"%~1\"==\"Username for 'https://github.com':\" (\r\n  echo %GIT_USERNAME%\r\n  exit /b 0\r\n)\r\necho %GIT_TOKEN%\r\n"
	} else {
		path = filepath.Join(dir, "askpass.sh")
		content = "#!/bin/sh\ncase \"$1\" in\n  Username*) printf '%s' \"$GIT_USERNAME\" ;;\n  *) printf '%s' \"$GIT_TOKEN\" ;;\nesac\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return path, cleanup, nil
}

func countWorkspaceFiles(root string) (int, int, error) {
	var fileCount, skipped int
	err := filepath.WalkDir(root, func(filePath string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, filePath)
		if err != nil || strings.HasPrefix(rel, "..") {
			skipped++
			return nil
		}
		if looksBinary(rel) {
			skipped++
			return nil
		}
		fileCount++
		return nil
	})
	return fileCount, skipped, err
}

// redactSecret replaces every known representation of secret with a
// placeholder. Git output may echo the PAT in raw form, base64-encoded as
// "user:pat" Basic-auth headers, URL-encoded inside a clone URL, or even as a
// double base64 encoding when wrapped by another tool. Each variant is
// substituted before the message reaches a log or error.
func redactSecret(s, secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return s
	}
	variants := []string{
		secret,
		base64.StdEncoding.EncodeToString([]byte(":" + secret)),
		base64.StdEncoding.EncodeToString([]byte(secret)),
		url.QueryEscape(secret),
		base64.StdEncoding.EncodeToString([]byte(base64.StdEncoding.EncodeToString([]byte(":" + secret)))),
	}
	for _, v := range variants {
		if v == "" {
			continue
		}
		s = strings.ReplaceAll(s, v, "[REDACTED]")
	}
	return s
}

func materializePaths(repo AzureRepository, items []GitItem) []string {
	include := splitCSV(repo.IncludePaths)
	exclude := splitCSV(repo.ExcludePaths)
	paths := make([]string, 0, len(items))
	for _, item := range items {
		if item.IsFolder || item.Path == "" || looksBinary(item.Path) || pathExcluded(item.Path, exclude) || !pathIncluded(item.Path, include) {
			continue
		}
		paths = append(paths, item.Path)
	}
	sort.SliceStable(paths, func(i, j int) bool {
		si := workspaceFilePriority(paths[i])
		sj := workspaceFilePriority(paths[j])
		if si == sj {
			return paths[i] < paths[j]
		}
		return si > sj
	})
	return paths
}

func workspaceFilePriority(p string) int {
	lower := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(p, "\\", "/"), "/"))
	base := filepath.Base(lower)
	score := 10
	if strings.Contains(lower, "testdata/") || strings.Contains(lower, "node_modules/") || strings.Contains(lower, "vendor/") || strings.Contains(lower, "external/") || strings.Contains(lower, "externallib/") {
		score -= 8
	}
	if strings.HasPrefix(base, "readme") || strings.Contains(lower, "/docs/") {
		score += 20
	}
	if strings.Contains(base, "version") || strings.Contains(base, "assemblyinfo") || strings.HasSuffix(base, ".csproj") || strings.HasSuffix(base, ".vcxproj") || strings.HasSuffix(base, ".props") || strings.HasSuffix(base, ".targets") || strings.HasSuffix(base, ".rc") || base == "package.json" || base == "pom.xml" || base == "build.gradle" {
		score += 35
	}
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".cs", ".cpp", ".c", ".h", ".hpp", ".java", ".py", ".rs", ".kt", ".swift", ".php", ".rb":
		score += 15
	case ".json", ".yaml", ".yml", ".toml", ".xml", ".ini", ".conf", ".config", ".md", ".txt":
		score += 12
	}
	return score
}

func readWorkspaceMarker(path string, repoID int64, branch string, maxAge time.Duration) (workspaceMarker, bool) {
	data, err := os.ReadFile(filepath.Join(path, ".qa-workspace.json"))
	if err != nil {
		return workspaceMarker{}, false
	}
	var marker workspaceMarker
	if err := json.Unmarshal(data, &marker); err != nil {
		return workspaceMarker{}, false
	}
	if marker.Source == "" {
		marker.Source = "api-snapshot"
	}
	if marker.RepositoryID != repoID || cleanBranch(marker.Branch) != cleanBranch(branch) || marker.FileCount == 0 {
		return workspaceMarker{}, false
	}
	if maxAge > 0 && time.Since(marker.SyncedAt) > maxAge {
		return workspaceMarker{}, false
	}
	return marker, true
}

func writeWorkspaceReadme(root string, marker workspaceMarker, repo AzureRepository, totalCandidates int) error {
	content := fmt.Sprintf("# RepoQ Workspace Snapshot\n\n- Project: %s\n- Repository: %s\n- Branch: %s\n- Source: %s\n- Azure URL: %s\n- Materialized files: %d / %d candidates\n- Skipped files: %d\n- Synced at: %s\n\nThis directory is a read-only analysis workspace generated from Azure DevOps for Codex-based Q&A.\n", marker.ProjectName, marker.RepoName, marker.Branch, marker.Source, repo.WebURL, marker.FileCount, totalCandidates, marker.SkippedCount, marker.SyncedAt.Format(time.RFC3339))
	return os.WriteFile(filepath.Join(root, "QA_WORKSPACE.md"), []byte(content), fileMode)
}

// textProbeBytes is the number of bytes inspected by looksTextContent to
// decide whether a file is text or binary.
const textProbeBytes = 4096

func looksTextContent(s string) bool {
	if s == "" {
		return false
	}
	limit := len(s)
	if limit > textProbeBytes {
		limit = textProbeBytes
	}
	for i := 0; i < limit; i++ {
		if s[i] == 0 {
			return false
		}
	}
	return true
}

// safePathPart sanitizes one segment of a workspace cache path. Path
// separators, drive markers, and shell metacharacters are replaced; "..",
// leading/trailing dots and whitespace are stripped to defeat traversal
// attempts even when the input came from an upstream repository name.
func safePathPart(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unknown"
	}
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	cleaned := strings.Trim(replacer.Replace(s), ". ")
	for strings.Contains(cleaned, "..") {
		cleaned = strings.ReplaceAll(cleaned, "..", "_")
	}
	if cleaned == "" {
		return "unknown"
	}
	return cleaned
}

// readGitRemoteURL returns the origin URL recorded in the existing .git dir.
// It is best-effort: any error means we cannot trust the existing checkout
// and the caller will re-clone.
func readGitRemoteURL(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "remote.origin.url")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git remote lookup: %w", err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// sameRemoteURL compares two git remote URLs while ignoring the userinfo
// component. The expected URL is plain, but the actual URL on disk may
// contain a stale credential prefix (e.g. https://user:token@host/...).
// Comparing scheme+host+path covers the cases that matter for "is this the
// same repository?".
func sameRemoteURL(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" || b == "" {
		return a == b
	}
	stripUser := func(s string) string {
		u, err := url.Parse(s)
		if err != nil {
			return strings.ToLower(s)
		}
		u.User = nil
		return strings.ToLower(strings.TrimSuffix(u.String(), "/"))
	}
	return stripUser(a) == stripUser(b)
}

func hashPart(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

func isWithinDir(root, child string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	childAbs, err := filepath.Abs(child)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, childAbs)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
