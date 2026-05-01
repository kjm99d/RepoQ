import { useCallback, useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import { api, apiArray } from "../../api";
import { useT } from "../../i18n";
import { fmtDate } from "../../lib/fmtDate";
import { userInitial } from "../../lib/userInitial";
import { Spinner } from "../../components/Spinner";
import { LoadingBlock } from "../../components/LoadingBlock";
import { PanelTitle } from "../../components/PanelTitle";
import { groupName, sortGroupsForTree, treePrefix } from "./groups/groupTree";
import type { Role, StatusTone, User, UserGroup } from "../../types";

export function UsersPanel() {
  const t = useT();
  const [users, setUsers] = useState<User[]>([]);
  const [groups, setGroups] = useState<UserGroup[]>([]);
  const [form, setForm] = useState({ username: "", display_name: "", password: "", role: "user", group_ids: [] as number[] });
  const [status, setStatus] = useState<{ text: string; tone: StatusTone } | null>(null);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [savingUserID, setSavingUserID] = useState<number | null>(null);
  const [editingUserID, setEditingUserID] = useState<number | null>(null);
  const [userQuery, setUserQuery] = useState("");
  const [roleFilter, setRoleFilter] = useState<"all" | Role>("all");
  const [groupFilter, setGroupFilter] = useState(0);
  const [userPage, setUserPage] = useState(1);
  const orderedGroups = useMemo(() => sortGroupsForTree(groups), [groups]);
  const pageSize = 25;
  const minPasswordLength = 12;
  const trimmedUsername = form.username.trim();
  const trimmedDisplayName = form.display_name.trim();
  const isCreateFormValid = Boolean(trimmedUsername && trimmedDisplayName && form.password.length >= minPasswordLength);
  const canCreateUser = !creating && isCreateFormValid;
  const createFormHelp = !trimmedUsername
    ? t("admin.users.createHelpUsername")
    : !trimmedDisplayName
      ? t("admin.users.createHelpDisplayName")
      : form.password.length < minPasswordLength
        ? t("admin.users.createHelpPassword", { count: minPasswordLength })
        : t("admin.users.createHelpReady");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [userList, groupList] = await Promise.all([apiArray<User>("/admin/api/users"), apiArray<UserGroup>("/admin/api/groups")]);
      setUsers(userList);
      setGroups(groupList);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);
  async function createUser(e: FormEvent) {
    e.preventDefault();
    setStatus(null);
    if (!isCreateFormValid) {
      setStatus({ text: createFormHelp, tone: "neutral" });
      return;
    }

    setCreating(true);
    try {
      await api<User>("/admin/api/users", {
        method: "POST",
        body: JSON.stringify({ ...form, username: trimmedUsername, display_name: trimmedDisplayName })
      });
      setForm({ username: "", display_name: "", password: "", role: "user", group_ids: [] });
      setStatus({ text: t("admin.users.userAdded"), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.users.addFailed"), tone: "danger" });
    } finally {
      setCreating(false);
    }
  }

  async function updateUserGroups(user: User, groupIDs: number[]) {
    setSavingUserID(user.id);
    setStatus(null);
    try {
      await api<User>(`/admin/api/users/${user.id}/groups`, {
        method: "PUT",
        body: JSON.stringify({ group_ids: [...new Set(groupIDs)] })
      });
      setStatus({ text: t("admin.users.userTeamUpdated", { name: user.display_name || user.username }), tone: "success" });
      await load();
    } catch (err) {
      setStatus({ text: err instanceof Error ? err.message : t("admin.users.userTeamFailed"), tone: "danger" });
    } finally {
      setSavingUserID(null);
    }
  }

  const filteredUsers = useMemo(() => {
    const query = userQuery.trim().toLowerCase();
    return users.filter(user => {
      if (roleFilter !== "all" && user.role !== roleFilter) return false;
      if (groupFilter && !(user.group_ids ?? []).includes(groupFilter)) return false;
      if (!query) return true;
      return `${user.display_name} ${user.username} ${user.role} ${(user.group_ids ?? []).map(id => groupName(groups, id)).join(" ")}`.toLowerCase().includes(query);
    });
  }, [users, groups, userQuery, roleFilter, groupFilter]);
  const totalUserPages = Math.max(1, Math.ceil(filteredUsers.length / pageSize));
  const pagedUsers = filteredUsers.slice((userPage - 1) * pageSize, userPage * pageSize);

  useEffect(() => {
    setUserPage(1);
  }, [userQuery, roleFilter, groupFilter]);

  useEffect(() => {
    setUserPage(page => Math.min(page, totalUserPages));
  }, [totalUserPages]);

  return (
    <div className="panel-grid two">
      <section className="panel">
        <PanelTitle title={t("admin.users.addTitle")} subtitle={t("admin.users.addSubtitle")} />
        <form className="stack-form" onSubmit={createUser}>
          <label>{t("admin.users.username")}<input value={form.username} onChange={e => setForm({ ...form, username: e.target.value })} autoComplete="username" /></label>
          <label>{t("admin.users.displayName")}<input value={form.display_name} onChange={e => setForm({ ...form, display_name: e.target.value })} autoComplete="name" /></label>
          <label>{t("admin.users.password")}<input type="password" value={form.password} onChange={e => setForm({ ...form, password: e.target.value })} autoComplete="new-password" /></label>
          <label>{t("admin.users.role")}<select value={form.role} onChange={e => setForm({ ...form, role: e.target.value })}><option value="user">{t("admin.users.roleUser")}</option><option value="admin">{t("admin.users.roleAdmin")}</option></select></label>
          <label>{t("admin.users.memberOf")}<select value="" onChange={e => {
              const id = Number(e.target.value);
              if (id) setForm({ ...form, group_ids: [...new Set([...form.group_ids, id])] });
            }}>
              <option value="">{t("admin.users.selectTeam")}</option>
              {orderedGroups.map(group => <option key={group.id} value={group.id}>{treePrefix(groups, group)}{group.name}</option>)}
            </select>
          </label>
          {!!form.group_ids.length && <div className="chip-row">{form.group_ids.map(id => <button type="button" className="chip-remove" key={id} onClick={() => setForm({ ...form, group_ids: form.group_ids.filter(groupID => groupID !== id) })}>{groupName(groups, id)} ×</button>)}</div>}
          <button type="submit" disabled={!canCreateUser}>{creating ? <><Spinner />{t("admin.users.addingTeam")}</> : t("admin.users.addUser")}</button>
          <p className="field-help form-submit-help" aria-live="polite">{createFormHelp}</p>
          {status && <p className={`notice ${status.tone}`}>{status.text}</p>}
        </form>
      </section>
      <section className="panel">
        <PanelTitle title={t("admin.users.listTitle")} subtitle={t("admin.users.listSubtitle", { filtered: filteredUsers.length, total: users.length })} />
        <div className="user-list-toolbar">
          <input className="search" aria-label={t("admin.users.searchAria")} value={userQuery} onChange={e => setUserQuery(e.target.value)} placeholder={t("admin.users.searchPlaceholder")} />
          <select value={roleFilter} onChange={e => setRoleFilter(e.target.value as "all" | Role)} aria-label={t("admin.users.roleFilter")}>
            <option value="all">{t("admin.users.allRoles")}</option>
            <option value="user">{t("admin.users.roleUser")}</option>
            <option value="admin">{t("admin.users.roleAdmin")}</option>
          </select>
          <select value={groupFilter} onChange={e => setGroupFilter(Number(e.target.value))} aria-label={t("admin.users.teamFilter")}>
            <option value={0}>{t("admin.users.allTeams")}</option>
            {orderedGroups.map(group => <option key={group.id} value={group.id}>{treePrefix(groups, group)}{group.name}</option>)}
          </select>
        </div>
        {loading && <LoadingBlock label={t("admin.users.loading")} />}
        <div className="user-card-list">
          {filteredUsers.length === 0 && !loading && <p className="hint">{t("admin.users.empty")}</p>}
          {pagedUsers.map(user => (
            <article className="user-card" key={user.id}>
              <div className="user-avatar" aria-hidden="true">{userInitial(user)}</div>
              <div className="user-main">
                <strong>{user.display_name || user.username}</strong>
                <span>@{user.username}</span>
              </div>
              <div className="user-meta">
                <span className={`role-pill ${user.role}`}>{user.role === "admin" ? t("admin.users.roleAdmin") : t("admin.users.roleUser")}</span>
                {(user.group_ids ?? []).map(id => <span key={id} className="status-pill neutral">{groupName(groups, id)}</span>)}
                <span className="user-login">{t("admin.users.lastLogin")} {fmtDate(user.last_login_at)}</span>
                <button type="button" className="btn--small" onClick={() => setEditingUserID(prev => prev === user.id ? null : user.id)}>
                  {editingUserID === user.id ? t("admin.users.closeEditTeams") : t("admin.users.editTeams")}
                </button>
              </div>
              {editingUserID === user.id && <div className="user-team-editor">
                <label>{t("admin.users.editTeams")}<select value="" disabled={savingUserID === user.id} onChange={e => {
                    const id = Number(e.target.value);
                    if (id) updateUserGroups(user, [...(user.group_ids ?? []), id]);
                  }}>
                    <option value="">{t("admin.users.addTeam")}</option>
                    {orderedGroups
                      .filter(group => !(user.group_ids ?? []).includes(group.id))
                      .map(group => <option key={group.id} value={group.id}>{treePrefix(groups, group)}{group.name}</option>)}
                  </select>
                </label>
                <div className="chip-row">
                  {(user.group_ids ?? []).length === 0 && <span className="hint">{t("admin.users.noTeam")}</span>}
                  {(user.group_ids ?? []).map(id => (
                    <button
                      type="button"
                      className="chip-remove"
                      key={id}
                      disabled={savingUserID === user.id}
                      onClick={() => updateUserGroups(user, (user.group_ids ?? []).filter(groupID => groupID !== id))}
                    >
                      {groupName(groups, id)} ×
                    </button>
                  ))}
                </div>
              </div>}
            </article>
          ))}
        </div>
        {filteredUsers.length > pageSize && (
          <div className="pagination-bar" aria-label={t("admin.users.pageAria")}>
            <button type="button" className="secondary" disabled={userPage <= 1} onClick={() => setUserPage(page => Math.max(1, page - 1))}>{t("admin.users.previous")}</button>
            <span>{t("admin.users.pageOf", { page: userPage, total: totalUserPages })}</span>
            <button type="button" className="secondary" disabled={userPage >= totalUserPages} onClick={() => setUserPage(page => Math.min(totalUserPages, page + 1))}>{t("admin.users.next")}</button>
          </div>
        )}
      </section>
    </div>
  );
}
