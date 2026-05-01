export type Role = "admin" | "user";

export type ApiErrorResponse = { error: string };

export type SyncResult = {
  project_count?: number;
  repository_count?: number;
  repo_count?: number;
};

export function asLiteral<T extends string>(v: string, options: readonly T[]): T | null {
  return (options as readonly string[]).includes(v) ? (v as T) : null;
}

export type User = {
  id: number;
  username: string;
  display_name: string;
  role: Role;
  group_ids?: number[];
  active: boolean;
  last_login_at?: string;
  created_at: string;
  updated_at: string;
};

export type AzureConnection = {
  id?: number;
  provider?: "azure" | "github";
  organization?: string;
  status?: string;
  has_pat?: boolean;
  last_checked_at?: string;
  configured?: boolean;
};

export type HealthStatus = {
  status: string;
  app?: string;
  db?: string;
  azure_configured: boolean;
  source_configured?: boolean;
  provider?: "azure" | "github";
  provider_label?: string;
  azure_status: string;
  azure_organization: string;
  azure_last_checked?: string;
  codex_model: string;
  codex_reasoning_effort?: string;
  codex_available: boolean;
  codex_path?: string;
  codex_timeout_secs: number;
  codex_uses_openai_key?: boolean;
  max_snippets?: number;
  max_context_chars?: number;
};

export type Repository = {
  id: number;
  project_id: number;
  project_name: string;
  name: string;
  default_branch: string;
  web_url: string;
  enabled: boolean;
  include_paths: string;
  exclude_paths: string;
  repository_instructions: string;
};

export type UserGroup = {
  id: number;
  parent_id: number;
  name: string;
  description: string;
  answer_instructions?: string;
  branch_accesses?: GroupRepositoryBranchAccess[];
  user_ids?: number[];
  branch_access_count?: number;
  user_count: number;
  created_at: string;
  updated_at: string;
};

export type ScopeRepository = {
  id: number;
  project_id: number;
  project_name: string;
  name: string;
  default_branch: string;
};

export type QuestionBranchRepository = {
  repository_id: number;
  project_id?: number;
  project_name?: string;
  repository_name?: string;
  branch_name: string;
  default_branch?: string;
  enabled?: boolean;
};

export type QuestionBranch = {
  project_id: number;
  project_name: string;
  name: string;
  description: string;
  repository_count: number;
  repositories?: QuestionBranchRepository[];
};

export type ScopeProject = {
  id: number;
  name: string;
  repository_count: number;
  repositories: ScopeRepository[];
  branches?: QuestionBranch[];
};

export type GroupRepositoryBranchAccess = {
  repository_id: number;
  project_id?: number;
  project_name?: string;
  repository_name?: string;
  branch_name: string;
  default_branch?: string;
  enabled?: boolean;
};

export type QuestionAccess = {
  projects: ScopeProject[];
  groups?: UserGroup[];
  repository_count: number;
  project_count: number;
  branch_count: number;
  has_access: boolean;
  is_admin: boolean;
};

export type RepositorySample = {
  project_name: string;
  repo_name: string;
  branch: string;
};

export type RepositoryBranch = {
  id: number;
  repository_id: number;
  name: string;
  object_id: string;
};

export type RepositorySummary = {
  total_count: number;
  enabled_count: number;
  sample_repositories: RepositorySample[];
  has_enabled_sources: boolean;
  can_answer_questions: boolean;
};

export type QARun = {
  id: number;
  actor_username: string;
  question: string;
  answer: string;
  status: string;
  blocked: boolean;
  error?: string;
  feedback_rating?: number;
  feedback_comment?: string;
  feedback_at?: string;
  created_at: string;
  completed_at?: string;
};

export type DashboardSummary = {
  provider_label: string;
  codex_model: string;
  codex_reasoning_effort?: string;
  codex_available: boolean;
  total_repositories: number;
  enabled_repositories: number;
  accessible_projects: number;
  accessible_repositories: number;
  accessible_branches: number;
  feedback: FeedbackSummary;
};

export type FeedbackSummary = {
  total_runs: number;
  completed_runs: number;
  failed_runs: number;
  blocked_runs: number;
  rated_runs: number;
  helpful_runs: number;
  unhelpful_runs: number;
  satisfaction_rate: number;
  recent_feedback: QARun[];
};

export type RunsPageResponse = {
  runs: QARun[];
  total: number;
  limit: number;
  offset: number;
};

export type SourceSnippet = {
  project_name: string;
  repo_name: string;
  file_path: string;
  branch: string;
  start_line: number;
  end_line: number;
};

export type SSEvent = {
  type: string;
  content?: string;
  error?: string;
  sources?: SourceSnippet[];
  run_id?: number;
};

export type MessageItem = {
  role: "user" | "assistant";
  text: string;
  run_id?: number;
  sources?: SourceSnippet[];
  error?: boolean;
  loading?: boolean;
  feedback_rating?: number;
  feedback_comment?: string;
  feedback_saving?: boolean;
  feedback_thanks?: boolean;
};

export type RepositoryFilter = "all" | "enabled" | "disabled";
export type StatusTone = "neutral" | "success" | "danger";
export type AdminTab = "repos" | "groups" | "users" | "runs" | "system";
export type MemberView = "all" | "members" | "available";
