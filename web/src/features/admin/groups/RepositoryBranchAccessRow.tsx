import React, { useEffect, useMemo, useRef, useState } from "react";
import { apiArray } from "../../../api";
import { useT } from "../../../i18n";
import type { Repository, RepositoryBranch } from "../../../types";
import { splitBranchAccessInput, qnaVisibility } from "./branchAccess";
import { BranchPicker } from "./BranchPicker";

type RepositoryBranchAccessRowProps = {
  repo: Repository;
  value: string;
  onChange: (repoID: number, branches: string) => void;
};

export const RepositoryBranchAccessRow = React.memo(function RepositoryBranchAccessRow({ repo, value, onChange }: RepositoryBranchAccessRowProps) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [branches, setBranches] = useState<string[]>([]);
  const [status, setStatus] = useState(() => t("admin.branches.openHint"));
  const [loading, setLoading] = useState(false);
  const [pendingBranch, setPendingBranch] = useState("");
  const loadedRef = useRef(false);
  const selectedBranches = useMemo(() => splitBranchAccessInput(value), [value]);
  const checked = selectedBranches.length > 0;
  const availableBranches = useMemo(
    () => branches.filter(branch => !selectedBranches.includes(branch)),
    [branches, selectedBranches]
  );
  const visibility = qnaVisibility(repo, selectedBranches);
  const visibilityLabel = visibility.tone === "success" ? t("admin.branches.qnaShown") : t("admin.branches.qnaHidden");
  const visibilityReason =
    visibility.tone === "danger"
      ? t("admin.branches.reasonDisabled")
      : visibility.tone === "neutral"
        ? t("admin.branches.reasonNoBranch")
        : t("admin.branches.reasonAllowed", { count: selectedBranches.length });

  useEffect(() => {
    if (!open || loadedRef.current || !repo.enabled) return;
    const ctrl = new AbortController();
    setLoading(true);
    setStatus(t("admin.branches.loadingList"));
    apiArray<RepositoryBranch>(`/admin/api/repositories/${repo.id}/branches`, { signal: ctrl.signal })
      .then(list => {
        if (ctrl.signal.aborted) return;
        const names = [...new Set(list.map(branch => branch.name).filter(Boolean))].sort((a, b) => a.localeCompare(b));
        setBranches(names);
        loadedRef.current = true;
        setStatus(names.length ? t("admin.branches.loadedCount", { count: names.length }) : t("admin.branches.noBranches"));
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setStatus(t("admin.branches.loadFailed"));
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => { ctrl.abort(); };
  }, [open, repo.id, repo.enabled, t]);

  function addBranch(branch = pendingBranch, trusted = false) {
    const nextBranch = branch.trim();
    if (!nextBranch || selectedBranches.includes(nextBranch)) return;
    if (!trusted && !branches.includes(nextBranch)) {
      setStatus(t("admin.branches.onlyListAllowed"));
      return;
    }
    onChange(repo.id, [...selectedBranches, nextBranch].join("\n"));
    setPendingBranch("");
  }

  function removeBranch(branch: string) {
    const next = selectedBranches.filter(item => item !== branch);
    onChange(repo.id, next.join("\n"));
  }

  function clearBranches() {
    onChange(repo.id, "");
    setPendingBranch("");
  }
  const defaultBranch = repo.default_branch || "";

  return (
    <article className={`repo-branch-access-row ${open ? "open" : ""} ${checked ? "checked" : ""} ${repo.enabled ? "" : "muted-check"}`}>
      <div className="repo-branch-row-header">
        <button
          type="button"
          className="repo-branch-row-trigger"
          aria-expanded={open}
          disabled={!repo.enabled}
          onClick={() => setOpen(prev => !prev)}
        >
          <span className="repo-branch-summary-main">
            <strong>{repo.name}</strong>
            <em>{repo.enabled ? t("admin.branches.useRepoQ") : t("admin.branches.disabled")} · {t("admin.branches.defaultBranch")} {repo.default_branch || t("admin.branches.notSynced")}</em>
          </span>
          <span className="repo-branch-summary-side">
            <strong className={`qna-visibility ${visibility.tone}`}>{visibilityLabel}</strong>
            <b>{visibilityReason}</b>
          </span>
        </button>
        <button
          type="button"
          className="secondary branch-open-button"
          disabled={!repo.enabled}
          aria-expanded={open}
          onClick={() => setOpen(prev => !prev)}
        >
          {open ? t("admin.branches.close") : checked ? t("admin.branches.edit") : t("admin.branches.select")}
          <i aria-hidden="true">›</i>
        </button>
      </div>
      {open && <div className="repo-branch-picker-panel">
        {!repo.enabled ? (
          <p className="hint">{t("admin.branches.disabledRepoHint")}</p>
        ) : (
          <>
            <div className="selected-branch-chip-row">
              {selectedBranches.length === 0 ? <span className="hint">{t("admin.branches.noSelected")}</span> : selectedBranches.map(branch => (
                <button type="button" className="chip-remove" key={branch} onClick={() => removeBranch(branch)}>{branch} ×</button>
              ))}
            </div>
            <div className="branch-select-add-row">
              <BranchPicker
                id={`group-branches-${repo.id}`}
                value={pendingBranch}
                branches={availableBranches}
                status={loading ? t("admin.branches.loading") : status}
                placeholder={t("admin.branches.pickerPlaceholder")}
                label={t("admin.branches.pickerLabel", { name: repo.name })}
                selectedLabel={t("admin.branches.alreadySelected")}
                onChange={setPendingBranch}
                onCommit={branch => addBranch(branch)}
              />
            </div>
            <div className="repo-branch-row-actions">
              <button type="button" className="btn--small" disabled={!defaultBranch || selectedBranches.includes(defaultBranch)} onClick={() => addBranch(defaultBranch, true)}>{t("admin.branches.addDefault")}</button>
              <button type="button" className="btn--small" disabled={!selectedBranches.length} onClick={clearBranches}>{t("admin.branches.clearAll")}</button>
            </div>
          </>
        )}
      </div>}
    </article>
  );
});
