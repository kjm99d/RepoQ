import { describe, expect, it } from "vitest";
import { buildGroupTree, descendantGroupIDs, flattenGroupTree, groupDepth } from "./groupTree";
import type { UserGroup } from "../../../types";

function makeGroup(partial: Partial<UserGroup> & Pick<UserGroup, "id" | "name">): UserGroup {
  return {
    parent_id: 0,
    description: "",
    user_count: 0,
    created_at: "",
    updated_at: "",
    ...partial,
  };
}

describe("buildGroupTree", () => {
  it("returns empty array for empty input", () => {
    expect(buildGroupTree([])).toEqual([]);
  });

  it("builds a single root for one group", () => {
    const groups = [makeGroup({ id: 1, name: "alpha" })];
    const tree = buildGroupTree(groups);
    expect(tree).toHaveLength(1);
    expect(tree[0]?.group.id).toBe(1);
    expect(tree[0]?.depth).toBe(0);
    expect(tree[0]?.children).toEqual([]);
  });

  it("nests children under their parent", () => {
    const groups = [
      makeGroup({ id: 1, name: "root" }),
      makeGroup({ id: 2, name: "child", parent_id: 1 }),
      makeGroup({ id: 3, name: "grand", parent_id: 2 }),
    ];
    const tree = buildGroupTree(groups);
    expect(tree).toHaveLength(1);
    expect(tree[0]?.children).toHaveLength(1);
    expect(tree[0]?.children[0]?.children).toHaveLength(1);
    expect(tree[0]?.children[0]?.children[0]?.group.id).toBe(3);
  });

  it("handles multi-root forest sorted by name", () => {
    const groups = [
      makeGroup({ id: 1, name: "zeta" }),
      makeGroup({ id: 2, name: "alpha" }),
      makeGroup({ id: 3, name: "mid" }),
    ];
    const tree = buildGroupTree(groups);
    expect(tree.map(node => node.group.name)).toEqual(["alpha", "mid", "zeta"]);
  });

  it("does not infinite-loop when a parent reference is circular", () => {
    const groups = [
      makeGroup({ id: 1, name: "a", parent_id: 2 }),
      makeGroup({ id: 2, name: "b", parent_id: 1 }),
    ];
    const tree = buildGroupTree(groups);
    const ids = new Set<number>();
    const visit = (nodes: ReturnType<typeof buildGroupTree>) => {
      for (const node of nodes) {
        ids.add(node.group.id);
        visit(node.children);
      }
    };
    visit(tree);
    expect(ids).toEqual(new Set([1, 2]));
  });

  it("treats self-parent reference as a root", () => {
    const groups = [makeGroup({ id: 7, name: "self", parent_id: 7 })];
    const tree = buildGroupTree(groups);
    expect(tree).toHaveLength(1);
    expect(tree[0]?.group.id).toBe(7);
  });
});

describe("flattenGroupTree", () => {
  it("returns empty list for empty tree", () => {
    expect(flattenGroupTree([], new Set())).toEqual([]);
  });

  it("flattens nested tree top-down respecting expanded state", () => {
    const groups = [
      makeGroup({ id: 1, name: "root" }),
      makeGroup({ id: 2, name: "child", parent_id: 1 }),
      makeGroup({ id: 3, name: "grand", parent_id: 2 }),
    ];
    const tree = buildGroupTree(groups);
    const rows = flattenGroupTree(tree, new Set());
    expect(rows.map(r => r.group.id)).toEqual([1, 2, 3]);
    expect(rows[0]?.expanded).toBe(true);
    expect(rows[2]?.hasChildren).toBe(false);
  });

  it("hides descendants when parent is collapsed", () => {
    const groups = [
      makeGroup({ id: 1, name: "root" }),
      makeGroup({ id: 2, name: "child", parent_id: 1 }),
    ];
    const rows = flattenGroupTree(buildGroupTree(groups), new Set([1]));
    expect(rows.map(r => r.group.id)).toEqual([1]);
    expect(rows[0]?.expanded).toBe(false);
  });
});

describe("descendantGroupIDs", () => {
  it("returns an empty set when target has no children", () => {
    const groups = [
      makeGroup({ id: 1, name: "root" }),
      makeGroup({ id: 2, name: "other" }),
    ];
    expect(descendantGroupIDs(groups, 1)).toEqual(new Set());
  });

  it("collects all descendants in a deep chain", () => {
    const groups = [
      makeGroup({ id: 1, name: "root" }),
      makeGroup({ id: 2, name: "lvl1", parent_id: 1 }),
      makeGroup({ id: 3, name: "lvl2", parent_id: 2 }),
      makeGroup({ id: 4, name: "lvl3", parent_id: 3 }),
      makeGroup({ id: 5, name: "lvl4", parent_id: 4 }),
    ];
    expect(descendantGroupIDs(groups, 1)).toEqual(new Set([2, 3, 4, 5]));
  });

  it("does not infinite-loop on circular parent references", () => {
    const groups = [
      makeGroup({ id: 1, name: "a", parent_id: 2 }),
      makeGroup({ id: 2, name: "b", parent_id: 1 }),
    ];
    const result = descendantGroupIDs(groups, 1);
    expect(result.size).toBeLessThanOrEqual(2);
  });
});

describe("groupDepth", () => {
  it("returns 0 for a root group", () => {
    const groups = [makeGroup({ id: 1, name: "root" })];
    expect(groupDepth(groups, groups[0]!)).toBe(0);
  });

  it("returns the chain length for a deep child", () => {
    const groups = [
      makeGroup({ id: 1, name: "root" }),
      makeGroup({ id: 2, name: "a", parent_id: 1 }),
      makeGroup({ id: 3, name: "b", parent_id: 2 }),
      makeGroup({ id: 4, name: "c", parent_id: 3 }),
      makeGroup({ id: 5, name: "d", parent_id: 4 }),
    ];
    expect(groupDepth(groups, groups[4]!)).toBe(4);
  });

  it("caps depth and avoids infinite recursion on circular references", () => {
    const groups = [
      makeGroup({ id: 1, name: "a", parent_id: 2 }),
      makeGroup({ id: 2, name: "b", parent_id: 1 }),
    ];
    const depth = groupDepth(groups, groups[0]!);
    expect(depth).toBeLessThanOrEqual(8);
    expect(Number.isFinite(depth)).toBe(true);
  });
});
