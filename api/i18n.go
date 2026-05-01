package api

import (
	"fmt"
	"strings"
)

func selectedBranchLabel(refs []RepositoryRef) string {
	if len(refs) == 0 {
		return "선택한 브랜치"
	}
	if strings.TrimSpace(refs[0].ProfileName) != "" {
		return refs[0].ProfileName
	}
	branches := make([]string, 0, len(refs))
	seen := map[string]bool{}
	for _, ref := range refs {
		branch := cleanBranch(firstNonEmpty(ref.BranchName, ref.Repository.DefaultBranch))
		if branch == "" || seen[branch] {
			continue
		}
		seen[branch] = true
		branches = append(branches, branch)
	}
	if len(branches) == 0 {
		return "기본 브랜치"
	}
	if len(branches) == 1 {
		return branches[0]
	}
	return fmt.Sprintf("%s 외 %d개 브랜치", branches[0], len(branches)-1)
}

func selectedBranchLabelForLanguage(refs []RepositoryRef, language string) string {
	label := selectedBranchLabel(refs)
	switch normalizeUILanguage(language) {
	case "en":
		if label == "선택한 브랜치" {
			return "selected branch"
		}
		if label == "기본 브랜치" {
			return "default branch"
		}
		if strings.Contains(label, " 외 ") && strings.Contains(label, "개 브랜치") {
			label = strings.Replace(label, " 외 ", " and ", 1)
			label = strings.Replace(label, "개 브랜치", " other branches", 1)
		}
	case "ja":
		if label == "선택한 브랜치" {
			return "選択したブランチ"
		}
		if label == "기본 브랜치" {
			return "デフォルトブランチ"
		}
		if strings.Contains(label, " 외 ") && strings.Contains(label, "개 브랜치") {
			label = strings.Replace(label, " 외 ", " 他 ", 1)
			label = strings.Replace(label, "개 브랜치", "個のブランチ", 1)
		}
	}
	return label
}

func selectedRepositoryScopeLabel(refs []RepositoryRef) string {
	if len(refs) == 0 {
		return "저장소 0개"
	}
	projects := map[string]bool{}
	repos := map[string]bool{}
	first := ""
	for _, ref := range refs {
		project := strings.TrimSpace(ref.Repository.ProjectName)
		repo := strings.TrimSpace(ref.Repository.Name)
		if project != "" {
			projects[project] = true
		}
		if repo != "" {
			repos[repo] = true
		}
		if first == "" {
			first = strings.TrimSpace(strings.Trim(project+" / "+repo, " /"))
		}
	}
	if first == "" {
		first = "선택한 저장소"
	}
	if len(repos) == 1 {
		return first
	}
	if len(projects) == 1 {
		return fmt.Sprintf("%s 포함 저장소 %d개", first, len(repos))
	}
	return fmt.Sprintf("%s 포함 프로젝트 %d개/저장소 %d개", first, len(projects), len(repos))
}

func selectedRepositoryScopeLabelForLanguage(refs []RepositoryRef, language string) string {
	if normalizeUILanguage(language) == "ko" {
		return selectedRepositoryScopeLabel(refs)
	}
	if len(refs) == 0 {
		if normalizeUILanguage(language) == "ja" {
			return "リポジトリ0件"
		}
		return "0 repositories"
	}
	projects := map[string]bool{}
	repos := map[string]bool{}
	first := ""
	for _, ref := range refs {
		project := strings.TrimSpace(ref.Repository.ProjectName)
		repo := strings.TrimSpace(ref.Repository.Name)
		if project != "" {
			projects[project] = true
		}
		if repo != "" {
			repos[repo] = true
		}
		if first == "" {
			first = strings.TrimSpace(strings.Trim(project+" / "+repo, " /"))
		}
	}
	if first == "" {
		if normalizeUILanguage(language) == "ja" {
			first = "選択したリポジトリ"
		} else {
			first = "selected repository"
		}
	}
	if len(repos) == 1 {
		return first
	}
	if normalizeUILanguage(language) == "ja" {
		if len(projects) == 1 {
			return fmt.Sprintf("%s を含むリポジトリ%d件", first, len(repos))
		}
		return fmt.Sprintf("%s を含むプロジェクト%d件/リポジトリ%d件", first, len(projects), len(repos))
	}
	if len(projects) == 1 {
		return fmt.Sprintf("%s including %d repositories", first, len(repos))
	}
	return fmt.Sprintf("%s including %d projects/%d repositories", first, len(projects), len(repos))
}

