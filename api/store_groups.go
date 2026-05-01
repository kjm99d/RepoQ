package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

const rootGroupName = "/"

func (s *Store) ensureRootGroup() error {
	return s.gdb.Transaction(func(tx *gorm.DB) error {
		var root DBUserGroup
		err := tx.Where("name = ?", rootGroupName).Order("id").First(&root).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			root = DBUserGroup{Name: rootGroupName, Description: "조직 루트"}
			if err := tx.Create(&root).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		updates := map[string]any{"parent_id": nil, "name": rootGroupName}
		if root.Description == "" {
			updates["description"] = "조직 루트"
		}
		if err := tx.Model(&DBUserGroup{}).Where("id = ?", root.ID).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Model(&DBUserGroup{}).Where("id <> ? AND parent_id IS NULL", root.ID).Update("parent_id", root.ID).Error; err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) RootGroupID(ctx context.Context) (int64, error) {
	var row DBUserGroup
	if err := s.gdb.WithContext(ctx).Where("name = ? AND parent_id IS NULL", rootGroupName).Order("id").First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, sql.ErrNoRows
		}
		return 0, err
	}
	return row.ID, nil
}

func (s *Store) isRootGroup(ctx context.Context, id int64) (bool, error) {
	rootID, err := s.RootGroupID(ctx)
	if err != nil {
		return false, err
	}
	return id == rootID, nil
}

func (s *Store) ListGroups(ctx context.Context) ([]UserGroup, error) {
	var rows []DBUserGroup
	if err := s.gdb.WithContext(ctx).Order("parent_id IS NOT NULL, parent_id, name").Find(&rows).Error; err != nil {
		return nil, err
	}
	groups := make([]UserGroup, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, groupFromDB(row))
	}
	if len(groups) == 0 {
		return groups, nil
	}
	type accessRow struct {
		GroupID       int64
		RepositoryID  int64
		ProjectID     int64
		ProjectName   string
		Name          string
		BranchName    string
		DefaultBranch string
		Enabled       bool
	}
	var accessRows []accessRow
	if err := s.gdb.WithContext(ctx).Raw(`SELECT gra.group_id, r.id, r.project_id, p.name, r.name, gra.branch_name, r.default_branch, r.enabled
		FROM group_repository_branch_access gra
		JOIN azure_repositories r ON r.id=gra.repository_id
		JOIN azure_projects p ON p.id=r.project_id
		ORDER BY p.name, r.name, gra.branch_name`).Scan(&accessRows).Error; err != nil {
		return nil, fmt.Errorf("list branch access: %w", err)
	}
	accessByGroup := map[int64][]GroupRepositoryBranchAccess{}
	for _, a := range accessRows {
		accessByGroup[a.GroupID] = append(accessByGroup[a.GroupID], GroupRepositoryBranchAccess{
			RepositoryID:   a.RepositoryID,
			ProjectID:      a.ProjectID,
			ProjectName:    a.ProjectName,
			RepositoryName: a.Name,
			BranchName:     cleanBranch(a.BranchName),
			DefaultBranch:  cleanBranch(a.DefaultBranch),
			Enabled:        a.Enabled,
		})
	}
	var memberRows []DBUserGroupMember
	if err := s.gdb.WithContext(ctx).Order("group_id, user_id").Find(&memberRows).Error; err != nil {
		return nil, fmt.Errorf("list group members: %w", err)
	}
	usersByGroup := map[int64][]int64{}
	for _, m := range memberRows {
		usersByGroup[m.GroupID] = append(usersByGroup[m.GroupID], m.UserID)
	}
	for i := range groups {
		groups[i].BranchAccesses = accessByGroup[groups[i].ID]
		groups[i].UserIDs = usersByGroup[groups[i].ID]
		groups[i].BranchAccessCount = len(groups[i].BranchAccesses)
		groups[i].UserCount = len(groups[i].UserIDs)
	}
	return groups, nil
}

func (s *Store) CreateGroup(ctx context.Context, parentID int64, name, description string) (UserGroup, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return UserGroup{}, fmt.Errorf("group name is required")
	}
	if name == rootGroupName {
		return UserGroup{}, fmt.Errorf("root group already exists")
	}
	if parentID == 0 {
		rootID, err := s.RootGroupID(ctx)
		if err != nil {
			return UserGroup{}, err
		}
		parentID = rootID
	}
	if parentID != 0 {
		if _, err := s.GetGroup(ctx, parentID); err != nil {
			return UserGroup{}, fmt.Errorf("parent group %d: %w", parentID, errors.Join(ErrGroupNotFound, err))
		}
	}
	row := DBUserGroup{Name: name, Description: description}
	if parentID != 0 {
		pid := parentID
		row.ParentID = &pid
	}
	if err := s.gdb.WithContext(ctx).Create(&row).Error; err != nil {
		return UserGroup{}, err
	}
	return s.GetGroup(ctx, row.ID)
}

