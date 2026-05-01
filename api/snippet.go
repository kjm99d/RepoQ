package api

import (
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// RetrieveFromWorkspace scores and returns the most relevant source snippets for question from a local workspace checkout.
func (r *Retriever) RetrieveFromWorkspace(question string, workspace WorkspaceContext) []SourceSnippet {
	limit := r.cfg.MaxSnippets
	if limit <= 0 {
		limit = 10
	}
	type candidate struct {
		snippet SourceSnippet
		score   int
	}
	var candidates []candidate
	terms := append(meaningfulTerms(question), queryHints(question)...)
	for _, repo := range workspace.Repos {
		root := repo.Path
		_ = filepath.WalkDir(root, func(filePath string, d fs.DirEntry, err error) error {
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
			if err != nil || strings.HasPrefix(rel, "..") || rel == ".qa-workspace.json" {
				return nil
			}
			relSlash := "/" + filepath.ToSlash(rel)
			if looksBinary(relSlash) {
				return nil
			}
			data, err := os.ReadFile(filePath)
			if err != nil || len(data) == 0 || len(data) > int(firstPositiveInt64(r.cfg.MaxWorkspaceFileBytes, 512*1024)) || !utf8.Valid(data) {
				return nil
			}
			content := string(data)
			if !looksTextContent(content) {
				return nil
			}
			score := scoreLocalFile(relSlash, content, terms, question)
			if score <= 0 {
				return nil
			}
			snippet := selectSnippet(content, question, r.cfg.SnippetMaxCharsOrDefault())
			snippet.Content = maskSecrets(snippet.Content)
			if matched, pattern := ScanRetrievedContent(snippet.Content); matched {
				slog.Warn("retrieved_content_filtered",
					"project", repo.ProjectName,
					"repo", repo.RepoName,
					"branch", repo.Branch,
					"path", relSlash,
					"pattern", pattern,
				)
				snippet.Content = retrievedContentRedactedMarker
			}
			snippet.RepositoryID = repo.RepositoryID
			snippet.ProjectName = repo.ProjectName
			snippet.RepoName = repo.RepoName
			snippet.FilePath = relSlash
			snippet.Branch = repo.Branch
			candidates = append(candidates, candidate{snippet: snippet, score: score})
			return nil
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score == candidates[j].score {
			return candidates[i].snippet.FilePath < candidates[j].snippet.FilePath
		}
		return candidates[i].score > candidates[j].score
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	out := make([]SourceSnippet, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.snippet)
	}
	return trimContext(out, r.cfg.MaxContextChars)
}

func scoreLocalFile(filePath, content string, terms []string, question string) int {
	lowerPath := strings.ToLower(filePath)
	lowerContent := strings.ToLower(content)
	score := 0
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if len([]rune(term)) < 2 {
			continue
		}
		if strings.Contains(lowerPath, term) {
			score += 25
		}
		count := strings.Count(lowerContent, term)
		if count > 0 {
			if count > 8 {
				count = 8
			}
			score += count * 8
		}
	}
	if strings.Contains(question, "버전") || strings.Contains(strings.ToLower(question), "version") || strings.Contains(question, "릴리즈") || strings.Contains(strings.ToLower(question), "release") {
		score += versionFileScore(lowerPath, filepath.Base(lowerPath))
	}
	return score
}

func firstPositiveInt64(vals ...int64) int64 {
	for _, v := range vals {
		if v > 0 {
			return v
		}
	}
	return 0
}

func selectSnippet(content, question string, maxChars int) SourceSnippet {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	lowerContent := strings.ToLower(content)
	terms := meaningfulTerms(question)
	idx := -1
	for _, term := range terms {
		if len(term) < 3 {
			continue
		}
		if pos := strings.Index(lowerContent, strings.ToLower(term)); pos >= 0 {
			idx = pos
			break
		}
	}
	if idx < 0 {
		idx = 0
	}
	startByte := idx - maxChars/2
	if startByte < 0 {
		startByte = 0
	}
	endByte := startByte + maxChars
	if endByte > len(content) {
		endByte = len(content)
	}
	startByte = retreatToLine(content, startByte)
	endByte = advanceToLine(content, endByte)
	snippet := content[startByte:endByte]
	startLine := 1 + strings.Count(content[:startByte], "\n")
	endLine := startLine + strings.Count(snippet, "\n")
	if len(lines) < endLine {
		endLine = len(lines)
	}
	return SourceSnippet{StartLine: startLine, EndLine: endLine, Content: strings.TrimSpace(snippet)}
}

func retreatToLine(s string, pos int) int {
	if pos <= 0 {
		return 0
	}
	for pos > 0 && s[pos-1] != '\n' {
		pos--
	}
	return pos
}

func advanceToLine(s string, pos int) int {
	if pos >= len(s) {
		return len(s)
	}
	for pos < len(s) && s[pos] != '\n' {
		pos++
	}
	return pos
}

var secretPattern = regexp.MustCompile(
	`(?i)(password|passwd|secret|api[_-]?key|access[_-]?token|refresh[_-]?token|client[_-]?secret)\s*[:=]\s*['"]?[^'"\s,;]+` +
		`|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}` +
		`|AKIA[0-9A-Z]{16}` +
		`|-----BEGIN [A-Z ]+PRIVATE KEY-----`,
)

func maskSecrets(s string) string {
	return secretPattern.ReplaceAllString(s, `$1=[REDACTED]`)
}

func trimContext(snippets []SourceSnippet, maxChars int) []SourceSnippet {
	if maxChars <= 0 {
		return snippets
	}
	var used int
	var out []SourceSnippet
	for _, sn := range snippets {
		next := used + len(sn.Content)
		if next > maxChars {
			remain := maxChars - used
			if remain < 1000 {
				break
			}
			r := []rune(sn.Content)
			if len(r) > remain {
				sn.Content = string(r[:remain])
				sn.EndLine = sn.StartLine + strings.Count(sn.Content, "\n")
			}
			out = append(out, sn)
			break
		}
		used = next
		out = append(out, sn)
	}
	return out
}
