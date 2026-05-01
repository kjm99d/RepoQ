import { pluralForm, type Pattern } from "./types";

// Patterns that translate count-style suffixes ("N개", "N건", "N명", ...).
// Anchored variants come first so they match before the global ones.
export const countPatterns: Pattern[] = [
  {
    pattern: /^(\d+)개 브랜치 허용$/,
    replace: lang => (_, n) =>
      lang === "en"
        ? pluralForm(lang, Number(n)) === "one" ? `${n} branch allowed` : `${n} branches allowed`
        : `${n}個のブランチを許可`,
  },
  {
    pattern: /^(\d+)\/(\d+)개 RepoQ 사용$/,
    replace: lang => (_, a, b) =>
      lang === "en" ? `${a}/${b} RepoQ enabled` : `${a}/${b}個 RepoQ 使用`,
  },
  {
    pattern: /^(\d+)\/(\d+)개 팀 설정$/,
    replace: lang => (_, a, b) =>
      lang === "en" ? `${a}/${b} teams configured` : `${a}/${b}チーム設定済み`,
  },
  {
    pattern: /^(\d+)건 평가됨 · 좋아요 (\d+) \/ 개선 필요 (\d+)$/,
    replace: lang => (_, rated, good, bad) =>
      lang === "en"
        ? `${rated} ratings · Helpful ${good} / Needs improvement ${bad}`
        : `${rated}件評価済み・よかった ${good} / 改善が必要 ${bad}`,
  },
  {
    pattern: /^동기화 완료: 프로젝트 (\d+)개, 저장소 (\d+)개$/,
    replace: lang => (_, p, r) =>
      lang === "en"
        ? `Sync complete: ${p} projects, ${r} repositories`
        : `同期完了: プロジェクト ${p}個、リポジトリ ${r}個`,
  },
  {
    pattern: /^(\d+)개 표시 · (\d+)개 RepoQ 사용 \/ 전체 (\d+)개$/,
    replace: lang => (_, shown, enabled, total) =>
      lang === "en"
        ? `${shown} shown · ${enabled} RepoQ enabled / ${total} total`
        : `${shown}件表示・${enabled}件 RepoQ 使用 / 全${total}件`,
  },
  {
    pattern: /^(\d+)개 전체 브랜치 · 입력하면 검색됩니다$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} total branches · type to search` : `全${n}ブランチ・入力すると検索されます`,
  },
  {
    pattern: /^(\d+)개 검색 결과$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} search results` : `${n}件の検索結果`,
  },
  {
    pattern: /^상위 (\d+)개만 표시 중 · 더 좁게 검색하세요$/,
    replace: lang => (_, n) =>
      lang === "en" ? `Showing top ${n} only · narrow your search` : `上位${n}件のみ表示中・さらに絞り込んでください`,
  },
  {
    pattern: /^(\d+)개 브랜치 허용 · Q&A에 실제로 표시될 범위를 설정합니다\.$/,
    replace: lang => (_, n) =>
      lang === "en"
        ? `${n} branches allowed · configure what will actually appear in Q&A.`
        : `${n}個のブランチ許可・Q&Aに実際に表示される範囲を設定します。`,
  },
  {
    pattern: /^(\d+)개 브랜치 · 검색해서 선택하세요$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} branches · search and select` : `${n}個のブランチ・検索して選択してください`,
  },
  {
    pattern: /^(\d+)(?:건| items) 검색됨 · (\d+) \/ (\d+) 페이지 · 페이지당 (\d+)(?:건| items)$/,
    replace: lang => (_, total, page, pages, size) =>
      lang === "en"
        ? `${total} found · ${page} / ${pages} pages · ${size} per page`
        : `${total}件検索・${page} / ${pages}ページ・1ページ${size}件`,
  },
  {
    pattern: /^(\d+) \/ (\d+) 페이지$/,
    replace: lang => (_, page, pages) =>
      lang === "en" ? `${page} / ${pages} pages` : `${page} / ${pages}ページ`,
  },
  {
    pattern: /^(.+)개 저장소$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} repositories` : `${n}個のリポジトリ`,
  },
  {
    pattern: /^(.+)개 프로젝트$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} projects` : `${n}個のプロジェクト`,
  },
  {
    pattern: /^(.+)개 브랜치$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} branches` : `${n}個のブランチ`,
  },
  {
    pattern: /^(\d+)개 팀$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} teams` : `${n}チーム`,
  },
  {
    pattern: /^(\d+)개$/,
    replace: lang => (_, n) =>
      lang === "en"
        ? pluralForm(lang, Number(n)) === "one" ? `${n} item` : `${n} items`
        : `${n}件`,
  },
  {
    pattern: /^([\d,]+)자$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} chars` : `${n}文字`,
  },
  {
    pattern: /^(.+)명$/,
    replace: lang => (_, n) =>
      lang === "en"
        ? pluralForm(lang, Number(n)) === "one" ? `${n} user` : `${n} users`
        : `${n}名`,
  },
  {
    pattern: /^(.+)팀$/,
    replace: lang => (_, n) =>
      lang === "en" ? `${n} teams` : `${n}チーム`,
  },
  {
    pattern: /^(.+) (\d+)건$/,
    replace: lang => (_, label, n) =>
      lang === "en" ? `${label} ${n} items` : `${label} ${n}件`,
  },
  {
    pattern: /^(.+)건$/,
    replace: lang => (_, n) =>
      lang === "en"
        ? pluralForm(lang, Number(n)) === "one" ? `${n} item` : `${n} items`
        : `${n}件`,
  },
];

// Global (non-anchored) count substitutions applied near the end of the
// pipeline so they only catch leftover phrases.
export const countPatternsGlobal: Pattern[] = [
  {
    pattern: /(\d+)개 프로젝트/g,
    replace: lang => (lang === "en" ? "$1 projects" : "$1個のプロジェクト"),
  },
  {
    pattern: /(\d+)개 저장소/g,
    replace: lang => (lang === "en" ? "$1 repositories" : "$1個のリポジトリ"),
  },
  {
    pattern: /(\d+)개 브랜치/g,
    replace: lang => (lang === "en" ? "$1 branches" : "$1個のブランチ"),
  },
  {
    pattern: /(\d+)개 허용 브랜치/g,
    replace: lang => (lang === "en" ? "$1 allowed branches" : "$1個の許可ブランチ"),
  },
  {
    pattern: /(\d+)명/g,
    replace: lang => (lang === "en" ? "$1 users" : "$1名"),
  },
  {
    pattern: /(\d+)팀/g,
    replace: lang => (lang === "en" ? "$1 teams" : "$1チーム"),
  },
  {
    pattern: /(\d+)건/g,
    replace: lang => (lang === "en" ? "$1 items" : "$1件"),
  },
  {
    pattern: /평가 (\d+)건/g,
    replace: lang => (lang === "en" ? "$1 ratings" : "評価 $1件"),
  },
  {
    pattern: /좋아요 (\d+) · 개선 필요 (\d+)/g,
    replace: lang =>
      lang === "en" ? "Helpful $1 · Needs improvement $2" : "よかった $1・改善が必要 $2",
  },
  {
    pattern: /(.+) · (.+) · (\d+)개 저장소/g,
    replace: lang => (_, a, b, c) =>
      lang === "en" ? `${a} · ${b} · ${c} repositories` : `${a} · ${b} · ${c}個のリポジトリ`,
  },
];
