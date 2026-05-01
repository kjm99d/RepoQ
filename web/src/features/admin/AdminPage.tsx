import { useEffect, useRef, useState } from "react";
import { useT } from "../../i18n";
import { PageHeader } from "../../components/PageHeader";
import { ConnectionPanel } from "./ConnectionPanel";
import { RepositoriesPanel } from "./RepositoriesPanel";
import { GroupsPanel } from "./GroupsPanel";
import { UsersPanel } from "./UsersPanel";
import { RunsPanel } from "./RunsPanel";
import { useRouteContext } from "../../lib/RouteContext";
import type { AdminTab } from "../../types";

const TAB_ORDER: AdminTab[] = ["repos", "groups", "users", "runs", "system"];
const TAB_LABEL_KEY: Record<AdminTab, string> = {
  repos: "admin.console.tabRepos",
  groups: "admin.console.tabGroups",
  users: "admin.console.tabUsers",
  runs: "admin.console.tabRuns",
  system: "admin.console.tabSystem",
};
const TAB_QUERY_VALUE: Record<AdminTab, string> = {
  repos: "sources",
  groups: "access",
  users: "users",
  runs: "runs",
  system: "settings",
};
const TAB_QUERY_ALIAS: Record<string, AdminTab> = {
  repos: "repos",
  repo: "repos",
  sources: "repos",
  source: "repos",
  groups: "groups",
  group: "groups",
  access: "groups",
  users: "users",
  user: "users",
  runs: "runs",
  run: "runs",
  history: "runs",
  system: "system",
  systems: "system",
  settings: "system",
  setting: "system",
};

function tabFromSearch(search: string): AdminTab | null {
  const raw = new URLSearchParams(search).get("tab")?.trim().toLowerCase();
  return raw ? TAB_QUERY_ALIAS[raw] ?? null : null;
}

export function AdminPage() {
  const t = useT();
  const { search, navigate } = useRouteContext();
  const [tab, setTab] = useState<AdminTab>("repos");
  const tabRefs = useRef<Record<string, HTMLButtonElement | null>>({});

  useEffect(() => {
    const next = tabFromSearch(search);
    if (next && next !== tab) setTab(next);
  }, [search, tab]);

  useEffect(() => {
    tabRefs.current[tab]?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [tab]);

  function selectTab(next: AdminTab) {
    setTab(next);
    navigate(`/admin?tab=${TAB_QUERY_VALUE[next]}`);
  }

  function handleTabKeyDown(e: React.KeyboardEvent<HTMLButtonElement>, current: AdminTab) {
    const idx = TAB_ORDER.indexOf(current);
    let next: number | null = null;
    if (e.key === "ArrowRight") next = (idx + 1) % TAB_ORDER.length;
    else if (e.key === "ArrowLeft") next = (idx - 1 + TAB_ORDER.length) % TAB_ORDER.length;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = TAB_ORDER.length - 1;
    if (next !== null) {
      e.preventDefault();
      const nextTab = TAB_ORDER[next]!;
      selectTab(nextTab);
      tabRefs.current[nextTab]?.focus();
    }
  }

  return (
    <div className="page admin-page">
      <PageHeader eyebrow="Operations Console" title={t("admin.console.title")} subtitle={t("admin.console.subtitle")} />
      <div className="tabs admin-tabs" role="tablist" aria-label={t("admin.console.menuLabel")}>
        {TAB_ORDER.map(name => (
          <button
            key={name}
            ref={el => { tabRefs.current[name] = el; }}
            type="button"
            role="tab"
            id={`admin-tab-${name}`}
            aria-selected={tab === name}
            aria-controls={`admin-panel-${name}`}
            tabIndex={tab === name ? 0 : -1}
            className={tab === name ? "active" : ""}
            onClick={() => selectTab(name)}
            onKeyDown={e => handleTabKeyDown(e, name)}
          >
            {t(TAB_LABEL_KEY[name])}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="admin-panel-repos" aria-labelledby="admin-tab-repos" hidden={tab !== "repos"}>
        <RepositoriesPanel />
      </div>
      <div role="tabpanel" id="admin-panel-groups" aria-labelledby="admin-tab-groups" hidden={tab !== "groups"}>
        <GroupsPanel />
      </div>
      <div role="tabpanel" id="admin-panel-users" aria-labelledby="admin-tab-users" hidden={tab !== "users"}>
        <UsersPanel />
      </div>
      <div role="tabpanel" id="admin-panel-runs" aria-labelledby="admin-tab-runs" hidden={tab !== "runs"}>
        <RunsPanel />
      </div>
      <div role="tabpanel" id="admin-panel-system" aria-labelledby="admin-tab-system" hidden={tab !== "system"}>
        <ConnectionPanel />
      </div>
    </div>
  );
}
