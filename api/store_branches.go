package api

import (
	"context"

	"gorm.io/gorm"
)

func (s *Store) ReplaceBranches(ctx context.Context, repoID int64, branches []RepositoryBranch) error {
	return s.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&DBRepositoryBranch{}, "repository_id = ?", repoID).Error; err != nil {
			return err
		}
		for _, b := range branches {
			if b.Name == "" {
				continue
			}
			if err := tx.Create(&DBRepositoryBranch{RepositoryID: repoID, Name: cleanBranch(b.Name), ObjectID: b.ObjectID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ListBranches(ctx context.Context, repoID int64) ([]RepositoryBranch, error) {
	var rows []DBRepositoryBranch
	if err := s.gdb.WithContext(ctx).Where("repository_id = ?", repoID).Order("name").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]RepositoryBranch, 0, len(rows))
	for _, b := range rows {
		out = append(out, RepositoryBranch{ID: b.ID, RepositoryID: b.RepositoryID, Name: b.Name, ObjectID: b.ObjectID})
	}
	return out, nil
}

func (s *Store) RepositoryBranchExists(ctx context.Context, repoID int64, branch string) (bool, error) {
	branch = cleanBranch(branch)
	if branch == "" {
		return false, nil
	}
	var count int64
	if err := s.gdb.WithContext(ctx).Model(&DBRepositoryBranch{}).Where("repository_id = ? AND name = ?", repoID, branch).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) repositoryHasQuestionBranch(ctx context.Context, repo AzureRepository, branch string) (bool, error) {
	branch = optionalBranchName(branch)
	if branch == "" {
		return false, nil
	}
	branches, err := s.ListBranches(ctx, repo.ID)
	if err != nil {
		return false, err
	}
	if len(branches) == 0 {
		return cleanBranch(repo.DefaultBranch) == branch, nil
	}
	for _, item := range branches {
		if optionalBranchName(item.Name) == branch {
			return true, nil
		}
	}
	return false, nil
}
