package api

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestAskRequestNormalizeAndValidate(t *testing.T) {
	req := askRequest{Question: "  hello  ", Language: "en-US", ProjectID: 42, BranchName: "  main  "}
	req.normalize()
	if req.Question != "hello" || req.Language != "en" || req.BranchName != "main" {
		t.Fatalf("normalize = %#v", req)
	}
	if err := req.validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}

	missing := askRequest{Question: " "}
	missing.normalize()
	if !errors.Is(missing.validate(), errAskQuestionRequired) {
		t.Fatalf("expected question validation error")
	}
}

func TestSourceSyncServiceDelegatesProviderAndUpdatesStatus(t *testing.T) {
	store := &fakeSourceSyncStore{
		conn: AzureConnection{ID: 7, Provider: "azure", Organization: "org", PATSecret: "pat"},
		ok:   true,
	}
	service := &SourceSyncService{
		store: store,
		providers: map[string]catalogSyncer{
			"azure": stubCatalogSyncer(func(ctx context.Context, conn AzureConnection, store sourceSyncStore) (SourceSyncResult, error) {
				if conn.ID != 7 || conn.Organization != "org" {
					t.Fatalf("unexpected connection: %#v", conn)
				}
				return SourceSyncResult{ProjectCount: 2, RepoCount: 3}, nil
			}),
		},
	}

	result, err := service.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !result.OK || result.Provider != "azure" || result.ProjectCount != 2 || result.RepoCount != 3 {
		t.Fatalf("unexpected result: %#v", result)
	}
	if got := store.status[7]; got != "ok" {
		t.Fatalf("status = %q, want ok", got)
	}
}

func TestSourceSyncServiceMarksProviderFailure(t *testing.T) {
	store := &fakeSourceSyncStore{
		conn: AzureConnection{ID: 7, Provider: "github", Organization: "owner", PATSecret: "token"},
		ok:   true,
	}
	service := &SourceSyncService{
		store: store,
		providers: map[string]catalogSyncer{
			"github": stubCatalogSyncer(func(ctx context.Context, conn AzureConnection, store sourceSyncStore) (SourceSyncResult, error) {
				return SourceSyncResult{}, fmt.Errorf("%w: upstream", ErrSourceProviderFailed)
			}),
		},
	}

	_, err := service.Sync(context.Background())
	if !errors.Is(err, ErrSourceProviderFailed) {
		t.Fatalf("expected provider failure, got %v", err)
	}
	if got := store.status[7]; got != "error" {
		t.Fatalf("status = %q, want error", got)
	}
}

func TestSourceSyncServiceRequiresConfiguredConnection(t *testing.T) {
	service := &SourceSyncService{store: &fakeSourceSyncStore{}, providers: map[string]catalogSyncer{}}
	_, err := service.Sync(context.Background())
	if !errors.Is(err, ErrSourceConnectionNotConfigured) {
		t.Fatalf("expected missing connection error, got %v", err)
	}
}

type stubCatalogSyncer func(context.Context, AzureConnection, sourceSyncStore) (SourceSyncResult, error)

func (s stubCatalogSyncer) Sync(ctx context.Context, conn AzureConnection, store sourceSyncStore) (SourceSyncResult, error) {
	return s(ctx, conn, store)
}

type fakeSourceSyncStore struct {
	conn   AzureConnection
	ok     bool
	status map[int64]string
}

func (s *fakeSourceSyncStore) GetConnection(ctx context.Context) (AzureConnection, bool, error) {
	return s.conn, s.ok, nil
}

func (s *fakeSourceSyncStore) SetConnectionStatus(_ context.Context, id int64, status string) error {
	if s.status == nil {
		s.status = map[int64]string{}
	}
	s.status[id] = status
	return nil
}

func (s *fakeSourceSyncStore) UpsertProject(ctx context.Context, p AzureProject) (int64, error) {
	return p.ID, nil
}

func (s *fakeSourceSyncStore) UpsertRepository(ctx context.Context, r AzureRepository) (int64, error) {
	return r.ID, nil
}

func (s *fakeSourceSyncStore) ReplaceBranches(ctx context.Context, repoID int64, branches []RepositoryBranch) error {
	return nil
}

func TestSourceBranchServiceRefreshesThroughProvider(t *testing.T) {
	store := &fakeBranchStore{
		repo: AzureRepository{ID: 11, ProjectName: "Proj", AzureRepoID: "owner/repo"},
		conn: AzureConnection{ID: 7, Provider: "github", Organization: "owner", PATSecret: "token"},
		ok:   true,
	}
	service := &SourceBranchService{
		store: store,
		providers: map[string]branchRefresher{
			"github": stubBranchRefresher(func(ctx context.Context, conn AzureConnection, repo AzureRepository) ([]RepositoryBranch, error) {
				if repo.AzureRepoID != "owner/repo" {
					t.Fatalf("unexpected repo: %#v", repo)
				}
				return []RepositoryBranch{{Name: "main", ObjectID: "sha"}}, nil
			}),
		},
	}

	result, err := service.Refresh(context.Background(), 11)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if result.Source != "github" || len(result.Branches) != 1 || result.Branches[0].RepositoryID != 11 {
		t.Fatalf("unexpected result: %#v", result)
	}
	if len(store.replaced) != 1 || store.replaced[0].RepositoryID != 11 {
		t.Fatalf("branches were not persisted with repository id: %#v", store.replaced)
	}
}

func TestSourceBranchServiceFallsBackToCacheWithoutConnection(t *testing.T) {
	store := &fakeBranchStore{
		repo:   AzureRepository{ID: 11},
		cached: []RepositoryBranch{{RepositoryID: 11, Name: "cached"}},
	}
	service := &SourceBranchService{store: store, providers: map[string]branchRefresher{}}

	result, err := service.Refresh(context.Background(), 11)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if result.Source != "cache" || len(result.Branches) != 1 || result.Branches[0].Name != "cached" {
		t.Fatalf("unexpected cache result: %#v", result)
	}
}

type stubBranchRefresher func(context.Context, AzureConnection, AzureRepository) ([]RepositoryBranch, error)

func (s stubBranchRefresher) Refresh(ctx context.Context, conn AzureConnection, repo AzureRepository) ([]RepositoryBranch, error) {
	return s(ctx, conn, repo)
}

type fakeBranchStore struct {
	repo     AzureRepository
	conn     AzureConnection
	ok       bool
	cached   []RepositoryBranch
	replaced []RepositoryBranch
}

func (s *fakeBranchStore) GetRepository(ctx context.Context, id int64) (AzureRepository, error) {
	s.repo.ID = id
	return s.repo, nil
}

func (s *fakeBranchStore) GetConnection(ctx context.Context) (AzureConnection, bool, error) {
	return s.conn, s.ok, nil
}

func (s *fakeBranchStore) ListBranches(ctx context.Context, repoID int64) ([]RepositoryBranch, error) {
	if s.cached != nil {
		return s.cached, nil
	}
	return s.replaced, nil
}

func (s *fakeBranchStore) ReplaceBranches(ctx context.Context, repoID int64, branches []RepositoryBranch) error {
	s.replaced = append([]RepositoryBranch(nil), branches...)
	return nil
}
