import type { Repository } from "../../../types";

export function splitBranchAccessInput(value: string) {
  return [...new Set(value
    .split(/[\n,]+/)
    .map(item => item.trim())
    .filter(Boolean))];
}

export function branchAccessCount(draft: Record<number, string>) {
  return Object.values(draft).reduce((sum, value) => sum + splitBranchAccessInput(value).length, 0);
}

export function qnaVisibility(repo: Repository, selectedBranches: string[]) {
  if (!repo.enabled) return { label: "Q&A 표시 안 됨", reason: "소스 관리에서 비활성", tone: "danger" as const };
  if (selectedBranches.length === 0) return { label: "Q&A 표시 안 됨", reason: "질문 가능 브랜치 없음", tone: "neutral" as const };
  return { label: "Q&A 표시됨", reason: `${selectedBranches.length}개 브랜치 허용`, tone: "success" as const };
}
