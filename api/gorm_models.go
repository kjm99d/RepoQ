package api

import "time"

// DBAzureConnection stores the provider connection credentials (PAT, org, base URL) for Azure DevOps or GitHub.
type DBAzureConnection struct {
	ID            int64      `gorm:"primaryKey;column:id"`
	Provider      string     `gorm:"column:provider;default:azure;not null"`
	Organization  string     `gorm:"column:organization;default:'';not null"`
	BaseURL       string     `gorm:"column:base_url;default:'';not null"`
	AuthType      string     `gorm:"column:auth_type;default:pat;not null"`
	PATSecret     string     `gorm:"column:pat_secret;default:'';not null"`
	Status        string     `gorm:"column:status;default:unknown;not null"`
	LastCheckedAt *time.Time `gorm:"column:last_checked_at"`
	CreatedAt     time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;not null"`
}

func (DBAzureConnection) TableName() string { return "azure_connections" }

// DBAzureProject represents a synced Azure DevOps or GitHub project/organisation.
type DBAzureProject struct {
	ID             int64      `gorm:"primaryKey;column:id"`
	ConnectionID   int64      `gorm:"column:connection_id;not null;uniqueIndex:idx_az_project"`
	AzureProjectID string     `gorm:"column:azure_project_id;not null;uniqueIndex:idx_az_project"`
	Name           string     `gorm:"column:name;not null"`
	State          string     `gorm:"column:state;not null"`
	Visibility     string     `gorm:"column:visibility;not null"`
	LastSyncedAt   *time.Time `gorm:"column:last_synced_at"`
}

func (DBAzureProject) TableName() string { return "azure_projects" }

// DBAzureRepository holds repository metadata, enabled state, and include/exclude path filters.
type DBAzureRepository struct {
	ID                     int64      `gorm:"primaryKey;column:id"`
	ConnectionID           int64      `gorm:"column:connection_id;not null;uniqueIndex:idx_az_repo"`
	ProjectID              int64      `gorm:"column:project_id;not null"`
	AzureRepoID            string     `gorm:"column:azure_repo_id;not null;uniqueIndex:idx_az_repo"`
	Name                   string     `gorm:"column:name;not null"`
	DefaultBranch          string     `gorm:"column:default_branch;default:main;not null"`
	WebURL                 string     `gorm:"column:web_url;default:'';not null"`
	Enabled                bool       `gorm:"column:enabled;default:false;not null"`
	IncludePaths           string     `gorm:"column:include_paths;default:'';not null"`
	ExcludePaths           string     `gorm:"column:exclude_paths;default:'';not null"`
	RepositoryInstructions string     `gorm:"column:repository_instructions;type:text;default:'';not null"`
	LastSyncedAt           *time.Time `gorm:"column:last_synced_at"`
}

func (DBAzureRepository) TableName() string { return "azure_repositories" }

// DBRepositoryBranch tracks branch names and their latest commit object IDs per repository.
type DBRepositoryBranch struct {
	ID           int64  `gorm:"primaryKey;column:id"`
	RepositoryID int64  `gorm:"column:repository_id;not null;uniqueIndex:idx_repo_branch"`
	Name         string `gorm:"column:name;not null;uniqueIndex:idx_repo_branch"`
	ObjectID     string `gorm:"column:object_id;default:'';not null"`
}

func (DBRepositoryBranch) TableName() string { return "repository_branches" }

// DBUser stores user credentials, role, active state, and session version for auth.
type DBUser struct {
	ID             int64      `gorm:"primaryKey;column:id"`
	Username       string     `gorm:"column:username;not null;uniqueIndex"`
	DisplayName    string     `gorm:"column:display_name;not null"`
	PasswordHash   string     `gorm:"column:password_hash;not null"`
	Role           string     `gorm:"column:role;default:user;not null"`
	Active         bool       `gorm:"column:active;default:true;not null"`
	SessionVersion int        `gorm:"column:session_version;default:1;not null"`
	LastLoginAt    *time.Time `gorm:"column:last_login_at"`
	CreatedAt      time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt      time.Time  `gorm:"column:updated_at;not null"`
}

func (DBUser) TableName() string { return "users" }

