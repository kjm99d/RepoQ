import type { QuestionBranch, ScopeProject } from "../../types";

export function branchValue(profile: QuestionBranch) {
  return profile.name;
}

export function projectBranches(project?: ScopeProject) {
  return project?.branches ?? [];
}