func noSourcesAnswer(branchLabel, scopeLabel string, refCount int) string {
	return fmt.Sprintf("선택한 기준(%s, %s)에서 질문과 관련된 근거를 찾지 못했습니다. 검색 대상 저장소 %d개는 확인됐지만 로컬 코드 워크스페이스/보조 검색 결과가 0건이었습니다. Azure Repos Code Search 결과가 0건이거나 GitHub/로컬 워크스페이스에서 매칭 파일을 찾지 못한 상태입니다. 질문 키워드를 더 구체적으로 바꾸거나, 관리자 페이지에서 해당 저장소/브랜치가 활성화되어 있는지와 팀 권한·include/exclude path·브랜치 동기화 상태를 확인해 주세요.", branchLabel, scopeLabel, refCount)
}

func noSourcesAnswerForLanguage(branchLabel, scopeLabel string, refCount int, language string) string {
	switch normalizeUILanguage(language) {
	case "en":
		return fmt.Sprintf("No evidence related to the question was found for the selected scope (%s, %s). %d target repository was available, but the local code workspace and fallback search returned 0 results. Azure Repos Code Search may have 0 results, or no matching files were found in GitHub/local workspace. Try more specific keywords, or ask an admin to check whether the repository/branch is enabled, team permissions are assigned, include/exclude paths are correct, and branch sync is up to date.", branchLabel, scopeLabel, refCount)
	case "ja":
		return fmt.Sprintf("選択した基準（%s, %s）で、質問に関連する根拠を見つけられませんでした。検索対象リポジトリ %d 件は確認できましたが、ローカルコードワークスペース/補助検索の結果は 0 件でした。Azure Repos Code Search の結果が 0 件、または GitHub/ローカルワークスペースで一致するファイルが見つからない状態です。質問キーワードをより具体的にするか、管理者ページで対象リポジトリ/ブランチの有効化、チーム権限、include/exclude path、ブランチ同期状態を確認してください。", branchLabel, scopeLabel, refCount)
	default:
		return noSourcesAnswer(branchLabel, scopeLabel, refCount)
	}
}

func emptyScopeAnswer(branchLabel, language string) string {
	switch normalizeUILanguage(language) {
	case "en":
		return fmt.Sprintf("There are no repositories/branches available for the selected scope (%s). In the admin page, check that team repository and branch permissions are configured.", branchLabel)
	case "ja":
		return fmt.Sprintf("選択した基準（%s）に質問可能なリポジトリ/ブランチがありません。管理者ページで、チームのリポジトリ権限とブランチプロファイルのリポジトリマッピングが両方設定されているか確認してください。", branchLabel)
	default:
		return fmt.Sprintf("선택한 기준(%s)에 질문 가능한 저장소/브랜치가 없습니다. 관리자 페이지에서 팀 저장소 권한과 브랜치 프로필의 저장소 매핑이 함께 설정되어 있는지 확인해 주세요.", branchLabel)
	}
}

// blockedMsgKO is the Korean-language security-rejection message, used as the
// default locale by blockedMessageForLanguage. Defined here alongside the other
// i18n strings so all localized messages are maintained in one place.
const blockedMsgKO = "죄송합니다. 해당 요청은 보안 정책상 답변드리기 어렵습니다.\n\n기술 지원 관련 정상적인 질문(제품 스펙, 기능, 구조, API 사용법 등)은 언제든지 도움드릴 수 있습니다."

func blockedMessageForLanguage(language string) string {
	switch normalizeUILanguage(language) {
	case "en":
		return "Sorry, this request cannot be answered due to the security policy.\n\nI can help with normal technical-support questions such as product specifications, features, architecture, and API usage."
	case "ja":
		return "申し訳ありません。このリクエストはセキュリティポリシー上、回答できません。\n\n製品仕様、機能、構造、API利用方法など、技術サポート関連の通常の質問にはいつでも対応できます。"
	default:
		return blockedMsgKO
	}
}

func localizedAskMessage(key, language string) string {
	switch normalizeUILanguage(language) {
	case "en":
		switch key {
		case "sync_workspace":
			return "Syncing the %s workspace for %s."
		case "local_search":
			return "Searching the local codebase index for related files."
		case "provider_search":
			return "Running fallback %s search for %s."
		case "codex_analyzing":
			return "Codex is analyzing the selected branch workspace."
		}
	case "ja":
		switch key {
		case "sync_workspace":
			return "%s 基準で %s ワークスペースを同期しています。"
		case "local_search":
			return "ローカルコードベースのインデックスで関連ファイルを検索しています。"
		case "provider_search":
			return "%s 基準で %s の補助検索を実行しています。"
		case "codex_analyzing":
			return "Codex が選択したブランチワークスペースを分析しています。"
		}
	default:
		switch key {
		case "sync_workspace":
			return "%s 기준으로 %s 워크스페이스를 동기화하는 중입니다."
		case "local_search":
			return "로컬 코드베이스 인덱스에서 관련 파일을 찾는 중입니다."
		case "provider_search":
			return "%s 기준으로 %s 보조 검색을 실행하는 중입니다."
		case "codex_analyzing":
			return "Codex가 선택한 브랜치 워크스페이스를 분석하는 중입니다."
		}
	}
	return key
}
