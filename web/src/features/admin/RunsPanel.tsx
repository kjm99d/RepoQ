import { useEffect, useMemo, useState } from "react";
import { api } from "../../api";
import { useT } from "../../i18n";
import { fmtDate } from "../../lib/fmtDate";
import { statusLabel } from "../../lib/statusLabel";
import { feedbackLabel } from "../../lib/feedbackLabel";
import { useDebouncedValue } from "../../lib/useDebouncedValue";
import { LoadingBlock } from "../../components/LoadingBlock";
import { Metric } from "../../components/Metric";
import { PanelTitle } from "../../components/PanelTitle";
import { StatusBadge } from "../../components/StatusBadge";
import { FeedbackBadge } from "../../components/FeedbackBadge";
import { MarkdownMessage } from "../markdown/MarkdownMessage";
import type { QARun, RunsPageResponse } from "../../types";

export function RunsPanel() {
  const t = useT();
  const [runs, setRuns] = useState<QARun[]>([]);
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [runPage, setRunPage] = useState(1);
  const [totalRuns, setTotalRuns] = useState(0);
  const [selected, setSelected] = useState<QARun | null>(null);
  const [loading, setLoading] = useState(true);
  const runPageSize = 50;
  const debouncedQuery = useDebouncedValue(query, 300);

  useEffect(() => {
    const ctrl = new AbortController();
    setLoading(true);
    const params = new URLSearchParams({
      limit: String(runPageSize),
      offset: String((runPage - 1) * runPageSize),
      q: debouncedQuery,
      status: statusFilter
    });
    api<RunsPageResponse>(`/admin/api/runs?${params.toString()}`, { signal: ctrl.signal })
      .then(result => {
        if (ctrl.signal.aborted) return;
        setRuns(result.runs ?? []);
        setTotalRuns(result.total ?? 0);
      })
      .catch(() => {})
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => { ctrl.abort(); };
  }, [runPage, debouncedQuery, statusFilter]);
  const totalRunPages = Math.max(1, Math.ceil(totalRuns / runPageSize));
  useEffect(() => {
    setRunPage(1);
  }, [debouncedQuery, statusFilter]);
  useEffect(() => {
    setRunPage(page => Math.min(page, totalRunPages));
  }, [totalRunPages]);
  const stats = useMemo(() => ({
    total: totalRuns,
    failed: runs.filter(r => r.status === "failed").length,
    blocked: runs.filter(r => r.blocked).length,
    rated: runs.filter(r => (r.feedback_rating || 0) !== 0).length
  }), [runs, totalRuns]);
  const summaryText = t("admin.runs.summary", { total: totalRuns, page: runPage, totalPages: totalRunPages, pageSize: runPageSize });
  const pageText = t("admin.runs.pageOf", { page: runPage, total: totalRunPages });

  return (
    <div className="panel-grid runs">
      <section className="panel">
        <div className="panel-head">
          <div>
            <PanelTitle title={t("admin.runs.monitoring")} subtitle={summaryText} />
          </div>
          <div className="runs-toolbar">
            <input className="search" aria-label={t("admin.runs.searchAria")} value={query} onChange={e => setQuery(e.target.value)} placeholder={t("admin.runs.searchPlaceholder")} />
            <select value={statusFilter} onChange={e => setStatusFilter(e.target.value)} aria-label={t("admin.runs.statusFilterAria")}>
              <option value="all">{t("admin.runs.allStatus")}</option>
              <option value="completed">{t("admin.runs.completed")}</option>
              <option value="failed">{t("admin.runs.failed")}</option>
              <option value="blocked">{t("admin.runs.blocked")}</option>
              <option value="running">{t("admin.runs.running")}</option>
            </select>
          </div>
        </div>
        <div className="metrics">
          <Metric label={t("admin.runs.searchResults")} value={String(stats.total)} />
          <Metric label={t("admin.runs.currentPageFailures")} value={String(stats.failed)} />
          <Metric label={t("admin.runs.currentPageBlocked")} value={String(stats.blocked)} />
          <Metric label={t("admin.runs.currentPageRatings")} value={String(stats.rated)} />
        </div>
        {loading && <LoadingBlock label={t("admin.runs.loading")} />}
        <div className="table-wrap">
          <table className="data-table">
            <thead><tr><th>{t("admin.runs.time")}</th><th>{t("admin.runs.user")}</th><th>{t("admin.runs.status")}</th><th>{t("admin.runs.rating")}</th><th>{t("admin.runs.question")}</th></tr></thead>
            <tbody>
              {runs.length === 0 && !loading && <tr><td colSpan={5} className="empty-table">{t("admin.runs.empty")}</td></tr>}
              {runs.map(r => <tr key={r.id} role="button" tabIndex={0} aria-pressed={selected?.id === r.id} onClick={() => setSelected(r)} onKeyDown={e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); setSelected(r); } }} className={selected?.id === r.id ? "selected" : ""}><td>{fmtDate(r.created_at)}</td><td>{r.actor_username || "-"}</td><td><StatusBadge status={r.status} blocked={r.blocked} /></td><td><FeedbackBadge rating={r.feedback_rating || 0} /></td><td className="question-cell">{r.question}</td></tr>)}
            </tbody>
          </table>
        </div>
        {totalRuns > runPageSize && (
          <div className="pagination-bar" aria-label={t("admin.runs.pageAria")}>
            <button type="button" className="secondary" disabled={runPage <= 1} onClick={() => setRunPage(page => Math.max(1, page - 1))}>{t("admin.runs.previous")}</button>
            <span>{pageText}</span>
            <button type="button" className="secondary" disabled={runPage >= totalRunPages} onClick={() => setRunPage(page => Math.min(totalRunPages, page + 1))}>{t("admin.runs.next")}</button>
          </div>
        )}
      </section>
      <section className="panel run-detail">
        <PanelTitle title={t("admin.runs.details")} subtitle={t("admin.runs.detailsHelp")} />
        {selected ? <>
          <div className="kv-list">
            <Metric label={t("admin.runs.user")} value={selected.actor_username || "-"} />
            <Metric label={t("admin.runs.status")} value={selected.blocked ? t("admin.runs.blocked") : statusLabel(selected.status)} badge={selected.blocked ? "danger" : selected.status === "completed" ? "success" : selected.status === "failed" ? "danger" : "neutral"} />
            <Metric label={t("admin.runs.satisfaction")} value={feedbackLabel(selected.feedback_rating || 0)} badge={(selected.feedback_rating || 0) > 0 ? "success" : (selected.feedback_rating || 0) < 0 ? "danger" : "neutral"} />
          </div>
          {!!selected.feedback_comment && (
            <article className="run-content-card feedback-note">
              <div className="run-content-head"><span>{t("admin.runs.userComment")}</span><strong>{fmtDate(selected.feedback_at || selected.created_at)}</strong></div>
              <MarkdownMessage text={selected.feedback_comment} />
            </article>
          )}
          <article className="run-content-card question">
            <div className="run-content-head">
              <span>{t("admin.runs.question")}</span>
              <strong>{fmtDate(selected.created_at)}</strong>
            </div>
            <MarkdownMessage text={selected.question || "-"} />
          </article>
          <article className={`run-content-card answer ${selected.error ? "error" : ""}`}>
            <div className="run-content-head">
              <span>{selected.error ? t("admin.runs.error") : t("admin.runs.answer")}</span>
              <strong>{statusLabel(selected.status)}</strong>
            </div>
            <MarkdownMessage text={selected.answer || selected.error || "-"} />
          </article>
        </> : <p className="hint">{t("admin.runs.selectPrompt")}</p>}
      </section>
    </div>
  );
}
