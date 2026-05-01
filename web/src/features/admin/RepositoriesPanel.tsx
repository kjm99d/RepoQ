import { useCallback, useEffect, useMemo, useState } from "react";
import { api, apiArray } from "../../api";
import { useT } from "../../i18n";
import { Spinner } from "../../components/Spinner";
import { LoadingBlock } from "../../components/LoadingBlock";
import { PanelTitle } from "../../components/PanelTitle";
import { RepositoryEditor } from "./RepositoryEditor";
import { useRouteContext } from "../../lib/RouteContext";
import type { HealthStatus, Repository, RepositoryFilter, StatusTone } from "../../types";

export function RepositoriesPanel() {
  const t = useT();
  const { navigate } = useRouteContext();
  const [repos, setRepos] = useState<Repository[]>([]);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<RepositoryFilter>("all");
  const [selectedID, setSelectedID] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState<number | null>(null);
  const [syncing, setSyncing] = useState(false);
  const [sourceConfigured, setSourceConfigured] = useState(false);
  const [status, setStatus] = useState<{ text: string; tone: StatusTone } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [repositoriesResult, healthResult] = await Promise.allSettled([
        apiArray<Repository>("/admin/api/repositories"),
        api<HealthStatus>("/health")
      ]);

      if (healthResult.status === "fulfilled") {
        setSourceConfigured(Boolean(healthResult.value.source_configured || healthResult.value.azure_configured));
      } else {
        setSourceConfigured(false);
      }

      if (repositoriesResult.status === "rejected") {
        throw repositoriesResult.reason;
      }

      const list = repositoriesResult.value;
      setRepos(list);
      setSelectedID(prev => prev && list.some(repo => repo.id === prev) ? prev : list[0]?.id ?? null);
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.repositories.loadFailed"), tone: "danger" });
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => { void load(); }, [load]);

  async function handleSync() {
    if (!sourceConfigured) {
      setStatus({ text: t("admin.repositories.syncRequiresConnection"), tone: "neutral" });
      return;
    }

    setSyncing(true);
    setStatus(null);
    try {
      await api<Record<string, unknown>>("/admin/api/sync", { method: "POST" });
      setStatus({ text: t("admin.connection.syncSuccess", { projects: 0, repos: 0 }), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.connection.syncFailed"), tone: "danger" });
    } finally {
      setSyncing(false);
    }
  }

  const stats = useMemo(() => ({
    total: repos.length,
    enabled: repos.filter(r => r.enabled).length,
    disabled: repos.filter(r => !r.enabled).length
  }), [repos]);

  const filtered = repos.filter(r => {
    const matchesQuery = `${r.project_name} ${r.name}`.toLowerCase().includes(query.toLowerCase());
    const matchesFilter = filter === "all" || (filter === "enabled" ? r.enabled : !r.enabled);
    return matchesQuery && matchesFilter;
  });
  const selectedRepo = repos.find(repo => repo.id === selectedID) ?? null;
  const showEmptyCatalog = !loading && repos.length === 0 && !query && filter === "all";
  const canSyncSources = sourceConfigured && !syncing;

  async function patch(id: number, body: Partial<Repository>, okMessage?: string) {
    setSaving(id);
    setStatus(null);
    try {
      await api(`/admin/api/repositories/${id}`, { method: "PATCH", body: JSON.stringify(body) });
      setRepos(prev => prev.map(r => r.id === id ? { ...r, ...body } : r));
      setStatus({ text: okMessage ?? t("admin.repositories.saveSuccess"), tone: "success" });
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.repositories.saveFailed"), tone: "danger" });
    } finally {
      setSaving(null);
    }
  }

  return (
    <div className="repo-layout">
      <section className="panel repo-list-panel">
        <div className="panel-head">
          <PanelTitle title={t("admin.repositories.title")} subtitle={t("admin.repositories.subtitle", { filtered: filtered.length, enabled: stats.enabled, total: stats.total })} />
          <input className="search" aria-label={t("admin.repositories.searchAria")} value={query} onChange={e => setQuery(e.target.value)} placeholder={t("admin.repositories.searchPlaceholder")} />
        </div>
        <div className="repo-toolbar" aria-label={t("admin.repositories.filterAria")}>
          <button type="button" className={filter === "all" ? "active" : ""} onClick={() => setFilter("all")}>{t("admin.repositories.filterAll")} {stats.total}</button>
          <button type="button" className={filter === "enabled" ? "active" : ""} onClick={() => setFilter("enabled")}>RepoQ {t("admin.repositories.filterEnabled")} {stats.enabled}</button>
          <button type="button" className={filter === "disabled" ? "active" : ""} onClick={() => setFilter("disabled")}>{t("admin.repositories.filterDisabled")} {stats.disabled}</button>
        </div>
        <p className="repo-selection-help">{t("admin.repositories.selectionHelp")}</p>
        {status && <p className={`notice ${status.tone}`} role="status">{status.text}</p>}
        {loading && <LoadingBlock label={t("admin.repositories.loading")} />}
        {showEmptyCatalog ? (
          <div className="empty-state-card repo-empty-card">
            <strong>{t("admin.repositories.emptyTitle")}</strong>
            <p>{t("admin.repositories.emptyBody")}</p>
            <div className="empty-state-actions" role="group" aria-label={t("admin.repositories.emptyTitle")}>
              <button type="button" onClick={() => navigate("/admin?tab=settings")}>{t("admin.repositories.ctaSystemSettings")}</button>
              <button
                type="button"
                className="secondary"
                disabled={!canSyncSources}
                title={!sourceConfigured ? t("admin.repositories.syncRequiresConnection") : undefined}
                onClick={handleSync}
              >
                {syncing ? <><Spinner /> {t("admin.connection.syncing")}</> : t("admin.repositories.ctaSync")}
              </button>
            </div>
            {!sourceConfigured && <p className="field-help repo-empty-help">{t("admin.repositories.syncRequiresConnection")}</p>}
          </div>
        ) : (
          <div className="table-wrap repo-table-wrap">
            <table className="data-table repo-list-table">
              <thead><tr><th>{t("admin.repositories.colUseRepoQ")}</th><th>{t("admin.repositories.colRepository")}</th></tr></thead>
              <tbody>
                {filtered.length === 0 && !loading && (
                  <tr><td colSpan={2} className="empty-table">{t("admin.repositories.empty")}</td></tr>
                )}
                {filtered.map(repo => <tr key={repo.id} className={`repo-select-row ${selectedID === repo.id ? "selected" : ""} ${!repo.enabled ? "muted-row" : ""}`} role="button" tabIndex={0} aria-pressed={selectedID === repo.id} onClick={() => setSelectedID(repo.id)} onKeyDown={e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); setSelectedID(repo.id); } }}>
                  <td><label className="switch" onClick={e => e.stopPropagation()}><input aria-label={t("admin.repositories.useRepoQAria", { name: repo.name })} type="checkbox" checked={repo.enabled} disabled={saving === repo.id} onChange={e => patch(repo.id, { enabled: e.target.checked }, e.target.checked ? t("admin.repositories.enabledChange") : t("admin.repositories.disabledChange"))} /><span /></label></td>
                  <td className="repo-main-cell">
                    <strong>{repo.name}</strong>
                    <span>{repo.project_name}</span>
                    <span className="repo-row-meta">
                      <em>{repo.enabled ? t("admin.repositories.useRepoQRequiresAccess") : t("admin.repositories.disabled")}</em>
                      <em>{repo.repository_instructions?.trim() ? t("admin.repositories.instructionsSet") : t("admin.repositories.noInstructions")}</em>
                      {repo.web_url && <a className="repo-inline-link" href={repo.web_url} target="_blank" rel="noopener noreferrer" onClick={e => e.stopPropagation()}>{t("admin.repositories.openRepo")}</a>}
                    </span>
                  </td>
                </tr>)}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <RepositoryEditor
        repo={selectedRepo}
        saving={!!selectedRepo && saving === selectedRepo.id}
        onSave={body => selectedRepo ? patch(selectedRepo.id, body, body.repository_instructions !== undefined ? t("admin.repositories.instructionsSaved") : t("admin.repositories.saveSuccess")) : Promise.resolve()}
      />
    </div>
  );
}
