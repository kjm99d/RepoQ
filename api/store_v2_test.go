package api

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

type seededStore struct {
	store   *Store
	admin   User
	user    User
	project AzureProject
	repoAPI AzureRepository
	repoWeb AzureRepository
	group   UserGroup
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func seedQuestionData(t *testing.T, s *Store) seededStore {
	t.Helper()
	ctx := context.Background()
	if err := s.UpsertConnection("org", "pat"); err != nil {
		t.Fatalf("UpsertConnection: %v", err)
	}
	admin, err := s.CreateUser(ctx, "admin", "Admin", "adminpass1234", "admin")
	if err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	user, err := s.CreateUser(ctx, "agent", "Agent", "userpass1234", "user")
	if err != nil {
		t.Fatalf("CreateUser user: %v", err)
	}
	projectID, err := s.UpsertProject(ctx, AzureProject{ConnectionID: 1, AzureProjectID: "p1", Name: "Customer Portal", State: "wellFormed", Visibility: "private"})
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	repoAPIID, err := s.UpsertRepository(ctx, AzureRepository{ConnectionID: 1, ProjectID: projectID, AzureRepoID: "r-api", Name: "api", DefaultBranch: "main", WebURL: "https://example/api"})
	if err != nil {
		t.Fatalf("UpsertRepository api: %v", err)
	}
	repoWebID, err := s.UpsertRepository(ctx, AzureRepository{ConnectionID: 1, ProjectID: projectID, AzureRepoID: "r-web", Name: "web", DefaultBranch: "develop", WebURL: "https://example/web"})
	if err != nil {
		t.Fatalf("UpsertRepository web: %v", err)
	}
	enabled := true
	if err := s.UpdateRepository(ctx, RepositoryUpdate{ID: repoAPIID, Enabled: &enabled}); err != nil {
		t.Fatalf("enable api: %v", err)
	}
	if err := s.UpdateRepository(ctx, RepositoryUpdate{ID: repoWebID, Enabled: &enabled}); err != nil {
		t.Fatalf("enable web: %v", err)
	}
	if err := s.ReplaceBranches(ctx, repoAPIID, []RepositoryBranch{{Name: "main"}, {Name: "release/1.0"}}); err != nil {
		t.Fatalf("ReplaceBranches api: %v", err)
	}
	if err := s.ReplaceBranches(ctx, repoWebID, []RepositoryBranch{{Name: "develop"}, {Name: "release/1.0"}}); err != nil {
		t.Fatalf("ReplaceBranches web: %v", err)
	}
	group, err := s.CreateGroup(ctx, 0, "CS Team", "Customer support")
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if err := s.SetUserGroups(ctx, user.ID, []int64{group.ID}); err != nil {
		t.Fatalf("SetUserGroups: %v", err)
	}
	user, err = s.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	repoAPI, err := s.GetRepository(ctx, repoAPIID)
	if err != nil {
		t.Fatalf("GetRepository api: %v", err)
	}
	repoWeb, err := s.GetRepository(ctx, repoWebID)
	if err != nil {
		t.Fatalf("GetRepository web: %v", err)
	}
	return seededStore{store: s, admin: admin, user: user, project: AzureProject{ID: projectID, Name: "Customer Portal"}, repoAPI: repoAPI, repoWeb: repoWeb, group: group}
}

func TestQuestionAccessAndRepositoryRefsUseTeamBranchPermissions(t *testing.T) {
	s := newTestStore(t)
	seed := seedQuestionData(t, s)
	ctx := context.Background()
	if err := s.SetGroupRepositoryBranchAccess(ctx, seed.group.ID, []GroupRepositoryBranchAccess{
		{RepositoryID: seed.repoAPI.ID, BranchName: "release/1.0"},
		{RepositoryID: seed.repoWeb.ID, BranchName: "release/1.0"},
	}); err != nil {
		t.Fatalf("SetGroupRepositoryBranchAccess: %v", err)
	}

	access, err := s.BuildQuestionAccess(ctx, seed.user)
	if err != nil {
		t.Fatalf("BuildQuestionAccess: %v", err)
	}
	if !access.HasAccess || access.RepositoryCount != 2 || access.ProjectCount != 1 || access.BranchCount != 1 {
		t.Fatalf("unexpected access: access=%v repos=%d projects=%d branches=%d", access.HasAccess, access.RepositoryCount, access.ProjectCount, access.BranchCount)
	}
	if got := len(access.Projects[0].Branches); got != 1 {
		t.Fatalf("expected 1 branch in access scope, got %d", got)
	}
	if got := access.Projects[0].Branches[0].RepositoryCount; got != 2 {
		t.Fatalf("expected release branch to include 2 repositories, got %d", got)
	}

	refs, err := s.ListQuestionRepositoryRefsByBranch(ctx, seed.user, seed.project.ID, "release/1.0")
	if err != nil {
		t.Fatalf("ListQuestionRepositoryRefsByBranch: %v", err)
	}
	if len(refs) != 2 {
		t.Fatalf("expected 2 release refs, got %d", len(refs))
	}
	for _, ref := range refs {
		if ref.BranchName != "release/1.0" {
			t.Fatalf("unexpected ref branch: %#v", ref)
		}
	}
}

func TestAdminWithoutTeamCanSeeEnabledRepositoryBranches(t *testing.T) {
	s := newTestStore(t)
	seed := seedQuestionData(t, s)
	ctx := context.Background()

	access, err := s.BuildQuestionAccess(ctx, seed.admin)
	if err != nil {
		t.Fatalf("BuildQuestionAccess admin: %v", err)
	}
	if !access.HasAccess || access.RepositoryCount != 2 || access.ProjectCount != 1 {
		t.Fatalf("unexpected admin access: %#v", access)
	}
	refs, err := s.ListQuestionRepositoryRefsByBranch(ctx, seed.admin, seed.project.ID, "develop")
	if err != nil {
		t.Fatalf("ListQuestionRepositoryRefsByBranch admin: %v", err)
	}
	if len(refs) != 1 || refs[0].Repository.ID != seed.repoWeb.ID || refs[0].BranchName != "develop" {
		t.Fatalf("expected admin to see web develop only, got %#v", refs)
	}
}

func TestGroupRepositoryBranchAccessRequiresEnabledRepoAndKnownBranch(t *testing.T) {
	s := newTestStore(t)
	seed := seedQuestionData(t, s)
	ctx := context.Background()

	if err := s.SetGroupRepositoryBranchAccess(ctx, seed.group.ID, []GroupRepositoryBranchAccess{
		{RepositoryID: seed.repoAPI.ID, BranchName: "release/1.0"},
	}); err != nil {
		t.Fatalf("expected known branch to save: %v", err)
	}
	accesses, err := s.ListGroupRepositoryBranchAccess(ctx, seed.group.ID)
	if err != nil {
		t.Fatalf("ListGroupRepositoryBranchAccess: %v", err)
	}
	if len(accesses) != 1 || accesses[0].BranchName != "release/1.0" {
		t.Fatalf("unexpected accesses: %#v", accesses)
	}

	if err := s.SetGroupRepositoryBranchAccess(ctx, seed.group.ID, []GroupRepositoryBranchAccess{
		{RepositoryID: seed.repoAPI.ID, BranchName: "not-a-real-branch"},
	}); err == nil {
		t.Fatalf("expected unknown branch to be rejected")
	}

	disabled := false
	if err := s.UpdateRepository(ctx, RepositoryUpdate{ID: seed.repoWeb.ID, Enabled: &disabled}); err != nil {
		t.Fatalf("disable repo: %v", err)
	}
	if err := s.SetGroupRepositoryBranchAccess(ctx, seed.group.ID, []GroupRepositoryBranchAccess{
		{RepositoryID: seed.repoWeb.ID, BranchName: "develop"},
	}); err == nil {
		t.Fatalf("expected disabled repository to be rejected")
	}
}

func TestQuestionAccessAllProjectsUsesAssignedBranchesWithoutMainFilter(t *testing.T) {
	s := newTestStore(t)
	seed := seedQuestionData(t, s)
	ctx := context.Background()
	if err := s.SetGroupRepositoryBranchAccess(ctx, seed.group.ID, []GroupRepositoryBranchAccess{
		{RepositoryID: seed.repoAPI.ID, BranchName: "release/1.0"},
	}); err != nil {
		t.Fatalf("SetGroupRepositoryBranchAccess: %v", err)
	}
	refs, err := s.ListQuestionRepositoryRefs(ctx, seed.user, 0, 0)
	if err != nil {
		t.Fatalf("ListQuestionRepositoryRefs all: %v", err)
	}
	if len(refs) != 1 || refs[0].BranchName != "release/1.0" {
		t.Fatalf("all-project branch access should not be implicitly filtered to main: %#v", refs)
	}
	access, err := s.BuildQuestionAccess(ctx, seed.user)
	if err != nil {
		t.Fatalf("BuildQuestionAccess: %v", err)
	}
	if access.ProjectCount != 1 || access.RepositoryCount != 1 || len(access.Projects) != 1 || access.Projects[0].Branches[0].Name != "release/1.0" {
		t.Fatalf("unexpected direct branch access: %#v", access)
	}
}

func TestRootGroupIsDefaultParentAndProtected(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	rootID, err := s.RootGroupID(ctx)
	if err != nil {
		t.Fatalf("RootGroupID: %v", err)
	}
	root, err := s.GetGroup(ctx, rootID)
	if err != nil {
		t.Fatalf("GetGroup root: %v", err)
	}
	if root.Name != "/" || root.ParentID != 0 {
		t.Fatalf("unexpected root group: %#v", root)
	}
	child, err := s.CreateGroup(ctx, 0, "Support", "")
	if err != nil {
		t.Fatalf("CreateGroup child: %v", err)
	}
	if child.ParentID != rootID {
		t.Fatalf("expected child parent to be root %d, got %d", rootID, child.ParentID)
	}
	if err := s.DeleteGroup(ctx, rootID); err == nil {
		t.Fatalf("expected root delete to be rejected")
	}
	renamed := "Root"
	if _, err := s.UpdateGroup(ctx, rootID, nil, &renamed, nil, nil); err == nil {
		t.Fatalf("expected root rename to be rejected")
	}
}

func TestPasswordChangeAndAuthenticate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	user, err := s.CreateUser(ctx, "user1", "User One", "oldpass123456", "user")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := s.AuthenticateUser(ctx, "user1", "oldpass123456"); err != nil {
		t.Fatalf("Authenticate old password: %v", err)
	}
	if _, err := s.ChangeUserPassword(ctx, user.ID, "", "oldpass123456", "newpass123456"); err != nil {
		t.Fatalf("ChangeUserPassword: %v", err)
	}
	if _, err := s.AuthenticateUser(ctx, "user1", "oldpass123456"); err == nil {
		t.Fatalf("old password should fail after change")
	}
	if _, err := s.AuthenticateUser(ctx, "user1", "newpass123456"); err != nil {
		t.Fatalf("new password should authenticate: %v", err)
	}
}

