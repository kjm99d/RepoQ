import { useT } from "../../i18n";
import { Spinner } from "../../components/Spinner";
import { ScopeSelector } from "./ScopeSelector";
import { BranchSelector } from "./BranchSelector";
import { branchValue, projectBranches } from "./branchHelpers";
import { useUser } from "../../auth/UserContext";
import { useRouteContext } from "../../lib/RouteContext";
import type { QuestionAccess, RepositorySummary } from "../../types";

export function QNAWelcome({ summary, scope, selectedProjectID, selectedBranchName, onProjectChange, onBranchChange, rangeText: _rangeText, scopeHelpText, canAsk, selectedRepositoryCount, error }: { summary: RepositorySummary | null; scope: QuestionAccess | null; selectedProjectID: string; selectedBranchName: string; onProjectChange: (id: string) => void; onBranchChange: (id: string) => void; rangeText: string; scopeHelpText: string; canAsk: boolean; selectedRepositoryCount: number; error: string }) {
  const t = useT();
  const { me } = useUser();
  const { navigate } = useRouteContext();
  const selectedProject = (scope?.projects ?? []).find(project => String(project.id) === selectedProjectID);
  const visibleBranches = projectBranches(selectedProject);
  const selectedBranch = visibleBranches.find(branch => branchValue(branch) === selectedBranchName);
  const hasProjects = scope ? scope.project_count > 0 : (summary?.has_enabled_sources ?? false);
  const isAdmin = me?.role === "admin";

  if (scope && !hasProjects) {
    return (
      <section className="qna-empty-state" aria-label={t("qna.page.welcomeAria")}>
        {isAdmin ? (
          <div className="empty-state-card admin">
            <strong>{t("qna.emptyState.adminTitle")}</strong>
            <p>{t("qna.emptyState.adminBody")}</p>
            <div className="empty-state-actions" role="group" aria-label={t("qna.emptyState.adminTitle")}>
              <button type="button" onClick={() => navigate("/admin?tab=settings")}>{t("qna.emptyState.ctaConnectSource")}</button>
              {" "}
              <button type="button" className="secondary" onClick={() => navigate("/admin?tab=access")}>{t("qna.emptyState.ctaSetAccess")}</button>
            </div>
          </div>
        ) : (
          <div className="empty-state-card user">
            <strong>{t("qna.emptyState.userTitle")}</strong>
            <p>{t("qna.emptyState.userBody")}</p>
            <div className="empty-state-actions" role="group" aria-label={t("qna.emptyState.userTitle")}>
              <button type="button" className="secondary" disabled>{t("qna.emptyState.requestAccess")}</button>
            </div>
          </div>
        )}
      </section>
    );
  }

  return (
    <section className="qna-welcome" aria-label={t("qna.page.welcomeAria")}>
      <div className={`scope-card ${hasProjects ? "ready" : summary ? "warning" : ""}`}>
        <div>
          <strong>{error ? t("qna.messages.scopeCheckFailed") : scope ? (hasProjects ? t("qna.scope.ready") : t("qna.scope.noProjects")) : t("qna.scope.checking")}</strong>
          <p>{error ? error : (scope ? t("qna.scope.repoSearchSummary", { projects: scope.project_count, repos: scope.repository_count }) : t("qna.scope.loading"))}</p>
        </div>
        {scope ? <span className={`status-pill ${hasProjects ? "success" : "danger"}`}>{hasProjects ? "ready" : t("qna.scope.setupNeeded")}</span> : <Spinner />}
        <ScopeSelector scope={scope} selectedProjectID={selectedProjectID} onChange={onProjectChange} />
        <BranchSelector project={selectedProject} selectedProjectID={selectedProjectID} selectedBranchName={selectedBranchName} onChange={onBranchChange} />
        <div className="range-step-grid" aria-label={t("qna.scope.stepsAria")}>
          <div className={`range-step ${selectedProject ? "active" : "blocked"}`}><b>1</b><span>{t("qna.scope.project")}</span><strong>{selectedProject?.name || t("qna.scope.selectionRequired")}</strong></div>
          <div className={`range-step ${selectedBranch ? "active" : "blocked"}`}><b>2</b><span>{t("qna.scope.branch")}</span><strong>{selectedBranch?.name || t("qna.scope.selectionRequired")}</strong></div>
          <div className={`range-step ${selectedRepositoryCount > 0 ? "active" : "blocked"}`}><b>3</b><span>{t("qna.scope.searchRepositories")}</span><strong>{t("qna.scope.stepRepositoryCount", { count: selectedRepositoryCount })}</strong></div>
        </div>
        <p className={`notice ${canAsk ? "success" : "warning"}`}>{scopeHelpText}</p>
        {!!summary?.sample_repositories?.length && (
          <div className="scope-samples" aria-label={t("qna.scope.branchSampleAria")}>
            <strong>{t("qna.scope.branchSample")}</strong>
            {(summary.sample_repositories ?? []).map(repo => (
              <span key={`${repo.project_name}/${repo.repo_name}`}>{repo.project_name} / {repo.repo_name}<em>{repo.branch}</em></span>
            ))}
          </div>
        )}
      </div>
    </section>
  );
}
