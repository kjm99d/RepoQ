import type { Pattern } from "./types";

// Patterns that translate "scope/range" style sentences carrying provider,
// project, branch names, etc.
export const rangePatterns: Pattern[] = [
  {
    pattern: /^(.+) · RepoQ 사용 저장소 (\d+)\/(\d+)개$/,
    replace: lang => (_, provider, enabled, total) =>
      lang === "en"
        ? `${provider} · RepoQ-enabled repositories ${enabled}/${total}`
        : `${provider}・RepoQ 使用リポジトリ ${enabled}/${total}`,
  },
  {
    pattern: /^(.+) · RepoQ 사용 저장소$/,
    replace: lang => (_, provider) =>
      lang === "en"
        ? `${provider} · RepoQ-enabled repositories`
        : `${provider}・RepoQ 使用リポジトリ`,
  },
  {
    pattern: /^답변 만족도 (.+)$/,
    replace: lang => (_, label) =>
      lang === "en" ? `Answer satisfaction ${label}` : `回答満足度 ${label}`,
  },
  {
    pattern: /^(.+)개 프로젝트 · (.+)개 저장소에 질문할 수 있습니다\.$/,
    replace: lang => (_, p, r) =>
      lang === "en"
        ? `You can ask questions across ${p} projects · ${r} repositories.`
        : `${p}個のプロジェクト・${r}個のリポジトリに質問できます。`,
  },
  {
    pattern: /^선택한 프로젝트의 (.+) 브랜치에 매핑된 저장소만 검색합니다\.$/,
    replace: lang => (_, branch) =>
      lang === "en"
        ? `Only repositories mapped to the ${branch} branch of the selected project will be searched.`
        : `選択したプロジェクトの ${branch} ブランチにマッピングされたリポジトリのみ検索します。`,
  },
  {
    pattern: /^(\d+)개 프로젝트 중 1개 선택 · 선택 프로젝트의 (\d+)개 브랜치 중 1개 선택$/,
    replace: lang => (_, p, b) =>
      lang === "en"
        ? `Select 1 of ${p} projects · select 1 of ${b} branches in the selected project`
        : `${p}個のプロジェクトから1つ選択・選択プロジェクトの${b}個のブランチから1つ選択`,
  },
];
