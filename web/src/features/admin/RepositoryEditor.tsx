import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "../../i18n";
import { Spinner } from "../../components/Spinner";
import { PanelTitle } from "../../components/PanelTitle";
import type { Repository } from "../../types";

export function RepositoryEditor({ repo, saving, onSave }: { repo: Repository | null; saving: boolean; onSave: (body: Partial<Repository>) => Promise<void> }) {
  const t = useT();
  const [draft, setDraft] = useState({ include_paths: "", exclude_paths: "", repository_instructions: "" });

  useEffect(() => {
    if (!repo) return;
    setDraft({
      include_paths: repo.include_paths || "",
      exclude_paths: repo.exclude_paths || "",
      repository_instructions: repo.repository_instructions || ""
    });
  }, [repo?.id]);

  if (!repo) {
    return (
      <section className="panel repo-editor empty-state">
        <PanelTitle title={t("admin.repositoryEditor.title")} subtitle={t("admin.repositoryEditor.selectFromList")} />
        <p className="hint">{t("admin.repositoryEditor.emptyHelp")}</p>
      </section>
    );
  }

  const dirty = draft.include_paths !== (repo.include_paths || "") || draft.exclude_paths !== (repo.exclude_paths || "") || draft.repository_instructions !== (repo.repository_instructions || "");

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!dirty || saving) return;
    await onSave(draft);
  }

  return (
    <section className={`panel repo-editor ${repo.enabled ? "" : "repo-editor-disabled"}`}>
      <div className="repo-editor-title">
        <PanelTitle title={t("admin.repositoryEditor.title")} subtitle={t("admin.repositoryEditor.subtitleFormat", { project: repo.project_name, name: repo.name })} />
        <span className={`status-pill ${repo.enabled ? "success" : "neutral"}`}>{repo.enabled ? t("admin.repositoryEditor.useRepoQ") : t("admin.repositoryEditor.disabled")}</span>
      </div>
      {!repo.enabled && (
        <div className="repo-disabled-callout" role="note">
          <div>
            <strong>{t("admin.repositoryEditor.outOfScope")}</strong>
            <span>{t("admin.repositoryEditor.outOfScopeReason")}</span>
          </div>
          <button type="button" className="secondary" disabled={saving} onClick={() => onSave({ enabled: true })}>{t("admin.repositoryEditor.enable")}</button>
        </div>
      )}
      <form className="stack-form" onSubmit={submit}>
        <label>{t("admin.repositoryEditor.includePaths")}<textarea className="path-textarea" aria-label={t("admin.repositoryEditor.includePaths")} value={draft.include_paths} onChange={e => setDraft({ ...draft, include_paths: e.target.value })} placeholder="/src,/apps" />
          <span className="field-help">{t("admin.repositoryEditor.includePathsHelp")}</span>
        </label>
        <label>{t("admin.repositoryEditor.excludePaths")}<textarea className="path-textarea" aria-label={t("admin.repositoryEditor.excludePaths")} value={draft.exclude_paths} onChange={e => setDraft({ ...draft, exclude_paths: e.target.value })} placeholder="node_modules,dist,*.lock" />
        </label>
        <label className="repo-instruction-field">{t("admin.repositoryEditor.instructions")}<textarea
            className="repository-instruction-textarea"
            aria-label={t("admin.repositoryEditor.instructions")}
            value={draft.repository_instructions}
            onChange={e => setDraft({ ...draft, repository_instructions: e.target.value })}
            placeholder={`제품 설명:
...

주요 모듈:
...

검색 키워드:
...

탐색 시 주의사항:
...`}
          />
          <span className="field-help">{t("admin.repositoryEditor.instructionsHelp")}</span>
        </label>
        <div className="actions">
          <button type="submit" disabled={!dirty || saving}>{saving ? <><Spinner />{t("admin.repositoryEditor.saving")}</> : t("admin.repositoryEditor.save")}</button>
          <button type="button" className="secondary" disabled={!dirty || saving} onClick={() => setDraft({ include_paths: repo.include_paths || "", exclude_paths: repo.exclude_paths || "", repository_instructions: repo.repository_instructions || "" })}>{t("admin.repositoryEditor.revert")}</button>
        </div>
      </form>
    </section>
  );
}
