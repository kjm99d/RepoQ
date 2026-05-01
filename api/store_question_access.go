package api

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

func (s *Store) ListQuestionRepositoryRefs(ctx context.Context, user User, projectID, legacyScopeID int64) ([]RepositoryRef, error) {
	if legacyScopeID != 0 {
		return nil, fmt.Errorf("legacy branch profile/question scope ids are no longer supported; select a project and branch")
	}
	if useTeamAccess, err := s.shouldUseTeamBranchAccess(ctx, user); err != nil {
		return nil, err
	} else if useTeamAccess {
		return s.listUserRepositoryBranchRefs(ctx, user.ID, projectID, "")
	}
	return s.listEnabledRepositoryRefsByBranch(ctx, projectID, "")
}

func (s *Store) ListQuestionRepositoryRefsByBranch(ctx context.Context, user User, projectID int64, branchName string) ([]RepositoryRef, error) {
	branch := optionalBranchName(branchName)
	if projectID <= 0 || branch == "" {
		return []RepositoryRef{}, nil
	}
	if useTeamAccess, err := s.shouldUseTeamBranchAccess(ctx, user); err != nil {
		return nil, err
	} else if useTeamAccess {
		return s.listUserRepositoryBranchRefs(ctx, user.ID, projectID, branch)
	}
	return s.listEnabledRepositoryRefsByBranch(ctx, projectID, branch)
}

func (s *Store) shouldUseTeamBranchAccess(ctx context.Context, user User) (bool, error) {
	if normalizeRole(user.Role) != "admin" {
		return true, nil
	}
	groupIDs := user.GroupIDs
	if len(groupIDs) == 0 && user.ID != 0 {
		var err error
		groupIDs, err = s.ListUserGroupIDs(ctx, user.ID)
		if err != nil {
			return false, err
		}
	}
	return len(groupIDs) > 0, nil
}

