package api

import "time"

// AzureConnection represents a configured Azure DevOps or GitHub provider connection, including auth credentials and sync state.
type AzureConnection struct {
	ID            int64      `json:"id"`
	Provider      string     `json:"provider"`
	Organization  string     `json:"organization"`
	BaseURL       string     `json:"base_url"`
	AuthType      string     `json:"auth_type"`
	Status        string     `json:"status"`
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	HasPAT        bool       `json:"has_pat"`
	PATSecret     string     `json:"-"`
}

// AzureProject represents a project within an Azure DevOps organization, including sync state.
type AzureProject struct {
	ID             int64      `json:"id"`
	ConnectionID   int64      `json:"connection_id"`
	AzureProjectID string     `json:"azure_project_id"`
	Name           string     `json:"name"`
	State          string     `json:"state"`
	Visibility     string     `json:"visibility"`
	LastSyncedAt   *time.Time `json:"last_synced_at,omitempty"`
}

// AzureRepository represents a repository within an Azure DevOps project, with sync and access control settings.
type AzureRepository struct {
	ID                     int64      `json:"id"`
	ConnectionID           int64      `json:"connection_id"`
	ProjectID              int64      `json:"project_id"`
	ProjectName            string     `json:"project_name"`
	AzureRepoID            string     `json:"azure_repo_id"`
	Name                   string     `json:"name"`
	DefaultBranch          string     `json:"default_branch"`
	WebURL                 string     `json:"web_url"`
	Enabled                bool       `json:"enabled"`
	IncludePaths           string     `json:"include_paths"`
	ExcludePaths           string     `json:"exclude_paths"`
	RepositoryInstructions string     `json:"repository_instructions"`
	LastSyncedAt           *time.Time `json:"last_synced_at,omitempty"`
}

// UserGroup represents a named group of users with shared repository branch access and answer instructions.
type UserGroup struct {
	ID                 int64                         `json:"id"`
	ParentID           int64                         `json:"parent_id"`
	Name               string                        `json:"name"`
	Description        string                        `json:"description"`
	AnswerInstructions string                        `json:"answer_instructions"`
	BranchAccesses     []GroupRepositoryBranchAccess `json:"branch_accesses,omitempty"`
	UserIDs            []int64                       `json:"user_ids,omitempty"`
	BranchAccessCount  int                           `json:"branch_access_count"`
	UserCount          int                           `json:"user_count"`
	CreatedAt          time.Time                     `json:"created_at"`
	UpdatedAt          time.Time                     `json:"updated_at"`
}

// GroupRepositoryBranchAccess records that a user group may access a specific repository branch.
type GroupRepositoryBranchAccess struct {
	RepositoryID   int64  `json:"repository_id"`
	ProjectID      int64  `json:"project_id"`
	ProjectName    string `json:"project_name"`
	RepositoryName string `json:"repository_name"`
	BranchName     string `json:"branch_name"`
	DefaultBranch  string `json:"default_branch"`
	Enabled        bool   `json:"enabled"`
}

// ScopeRepository is a lightweight repository reference used within question access scope projections.
type ScopeRepository struct {
	ID            int64  `json:"id"`
	ProjectID     int64  `json:"project_id"`
	ProjectName   string `json:"project_name"`
	Name          string `json:"name"`
	DefaultBranch string `json:"default_branch"`
}

// ScopeProject groups repositories and branches accessible to a user within a single Azure DevOps project.
type ScopeProject struct {
	ID              int64             `json:"id"`
	Name            string            `json:"name"`
	RepositoryCount int               `json:"repository_count"`
	Repositories    []ScopeRepository `json:"repositories"`
	Branches        []QuestionBranch  `json:"branches"`
}

// QuestionAccess describes the full set of projects, groups, and branches a user may query against.
type QuestionAccess struct {
	Projects        []ScopeProject `json:"projects"`
	Groups          []UserGroup    `json:"groups,omitempty"`
	RepositoryCount int            `json:"repository_count"`
	ProjectCount    int            `json:"project_count"`
	BranchCount     int            `json:"branch_count"`
	HasAccess       bool           `json:"has_access"`
	IsAdmin         bool           `json:"is_admin"`
}

// QuestionBranch represents a branch accessible to a user, including the repositories it spans.
type QuestionBranch struct {
	ProjectID       int64                      `json:"project_id"`
	ProjectName     string                     `json:"project_name"`
	Name            string                     `json:"name"`
	Description     string                     `json:"description"`
	RepositoryCount int                        `json:"repository_count"`
	Repositories    []QuestionBranchRepository `json:"repositories,omitempty"`
}