// Do NOT add t.Parallel() here — t.Setenv sets process-wide env vars that
// would race with any parallel test reading the same variable names.
func TestFilteredCodexEnvProtectsSecrets(t *testing.T) {
	t.Setenv("AZDO_PAT", "secret-azdo")
	t.Setenv("AZURE_DEVOPS_EXT_PAT", "secret-ext")
	t.Setenv("OPENAI_API_KEY", "secret-openai")
	t.Setenv("CODEX_ALLOW_OPENAI_API_KEY", "0")
	env := filteredCodexEnv()
	for _, item := range env {
		if item == "AZDO_PAT=secret-azdo" || item == "AZURE_DEVOPS_EXT_PAT=secret-ext" || item == "OPENAI_API_KEY=secret-openai" {
			t.Fatalf("secret leaked into codex env: %s", item)
		}
	}
	t.Setenv("CODEX_ALLOW_OPENAI_API_KEY", "1")
	env = filteredCodexEnv()
	foundOpenAI := false
	for _, item := range env {
		if item == "OPENAI_API_KEY=secret-openai" {
			foundOpenAI = true
		}
		if item == "AZDO_PAT=secret-azdo" || item == "AZURE_DEVOPS_EXT_PAT=secret-ext" {
			t.Fatalf("Azure secret leaked into codex env: %s", item)
		}
	}
	if !foundOpenAI {
		t.Fatalf("OPENAI_API_KEY should be allowed when CODEX_ALLOW_OPENAI_API_KEY=1")
	}
}

