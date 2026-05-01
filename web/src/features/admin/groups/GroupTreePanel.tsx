import React, { useEffect, useMemo, useState } from "react";
import { useT } from "../../../i18n";
import type { UserGroup } from "../../../types";
import { buildGroupTree, flattenGroupTree, isRootGroup } from "./groupTree";

type GroupTreePanelProps = {
  groups: UserGroup[];
  selectedID: number | null;
  creating: boolean;
  saving: boolean;
  onSelect: (id: number) => void;
  onAddChild: (group: UserGroup) => void;
  onDeleteGroup: (group: UserGroup) => void;
};

export function GroupTreePanel({ groups, selectedID, creating, saving, onSelect, onAddChild, onDeleteGroup }: GroupTreePanelProps) {
  const t = useT();
  const [collapsedIDs, setCollapsedIDs] = useState<number[]>([]);

  useEffect(() => {
    setCollapsedIDs(prev => prev.filter(id => groups.some(group => group.id === id)));
  }, [groups]);

  const groupTree = useMemo(() => buildGroupTree(groups), [groups]);
  const treeRows = useMemo(() => flattenGroupTree(groupTree, new Set(collapsedIDs)), [groupTree, collapsedIDs]);
  const groupIDsWithChildren = useMemo(
    () => groups.filter(group => groups.some(child => child.parent_id === group.id)).map(group => group.id),
    [groups]
  );

  function toggleCollapse(id: number) {
    setCollapsedIDs(prev => prev.includes(id) ? prev.filter(groupID => groupID !== id) : [...prev, id]);
  }

  return (
    <section className="panel groups-tree-panel">
      <div className="panel-title">
        <h2>{t("admin.groupTree.title")}</h2>
        <p>{t("admin.groupTree.intro")}</p>
      </div>
      <div className="team-tree-toolbar">
        <span>{t("admin.groupTree.summary", { count: groups.length })}</span>
        <div>
          <button type="button" className="btn--small btn--touch" aria-label={t("admin.groupTree.expandAllAria")} disabled={!groupIDsWithChildren.length} onClick={() => setCollapsedIDs([])}>{t("admin.groupTree.expandAll")}</button>
          <button type="button" className="btn--small btn--touch" aria-label={t("admin.groupTree.collapseAllAria")} disabled={!groupIDsWithChildren.length} onClick={() => setCollapsedIDs(groupIDsWithChildren)}>{t("admin.groupTree.collapseAll")}</button>
        </div>
      </div>
      <div className="team-tree" role="tree" aria-label={t("admin.groupTree.treeAria")}>
        {treeRows.length === 0 && <p className="hint">{t("admin.groupTree.rootPending")}</p>}
        {treeRows.map(item => (
          <div
            key={item.group.id}
            className={`team-tree-item depth-${Math.min(item.depth, 6)} ${selectedID === item.group.id ? "active" : ""}`}
            style={{ "--depth": item.depth } as React.CSSProperties}
          >
            <button
              type="button"
              className={`tree-toggle btn--touch ${item.hasChildren ? "" : "empty"} ${item.expanded ? "expanded" : ""}`}
              aria-label={item.hasChildren ? (item.expanded ? t("admin.groupTree.collapseAria", { name: item.group.name }) : t("admin.groupTree.expandAria", { name: item.group.name })) : t("admin.groupTree.noChildrenAria", { name: item.group.name })}
              disabled={!item.hasChildren}
              onClick={() => toggleCollapse(item.group.id)}
            >
              {item.hasChildren ? <span className="tree-chevron" aria-hidden="true">›</span> : ""}
            </button>
            <div className={`team-node__card ${selectedID === item.group.id ? "active" : ""}`}>
              <button
                type="button"
                role="treeitem"
                aria-level={item.depth + 1}
                aria-expanded={item.hasChildren ? item.expanded : undefined}
                className={`team-node ${selectedID === item.group.id ? "active" : ""}`}
                onClick={() => onSelect(item.group.id)}
              >
                <span className="team-node__body">
                  <strong>{item.group.name}</strong>
                  {item.group.description && <small>{item.group.description}</small>}
                </span>
                <em>{t("admin.groupTree.nodeMembers", { count: item.group.user_count })} · {t("admin.groupTree.nodePerm")} {t("admin.groupTree.nodeBranches", { count: item.group.branch_access_count || 0 })}{item.hasChildren ? t("admin.groupTree.nodeChildren", { count: item.children.length }) : ""}</em>
              </button>
              <div className="team-node__actions" aria-label={t("admin.groupTree.actionAria", { name: item.group.name })}>
                <button type="button" className="team-node__action-btn add btn--touch" aria-label={t("admin.groupTree.addChildAria", { parent: item.group.name })} title={t("admin.groupTree.addChild")} disabled={creating} onClick={() => onAddChild(item.group)}>+</button>
                {!isRootGroup(item.group) && <button type="button" className="team-node__action-btn remove btn--touch" aria-label={t("admin.groupTree.deleteOrgAria", { name: item.group.name })} title={t("admin.groupTree.deleteOrg")} disabled={saving} onClick={() => onDeleteGroup(item.group)}>−</button>}
              </div>
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}
