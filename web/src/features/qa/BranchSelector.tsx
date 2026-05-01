import { useT } from "../../i18n";
import type { ScopeProject } from "../../types";
import { branchValue, projectBranches } from "./branchHelpers";

export function BranchSelector({ project, selectedProjectID, selectedBranchName, onChange, compact = false }: { project?: ScopeProject; selectedProjectID: string; selectedBranchName: string; onChange: (id: string) => void; compact?: boolean }) {
  const t = useT();
  const branches = projectBranches(project);
  const disabled = !selectedProjectID || !project;
  return (
    <label className={`scope-selector branch-scope-selector ${compact ? "compact" : ""}`}>{t("qna.scope.branch")}
      <select value={disabled ? "" : selectedBranchName} disabled={disabled} onChange={e => onChange(e.target.value)}>
        <option value="">{disabled ? t("qna.scope.selectProjectFirst") : t("qna.scope.branchRequired")}</option>
        {branches.map(branch => (
          <option key={`${branch.project_id}-${branch.name}`} value={branchValue(branch)}>{branch.name} ({t("qna.scope.branchOptionRepoCount", { count: branch.repository_count || branch.repositories?.length || 0 })})</option>
        ))}
      </select>
      {!compact && <span className="field-help">{t("qna.scope.branchHelp")}</span>}
    </label>
  );
}