func testConfig(dbPath string) AppConfig {
	return AppConfig{AppName: "RepoQ Test", DBPath: dbPath, CodexModel: "test-codex", CodexReasoningEffort: "xhigh", CodexTimeout: time.Second, MaxSnippets: 3, MaxContextChars: 1200}
}

type minimalAccessSeed struct {
	user  User
	group UserGroup
	repo  AzureRepository
}

// seedMinimalAccessTest creates a single user + group + repo for tests that
// don't need the full seedQuestionData world state. Returns only the IDs the
// test actually needs.
func seedMinimalAccessTest(t *testing.T, s *Store) minimalAccessSeed {
	t.Helper()
	ctx := context.Background()
	if err := s.UpsertConnection("org", "pat"); err != nil {
		t.Fatalf("UpsertConnection: %v", err)
	}
	user, err := s.CreateUser(ctx, "minuser", "Min User", "minpassword1234", "user")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	projectID, err := s.UpsertProject(ctx, AzureProject{ConnectionID: 1, AzureProjectID: "mp1", Name: "MinProject", State: "wellFormed", Visibility: "private"})
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	repoID, err := s.UpsertRepository(ctx, AzureRepository{ConnectionID: 1, ProjectID: projectID, AzureRepoID: "mr1", Name: "minrepo", DefaultBranch: "main", WebURL: "https://example/min"})
	if err != nil {
		t.Fatalf("UpsertRepository: %v", err)
	}
	enabled := true
	if err := s.UpdateRepository(ctx, RepositoryUpdate{ID: repoID, Enabled: &enabled}); err != nil {
		t.Fatalf("enable repo: %v", err)
	}
	if err := s.ReplaceBranches(ctx, repoID, []RepositoryBranch{{Name: "main"}}); err != nil {
		t.Fatalf("ReplaceBranches: %v", err)
	}
	group, err := s.CreateGroup(ctx, 0, "MinTeam", "")
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if err := s.SetUserGroups(ctx, user.ID, []int64{group.ID}); err != nil {
		t.Fatalf("SetUserGroups: %v", err)
	}
	user, err = s.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	repo, err := s.GetRepository(ctx, repoID)
	if err != nil {
		t.Fatalf("GetRepository: %v", err)
	}
	return minimalAccessSeed{user: user, group: group, repo: repo}
}

