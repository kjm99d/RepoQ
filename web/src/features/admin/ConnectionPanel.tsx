import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import { api } from "../../api";
import { useT } from "../../i18n";
import { fmtDate } from "../../lib/fmtDate";
import { Spinner } from "../../components/Spinner";
import { LoadingBlock } from "../../components/LoadingBlock";
import { Metric } from "../../components/Metric";
import { PanelTitle } from "../../components/PanelTitle";
import type { AzureConnection, HealthStatus, StatusTone } from "../../types";

type SummaryTone = "success" | "danger" | "neutral";

function StatusSummaryCard({
  label,
  value,
  hint,
  tone
}: {
  label: string;
  value: string;
  hint: string;
  tone: SummaryTone;
}) {
  return (
    <div className={`connection-status-card ${tone}`}>
      <span>{label}</span>
      <strong>{value}</strong>
      <small>{hint}</small>
    </div>
  );
}

export function ConnectionPanel() {
  const t = useT();
  const [connection, setConnection] = useState<AzureConnection | null>(null);
  const [health, setHealth] = useState<HealthStatus | null>(null);
  const [provider, setProvider] = useState<"azure" | "github">("azure");
  const [organization, setOrganization] = useState("");
  const [pat, setPat] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [status, setStatus] = useState<{ text: string; tone: StatusTone } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [conn, nextHealth] = await Promise.all([
        api<AzureConnection>("/admin/api/connection"),
        api<HealthStatus>("/health")
      ]);
      setConnection(conn);
      setHealth(nextHealth);
      const nextProvider = conn.provider || nextHealth.provider || "azure";
      setProvider(nextProvider);
      setOrganization(conn.organization || nextHealth.azure_organization || "");
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.connection.loadFailed"), tone: "danger" });
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => { void load(); }, [load]);

  async function saveConnection(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setStatus(null);
    try {
      const conn = await api<AzureConnection>("/admin/api/connection", {
        method: "PUT",
        body: JSON.stringify({ provider, organization, pat })
      });
      setConnection(conn);
      setPat("");
      setStatus({ text: t("admin.connection.saveSuccess"), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.connection.saveFailed"), tone: "danger" });
    } finally {
      setSaving(false);
    }
  }

  async function syncSources() {
    setSyncing(true);
    setStatus(null);
    try {
      const syncOutcome = await api<Record<string, unknown>>("/admin/api/sync", { method: "POST" });
      setStatus({ text: t("admin.connection.syncSuccess", { projects: syncOutcome.project_count ?? 0, repos: syncOutcome.repo_count ?? 0 }), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.connection.syncFailed"), tone: "danger" });
    } finally {
      setSyncing(false);
    }
  }

  const configuredProvider = connection?.provider || health?.provider;
  const configuredProviderLabel = (configuredProvider || provider) === "github" ? "GitHub" : "Azure DevOps";
  const organizationName = organization.trim();
  const hasStoredToken = Boolean(connection?.has_pat || connection?.configured || health?.source_configured);
  const providerChanged = Boolean(hasStoredToken && configuredProvider && configuredProvider !== provider);
  const needsToken = !hasStoredToken || providerChanged;
  const hasTokenInput = pat.trim().length > 0;
  const sourceConfigured = Boolean(hasStoredToken || health?.azure_configured);
  const syncReady = Boolean(hasStoredToken || health?.source_configured);
  const codexReady = Boolean(health?.codex_available);
  const canSaveConnection = !saving && organizationName.length > 0 && (!needsToken || hasTokenInput);
  const canSyncSources = !syncing && syncReady;
  const patPlaceholder = needsToken
    ? t("admin.connection.patPlaceholderRequired")
    : t("admin.connection.patPlaceholderSaved");

  const sourceSummaryHint = sourceConfigured
    ? t("admin.connection.sourceConnectedHint", { provider: configuredProviderLabel, organization: organizationName || "-" })
    : t("admin.connection.sourceNotConfiguredHint");
  const syncSummaryHint = syncReady
    ? t("admin.connection.syncReadyHint")
    : t("admin.connection.syncBlockedHint");
  const codexSummaryHint = codexReady
    ? t("admin.connection.codexAvailableHint", {
        model: health?.codex_model || "-",
        reasoning: health?.codex_reasoning_effort || "-"
      })
    : t("admin.connection.codexMissingHint");
  const saveHelp = organizationName.length === 0
    ? t("admin.connection.saveDisabledOrg")
    : providerChanged && !hasTokenInput
      ? t("admin.connection.saveDisabledProviderToken")
      : !hasStoredToken && !hasTokenInput
        ? t("admin.connection.saveDisabledToken")
        : providerChanged
          ? t("admin.connection.saveReadyProviderSwitch")
          : hasStoredToken
            ? t("admin.connection.saveReadyUpdate")
            : t("admin.connection.saveReadyNew");
  const syncHelp = syncReady
    ? t("admin.connection.syncReadyActionHelp")
    : t("admin.connection.syncDisabledActionHelp");

  return (
    <div className="system-grid">
      <section className="panel">
        <PanelTitle title={t("admin.connection.sourceTitle")} subtitle={t("admin.connection.sourceSubtitle")} />
        {loading && <LoadingBlock label={t("admin.connection.loading")} />}
        {status && <p className={`notice ${status.tone}`} role="status">{status.text}</p>}
        <div className="connection-summary" aria-label={t("admin.connection.summaryLabel")}>
          <StatusSummaryCard
            label={t("admin.connection.sourceStatus")}
            value={sourceConfigured ? t("admin.connection.sourceConnected") : t("admin.connection.sourceNotConfigured")}
            hint={sourceSummaryHint}
            tone={sourceConfigured ? "success" : "danger"}
          />
          <StatusSummaryCard
            label={t("admin.connection.syncStatus")}
            value={syncReady ? t("admin.connection.syncReady") : t("admin.connection.syncBlocked")}
            hint={syncSummaryHint}
            tone={syncReady ? "success" : "neutral"}
          />
          <StatusSummaryCard
            label={t("admin.connection.codexStatus")}
            value={codexReady ? t("admin.connection.codexAvailableState") : t("admin.connection.codexMissingState")}
            hint={codexSummaryHint}
            tone={codexReady ? "success" : "danger"}
          />
        </div>
        <form className="stack-form" onSubmit={saveConnection}>
          <label>{t("admin.connection.providerField")}
            <select value={provider} onChange={e => setProvider(e.target.value as "azure" | "github")}>
              <option value="azure">Azure DevOps</option>
              <option value="github">GitHub</option>
            </select>
          </label>
          <label>{provider === "github" ? t("admin.connection.githubOwnerLabel") : t("admin.connection.azureOrgLabel")}
            <input value={organization} onChange={e => setOrganization(e.target.value)} placeholder={provider === "github" ? t("admin.connection.githubOrgPlaceholder") : t("admin.connection.azureOrgPlaceholder")} autoComplete="organization" />
          </label>
          <label>{provider === "github" ? t("admin.connection.githubTokenLabel") : t("admin.connection.patLabel")}
            <input type="password" value={pat} onChange={e => setPat(e.target.value)} placeholder={patPlaceholder} autoComplete="new-password" />
          </label>
          <div className="actions connection-actions">
            <button type="submit" disabled={!canSaveConnection}>{saving ? <><Spinner /> {t("admin.connection.saving")}</> : t("admin.connection.saveConnection")}</button>
            <button type="button" className="secondary" disabled={!canSyncSources} onClick={syncSources}>{syncing ? <><Spinner /> {t("admin.connection.syncing")}</> : t("admin.connection.syncSources")}</button>
          </div>
          <div className="connection-action-help" aria-live="polite">
            <p className="field-help">{saveHelp}</p>
            <p className="field-help">{syncHelp}</p>
          </div>
        </form>
      </section>
      <section className="panel">
        <PanelTitle title={t("admin.connection.codexTitle")} subtitle={t("admin.connection.codexSubtitle")} />
        <div className="metric-grid">
          <Metric label={t("admin.connection.providerLabel")} value={health?.provider_label || (provider === "github" ? "GitHub" : "Azure DevOps")} badge={health?.source_configured ? "success" : "neutral"} />
          <Metric label={t("admin.connection.codexModel")} value={health?.codex_model || "-"} />
          <Metric label={t("admin.connection.reasoning")} value={health?.codex_reasoning_effort || "-"} />
          <Metric label={t("admin.connection.codexCli")} value={health?.codex_available ? t("admin.connection.codexAvailable") : t("admin.connection.codexMissing")} badge={health?.codex_available ? "success" : "danger"} />
          <Metric label={t("admin.connection.maxEvidence")} value={health?.max_snippets ? t("admin.connection.evidenceCount", { count: health.max_snippets }) : "-"} />
          <Metric label={t("admin.connection.context")} value={health?.max_context_chars ? t("admin.connection.contextChars", { value: health.max_context_chars.toLocaleString() }) : "-"} />
          <Metric label={t("admin.connection.lastChecked")} value={fmtDate(connection?.last_checked_at || health?.azure_last_checked)} />
        </div>
      </section>
    </div>
  );
}
