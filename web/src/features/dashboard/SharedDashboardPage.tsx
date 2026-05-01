import { useEffect, useState } from "react";
import { api } from "../../api";
import { fmtDate } from "../../lib/fmtDate";
import { useT } from "../../i18n";
import { LoadingBlock } from "../../components/LoadingBlock";
import { Metric } from "../../components/Metric";
import { PageHeader } from "../../components/PageHeader";
import { PanelTitle } from "../../components/PanelTitle";
import { QualityDonut } from "./QualityDonut";
import { StackedStatusBar } from "./StackedStatusBar";
import { HorizontalBars } from "./HorizontalBars";
import { useUser } from "../../auth/UserContext";
import { useRouteContext } from "../../lib/RouteContext";
import type { DashboardSummary } from "../../types";

export function SharedDashboardPage() {
  const t = useT();
  const { me } = useUser();
  const { navigate } = useRouteContext();
  const [summary, setSummary] = useState<DashboardSummary | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    api<DashboardSummary>("/api/dashboard-summary")
      .then(setSummary)
      .catch(err => setError(err instanceof Error ? err.message : t("dashboard.summary.loadFailed")))
      .finally(() => setLoading(false));
  }, []);

  const isAdmin = me?.role === "admin";

  const feedback = summary?.feedback;
  const satisfactionValue = feedback?.rated_runs ? Math.round(feedback.satisfaction_rate) : 0;
  const satisfaction = feedback?.rated_runs ? `${satisfactionValue}%` : t("dashboard.summary.dataEmpty");
  const ratingRateValue = feedback?.total_runs ? Math.round(((feedback.rated_runs || 0) / feedback.total_runs) * 100) : 0;
  const ratingRate = feedback?.total_runs ? `${ratingRateValue}%` : "0%";
  const statusTotal = Math.max(1, (feedback?.completed_runs ?? 0) + (feedback?.failed_runs ?? 0) + (feedback?.blocked_runs ?? 0));
  const statusBars = [
    { label: t("dashboard.status.completed"), value: feedback?.completed_runs ?? 0, percent: Math.round(((feedback?.completed_runs ?? 0) / statusTotal) * 100), tone: "success" as const },
    { label: t("dashboard.status.failed"), value: feedback?.failed_runs ?? 0, percent: Math.round(((feedback?.failed_runs ?? 0) / statusTotal) * 100), tone: "danger" as const },
    { label: t("dashboard.status.blocked"), value: feedback?.blocked_runs ?? 0, percent: Math.round(((feedback?.blocked_runs ?? 0) / statusTotal) * 100), tone: "neutral" as const }
  ];
  const qualityBars = [
    { label: t("dashboard.feedback.helpful"), value: feedback?.helpful_runs ?? 0, tone: "success" as const },
    { label: t("dashboard.feedback.needsImprovement"), value: feedback?.unhelpful_runs ?? 0, tone: "danger" as const },
    { label: t("dashboard.status.unrated"), value: Math.max(0, (feedback?.total_runs ?? 0) - (feedback?.rated_runs ?? 0)), tone: "neutral" as const }
  ];

  return (
    <div className="page shared-dashboard-page">
      <PageHeader eyebrow="Team Quality Dashboard" title={t("dashboard.summary.title")} subtitle={t("dashboard.summary.subtitle")} />
      {loading && <LoadingBlock label={t("dashboard.summary.loading")} />}
      {error && <p className="notice danger" role="status">{error}</p>}
      <section className="panel ops-hero-panel">
        <div>
          <span className="eyebrow">Shared visibility</span>
          <h2>{t("dashboard.hero.title")}</h2>
          <p>{t("dashboard.hero.body")}</p>
        </div>
        <div className="setup-score" aria-label={t("dashboard.feedback.satisfaction")}><strong>{satisfaction}</strong><span>{t("dashboard.feedback.satisfaction")}</span></div>
      </section>
      <section className="ops-metrics metrics">
        <Metric label="AI/Codex" value={summary?.codex_available ? `${summary.codex_model || t("dashboard.summary.connected")}${summary.codex_reasoning_effort ? ` · ${summary.codex_reasoning_effort}` : ""}` : t("dashboard.summary.needsCheck")} badge={summary?.codex_available ? "success" : "danger"} />
        <Metric label={t("dashboard.summary.myProjects")} value={String(summary?.accessible_projects ?? 0)} badge={(summary?.accessible_projects ?? 0) > 0 ? "success" : "neutral"} />
        <Metric label={t("dashboard.summary.myRepositories")} value={String(summary?.accessible_repositories ?? 0)} badge={(summary?.accessible_repositories ?? 0) > 0 ? "success" : "neutral"} />
        <Metric label={t("dashboard.summary.myBranches")} value={String(summary?.accessible_branches ?? 0)} badge={(summary?.accessible_branches ?? 0) > 0 ? "success" : "neutral"} />
      </section>
      {!loading && !error && summary && (summary.feedback?.total_runs ?? 0) === 0 && (
        <section className="panel empty-state-card dashboard-empty-state">
          {isAdmin ? (
            <>
              <strong>{t("dashboard.emptyState.adminTitle")}</strong>
              <p>{t("dashboard.emptyState.adminBody")}</p>
              <div className="empty-state-actions" role="group" aria-label={t("dashboard.emptyState.adminTitle")}>
                <button type="button" onClick={() => navigate("/admin?tab=settings")}>{t("dashboard.emptyState.ctaConnectSource")}</button>
                {" "}
                <button type="button" className="secondary" onClick={() => navigate("/qa")}>{t("dashboard.emptyState.ctaQA")}</button>
              </div>
            </>
          ) : (
            <>
              <strong>{t("dashboard.emptyState.userTitle")}</strong>
              <p>{t("dashboard.emptyState.userBody")}</p>
              <div className="empty-state-actions" role="group" aria-label={t("dashboard.emptyState.userTitle")}>
                <button type="button" onClick={() => navigate("/qa")}>{t("dashboard.emptyState.ctaQA")}</button>
              </div>
            </>
          )}
        </section>
      )}
      <div className="dashboard-chart-grid">
        <section className="panel chart-panel satisfaction-chart-card">
          <PanelTitle title={t("dashboard.feedback.satisfactionTitle")} subtitle={t("dashboard.feedback.satisfactionSubtitle")} />
          <QualityDonut value={satisfactionValue} label={feedback?.rated_runs ? satisfaction : t("dashboard.feedback.ratingPending")} muted={!feedback?.rated_runs} />
          <div className="chart-caption">
            <span>{t("dashboard.feedback.ratedCount", { count: feedback?.rated_runs ?? 0 })}</span>
            <strong>{t("dashboard.feedback.helpfulCount", { helpful: feedback?.helpful_runs ?? 0, unhelpful: feedback?.unhelpful_runs ?? 0 })}</strong>
          </div>
        </section>
        <section className="panel chart-panel">
          <PanelTitle title={t("dashboard.status.statusTitle")} subtitle={t("dashboard.status.statusSubtitle")} />
          <StackedStatusBar items={statusBars} />
        </section>
        <section className="panel chart-panel">
          <PanelTitle title={t("dashboard.feedback.feedbackTitle")} subtitle={t("dashboard.feedback.feedbackSubtitle")} />
          <HorizontalBars items={qualityBars} total={Math.max(1, feedback?.total_runs ?? 0)} />
        </section>
      </div>
      <div className="panel-grid two">
        <section className="panel ops-next-actions">
          <PanelTitle title={t("dashboard.quality.qualityTitle")} subtitle={t("dashboard.quality.qualitySubtitle")} />
          <div className="feedback-summary-grid">
            <Metric label={t("dashboard.quality.totalQuestions")} value={String(feedback?.total_runs ?? 0)} />
            <Metric label={t("dashboard.status.completed")} value={String(feedback?.completed_runs ?? 0)} badge="success" />
            <Metric label={t("dashboard.status.failed")} value={String(feedback?.failed_runs ?? 0)} badge={(feedback?.failed_runs ?? 0) > 0 ? "danger" : "success"} />
            <Metric label={t("dashboard.quality.ratingRate")} value={ratingRate} />
            <Metric label={t("dashboard.feedback.helpful")} value={String(feedback?.helpful_runs ?? 0)} badge="success" />
            <Metric label={t("dashboard.feedback.needsImprovement")} value={String(feedback?.unhelpful_runs ?? 0)} badge={(feedback?.unhelpful_runs ?? 0) > 0 ? "danger" : "neutral"} />
          </div>
        </section>
        <section className="panel ops-next-actions">
          <PanelTitle title={t("dashboard.feedback.recentTitle")} subtitle={t("dashboard.feedback.recentSubtitle")} />
          <div className="feedback-recent-list">
            {(feedback?.recent_feedback ?? []).length === 0 && <p className="hint">{t("dashboard.feedback.noFeedback")}</p>}
            {(feedback?.recent_feedback ?? []).slice(0, 6).map(item => (
              <div key={item.id} className={`feedback-recent-item ${item.feedback_rating && item.feedback_rating > 0 ? "positive" : "negative"}`}>
                <span>{item.feedback_rating && item.feedback_rating > 0 ? t("dashboard.feedback.helpful") : t("dashboard.feedback.needsImprovement")}<em>{fmtDate(item.feedback_at || item.created_at)}</em></span>
                <strong>{item.feedback_comment || item.question}</strong>
              </div>
            ))}
          </div>
        </section>
      </div>
      <section className="panel current-range-card">
        <span>{t("dashboard.summary.sharedScope")}</span>
        <strong>{t("dashboard.summary.enabledReposOf", { provider: summary?.provider_label || "Provider", enabled: summary?.enabled_repositories ?? 0, total: summary?.total_repositories ?? 0 })}</strong>
        <p>{t("dashboard.summary.sharedScopeHelp")}</p>
      </section>
    </div>
  );
}