func TestUserWithNoGroupAccessHasNoAccess(t *testing.T) {
	s := newTestStore(t)
	seed := seedMinimalAccessTest(t, s)
	ctx := context.Background()

	access, err := s.BuildQuestionAccess(ctx, seed.user)
	if err != nil {
		t.Fatalf("BuildQuestionAccess: %v", err)
	}
	if access.HasAccess {
		t.Fatalf("user with no branch access should have HasAccess=false, got %#v", access)
	}
}

func TestUserWithGroupBranchAccessCanSeeRepo(t *testing.T) {
	s := newTestStore(t)
	seed := seedMinimalAccessTest(t, s)
	ctx := context.Background()

	if err := s.SetGroupRepositoryBranchAccess(ctx, seed.group.ID, []GroupRepositoryBranchAccess{
		{RepositoryID: seed.repo.ID, BranchName: "main"},
	}); err != nil {
		t.Fatalf("SetGroupRepositoryBranchAccess: %v", err)
	}

	access, err := s.BuildQuestionAccess(ctx, seed.user)
	if err != nil {
		t.Fatalf("BuildQuestionAccess: %v", err)
	}
	if !access.HasAccess || access.RepositoryCount != 1 {
		t.Fatalf("expected access to 1 repo, got %#v", access)
	}
}

func TestCreateUserWithDuplicateUsernameIsRejected(t *testing.T) {
	s := newTestStore(t)
	seed := seedMinimalAccessTest(t, s)
	ctx := context.Background()

	_, err := s.CreateUser(ctx, seed.user.Username, "Duplicate", "duppassword1234", "user")
	if err == nil {
		t.Fatalf("expected duplicate username to be rejected")
	}
}
