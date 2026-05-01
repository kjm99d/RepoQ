import type { UserGroup } from "../../../types";

export type GroupTreeNode = {
  group: UserGroup;
  depth: number;
  children: GroupTreeNode[];
};

export type GroupTreeRow = GroupTreeNode & {
  hasChildren: boolean;
  expanded: boolean;
};

export function isRootGroup(group?: UserGroup | null) {
  return group?.name === "/" && !group.parent_id;
}

export function buildGroupTree(groups: UserGroup[]): GroupTreeNode[] {
  const byID = new Map(groups.map(group => [group.id, group]));
  const children = new Map<number, UserGroup[]>();
  groups.forEach(group => {
    const parentID = group.parent_id && group.parent_id !== group.id && byID.has(group.parent_id) ? group.parent_id : 0;
    children.set(parentID, [...(children.get(parentID) ?? []), group]);
  });
  children.forEach(list => list.sort((a, b) => a.name.localeCompare(b.name)));

  const visited = new Set<number>();
  const visit = (group: UserGroup, depth: number, trail: Set<number>): GroupTreeNode => {
    visited.add(group.id);
    const nextTrail = new Set(trail);
    nextTrail.add(group.id);
    return {
      group,
      depth,
      children: (children.get(group.id) ?? [])
        .filter(child => !nextTrail.has(child.id))
        .map(child => visit(child, depth + 1, nextTrail))
    };
  };

  const roots = (children.get(0) ?? []).map(group => visit(group, 0, new Set<number>()));
  groups
    .filter(group => !visited.has(group.id))
    .sort((a, b) => a.name.localeCompare(b.name))
    .forEach(group => roots.push(visit(group, 0, new Set<number>())));
  return roots;
}

export function flattenGroupTree(tree: GroupTreeNode[], collapsedIDs: Set<number>) {
  const rows: GroupTreeRow[] = [];
  const visit = (node: GroupTreeNode) => {
    const hasChildren = node.children.length > 0;
    const expanded = hasChildren && !collapsedIDs.has(node.group.id);
    rows.push({ ...node, hasChildren, expanded });
    if (expanded) node.children.forEach(visit);
  };
  tree.forEach(visit);
  return rows;
}

export function descendantGroupIDs(groups: UserGroup[], id: number) {
  const children = new Map<number, UserGroup[]>();
  groups.forEach(group => children.set(group.parent_id || 0, [...(children.get(group.parent_id || 0) ?? []), group]));
  const out = new Set<number>();
  const visit = (parentID: number) => {
    for (const child of children.get(parentID) ?? []) {
      if (out.has(child.id)) continue;
      out.add(child.id);
      visit(child.id);
    }
  };
  visit(id);
  return out;
}

export function sortGroupsForTree(groups: UserGroup[]) {
  const children = new Map<number, UserGroup[]>();
  groups.forEach(group => {
    const parent = group.parent_id || 0;
    children.set(parent, [...(children.get(parent) ?? []), group]);
  });
  children.forEach(list => list.sort((a, b) => a.name.localeCompare(b.name)));
  const out: UserGroup[] = [];
  const visit = (parentID: number) => {
    for (const group of children.get(parentID) ?? []) {
      out.push(group);
      visit(group.id);
    }
  };
  visit(0);
  groups.forEach(group => {
    if (!out.some(item => item.id === group.id)) out.push(group);
  });
  return out;
}

export function groupDepth(groups: UserGroup[], group: UserGroup) {
  const byID = new Map(groups.map(item => [item.id, item]));
  let depth = 0;
  let parentID = group.parent_id;
  const seen = new Set<number>();
  while (parentID && byID.has(parentID) && !seen.has(parentID) && depth < 8) {
    seen.add(parentID);
    depth++;
    parentID = byID.get(parentID)?.parent_id ?? 0;
  }
  return depth;
}

export function treePrefix(groups: UserGroup[], group: UserGroup) {
  return "— ".repeat(groupDepth(groups, group));
}

export function groupName(groups: UserGroup[], id: number, fallback = `팀 ${id}`) {
  return groups.find(group => group.id === id)?.name ?? fallback;
}

export const groupTree = {
  sort: sortGroupsForTree,
  build: buildGroupTree,
  flatten: flattenGroupTree,
  descendantIDs: descendantGroupIDs,
  depth: groupDepth,
};
