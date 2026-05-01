import { useCallback, useEffect, useMemo, useState } from "react";
import { api, apiArray } from "../../api";
import { useT } from "../../i18n";
import { Spinner } from "../../components/Spinner";
import { PanelTitle } from "../../components/PanelTitle";
import { useDialog } from "../../components/Modal";
import { branchAccessCount, splitBranchAccessInput } from "./groups/branchAccess";
import { GroupTreePanel } from "./groups/GroupTreePanel";
import { descendantGroupIDs, isRootGroup, sortGroupsForTree, treePrefix } from "./groups/groupTree";
import { RepositoryBranchAccessRow } from "./groups/RepositoryBranchAccessRow";
import type { MemberView, Repository, StatusTone, User, UserGroup } from "../../types";

export function GroupsPanel() {
  const t = useT();
  const [groups, setGroups] = useState<UserGroup[]>([]);
  const [repos, setRepos] = useState<Repository[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [selectedID, setSelectedID] = useState<number | null>(null);
  const [creating, setCreating] = useState(false);
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<{ text: string; tone: StatusTone } | null>(null);
  const [detail, setDetail] = useState({ parent_id: 0, name: "", description: "", answer_instructions: "" });
  const [branchAccessDraft, setBranchAccessDraft] = useState<Record<number, string>>({});
  const [repoQuery, setRepoQuery] = useState("");
  const [memberQuery, setMemberQuery] = useState("");
  const [memberView, setMemberView] = useState<MemberView>("all");
  const dialog = useDialog();

  const load = useCallback(async () => {
    const [groupList, repoList, userList] = await Promise.all([
      apiArray<UserGroup>("/admin/api/groups"),
      apiArray<Repository>("/admin/api/repositories"),
      apiArray<User>("/admin/api/users")
    ]);
    setGroups(groupList);
    setRepos(repoList);
    setUsers(userList);
    setSelectedID(prev => prev && groupList.some(group => group.id === prev) ? prev : groupList[0]?.id ?? null);
  }, []);

  useEffect(() => { void load(); }, [load]);

  const selected = groups.find(group => group.id === selectedID) ?? null;
  useEffect(() => {
    if (!selected) return;
    setDetail({ parent_id: selected.parent_id || 0, name: selected.name, description: selected.description || "", answer_instructions: selected.answer_instructions || "" });
    const nextAccess: Record<number, string> = {};
    (selected.branch_accesses ?? []).forEach(access => {
      const branch = access.branch_name || access.default_branch || "";
      if (!branch) return;
      const current = splitBranchAccessInput(nextAccess[access.repository_id] ?? "");
      if (!current.includes(branch)) current.push(branch);
      nextAccess[access.repository_id] = current.join("\n");
    });
    setBranchAccessDraft(nextAccess);
  }, [selected]);
  const sortedGroups = useMemo(() => sortGroupsForTree(groups), [groups]);
  const descendantIDs = useMemo(() => selected ? descendantGroupIDs(groups, selected.id) : new Set<number>(), [groups, selected?.id]);
  const reposByProject = useMemo(() => {
    const map = new Map<string, Repository[]>();
    repos.forEach(repo => {
      const key = repo.project_name || "기타";
      map.set(key, [...(map.get(key) ?? []), repo]);
    });
    return [...map.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [repos]);
  const repoByID = useMemo(() => new Map(repos.map(repo => [repo.id, repo])), [repos]);
  const filteredReposByProject = useMemo(() => {
    const query = repoQuery.trim().toLowerCase();
    return reposByProject
      .map(([project, projectRepos]) => {
        const filtered = projectRepos.filter(repo => {
          if (!repo.enabled) return false;
          if (!query) return true;
          return `${project} ${repo.name} ${repo.default_branch}`.toLowerCase().includes(query);
        });
        return [project, filtered] as [string, Repository[]];
      })
      .filter(([, projectRepos]) => projectRepos.length > 0);
  }, [reposByProject, repoQuery]);
  const visibleRepoCount = filteredReposByProject.reduce((sum, [, projectRepos]) => sum + projectRepos.length, 0);
  const totalBranchAccessCount = branchAccessCount(branchAccessDraft);
  const branchAccessPreview = useMemo(() => {
    const map = new Map<string, { repo: Repository; branches: string[] }[]>();
    Object.entries(branchAccessDraft).forEach(([repoID, value]) => {
      const repo = repoByID.get(Number(repoID));
      const branches = splitBranchAccessInput(value);
      if (!repo || branches.length === 0) return;
      const project = repo.project_name || "기타";
      map.set(project, [...(map.get(project) ?? []), { repo, branches }]);
    });
    return [...map.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [branchAccessDraft, repoByID]);
  const repoStats = useMemo(() => ({
    total: repos.filter(repo => repo.enabled).length,
    enabled: repos.filter(repo => repo.enabled).length,
    selected: Object.values(branchAccessDraft).filter(value => splitBranchAccessInput(value).length > 0).length
  }), [repos, branchAccessDraft]);
  const selectedMemberCount = selected ? users.filter(user => (user.group_ids ?? []).includes(selected.id)).length : 0;
  const filteredMembers = useMemo(() => {
    if (!selected) return [];
    const query = memberQuery.trim().toLowerCase();
    return users.filter(user => {
      const isMember = (user.group_ids ?? []).includes(selected.id);
      if (memberView === "members" && !isMember) return false;
      if (memberView === "available" && isMember) return false;
      if (!query) return true;
      return `${user.display_name} ${user.username} ${user.role}`.toLowerCase().includes(query);
    });
  }, [users, selected?.id, memberQuery, memberView]);
  const availableMembers = useMemo(
    () => selected ? users.filter(user => !(user.group_ids ?? []).includes(selected.id)) : [],
    [users, selected?.id]
  );

  async function saveGroup() {
    if (!selected) return;
    setSaving(true);
    setStatus(null);
    try {
      await api<UserGroup>(`/admin/api/groups/${selected.id}`, { method: "PATCH", body: JSON.stringify(detail) });
      setStatus({ text: t("admin.groups.saveTeamSuccess"), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.groups.saveTeamFailed"), tone: "danger" });
    } finally {
      setSaving(false);
    }
  }

  async function saveRepositoryBranches() {
    if (!selected) return;
    const accesses = Object.entries(branchAccessDraft)
      .flatMap(([repoID, value]) => splitBranchAccessInput(value).map(branch => ({ repository_id: Number(repoID), branch_name: branch })));
    setSaving(true);
    setStatus(null);
    try {
      await api<UserGroup>(`/admin/api/groups/${selected.id}/repository-branches`, { method: "PUT", body: JSON.stringify({ accesses }) });
      setStatus({ text: t("admin.groups.saveBranchesSuccess"), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.groups.saveBranchesFailed"), tone: "danger" });
    } finally {
      setSaving(false);
    }
  }

  const setBranchAccessName = useCallback((repoID: number, branches: string) => {
    setBranchAccessDraft(prev => ({ ...prev, [repoID]: branches }));
  }, []);

  async function toggleUser(user: User, checked: boolean) {
    if (!selected) return;
    const current = new Set(user.group_ids ?? []);
    if (checked) current.add(selected.id);
    else current.delete(selected.id);
    setSaving(true);
    setStatus(null);
    try {
      await api<User>(`/admin/api/users/${user.id}/groups`, { method: "PUT", body: JSON.stringify({ group_ids: [...current] }) });
      setStatus({ text: t("admin.groups.memberUpdated"), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.groups.memberSaveFailed"), tone: "danger" });
    } finally {
      setSaving(false);
    }
  }

  async function deleteGroup() {
    if (!selected) return;
    const ok = await dialog.confirm(t("admin.groups.deleteConfirm", { name: selected.name }));
    if (!ok) return;
    setSaving(true);
    setStatus(null);
    try {
      await api(`/admin/api/groups/${selected.id}`, { method: "DELETE" });
      setSelectedID(null);
      setStatus({ text: t("admin.groups.deleted"), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.groups.deleteFailed"), tone: "danger" });
    } finally {
      setSaving(false);
    }
  }

  async function quickAddChild(parent: UserGroup) {
    const name = await dialog.prompt(t("admin.groups.childAddPrompt", { parent: parent.name }));
    if (!name?.trim()) return;
    setCreating(true);
    setStatus(null);
    try {
      const created = await api<UserGroup>("/admin/api/groups", {
        method: "POST",
        body: JSON.stringify({ parent_id: parent.id, name: name.trim(), description: "" })
      });
      setSelectedID(created.id);
      setStatus({ text: t("admin.groups.childAddSuccess", { parent: parent.name, name: created.name }), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.groups.childAddFailed"), tone: "danger" });
    } finally {
      setCreating(false);
    }
  }

  async function quickDeleteGroup(group: UserGroup) {
    if (isRootGroup(group)) return;
    const ok = await dialog.confirm(t("admin.groups.childDeleteConfirm", { name: group.name }));
    if (!ok) return;
    setSaving(true);
    setStatus(null);
    try {
      await api(`/admin/api/groups/${group.id}`, { method: "DELETE" });
      if (selectedID === group.id) setSelectedID(null);
      setStatus({ text: t("admin.groups.childDeleted", { name: group.name }), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.groups.childDeleteFailed"), tone: "danger" });
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="groups-layout">
      <GroupTreePanel
        groups={groups}
        selectedID={selectedID}
        creating={creating}
        saving={saving}
        onSelect={setSelectedID}
        onAddChild={quickAddChild}
        onDeleteGroup={quickDeleteGroup}
      />

      <section className="panel group-detail-panel">
        {status && <p className={`notice ${status.tone}`} role="status">{status.text}</p>}
        {!selected ? (
          <div className="empty-state">
            <PanelTitle title={t("admin.groups.title")} subtitle={t("admin.groups.emptyHint")} />
          </div>
        ) : isRootGroup(selected) ? (
          <div className="empty-state root-group-guide">
            <PanelTitle title={t("admin.groups.rootTitle")} subtitle={t("admin.groups.rootSubtitle")} />
            <button type="button" disabled={creating} onClick={() => quickAddChild(selected)}>{creating ? <><Spinner />{t("admin.groups.addingChild")}</> : t("admin.groups.addUnderRoot")}</button>
          </div>
        ) : (
          <>
            <div className="panel-head">
              <PanelTitle title={t("admin.groups.title")} subtitle={t("admin.groups.detailSubtitle", { team: selected.name })} />
              <button type="button" className="secondary danger-button" disabled={saving} onClick={deleteGroup}>{t("admin.groups.delete")}</button>
            </div>
            <div className="permission-flow-strip">
              <div className="range-step active"><b>1</b><span>{t("admin.groups.stepTeam")}</span><strong>{selected.name}</strong></div>
              <div className={`range-step ${users.some(user => (user.group_ids ?? []).includes(selected.id)) ? "active" : "blocked"}`}><b>2</b><span>{t("admin.groups.stepMembers")}</span><strong>{t("admin.groups.memberCount", { count: users.filter(user => (user.group_ids ?? []).includes(selected.id)).length })}</strong></div>
              <div className={`range-step ${totalBranchAccessCount ? "active" : "blocked"}`}><b>3</b><span>{t("admin.groups.stepBranches")}</span><strong>{t("admin.groups.branchCount", { count: totalBranchAccessCount })}</strong></div>
            </div>
            <div className="group-detail-grid">
              <form className="stack-form" onSubmit={e => { e.preventDefault(); saveGroup(); }}>
                <label>{t("admin.groups.parentTeam")}<select value={detail.parent_id} onChange={e => setDetail({ ...detail, parent_id: Number(e.target.value) })}>
                    <option value={0}>{t("admin.groups.rootOption")}</option>
                    {sortedGroups
                      .filter(group => group.id !== selected.id && !descendantIDs.has(group.id))
                      .map(group => <option key={group.id} value={group.id}>{treePrefix(groups, group)}{group.name}</option>)}
                  </select>
                </label>
                <label>{t("admin.groups.teamName")}<input value={detail.name} onChange={e => setDetail({ ...detail, name: e.target.value })} /></label>
                <label>{t("admin.groups.teamDesc")}<textarea value={detail.description} onChange={e => setDetail({ ...detail, description: e.target.value })} placeholder={t("admin.groups.teamDescPlaceholder")} /></label>
                <label>{t("admin.groups.answerInstructions")}<textarea
                    className="answer-instruction-textarea"
                    value={detail.answer_instructions}
                    onChange={e => setDetail({ ...detail, answer_instructions: e.target.value })}
                    placeholder={t("admin.groups.answerInstructionsPlaceholder")}
                  />
                  <span className="field-help">{t("admin.groups.answerInstructionsHelp")}</span>
                </label>
                <button type="submit" disabled={saving || !detail.name.trim()}>{saving ? <><Spinner />{t("admin.groups.saving")}</> : t("admin.groups.saveTeam")}</button>
              </form>
              <div className="team-members">
                <h3>{t("admin.groups.members")}</h3>
                <p className="hint">{t("admin.groups.membersHint")}</p>
                <div className="member-manager">
                  <label>{t("admin.groups.quickAddMember")}<select value="" disabled={saving || availableMembers.length === 0} onChange={e => {
                      const user = users.find(item => item.id === Number(e.target.value));
                      if (user) toggleUser(user, true);
                    }}>
                      <option value="">{availableMembers.length ? t("admin.groups.selectUser") : t("admin.groups.noAddableUsers")}</option>
                      {availableMembers.map(user => <option key={user.id} value={user.id}>{user.display_name || user.username} (@{user.username})</option>)}
                    </select>
                  </label>
                  <label>{t("admin.groups.memberSearch")}<input value={memberQuery} onChange={e => setMemberQuery(e.target.value)} placeholder={t("admin.groups.memberSearchPlaceholder")} />
                  </label>
                  <div className="repo-filter-group member-filter-group" role="group" aria-label={t("admin.groups.memberViewFilter")}>
                    <button type="button" className={memberView === "all" ? "active" : ""} onClick={() => setMemberView("all")}>{t("admin.groups.viewAll", { count: users.length })}</button>
                    <button type="button" className={memberView === "members" ? "active" : ""} onClick={() => setMemberView("members")}>{t("admin.groups.viewAssigned", { count: selectedMemberCount })}</button>
                    <button type="button" className={memberView === "available" ? "active" : ""} onClick={() => setMemberView("available")}>{t("admin.groups.viewUnassigned", { count: users.length - selectedMemberCount })}</button>
                  </div>
                </div>
                <div className="check-list">
                  {filteredMembers.length === 0 && <p className="hint">{t("admin.groups.noMatchingUsers")}</p>}
                  {filteredMembers.map(user => (
                    <label key={user.id} className="check-row">
                      <input type="checkbox" checked={(user.group_ids ?? []).includes(selected.id)} onChange={e => toggleUser(user, e.target.checked)} />
                      <span>{user.display_name || user.username}<em>@{user.username}</em></span>
                    </label>
                  ))}
                </div>
              </div>
            </div>
            <div className="repo-access-panel branch-permission-panel">
              <div className="repo-access-header">
                <PanelTitle title={t("admin.groups.branchPanelTitle")} subtitle={t("admin.groups.branchPanelSubtitle", { count: branchAccessCount(branchAccessDraft) })} />
                <button type="button" disabled={saving} onClick={saveRepositoryBranches}>{saving ? <><Spinner />{t("admin.groups.saving")}</> : t("admin.groups.saveBranches")}</button>
              </div>
              <p className="notice neutral">{t("admin.groups.branchPanelNotice")}</p>
              <div className="branch-permission-guide" aria-label={t("admin.groups.branchPanelGuide")}>
                <span><b>1</b>{t("admin.groups.step1")}</span>
                <span><b>2</b><strong>{t("admin.groups.step2")}</strong>{t("admin.groups.step2Click")}</span>
                <span><b>3</b>{t("admin.groups.step3")}</span>
                <span><b>4</b>{t("admin.groups.step4")}</span>
              </div>
              {repoStats.enabled === 0 && (
                <div className="repo-access-warning" role="note">{t("admin.groups.noEnabledRepos")}<strong>{t("admin.console.tabRepos")}</strong>{t("admin.groups.enableRepoFirst")}</div>
              )}
              <div className="repo-access-toolbar">
                <label className="repo-search-field">{t("admin.groups.repoSearchLabel")}<input value={repoQuery} onChange={e => setRepoQuery(e.target.value)} placeholder={t("admin.groups.repoSearchPlaceholder")} />
                </label>
                <span className="status-pill success">{t("admin.groups.summaryRepo", { enabled: repoStats.enabled, selected: repoStats.selected })}</span>
              </div>
              <div className="repo-access-list branch-access-list">
                {visibleRepoCount === 0 && (
                  <div className="repo-access-empty">
                    <strong>{t("admin.groups.noVisibleRepos")}</strong>
                    <span>{t("admin.groups.adjustFilter")}</span>
                  </div>
                )}
                {filteredReposByProject.map(([project, projectRepos]) => {
                  const selectedCount = projectRepos.reduce((sum, repo) => sum + splitBranchAccessInput(branchAccessDraft[repo.id] ?? "").length, 0);
                  return (
                    <details key={`branch-access-${project}`} open>
                      <summary><span className="repo-project-title">{project}<em>{t("admin.groups.projectRepoCount", { count: projectRepos.length })}</em></span><span className="repo-project-count">{t("admin.groups.projectBranchCount", { count: selectedCount })}</span></summary>
                      <div className="repo-branch-accordion-list">
                        {projectRepos.map(repo => (
                          <RepositoryBranchAccessRow
                            key={repo.id}
                            repo={repo}
                            value={branchAccessDraft[repo.id] ?? ""}
                            onChange={setBranchAccessName}
                          />
                        ))}
                      </div>
                    </details>
                  );
                })}
              </div>
            </div>
            <div className="permission-preview-panel">
              <div className="repo-access-header">
                <PanelTitle title={t("admin.groups.previewTitle")} subtitle={t("admin.groups.previewSubtitle")} />
                <span className="status-pill neutral">{t("admin.groups.previewSummary", { projects: branchAccessPreview.length, branches: totalBranchAccessCount })}</span>
              </div>
              {branchAccessPreview.length === 0 ? (
                <div className="repo-access-empty"><strong>{t("admin.groups.previewEmpty")}</strong><span>{t("admin.groups.previewEmptyHint")}</span></div>
              ) : (
                <div className="permission-preview-list">
                  {branchAccessPreview.map(([project, items]) => (
                    <article key={project} className="permission-preview-card">
                      <h3>{project}</h3>
                      {items.map(item => (
                        <div key={item.repo.id} className="permission-preview-section">
                          <span>{item.repo.name}<strong className="qna-visibility success">{t("admin.groups.qnaShown")}</strong></span>
                          {item.branches.map(branch => <em key={`${item.repo.id}-${branch}`}>{branch}</em>)}
                        </div>
                      ))}
                    </article>
                  ))}
                </div>
              )}
            </div>
          </>
        )}
      </section>
    </div>
  );
}
