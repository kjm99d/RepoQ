import { useT } from "../../i18n";
import type { QuestionAccess } from "../../types";

export function ScopeSelector({ scope, selectedProjectID, onChange, compact = false }: { scope: QuestionAccess | null; selectedProjectID: string; onChange: (id: string) => void; compact?: boolean }) {
  const t = useT();
  const disabled = !scope || !scope.has_access;
  const projects = scope?.projects ?? [];
  return (
    <label className={`scope-selector ${compact ? "compact" : ""}`}>{t("qna.scope.projectLabel")}
      <select value={selectedProjectID} disabled={disabled} onChange={e => onChange(e.target.value)}>
        <option value="">{t("qna.scope.projectRequired")}</option>
        {projects.map(project => (
          <option key={project.id} value={project.id}>{project.name} ({project.repository_count})</option>
        ))}
      </select>
      {!compact && <span className="field-help">{t("qna.scope.projectHelp")}</span>}
    </label>
  );
}
