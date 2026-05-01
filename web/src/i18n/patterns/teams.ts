import type { Pattern } from "./types";

// Patterns dealing with team / organization / branch-access phrasing.
export const teamPatterns: Pattern[] = [
  {
    pattern: /^(.+)에서 저장소와 브랜치를 동기화 중입니다\.$/,
    replace: lang => (_, provider) =>
      lang === "en"
        ? `Syncing repositories and branches from ${provider}.`
        : `${provider} からリポジトリとブランチを同期しています。`,
  },
  {
    pattern: /^(.+) RepoQ 사용 여부$/,
    replace: lang => (_, name) =>
      lang === "en" ? `${name} RepoQ enabled state` : `${name} RepoQ 使用状態`,
  },
  {
    pattern: /^"(.+)" 질문 범위를 삭제할까요\?$/,
    replace: lang => (_, name) =>
      lang === "en" ? `Delete question scope "${name}"?` : `質問範囲「${name}」を削除しますか？`,
  },
  {
    pattern: /^(.+) · (\d+)개 저장소가 이 질문 기준에 포함됩니다\.$/,
    replace: lang => (_, project, n) =>
      lang === "en"
        ? `${project} · ${n} repositories are included in this question basis.`
        : `${project}・${n}個のリポジトリがこの質問基準に含まれます。`,
  },
  {
    pattern: /^"(.+)" 팀을 삭제할까요\?$/,
    replace: lang => (_, name) =>
      lang === "en" ? `Delete team "${name}"?` : `チーム「${name}」を削除しますか？`,
  },
  {
    pattern: /^"\/" 아래에 "(.+)" 조직을 추가했습니다\.$/,
    replace: lang => (_, name) =>
      lang === "en"
        ? `Added organization "${name}" under "/".`
        : `「/」配下に組織「${name}」を追加しました。`,
  },
  {
    pattern: /^"(.+)" 하위 조직 이름을 입력하세요\.$/,
    replace: lang => (_, name) =>
      lang === "en"
        ? `Enter the child organization name under "${name}".`
        : `「${name}」の下位組織名を入力してください。`,
  },
  {
    pattern: /^"(.+)" 아래에 "(.+)" 조직을 추가했습니다\.$/,
    replace: lang => (_, parent, name) =>
      lang === "en"
        ? `Added organization "${name}" under "${parent}".`
        : `「${parent}」配下に組織「${name}」を追加しました。`,
  },
  {
    pattern: /^"(.+)" 조직을 삭제할까요\? 하위 조직은 최상위로 이동될 수 있습니다\.$/,
    replace: lang => (_, name) =>
      lang === "en"
        ? `Delete organization "${name}"? Child organizations may move to the top level.`
        : `組織「${name}」を削除しますか？下位組織は最上位へ移動される場合があります。`,
  },
  {
    pattern: /^"(.+)" 조직을 삭제했습니다\.$/,
    replace: lang => (_, name) =>
      lang === "en" ? `Deleted organization "${name}".` : `組織「${name}」を削除しました。`,
  },
  {
    pattern: /^(.+) (접기|펼치기)$/,
    replace: lang => (_, name, action) =>
      lang === "en"
        ? `${name} ${action === "접기" ? "collapse" : "expand"}`
        : `${name} ${action === "접기" ? "折りたたむ" : "展開"}`,
  },
  {
    pattern: /^· 하위 (\d+)$/,
    replace: lang => (_, n) =>
      lang === "en" ? `· ${n} child` : `・下位 ${n}`,
  },
  {
    pattern: /^(.+) 조직 빠른 작업$/,
    replace: lang => (_, name) =>
      lang === "en" ? `${name} quick organization actions` : `${name} 組織クイック操作`,
  },
  {
    pattern: /^(.+) 팀이 Q&A에서 사용할 수 있는 저장소와 질문 기준 브랜치입니다\.$/,
    replace: lang => (_, name) =>
      lang === "en"
        ? `Repositories and question branches available to team ${name} in Q&A.`
        : `${name} チームが Q&A で使用できるリポジトリと質問基準ブランチです。`,
  },
  {
    pattern: /^RepoQ 사용 (\d+)개 · Q&A 표시 후보 (\d+)개$/,
    replace: lang => (_, enabled, candidates) =>
      lang === "en"
        ? `RepoQ enabled ${enabled} · Q&A candidates ${candidates}`
        : `RepoQ 使用 ${enabled}件・Q&A 表示候補 ${candidates}件`,
  },
  {
    pattern: /^조직도 (\d+)개 팀$/,
    replace: lang => (_, n) =>
      lang === "en" ? `Organization chart · ${n} teams` : `組織図・${n}チーム`,
  },
  {
    pattern: /^전체 (\d+)명$/,
    replace: lang => (_, n) =>
      lang === "en" ? `All ${n}` : `すべて ${n}名`,
  },
  {
    pattern: /^소속 (\d+)명$/,
    replace: lang => (_, n) =>
      lang === "en" ? `Assigned ${n}` : `所属 ${n}名`,
  },
  {
    pattern: /^미소속 (\d+)명$/,
    replace: lang => (_, n) =>
      lang === "en" ? `Unassigned ${n}` : `未所属 ${n}名`,
  },
  {
    pattern: /^(.+) 브랜치 선택$/,
    replace: lang => (_, name) =>
      lang === "en" ? `Select ${name} branch` : `${name} ブランチ選択`,
  },
  {
    pattern: /^(.+) 사용자의 팀을 수정했습니다\.$/,
    replace: lang => (_, name) =>
      lang === "en" ? `Updated teams for user ${name}.` : `${name} ユーザーのチームを更新しました。`,
  },
  {
    pattern: /^(\d+)명 표시 · 전체 (\d+)명 · 팀 수정은 선택한 사용자만 펼칩니다\.$/,
    replace: lang => (_, shown, total) =>
      lang === "en"
        ? `${shown} shown · ${total} total · only the selected user's team editor expands.`
        : `${shown}名表示・全${total}名・チーム編集は選択したユーザーのみ展開します。`,
  },
  {
    pattern: /^팀 (\d+)$/,
    replace: lang => (_, id) =>
      lang === "en" ? `Team ${id}` : `チーム ${id}`,
  },
];