func (s *Store) GetGroup(ctx context.Context, id int64) (UserGroup, error) {
	var row DBUserGroup
	if err := s.gdb.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return UserGroup{}, sql.ErrNoRows
		}
		return UserGroup{}, err
	}
	g := groupFromDB(row)
	g.BranchAccesses, _ = s.ListGroupRepositoryBranchAccess(ctx, g.ID)
	g.UserIDs, _ = s.ListGroupUserIDs(ctx, g.ID)
	g.BranchAccessCount = len(g.BranchAccesses)
	g.UserCount = len(g.UserIDs)
	return g, nil
}

func groupFromDB(v DBUserGroup) UserGroup {
	g := UserGroup{
		ID:                 v.ID,
		Name:               v.Name,
		Description:        v.Description,
		AnswerInstructions: v.AnswerInstructions,
		CreatedAt:          v.CreatedAt,
		UpdatedAt:          v.UpdatedAt,
	}
	if v.ParentID != nil {
		g.ParentID = *v.ParentID
	}
	return g
}

func (s *Store) UpdateGroup(ctx context.Context, id int64, parentID *int64, name, description, answerInstructions *string) (UserGroup, error) {
	if id == 0 {
		return UserGroup{}, fmt.Errorf("group id required")
	}
	isRoot, err := s.isRootGroup(ctx, id)
	if err != nil {
		return UserGroup{}, err
	}
	var sets []string
	var args []any
	if parentID != nil {
		if isRoot {
			return UserGroup{}, fmt.Errorf("root group parent cannot be changed")
		}
		if *parentID == id {
			return UserGroup{}, fmt.Errorf("group cannot be its own parent")
		}
		nextParentID := *parentID
		if nextParentID == 0 {
			rootID, err := s.RootGroupID(ctx)
			if err != nil {
				return UserGroup{}, err
			}
			nextParentID = rootID
		}
		if _, err := s.GetGroup(ctx, nextParentID); err != nil {
			return UserGroup{}, fmt.Errorf("parent group %d: %w", nextParentID, errors.Join(ErrGroupNotFound, err))
		}
		sets = append(sets, "parent_id=?")
		args = append(args, nextParentID)
	}
	if name != nil {
		v := strings.TrimSpace(*name)
		if v == "" {
			return UserGroup{}, fmt.Errorf("group name is required")
		}
		if isRoot && v != rootGroupName {
			return UserGroup{}, fmt.Errorf("root group name cannot be changed")
		}
		if !isRoot && v == rootGroupName {
			return UserGroup{}, fmt.Errorf("group name %q is reserved", rootGroupName)
		}
		sets = append(sets, "name=?")
		args = append(args, v)
	}
	if description != nil {
		sets = append(sets, "description=?")
		args = append(args, strings.TrimSpace(*description))
	}
	if answerInstructions != nil {
		sets = append(sets, "answer_instructions=?")
		args = append(args, strings.TrimSpace(*answerInstructions))
	}
	if len(sets) > 0 {
		sets = append(sets, "updated_at=?")
		args = append(args, time.Now().UTC(), id)
		if err := s.gdb.WithContext(ctx).Exec(`UPDATE user_groups SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...).Error; err != nil {
			return UserGroup{}, err
		}
	}
	return s.GetGroup(ctx, id)
}

func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	if id == 0 {
		return fmt.Errorf("group id required")
	}
	isRoot, err := s.isRootGroup(ctx, id)
	if err != nil {
		return err
	}
	if isRoot {
		return fmt.Errorf("root group cannot be deleted")
	}
	return s.gdb.WithContext(ctx).Delete(&DBUserGroup{}, "id = ?", id).Error
}

func (s *Store) ListGroupUserIDs(ctx context.Context, groupID int64) ([]int64, error) {
	ids := []int64{}
	err := s.gdb.WithContext(ctx).Model(&DBUserGroupMember{}).
		Where("group_id = ?", groupID).
		Order("user_id").
		Pluck("user_id", &ids).Error
	return ids, err
}

func (s *Store) ListUserGroupIDs(ctx context.Context, userID int64) ([]int64, error) {
	ids := []int64{}
	err := s.gdb.WithContext(ctx).Model(&DBUserGroupMember{}).
		Where("user_id = ?", userID).
		Order("group_id").
		Pluck("group_id", &ids).Error
	return ids, err
}

func (s *Store) UserAnswerInstructions(ctx context.Context, user User) (string, error) {
	groupIDs := user.GroupIDs
	if len(groupIDs) == 0 && user.ID != 0 {
		var err error
		groupIDs, err = s.ListUserGroupIDs(ctx, user.ID)
		if err != nil {
			return "", err
		}
	}
	if len(groupIDs) == 0 {
		return "", nil
	}
	var rows []DBUserGroup
	if err := s.gdb.WithContext(ctx).
		Where("id IN ?", groupIDs).
		Order("parent_id IS NOT NULL, parent_id, name").
		Find(&rows).Error; err != nil {
		return "", err
	}
	var parts []string
	for _, row := range rows {
		instruction := strings.TrimSpace(row.AnswerInstructions)
		if instruction == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("[%s]\n%s", row.Name, instruction))
	}
	return strings.Join(parts, "\n\n"), nil
}

func (s *Store) ListGroupRepositoryBranchAccess(ctx context.Context, groupID int64) ([]GroupRepositoryBranchAccess, error) {
	type accessJoin struct {
		RepositoryID   int64
		ProjectID      int64
		ProjectName    string
		RepositoryName string
		BranchName     string
		DefaultBranch  string
		Enabled        bool
	}
	var rows []accessJoin
	err := s.gdb.WithContext(ctx).
		Table("group_repository_branch_access gra").
		Select("r.id AS repository_id, r.project_id, p.name AS project_name, r.name AS repository_name, gra.branch_name, r.default_branch, r.enabled").
		Joins("JOIN azure_repositories r ON r.id = gra.repository_id").
		Joins("JOIN azure_projects p ON p.id = r.project_id").
		Where("gra.group_id = ?", groupID).
		Order("p.name, r.name, gra.branch_name").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]GroupRepositoryBranchAccess, 0, len(rows))
	for _, row := range rows {
		out = append(out, GroupRepositoryBranchAccess{
			RepositoryID:   row.RepositoryID,
			ProjectID:      row.ProjectID,
			ProjectName:    row.ProjectName,
			RepositoryName: row.RepositoryName,
			BranchName:     cleanBranch(row.BranchName),
			DefaultBranch:  cleanBranch(row.DefaultBranch),
			Enabled:        row.Enabled,
		})
	}
	return out, nil
}

func (s *Store) SetGroupRepositoryBranchAccess(ctx context.Context, groupID int64, accesses []GroupRepositoryBranchAccess) error {
	if _, err := s.GetGroup(ctx, groupID); err != nil {
		return err
	}
	type key struct {
		repoID int64
		branch string
	}
	seen := map[key]struct{}{}
	validated := make([]GroupRepositoryBranchAccess, 0, len(accesses))
	for _, access := range accesses {
		if access.RepositoryID == 0 {
			continue
		}
		repo, err := s.GetRepository(ctx, access.RepositoryID)
		if err != nil {
			return err
		}
		if !repo.Enabled {
			return fmt.Errorf("repository %s is not enabled in source catalog", repo.Name)
		}
		rawBranch := strings.TrimPrefix(strings.TrimSpace(access.BranchName), "refs/heads/")
		if rawBranch == "" {
			continue
		}
		branch := cleanBranch(rawBranch)
		if branch == "" {
			continue
		}
		exists, err := s.RepositoryBranchExists(ctx, repo.ID, branch)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("branch %q does not exist in repository %s. Refresh branch list and select an existing branch", branch, repo.Name)
		}
		k := key{repoID: repo.ID, branch: branch}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		validated = append(validated, GroupRepositoryBranchAccess{RepositoryID: repo.ID, BranchName: branch})
	}
	return s.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&DBGroupRepositoryBranchAccess{}, "group_id = ?", groupID).Error; err != nil {
			return err
		}
		for _, access := range validated {
			if err := tx.Create(&DBGroupRepositoryBranchAccess{GroupID: groupID, RepositoryID: access.RepositoryID, BranchName: access.BranchName}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) SetUserGroups(ctx context.Context, userID int64, groupIDs []int64) error {
	if _, err := s.GetUserByID(ctx, userID); err != nil {
		return err
	}
	return s.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&DBUserGroupMember{}, "user_id = ?", userID).Error; err != nil {
			return err
		}
		for _, groupID := range unique(groupIDs) {
			if groupID == 0 {
				continue
			}
			if err := tx.Create(&DBUserGroupMember{UserID: userID, GroupID: groupID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
