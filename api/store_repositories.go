package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

func (s *Store) UpsertProject(ctx context.Context, p AzureProject) (int64, error) {
	now := time.Now().UTC()
	row := DBAzureProject{ConnectionID: p.ConnectionID, AzureProjectID: p.AzureProjectID, Name: p.Name, State: p.State, Visibility: p.Visibility, LastSyncedAt: &now}
	if err := s.gdb.WithContext(ctx).Where("connection_id = ? AND azure_project_id = ?", p.ConnectionID, p.AzureProjectID).Assign(row).FirstOrCreate(&row).Error; err != nil {
		return 0, err
	}
	return row.ID, nil
}

func (s *Store) UpsertRepository(ctx context.Context, r AzureRepository) (int64, error) {
	now := time.Now().UTC()
	defaultBranch := cleanBranch(r.DefaultBranch)
	var row DBAzureRepository
	err := s.gdb.WithContext(ctx).Where("connection_id = ? AND azure_repo_id = ?", r.ConnectionID, r.AzureRepoID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row = DBAzureRepository{ConnectionID: r.ConnectionID, ProjectID: r.ProjectID, AzureRepoID: r.AzureRepoID, Name: r.Name, DefaultBranch: defaultBranch, WebURL: r.WebURL, LastSyncedAt: &now}
		if err := s.gdb.WithContext(ctx).Create(&row).Error; err != nil {
			return 0, err
		}
	} else if err != nil {
		return 0, err
	} else {
		updates := map[string]any{"project_id": r.ProjectID, "name": r.Name, "web_url": r.WebURL, "last_synced_at": now}
		if strings.TrimSpace(row.DefaultBranch) == "" {
			updates["default_branch"] = defaultBranch
		}
		if err := s.gdb.WithContext(ctx).Model(&DBAzureRepository{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
			return 0, err
		}
	}
	return row.ID, nil
}

func (s *Store) ListProjects(ctx context.Context) ([]AzureProject, error) {
	var rows []DBAzureProject
	if err := s.gdb.WithContext(ctx).Order("name").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AzureProject, 0, len(rows))
	for _, row := range rows {
		out = append(out, AzureProject{ID: row.ID, ConnectionID: row.ConnectionID, AzureProjectID: row.AzureProjectID, Name: row.Name, State: row.State, Visibility: row.Visibility, LastSyncedAt: row.LastSyncedAt})
	}
	return out, nil
}

type repoWithProject struct {
	DBAzureRepository
	ProjectName string `gorm:"column:project_name"`
}

func listRepositoriesQuery(db *gorm.DB) *gorm.DB {
	return db.Table("azure_repositories r").
		Select(`r.id, r.connection_id, r.project_id, p.name AS project_name,
			r.azure_repo_id, r.name, r.default_branch, r.web_url, r.enabled,
			r.include_paths, r.exclude_paths, r.repository_instructions, r.last_synced_at`).
		Joins("JOIN azure_projects p ON p.id = r.project_id")
}

func (s *Store) ListRepositories(ctx context.Context) ([]AzureRepository, error) {
	var rows []repoWithProject
	if err := listRepositoriesQuery(s.gdb.WithContext(ctx)).Order("p.name, r.name").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AzureRepository, 0, len(rows))
	for _, row := range rows {
		out = append(out, repoWithProjectToDomain(row))
	}
	return out, nil
}

func (s *Store) GetRepository(ctx context.Context, id int64) (AzureRepository, error) {
	var row repoWithProject
	if err := listRepositoriesQuery(s.gdb.WithContext(ctx)).Where("r.id = ?", id).Scan(&row).Error; err != nil {
		return AzureRepository{}, err
	}
	if row.ID == 0 {
		return AzureRepository{}, sql.ErrNoRows
	}
	return repoWithProjectToDomain(row), nil
}

func repoWithProjectToDomain(row repoWithProject) AzureRepository {
	return AzureRepository{
		ID:                     row.ID,
		ConnectionID:           row.ConnectionID,
		ProjectID:              row.ProjectID,
		ProjectName:            row.ProjectName,
		AzureRepoID:            row.AzureRepoID,
		Name:                   row.Name,
		DefaultBranch:          cleanBranch(row.DefaultBranch),
		WebURL:                 row.WebURL,
		Enabled:                row.Enabled,
		IncludePaths:           row.IncludePaths,
		ExcludePaths:           row.ExcludePaths,
		RepositoryInstructions: row.RepositoryInstructions,
		LastSyncedAt:           row.LastSyncedAt,
	}
}

func (s *Store) ListEnabledRepositories(ctx context.Context) ([]AzureRepository, error) {
	return s.listEnabledRepositoriesByProject(ctx, 0)
}

func (s *Store) ListQuestionRepositories(ctx context.Context, user User, projectID int64) ([]AzureRepository, error) {
	refs, err := s.ListQuestionRepositoryRefs(ctx, user, projectID, 0)
	if err != nil {
		return nil, err
	}
	byID := map[int64]AzureRepository{}
	for _, ref := range refs {
		byID[ref.Repository.ID] = ref.Repository
	}
	out := make([]AzureRepository, 0, len(byID))
	for _, repo := range byID {
		out = append(out, repo)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ProjectName == out[j].ProjectName {
			return out[i].Name < out[j].Name
		}
		return out[i].ProjectName < out[j].ProjectName
	})
	return out, nil
}

func (s *Store) listEnabledRepositoriesByProject(ctx context.Context, projectID int64) ([]AzureRepository, error) {
	all, err := s.ListRepositories(ctx)
	if err != nil {
		return nil, err
	}
	out := []AzureRepository{}
	for _, repo := range all {
		if !repo.Enabled {
			continue
		}
		if projectID != 0 && repo.ProjectID != projectID {
			continue
		}
		out = append(out, repo)
	}
	return out, nil
}

type RepositoryUpdate struct {
	ID                     int64
	Enabled                *bool   `json:"enabled"`
	DefaultBranch          *string `json:"default_branch"`
	IncludePaths           *string `json:"include_paths"`
	ExcludePaths           *string `json:"exclude_paths"`
	RepositoryInstructions *string `json:"repository_instructions"`
}

func (s *Store) UpdateRepository(ctx context.Context, u RepositoryUpdate) error {
	if u.ID == 0 {
		return fmt.Errorf("repository id required")
	}
	updates := map[string]any{}
	if u.Enabled != nil {
		updates["enabled"] = *u.Enabled
	}
	if u.DefaultBranch != nil {
		updates["default_branch"] = cleanBranch(*u.DefaultBranch)
	}
	if u.IncludePaths != nil {
		updates["include_paths"] = strings.TrimSpace(*u.IncludePaths)
	}
	if u.ExcludePaths != nil {
		updates["exclude_paths"] = strings.TrimSpace(*u.ExcludePaths)
	}
	if u.RepositoryInstructions != nil {
		updates["repository_instructions"] = strings.TrimSpace(*u.RepositoryInstructions)
	}
	if len(updates) == 0 {
		return nil
	}
	return s.gdb.WithContext(ctx).Model(&DBAzureRepository{}).Where("id = ?", u.ID).Updates(updates).Error
}
