package api

import (
	"context"
)

// Retriever fetches relevant source snippets from Azure DevOps code search or
// local workspace files to provide context for Codex prompts.
type Retriever struct {
	store *Store
	cfg   AppConfig
}

// NewRetriever constructs a Retriever backed by the given store and configuration.
func NewRetriever(store *Store, cfg AppConfig) *Retriever {
	return &Retriever{store: store, cfg: cfg}
}

// Retrieve fetches relevant source snippets for question across all enabled repositories.
func (r *Retriever) Retrieve(ctx context.Context, question string) ([]SourceSnippet, error) {
	repos, err := r.store.ListEnabledRepositories(ctx)
	if err != nil {
		return nil, err
	}
	return r.RetrieveFromRepositories(ctx, question, repos)
}

// RetrieveFromRepositoryRefs fetches snippets for question from the specific repository branches identified by refs.
func (r *Retriever) RetrieveFromRepositoryRefs(ctx context.Context, question string, refs []RepositoryRef) ([]SourceSnippet, error) {
	repos := make([]AzureRepository, 0, len(refs))
	for _, ref := range refs {
		repo := ref.Repository
		repo.DefaultBranch = cleanBranch(firstNonEmpty(ref.BranchName, repo.DefaultBranch))
		repos = append(repos, repo)
	}
	return r.RetrieveFromRepositories(ctx, question, repos)
}