func (s *Store) listEnabledRepositoryRefsByBranch(ctx context.Context, projectID int64, branchName string) ([]RepositoryRef, error) {
	repos, err := s.listEnabledRepositoriesByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if len(repos) == 0 {
		return []RepositoryRef{}, nil
	}
	filterBranch := optionalBranchName(branchName)
	repoIDs := make([]int64, 0, len(repos))
	for _, repo := range repos {
		repoIDs = append(repoIDs, repo.ID)
	}
	var branchRows []DBRepositoryBranch
	if err := s.gdb.WithContext(ctx).Where("repository_id IN ?", repoIDs).Order("repository_id, name").Find(&branchRows).Error; err != nil {
		return nil, fmt.Errorf("preload branches: %w", err)
	}
	branchesByRepo := map[int64][]string{}
	for _, b := range branchRows {
		name := optionalBranchName(b.Name)
		if name == "" {
			continue
		}
		branchesByRepo[b.RepositoryID] = append(branchesByRepo[b.RepositoryID], name)
	}
	refs := make([]RepositoryRef, 0, len(repos))
	for _, repo := range repos {
		if filterBranch != "" {
			repoBranches := branchesByRepo[repo.ID]
			if len(repoBranches) == 0 {
				if cleanBranch(repo.DefaultBranch) != filterBranch {
					continue
				}
			} else {
				found := false
				for _, b := range repoBranches {
					if b == filterBranch {
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}
			refs = append(refs, RepositoryRef{Repository: repo, BranchName: filterBranch, ScopeName: filterBranch})
			continue
		}
		repoBranches := branchesByRepo[repo.ID]
		if len(repoBranches) == 0 {
			branch := cleanBranch(repo.DefaultBranch)
			refs = append(refs, RepositoryRef{Repository: repo, BranchName: branch, ScopeName: branch})
			continue
		}
		for _, branch := range repoBranches {
			refs = append(refs, RepositoryRef{Repository: repo, BranchName: branch, ScopeName: branch})
		}
	}
	return refs, nil
}

func (s *Store) listUserRepositoryBranchRefs(ctx context.Context, userID, projectID int64, branchName string) ([]RepositoryRef, error) {
	query := `SELECT DISTINCT r.id, r.connection_id, r.project_id, p.name, r.azure_repo_id, r.name, r.default_branch, r.web_url,
			r.enabled, r.include_paths, r.exclude_paths, r.repository_instructions, r.last_synced_at, gra.branch_name
		FROM user_group_members m
		JOIN group_repository_branch_access gra ON gra.group_id=m.group_id
		JOIN azure_repositories r ON r.id=gra.repository_id
		JOIN azure_projects p ON p.id=r.project_id
		WHERE m.user_id=? AND r.enabled=true`
	args := []any{userID}
	if projectID != 0 {
		query += ` AND r.project_id=?`
		args = append(args, projectID)
	}
	filterBranch := optionalBranchName(branchName)
	if filterBranch != "" {
		query += ` AND gra.branch_name=?`
		args = append(args, filterBranch)
	}
	query += ` ORDER BY p.name, r.name, gra.branch_name`
	rows, err := s.gdb.WithContext(ctx).Raw(query, args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	refs := []RepositoryRef{}
	for rows.Next() {
		var branch string
		repo, err := scanAzureRepositoryWithExtraBranch(rows, &branch)
		if err != nil {
			return nil, err
		}
		branch = cleanBranch(firstNonEmpty(branch, repo.DefaultBranch))
		refs = append(refs, RepositoryRef{Repository: repo, BranchName: branch, ScopeName: branch})
	}
	return refs, rows.Err()
}

func scanAzureRepositoryWithExtraBranch(row scanner, branch *string) (AzureRepository, error) {
	var r AzureRepository
	var last sql.NullTime
	if err := row.Scan(&r.ID, &r.ConnectionID, &r.ProjectID, &r.ProjectName, &r.AzureRepoID, &r.Name, &r.DefaultBranch, &r.WebURL, &r.Enabled, &r.IncludePaths, &r.ExcludePaths, &r.RepositoryInstructions, &last, branch); err != nil {
		return AzureRepository{}, err
	}
	r.DefaultBranch = cleanBranch(r.DefaultBranch)
	if last.Valid {
		t := last.Time
		r.LastSyncedAt = &t
	}
	return r, nil
}

func (s *Store) BuildQuestionAccess(ctx context.Context, user User) (QuestionAccess, error) {
	refs, err := s.ListQuestionRepositoryRefs(ctx, user, 0, 0)
	if err != nil {
		return QuestionAccess{}, err
	}
	access := buildQuestionAccessFromRefs(refs, normalizeRole(user.Role) == "admin")
	groups, err := s.userGroups(ctx, user)
	if err == nil {
		access.Groups = groups
	}
	return access, nil
}

func buildQuestionAccessFromRefs(refs []RepositoryRef, isAdmin bool) QuestionAccess {
	projectIndex := map[int64]int{}
	repoSeen := map[int64]struct{}{}
	branchSeen := map[string]struct{}{}
	branchIndex := map[int64]map[string]int{}
	projects := make([]ScopeProject, 0)
	for _, ref := range refs {
		repo := ref.Repository
		index, ok := projectIndex[repo.ProjectID]
		if !ok {
			projects = append(projects, ScopeProject{ID: repo.ProjectID, Name: repo.ProjectName, Repositories: []ScopeRepository{}, Branches: []QuestionBranch{}})
			index = len(projects) - 1
			projectIndex[repo.ProjectID] = index
			branchIndex[repo.ProjectID] = map[string]int{}
		}
		if _, ok := repoSeen[repo.ID]; !ok {
			repoSeen[repo.ID] = struct{}{}
			projects[index].Repositories = append(projects[index].Repositories, ScopeRepository{ID: repo.ID, ProjectID: repo.ProjectID, ProjectName: repo.ProjectName, Name: repo.Name, DefaultBranch: repo.DefaultBranch})
			projects[index].RepositoryCount = len(projects[index].Repositories)
		}
		branch := cleanBranch(ref.BranchName)
		bmap := branchIndex[repo.ProjectID]
		pidx, ok := bmap[branch]
		if !ok {
			projects[index].Branches = append(projects[index].Branches, QuestionBranch{
				ProjectID:    repo.ProjectID,
				ProjectName:  repo.ProjectName,
				Name:         branch,
				Description:  "팀에 부여된 저장소+브랜치 접근 권한",
				Repositories: []QuestionBranchRepository{},
			})
			pidx = len(projects[index].Branches) - 1
			bmap[branch] = pidx
			branchSeen[fmt.Sprintf("%d/%s", repo.ProjectID, branch)] = struct{}{}
		}
		qbranch := &projects[index].Branches[pidx]
		qbranch.Repositories = append(qbranch.Repositories, QuestionBranchRepository{RepositoryID: repo.ID, ProjectID: repo.ProjectID, ProjectName: repo.ProjectName, RepositoryName: repo.Name, BranchName: branch, DefaultBranch: repo.DefaultBranch, Enabled: repo.Enabled})
		qbranch.RepositoryCount = len(qbranch.Repositories)
	}
	for i := range projects {
		sort.SliceStable(projects[i].Branches, func(a, b int) bool {
			return projects[i].Branches[a].Name < projects[i].Branches[b].Name
		})
	}
	return QuestionAccess{
		Projects:        projects,
		RepositoryCount: len(repoSeen),
		ProjectCount:    len(projects),
		BranchCount:     len(branchSeen),
		HasAccess:       len(refs) > 0,
		IsAdmin:         isAdmin,
	}
}

func (s *Store) userGroups(ctx context.Context, user User) ([]UserGroup, error) {
	groupIDs := user.GroupIDs
	if len(groupIDs) == 0 && user.ID != 0 {
		var err error
		groupIDs, err = s.ListUserGroupIDs(ctx, user.ID)
		if err != nil {
			return nil, err
		}
	}
	if len(groupIDs) == 0 {
		return nil, nil
	}
	groups, err := s.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	membership := map[int64]struct{}{}
	for _, id := range groupIDs {
		membership[id] = struct{}{}
	}
	out := make([]UserGroup, 0, len(groupIDs))
	for _, group := range groups {
		if _, ok := membership[group.ID]; ok {
			out = append(out, group)
		}
	}
	return out, nil
}

func optionalBranchName(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "refs/heads/")
	if v == "" {
		return ""
	}
	return cleanBranch(v)
}
