package api

import (
	"fmt"
	"path/filepath"
	"strings"
)

func BuildRepositoryInstructions(refs []RepositoryRef) string {
	seen := map[int64]bool{}
	var b strings.Builder
	for _, ref := range refs {
		instructions := strings.TrimSpace(ref.Repository.RepositoryInstructions)
		if instructions == "" || seen[ref.Repository.ID] {
			continue
		}
		seen[ref.Repository.ID] = true
		fmt.Fprintf(&b, "[%s / %s]\n", ref.Repository.ProjectName, ref.Repository.Name)
		b.WriteString(instructions)
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

func BuildWorkspaceCodexPrompt(question string, snippets []SourceSnippet, workspace WorkspaceContext, teamInstructions, repositoryInstructions, language string) string {
	var b strings.Builder
	writeAnswerLanguageInstruction(&b, language)
	writeTeamAnswerInstructions(&b, teamInstructions)
	writeRepositoryInstructions(&b, repositoryInstructions)
	b.WriteString("[선택된 워크스페이스]\n")
	for _, repo := range workspace.Repos {
		relPath := "."
		if rel, err := filepath.Rel(workspace.Root, repo.Path); err == nil && rel != "." {
			relPath = filepath.ToSlash(rel)
		}
		fmt.Fprintf(&b, "- %s / %s (branch: %s, files: %d, skipped: %d, workspace subdir: %s)\n", repo.ProjectName, repo.RepoName, repo.Branch, repo.FileCount, repo.SkippedCount, relPath)
	}
	b.WriteString("\n[사용자 질문]\n")
	b.WriteString(question)
	b.WriteString("\n\n[검색 컨텍스트]\n")
	if len(snippets) == 0 {
		b.WriteString("\n- 사전 검색 후보 없음\n")
	} else {
		for i, sn := range snippets {
			fmt.Fprintf(&b, "\n--- Candidate %d: %s / %s %s:%d-%d (branch: %s) ---\n", i+1, sn.ProjectName, sn.RepoName, sn.FilePath, sn.StartLine, sn.EndLine, sn.Branch)
			b.WriteString(sn.Content)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func BuildCodexPrompt(question string, snippets []SourceSnippet, teamInstructions, repositoryInstructions, language string) string {
	var b strings.Builder
	writeAnswerLanguageInstruction(&b, language)
	writeTeamAnswerInstructions(&b, teamInstructions)
	writeRepositoryInstructions(&b, repositoryInstructions)
	b.WriteString("[사용자 질문]\n")
	b.WriteString(question)
	b.WriteString("\n\n[검색 컨텍스트]\n")
	for i, sn := range snippets {
		fmt.Fprintf(&b, "\n--- Source %d: %s / %s %s:%d-%d (branch: %s) ---\n",
			i+1, sn.ProjectName, sn.RepoName, sn.FilePath, sn.StartLine, sn.EndLine, sn.Branch)
		b.WriteString(sn.Content)
		b.WriteString("\n")
	}
	return b.String()
}

func writeAnswerLanguageInstruction(b *strings.Builder, language string) {
	switch normalizeUILanguage(language) {
	case "en":
		b.WriteString("[Answer language]\nRespond in English unless the user's question explicitly asks for another language.\n\n")
	case "ja":
		b.WriteString("[回答言語]\nユーザーが別の言語を明示しない限り、日本語で回答してください。\n\n")
	default:
		b.WriteString("[답변 언어]\n사용자가 다른 언어를 명시하지 않는 한 한국어로 답변하세요.\n\n")
	}
}

func writeTeamAnswerInstructions(b *strings.Builder, teamInstructions string) {
	teamInstructions = strings.TrimSpace(teamInstructions)
	if teamInstructions == "" {
		return
	}
	b.WriteString("[팀별 답변 지침]\n")
	b.WriteString(teamInstructions)
	b.WriteString("\n\n")
}

func writeRepositoryInstructions(b *strings.Builder, repositoryInstructions string) {
	repositoryInstructions = strings.TrimSpace(repositoryInstructions)
	if repositoryInstructions == "" {
		return
	}
	b.WriteString("[레포지토리 탐색 지침]\n")
	b.WriteString(repositoryInstructions)
	b.WriteString("\n\n")
}