// QuestionBranchRepository links a specific repository and branch within a QuestionBranch.
type QuestionBranchRepository struct {
	RepositoryID   int64  `json:"repository_id"`
	ProjectID      int64  `json:"project_id"`
	ProjectName    string `json:"project_name"`
	RepositoryName string `json:"repository_name"`
	BranchName     string `json:"branch_name"`
	DefaultBranch  string `json:"default_branch"`
	Enabled        bool   `json:"enabled"`
}

// RepositoryRef bundles an AzureRepository with a branch and optional scope/profile identifiers for a retrieval request.
type RepositoryRef struct {
	Repository  AzureRepository
	BranchName  string
	ProfileID   int64
	ProfileName string
	ScopeID     int64
	ScopeName   string
}

// RepositoryBranch is a stored branch record associated with a repository, including its git object ID.
type RepositoryBranch struct {
	ID           int64  `json:"id"`
	RepositoryID int64  `json:"repository_id"`
	Name         string `json:"name"`
	ObjectID     string `json:"object_id"`
}

// QARun records a single question-answer session, including the question, answer, status, feedback, and source citations.
type QARun struct {
	ID              int64      `json:"id"`
	SessionID       string     `json:"session_id"`
	ActorUserID     int64      `json:"actor_user_id"`
	ActorUsername   string     `json:"actor_username"`
	Question        string     `json:"question"`
	Answer          string     `json:"answer"`
	Status          string     `json:"status"`
	Blocked         bool       `json:"blocked"`
	Error           string     `json:"error,omitempty"`
	FeedbackRating  int        `json:"feedback_rating"`
	FeedbackComment string     `json:"feedback_comment,omitempty"`
	FeedbackAt      *time.Time `json:"feedback_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	Sources         []QASource `json:"sources,omitempty"`
}

// User represents an authenticated RepoQ user with role, group memberships, and session metadata.
type User struct {
	ID             int64      `json:"id"`
	Username       string     `json:"username"`
	DisplayName    string     `json:"display_name"`
	Role           string     `json:"role"`
	GroupIDs       []int64    `json:"group_ids,omitempty"`
	Active         bool       `json:"active"`
	LastLoginAt    *time.Time `json:"last_login_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	SessionVersion int        `json:"-"`
	PasswordHash   string     `json:"-"`
}

// DashboardSummary aggregates provider, model, repository counts, and feedback statistics for the admin dashboard.
type DashboardSummary struct {
	ProviderLabel        string          `json:"provider_label"`
	CodexModel           string          `json:"codex_model"`
	CodexReasoningEffort string          `json:"codex_reasoning_effort"`
	CodexAvailable       bool            `json:"codex_available"`
	TotalRepositories    int             `json:"total_repositories"`
	EnabledRepos         int             `json:"enabled_repositories"`
	AccessibleProjects   int             `json:"accessible_projects"`
	AccessibleRepos      int             `json:"accessible_repositories"`
	AccessibleBranches   int             `json:"accessible_branches"`
	Feedback             FeedbackSummary `json:"feedback"`
}

// FeedbackSummary holds aggregated QA run counts and satisfaction metrics for a reporting period.
type FeedbackSummary struct {
	TotalRuns        int     `json:"total_runs"`
	CompletedRuns    int     `json:"completed_runs"`
	FailedRuns       int     `json:"failed_runs"`
	BlockedRuns      int     `json:"blocked_runs"`
	RatedRuns        int     `json:"rated_runs"`
	HelpfulRuns      int     `json:"helpful_runs"`
	UnhelpfulRuns    int     `json:"unhelpful_runs"`
	SatisfactionRate float64 `json:"satisfaction_rate"`
	RecentFeedback   []QARun `json:"recent_feedback"`
}

// QASource records a single source file citation attached to a QARun, including location within the file.
type QASource struct {
	ID           int64  `json:"id"`
	QARunID      int64  `json:"qa_run_id"`
	RepositoryID int64  `json:"repository_id"`
	ProjectName  string `json:"project_name"`
	RepoName     string `json:"repo_name"`
	FilePath     string `json:"file_path"`
	Branch       string `json:"branch"`
	SnippetStart int    `json:"snippet_start"`
	SnippetEnd   int    `json:"snippet_end"`
}

// SourceSnippet is a retrieved excerpt from a source file, with line range and rendered content for Codex context.
type SourceSnippet struct {
	RepositoryID int64  `json:"repository_id"`
	ProjectName  string `json:"project_name"`
	RepoName     string `json:"repo_name"`
	FilePath     string `json:"file_path"`
	Branch       string `json:"branch"`
	StartLine    int    `json:"start_line"`
	EndLine      int    `json:"end_line"`
	Content      string `json:"content"`
	WebURL       string `json:"web_url"`
}
