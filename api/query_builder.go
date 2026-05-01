package api

import (
	"context"
	"fmt"
	"log/slog"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// RetrieveFromRepositories fetches relevant source snippets for question from the supplied list of repositories via Azure DevOps code search.
func (r *Retriever) RetrieveFromRepositories(ctx context.Context, question string, repos []AzureRepository) ([]SourceSnippet, error) {
	conn, ok, err := r.store.GetConnection(ctx)
	if err != nil {
		return nil, err
	}
	if !ok || conn.Organization == "" || conn.PATSecret == "" {
		return nil, fmt.Errorf("%s connection is not configured", providerLabel(conn.Provider))
	}
	if len(repos) == 0 {
		return nil, fmt.Errorf("no repositories are enabled for Q&A")
	}
	if normalizeProvider(conn.Provider) == "github" {
		// GitHub Q&A uses the local cloned workspace as the authoritative code
		// base. There is no Azure Code Search equivalent in this path.
		return []SourceSnippet{}, nil
	}

	client := NewAzureDevOpsClient(conn.Organization, conn.PATSecret).WithBaseURL(conn.BaseURL)
	queries := buildSearchQueries(question)
	perRepoTop := 4
	snippetMax := r.cfg.SnippetMaxCharsOrDefault()
	var snippets []SourceSnippet
	seen := map[string]bool{}
	searchedRepos := 0
	searchErrs := make([]string, 0)
	for _, repo := range repos {
		if len(snippets) >= r.cfg.MaxSnippets {
			break
		}
		for _, query := range queries {
			if len(snippets) >= r.cfg.MaxSnippets {
				break
			}
			results, err := client.SearchCode(ctx, repo, query, perRepoTop)
			if err != nil {
				searchErrs = append(searchErrs, fmt.Sprintf("%s/%s@%s query=%q: %v", repo.ProjectName, repo.Name, cleanBranch(repo.DefaultBranch), query, err))
				continue
			}
			searchedRepos++
			for _, result := range results {
				if len(snippets) >= r.cfg.MaxSnippets {
					break
				}
				if appendSearchResultSnippet(ctx, client, repo, result, question, seen, &snippets, snippetMax) {
					continue
				}
			}
		}
	}
	if len(snippets) == 0 && searchedRepos > 0 {
		for _, repo := range repos {
			if len(snippets) >= r.cfg.MaxSnippets {
				break
			}
			more, err := fallbackBrowseRepository(ctx, client, repo, question, r.cfg.MaxSnippets-len(snippets), seen, snippetMax)
			if err != nil {
				searchErrs = append(searchErrs, fmt.Sprintf("%s/%s@%s fallback: %v", repo.ProjectName, repo.Name, cleanBranch(repo.DefaultBranch), err))
				continue
			}
			snippets = append(snippets, more...)
		}
	}
	if searchedRepos == 0 && len(searchErrs) > 0 {
		return nil, fmt.Errorf("Azure Repos 검색 호출이 모두 실패했습니다. Azure DevOps 연결/PAT 권한, Code Search 사용 가능 여부, 브랜치명을 확인해 주세요. 첫 번째 오류: %s", searchErrs[0])
	}
	sort.SliceStable(snippets, func(i, j int) bool {
		if snippets[i].ProjectName == snippets[j].ProjectName {
			return snippets[i].RepoName < snippets[j].RepoName
		}
		return snippets[i].ProjectName < snippets[j].ProjectName
	})
	return trimContext(snippets, r.cfg.MaxContextChars), nil
}

func buildSearchQuery(question string) string {
	queries := buildSearchQueries(question)
	if len(queries) == 0 {
		return ""
	}
	return queries[0]
}

func buildSearchQueries(question string) []string {
	raw := normalizeSearchQuery(question)
	candidates := []string{raw}
	terms := meaningfulTerms(question)
	if len(terms) > 0 {
		candidates = append(candidates, strings.Join(terms, " "))
		candidates = append(candidates, terms...)
	}
	candidates = append(candidates, queryHints(question)...)
	seen := map[string]bool{}
	out := make([]string, 0, len(candidates))
	for _, q := range candidates {
		q = normalizeSearchQuery(q)
		key := strings.ToLower(q)
		if q == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, q)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func normalizeSearchQuery(q string) string {
	q = strings.TrimSpace(q)
	q = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(q)
	q = strings.Join(strings.Fields(q), " ")
	if utf8.RuneCountInString(q) > 160 {
		runes := []rune(q)
		q = string(runes[:160])
	}
	return q
}

func queryHints(question string) []string {
	lower := strings.ToLower(question)
	var hints []string
	if strings.Contains(question, "버전") || strings.Contains(lower, "version") || strings.Contains(question, "릴리즈") || strings.Contains(lower, "release") {
		hints = append(hints, "version", "Version", "ProductVersion", "FileVersion", "AssemblyVersion", "VERSION", "release", "AssemblyInfo")
	}
	if strings.Contains(question, "설정") || strings.Contains(lower, "config") {
		hints = append(hints, "config", "configuration", "settings", "appsettings")
	}
	if strings.Contains(question, "로그") || strings.Contains(lower, "log") {
		hints = append(hints, "log", "logger", "logging")
	}
	if strings.Contains(question, "인증") || strings.Contains(question, "로그인") || strings.Contains(lower, "auth") || strings.Contains(lower, "login") {
		hints = append(hints, "auth", "login", "authentication", "authorize")
	}
	return hints
}

func meaningfulTerms(question string) []string {
	parts := regexp.MustCompile(`[^\p{L}\p{N}_./-]+`).Split(question, -1)
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if len([]rune(p)) >= 2 {
			out = append(out, p)
		}
	}
	return out
}

func appendSearchResultSnippet(ctx context.Context, client *AzureDevOpsClient, repo AzureRepository, result CodeSearchResult, question string, seen map[string]bool, snippets *[]SourceSnippet, snippetMaxChars int) bool {
	key := repo.AzureRepoID + ":" + result.Branch + ":" + result.Path
	if seen[key] {
		return false
	}
	seen[key] = true
	content, err := client.FetchItemContent(ctx, repo.ProjectName, repo.AzureRepoID, result.Path, result.Branch)
	if err != nil || strings.TrimSpace(content) == "" {
		return false
	}
	snippet := selectSnippet(content, question, snippetMaxChars)
	snippet.Content = maskSecrets(snippet.Content)
	if matched, pattern := ScanRetrievedContent(snippet.Content); matched {
		slog.Warn("retrieved_content_filtered",
			"project", repo.ProjectName,
			"repo", repo.Name,
			"branch", result.Branch,
			"path", result.Path,
			"pattern", pattern,
		)
		snippet.Content = retrievedContentRedactedMarker
	}
	snippet.RepositoryID = repo.ID
	snippet.ProjectName = repo.ProjectName
	snippet.RepoName = repo.Name
	snippet.FilePath = result.Path
	snippet.Branch = result.Branch
	snippet.WebURL = repo.WebURL
	*snippets = append(*snippets, snippet)
	return true
}

func fallbackBrowseRepository(ctx context.Context, client *AzureDevOpsClient, repo AzureRepository, question string, limit int, seen map[string]bool, snippetMaxChars int) ([]SourceSnippet, error) {
	if limit <= 0 {
		return nil, nil
	}
	branch := cleanBranch(repo.DefaultBranch)
	items, err := client.ListRepositoryItems(ctx, repo, branch)
	if err != nil {
		return nil, err
	}
	paths := rankFallbackPaths(question, repo, items, limit*3)
	out := make([]SourceSnippet, 0, limit)
	for _, filePath := range paths {
		if len(out) >= limit {
			break
		}
		key := repo.AzureRepoID + ":" + branch + ":" + filePath
		if seen[key] {
			continue
		}
		seen[key] = true
		content, err := client.FetchItemContent(ctx, repo.ProjectName, repo.AzureRepoID, filePath, branch)
		if err != nil || strings.TrimSpace(content) == "" {
			continue
		}
		snippet := selectSnippet(content, question, snippetMaxChars)
		snippet.Content = maskSecrets(snippet.Content)
		if matched, pattern := ScanRetrievedContent(snippet.Content); matched {
			slog.Warn("retrieved_content_filtered",
				"project", repo.ProjectName,
				"repo", repo.Name,
				"branch", branch,
				"path", filePath,
				"pattern", pattern,
			)
			snippet.Content = retrievedContentRedactedMarker
		}
		snippet.RepositoryID = repo.ID
		snippet.ProjectName = repo.ProjectName
		snippet.RepoName = repo.Name
		snippet.FilePath = filePath
		snippet.Branch = branch
		snippet.WebURL = repo.WebURL
		out = append(out, snippet)
	}
	return out, nil
}

func rankFallbackPaths(question string, repo AzureRepository, items []GitItem, limit int) []string {
	type scoredPath struct {
		path  string
		score int
	}
	include := splitCSV(repo.IncludePaths)
	exclude := splitCSV(repo.ExcludePaths)
	terms := append(meaningfulTerms(question), queryHints(question)...)
	versionIntent := strings.Contains(question, "버전") || strings.Contains(strings.ToLower(question), "version") || strings.Contains(question, "릴리즈") || strings.Contains(strings.ToLower(question), "release")
	var scored []scoredPath
	for _, item := range items {
		if item.IsFolder || item.Path == "" || looksBinary(item.Path) || pathExcluded(item.Path, exclude) || !pathIncluded(item.Path, include) {
			continue
		}
		lowerPath := strings.ToLower(strings.TrimPrefix(item.Path, "/"))
		base := strings.ToLower(path.Base(lowerPath))
		score := 0
		for _, term := range terms {
			term = strings.ToLower(strings.TrimSpace(term))
			if len([]rune(term)) < 2 {
				continue
			}
			if strings.Contains(lowerPath, term) {
				score += 10
			}
			if strings.Contains(base, term) {
				score += 15
			}
		}
		if versionIntent {
			score += versionFileScore(lowerPath, base)
		}
		if strings.HasPrefix(lowerPath, "readme") || strings.Contains(lowerPath, "/readme") || strings.Contains(lowerPath, "/docs/") {
			score += 2
		}
		if score <= 0 {
			continue
		}
		scored = append(scored, scoredPath{path: item.Path, score: score})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].path < scored[j].path
		}
		return scored[i].score > scored[j].score
	})
	if limit <= 0 || limit > len(scored) {
		limit = len(scored)
	}
	out := make([]string, 0, limit)
	for _, item := range scored[:limit] {
		out = append(out, item.path)
	}
	return out
}

func versionFileScore(lowerPath, base string) int {
	score := 0
	versionNames := []string{"version", "assemblyinfo", "package.json", "package-lock.json", ".csproj", ".vcxproj", ".props", ".targets", ".nuspec", "global.json", "build.gradle", "gradle.properties", "pom.xml", "pyproject.toml", "setup.py", "info.plist", "manifest", "changelog", "release", ".rc"}
	for _, name := range versionNames {
		if strings.Contains(base, name) {
			score += 35
		} else if strings.Contains(lowerPath, name) {
			score += 20
		}
	}
	if strings.Contains(lowerPath, "bin/") || strings.Contains(lowerPath, "obj/") || strings.Contains(lowerPath, "node_modules/") || strings.Contains(lowerPath, "vendor/") {
		score -= 30
	}
	return score
}
