package api

import (
	"context"
	"fmt"
)

type BranchRefreshResult struct {
	Branches []RepositoryBranch
	Source   string
}

type sourceBranchStore interface {
	GetRepository(ctx context.Context, id int64) (AzureRepository, error)
	GetConnection(ctx context.Context) (AzureConnection, bool, error)
	ListBranches(ctx context.Context, repoID int64) ([]RepositoryBranch, error)
	ReplaceBranches(ctx context.Context, repoID int64, branches []RepositoryBranch) error
}

type branchRefresher interface {
	Refresh(ctx context.Context, conn AzureConnection, repo AzureRepository) ([]RepositoryBranch, error)
}

// SourceBranchService refreshes repository branches through provider-specific
// adapters. It keeps HTTP handlers closed to provider changes and falls back to
// cached branches when no connection is configured.
type SourceBranchService struct {
	store     sourceBranchStore
	providers map[string]branchRefresher
}

func NewSourceBranchService(store sourceBranchStore) *SourceBranchService {
	return &SourceBranchService{
		store: store,
		providers: map[string]branchRefresher{
			"azure": AzureDevOpsBranchRefresher{
				NewClient: func(org, pat string) AzureDevOpsBranchClient {
					return NewAzureDevOpsClient(org, pat)
				},
			},
			"github": GitHubBranchRefresher{
				NewClient: func(owner, token string) GitHubBranchClient {
					return NewGitHubClient(owner, token)
				},
			},
		},
	}
}

func (s *SourceBranchService) Refresh(ctx context.Context, repoID int64) (BranchRefreshResult, error) {
	repo, err := s.store.GetRepository(ctx, repoID)
	if err != nil {
		return BranchRefreshResult{}, err
	}
	conn, ok, err := s.store.GetConnection(ctx)
	if err != nil {
		return BranchRefreshResult{}, err
	}
	if !ok || conn.Organization == "" || conn.PATSecret == "" {
		cached, cacheErr := s.store.ListBranches(ctx, repoID)
		return BranchRefreshResult{Branches: cached, Source: "cache"}, cacheErr
	}
	provider := normalizeProvider(conn.Provider)
	refresher, ok := s.providers[provider]
	if !ok {
		return BranchRefreshResult{}, fmt.Errorf("%w: %s", ErrSourceProviderUnsupported, provider)
	}
	branches, err := refresher.Refresh(ctx, conn, repo)
	if err != nil {
		return BranchRefreshResult{}, err
	}
	for i := range branches {
		branches[i].RepositoryID = repoID
	}
	if err := s.store.ReplaceBranches(ctx, repoID, branches); err != nil {
		return BranchRefreshResult{}, err
	}
	branches, err = s.store.ListBranches(ctx, repoID)
	if err != nil {
		return BranchRefreshResult{}, err
	}
	return BranchRefreshResult{Branches: branches, Source: provider}, nil
}

type AzureDevOpsBranchClient interface {
	ListBranches(ctx context.Context, projectName, repoID string) ([]RepositoryBranch, error)
}

type AzureDevOpsBranchRefresher struct {
	NewClient func(org, pat string) AzureDevOpsBranchClient
}

func (r AzureDevOpsBranchRefresher) Refresh(ctx context.Context, conn AzureConnection, repo AzureRepository) ([]RepositoryBranch, error) {
	newClient := r.NewClient
	if newClient == nil {
		newClient = func(org, pat string) AzureDevOpsBranchClient {
			return NewAzureDevOpsClient(org, pat).WithBaseURL(conn.BaseURL)
		}
	}
	return newClient(conn.Organization, conn.PATSecret).ListBranches(ctx, repo.ProjectName, repo.AzureRepoID)
}

type GitHubBranchClient interface {
	ListBranches(ctx context.Context, fullName string) ([]RepositoryBranch, error)
}

type GitHubBranchRefresher struct {
	NewClient func(owner, token string) GitHubBranchClient
}

func (r GitHubBranchRefresher) Refresh(ctx context.Context, conn AzureConnection, repo AzureRepository) ([]RepositoryBranch, error) {
	newClient := r.NewClient
	if newClient == nil {
		newClient = func(owner, token string) GitHubBranchClient {
			return NewGitHubClient(owner, token).WithBaseURL(conn.BaseURL)
		}
	}
	return newClient(conn.Organization, conn.PATSecret).ListBranches(ctx, repo.AzureRepoID)
}
