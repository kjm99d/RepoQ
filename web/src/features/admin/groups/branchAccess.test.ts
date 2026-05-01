import { describe, expect, it } from "vitest";
import { branchAccessCount, qnaVisibility, splitBranchAccessInput } from "./branchAccess";
import type { Repository } from "../../../types";

describe("splitBranchAccessInput", () => {
  it("returns empty list for empty input", () => {
    expect(splitBranchAccessInput("")).toEqual([]);
  });

  it("trims whitespace and ignores blank entries", () => {
    expect(splitBranchAccessInput("  main \n   \n develop ")).toEqual(["main", "develop"]);
  });

  it("splits on commas and newlines", () => {
    expect(splitBranchAccessInput("main,develop\nrelease")).toEqual(["main", "develop", "release"]);
  });

  it("deduplicates duplicate branches", () => {
    expect(splitBranchAccessInput("main,main,develop\nmain")).toEqual(["main", "develop"]);
  });

  it("handles consecutive separators", () => {
    expect(splitBranchAccessInput(",,main\n\n,develop,,")).toEqual(["main", "develop"]);
  });
});

describe("branchAccessCount", () => {
  it("returns 0 for empty draft", () => {
    expect(branchAccessCount({})).toBe(0);
  });

  it("counts unique branches across single repo", () => {
    expect(branchAccessCount({ 1: "main,develop,main" })).toBe(2);
  });

  it("sums unique branches across multiple repos", () => {
    expect(branchAccessCount({ 1: "main,develop", 2: "release\nmain" })).toBe(4);
  });

  it("ignores whitespace-only entries in count", () => {
    expect(branchAccessCount({ 1: "  ,, \n " })).toBe(0);
  });
});

describe("qnaVisibility", () => {
  const baseRepo: Repository = {
    id: 1,
    project_id: 100,
    project_name: "p",
    name: "r",
    default_branch: "main",
    web_url: "",
    enabled: true,
    include_paths: "",
    exclude_paths: "",
    repository_instructions: "",
  };

  it("returns danger when repo is disabled", () => {
    const out = qnaVisibility({ ...baseRepo, enabled: false }, ["main"]);
    expect(out.tone).toBe("danger");
    expect(out.label).toContain("Q&A");
  });

  it("returns neutral when repo is enabled but no branches selected", () => {
    const out = qnaVisibility(baseRepo, []);
    expect(out.tone).toBe("neutral");
  });

  it("returns success when repo enabled and branches selected", () => {
    const out = qnaVisibility(baseRepo, ["main", "develop"]);
    expect(out.tone).toBe("success");
    expect(out.reason).toContain("2");
  });
});
