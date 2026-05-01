package api

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrSourceConnectionNotConfigured = errors.New("source connection is not configured")
	ErrSourceProviderFailed          = errors.New("source provider sync failed")
	ErrSourceProviderUnsupported     = errors.New("source provider is not supported")
)

type SourceSyncResult struct {
	OK           bool   `json:"ok"`
	Provider     string `json:"provider,omitempty"`
	ProjectCount int    `json:"project_count"`
	RepoCount    int    `json:"repo_count"`
	BranchErrors int    `json:"branch_errors"`
}

type sourceSyncStore interface {
	GetConnection(ctx context.Context) (AzureConnection, bool, error)
	SetConnectionStatus(ctx context.Context, id int64, status string) error
	UpsertProject(ctx context.Context, p AzureProject) (int64, error)
	UpsertRepository(ctx context.Context, r AzureRepository) (int64, error)
	ReplaceBranches(ctx context.Context, repoID int64, branches []RepositoryBranch) error
}

type catalogSyncer interface {
	Sync(ctx context.Context, conn AzureConnection, store sourceSyncStore) (SourceSyncResult, error)
}

// SourceSyncService coordinates source-provider catalog synchronization.
// The provider-specific details are behind catalogSyncer implementations, so
// adding another provider does not require editing HTTP handlers.
type SourceSyncService struct {
	store     sourceSyncStore
	providers map[string]catalogSyncer
}

func NewSourceSyncService(store sourceSyncStore) *SourceSyncService {
	return &SourceSyncService{
		store: store,
		providers: map[string]catalogSyncer{
			"azure": AzureDevOpsCatalogSyncer{
				NewClient: func(org, pat string) AzureDevOpsCatalogClient {
					return NewAzureDevOpsClient(org, pat)
				},
			},
			"github": GitHubCatalogSyncer{
				NewClient: func(owner, token string) GitHubCatalogClient {
					return NewGitHubClient(owner, token)
				},
			},
		},
	}
}

func (s *SourceSyncService) Sync(ctx context.Context) (SourceSyncResult, error) {
	conn, ok, err := s.store.GetConnection(ctx)
	if err != nil {
		return SourceSyncResult{}, err
	}
	if !ok || conn.Organization == "" || conn.PATSecret == "" {
		return SourceSyncResult{}, fmt.Errorf("%w: %s connection is not configured", ErrSourceConnectionNotConfigured, providerLabel(conn.Provider))
	}
	provider := normalizeProvider(conn.Provider)
	syncer, ok := s.providers[provider]
	if !ok {
		return SourceSyncResult{}, fmt.Errorf("%w: %s", ErrSourceProviderUnsupported, provider)
	}
	result, err := syncer.Sync(ctx, conn, s.store)
	if err != nil {
		if errors.Is(err, ErrSourceProviderFailed) {
			_ = s.store.SetConnectionStatus(ctx, conn.ID, "error")
		}
		return result, err
	}
	result.OK = true
	result.Provider = provider
	_ = s.store.SetConnectionStatus(ctx, conn.ID, "ok")
	return result, nil
}

type AzureDevOpsCatalogClient interface {
	ListProjects(ctx context.Context) ([]AzureProject, error)
	ListRepositories(ctx context.Context, projectName string) ([]AzureRepository, error)
	ListBranches(ctx context.Context, projectName, repoID string) ([]RepositoryBranch, error)
}

type AzureDevOpsCatalogSyncer struct {
	NewClient func(org, pat string) AzureDevOpsCatalogClient
}

func (s AzureDevOpsCatalogSyncer) Sync(ctx context.Context, conn AzureConnection, store sourceSyncStore) (SourceSyncResult, error) {
	newClient := s.NewClient
	if newClient == nil {
		newClient = func(org, pat string) AzureDevOpsCatalogClient {
			return NewAzureDevOpsClient(org, pat).WithBaseURL(conn.BaseURL)
		}
	}
	client := newClient(conn.Organization, conn.PATSecret)
	projects, err := client.ListProjects(ctx)
	if err != nil {
		return SourceSyncResult{Provider: "azure"}, fmt.Errorf("%w: %v", ErrSourceProviderFailed, err)
	}
	result := SourceSyncResult{Provider: "azure", ProjectCount: len(projects)}
	for _, p := range projects {
		p.ConnectionID = conn.ID
		projectID, err := store.UpsertProject(ctx, p)
		if err != nil {
			return result, err
		}
		repos, err := client.ListRepositories(ctx, p.Name)
		if err != nil {
			continue
		}
		for _, repo := range repos {
			repo.ConnectionID = conn.ID
			repo.ProjectID = projectID
			repoID, err := store.UpsertRepository(ctx, repo)
			if err != nil {
				return result, err
			}
			branches, err := client.ListBranches(ctx, p.Name, repo.AzureRepoID)
			if err == nil {
				_ = store.ReplaceBranches(ctx, repoID, branches)
			} else {
				result.BranchErrors++
			}
			result.RepoCount++
		}
	}
	return result, nil
}

type GitHubCatalogClient interface {
	SyntheticProject(connectionID int64) AzureProject
	ListRepositories(ctx context.Context) ([]AzureRepository, error)
	ListBranches(ctx context.Context, repoID string) ([]RepositoryBranch, error)
}

type GitHubCatalogSyncer struct {
	NewClient func(owner, token string) GitHubCatalogClient
}

func (s GitHubCatalogSyncer) Sync(ctx context.Context, conn AzureConnection, store sourceSyncStore) (SourceSyncResult, error) {
	newClient := s.NewClient
	if newClient == nil {
		newClient = func(owner, token string) GitHubCatalogClient {
			return NewGitHubClient(owner, token).WithBaseURL(conn.BaseURL)
		}
	}
	client := newClient(conn.Organization, conn.PATSecret)
	projectID, err := store.UpsertProject(ctx, client.SyntheticProject(conn.ID))
	if err != nil {
		return SourceSyncResult{Provider: "github"}, err
	}
	repos, err := client.ListRepositories(ctx)
	if err != nil {
		return SourceSyncResult{Provider: "github", ProjectCount: 1}, fmt.Errorf("%w: %v", ErrSourceProviderFailed, err)
	}
	result := SourceSyncResult{Provider: "github", ProjectCount: 1}
	for _, repo := range repos {
		repo.ConnectionID = conn.ID
		repo.ProjectID = projectID
		repoID, err := store.UpsertRepository(ctx, repo)
		if err != nil {
			return result, err
		}
		branches, err := client.ListBranches(ctx, repo.AzureRepoID)
		if err == nil {
			_ = store.ReplaceBranches(ctx, repoID, branches)
		} else {
			result.BranchErrors++
		}
		result.RepoCount++
	}
	return result, nil
}