// DBAuthSession represents an active login session token with expiry for a user.
type DBAuthSession struct {
	ID             string    `gorm:"primaryKey;column:id"`
	UserID         int64     `gorm:"column:user_id;not null;index:idx_auth_sessions_user"`
	SessionVersion int       `gorm:"column:session_version;default:1;not null"`
	ExpiresAt      time.Time `gorm:"column:expires_at;not null;index:idx_auth_sessions_expires"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
}

func (DBAuthSession) TableName() string { return "auth_sessions" }

// DBUserGroup defines a named group with optional answer instructions and a parent hierarchy.
type DBUserGroup struct {
	ID                 int64     `gorm:"primaryKey;column:id"`
	ParentID           *int64    `gorm:"column:parent_id;index"`
	Name               string    `gorm:"column:name;not null"`
	Description        string    `gorm:"column:description;default:'';not null"`
	AnswerInstructions string    `gorm:"column:answer_instructions;type:text;default:'';not null"`
	CreatedAt          time.Time `gorm:"column:created_at;not null"`
	UpdatedAt          time.Time `gorm:"column:updated_at;not null"`
}

func (DBUserGroup) TableName() string { return "user_groups" }

// DBUserGroupMember is the join table linking users to their groups.
type DBUserGroupMember struct {
	UserID    int64     `gorm:"primaryKey;column:user_id"`
	GroupID   int64     `gorm:"primaryKey;column:group_id"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

func (DBUserGroupMember) TableName() string { return "user_group_members" }

// DBGroupRepositoryBranchAccess grants a group access to a specific repository branch.
type DBGroupRepositoryBranchAccess struct {
	GroupID      int64     `gorm:"primaryKey;column:group_id"`
	RepositoryID int64     `gorm:"primaryKey;column:repository_id;index"`
	BranchName   string    `gorm:"primaryKey;column:branch_name"`
	CreatedAt    time.Time `gorm:"column:created_at;not null"`
	UpdatedAt    time.Time `gorm:"column:updated_at;not null"`
}

func (DBGroupRepositoryBranchAccess) TableName() string {
	return "group_repository_branch_access"
}

// DBQARun records a single Q&A request lifecycle including question, answer, status, and user feedback.
type DBQARun struct {
	ID              int64      `gorm:"primaryKey;column:id"`
	SessionID       string     `gorm:"column:session_id;not null"`
	ActorUserID     int64      `gorm:"column:actor_user_id;not null;index:idx_qa_runs_user_created,priority:1"`
	ActorUsername   string     `gorm:"column:actor_username;not null"`
	Question        string     `gorm:"column:question;not null"`
	Answer          string     `gorm:"column:answer"`
	Status          string     `gorm:"column:status;not null"`
	Blocked         bool       `gorm:"column:blocked;default:false;not null"`
	Error           string     `gorm:"column:error"`
	FeedbackRating  int        `gorm:"column:feedback_rating;default:0;not null"`
	FeedbackComment string     `gorm:"column:feedback_comment;type:text;default:'';not null"`
	FeedbackAt      *time.Time `gorm:"column:feedback_at"`
	CreatedAt       time.Time  `gorm:"column:created_at;not null;index:idx_qa_runs_user_created,priority:2;index:idx_qa_runs_created"`
	CompletedAt     *time.Time `gorm:"column:completed_at"`
}

func (DBQARun) TableName() string { return "qa_runs" }

// DBQASource links source code snippets retrieved during a QA run to their originating repository file.
type DBQASource struct {
	ID           int64  `gorm:"primaryKey;column:id"`
	QARunID      int64  `gorm:"column:qa_run_id;not null"`
	RepositoryID int64  `gorm:"column:repository_id;not null"`
	ProjectName  string `gorm:"column:project_name;not null"`
	RepoName     string `gorm:"column:repo_name;not null"`
	FilePath     string `gorm:"column:file_path;not null"`
	Branch       string `gorm:"column:branch;not null"`
	SnippetStart int    `gorm:"column:snippet_start;default:0;not null"`
	SnippetEnd   int    `gorm:"column:snippet_end;default:0;not null"`
}

func (DBQASource) TableName() string { return "qa_run_sources" }

// DBAuditEvent records admin and user actions for security auditing.
type DBAuditEvent struct {
	ID          int64     `gorm:"primaryKey;column:id"`
	Actor       string    `gorm:"column:actor;default:'';not null;index:idx_audit_actor"`
	Action      string    `gorm:"column:action;not null"`
	TargetType  string    `gorm:"column:target_type;default:'';not null"`
	TargetID    string    `gorm:"column:target_id;default:'';not null"`
	PayloadJSON string    `gorm:"column:payload_json;default:'';not null"`
	CreatedAt   time.Time `gorm:"column:created_at;not null;index:idx_audit_created"`
}

func (DBAuditEvent) TableName() string { return "audit_events" }

// DBAppSetting stores key/value application configuration that persists across restarts.
type DBAppSetting struct {
	Key       string    `gorm:"primaryKey;column:key"`
	Value     string    `gorm:"column:value;default:'';not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

func (DBAppSetting) TableName() string { return "app_settings" }
