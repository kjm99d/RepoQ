package api

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Pagination caps for QA-run list endpoints. Centralised so admin and
// non-admin views agree on the same upper bound and default — previously
// ListQARuns used 500/100 while ListQARunsPage used 100/50, which let
// non-paginated callers fetch larger pages than paginated ones.
const (
	DefaultPageSize = 50
	MaxPageSize     = 100

	// MaxFeedbackCommentLen is the maximum rune count accepted for a feedback
	// comment. Comments exceeding this are silently truncated before storage.
	MaxFeedbackCommentLen = 1000
)

func (s *Store) CreateQARun(ctx context.Context, sessionID string, actor User, question, status string, blocked bool) (int64, error) {
	row := DBQARun{SessionID: sessionID, ActorUserID: actor.ID, ActorUsername: actor.Username, Question: question, Status: status, Blocked: blocked}
	if err := s.gdb.WithContext(ctx).Create(&row).Error; err != nil {
		return 0, err
	}
	return row.ID, nil
}

func (s *Store) CompleteQARun(ctx context.Context, id int64, answer, status, errText string) error {
	return s.gdb.WithContext(ctx).Model(&DBQARun{}).Where("id = ?", id).Updates(map[string]any{"answer": answer, "status": status, "error": errText, "completed_at": time.Now().UTC()}).Error
}

func (s *Store) AddSources(ctx context.Context, runID int64, sources []SourceSnippet) error {
	return s.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, src := range sources {
			if err := tx.Create(&DBQASource{
				QARunID:      runID,
				RepositoryID: src.RepositoryID,
				ProjectName:  src.ProjectName,
				RepoName:     src.RepoName,
				FilePath:     src.FilePath,
				Branch:       src.Branch,
				SnippetStart: src.StartLine,
				SnippetEnd:   src.EndLine,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ListQARuns(ctx context.Context, limit int) ([]QARun, error) {
	if limit <= 0 || limit > MaxPageSize {
		limit = DefaultPageSize
	}
	var rows []DBQARun
	if err := s.gdb.WithContext(ctx).Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	runs := make([]QARun, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, qaRunFromDB(row))
	}
	return runs, nil
}

func (s *Store) ListQARunsPage(ctx context.Context, limit, offset int, query, status string) ([]QARun, int, error) {
	if limit <= 0 || limit > MaxPageSize {
		limit = DefaultPageSize
	}
	if offset < 0 {
		offset = 0
	}
	dbq := s.gdb.WithContext(ctx).Model(&DBQARun{})
	query = strings.ToLower(strings.TrimSpace(query))
	if query != "" {
		like := "%" + query + "%"
		dbq = dbq.Where(`LOWER(actor_username) LIKE ? OR LOWER(question) LIKE ? OR LOWER(answer) LIKE ? OR LOWER(error) LIKE ? OR LOWER(status) LIKE ? OR LOWER(feedback_comment) LIKE ?`, like, like, like, like, like, like)
	}
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "completed", "failed", "running":
		dbq = dbq.Where("status = ? AND blocked = false", status)
	case "blocked":
		dbq = dbq.Where("blocked = true")
	}
	var total64 int64
	if err := dbq.Count(&total64).Error; err != nil {
		return nil, 0, err
	}
	var dbRuns []DBQARun
	if err := dbq.Order("id DESC").Limit(limit).Offset(offset).Find(&dbRuns).Error; err != nil {
		return nil, 0, err
	}
	runs := make([]QARun, 0, len(dbRuns))
	for _, item := range dbRuns {
		runs = append(runs, qaRunFromDB(item))
	}
	return runs, int(total64), nil
}

func qaRunFromDB(row DBQARun) QARun {
	return QARun{
		ID:              row.ID,
		SessionID:       row.SessionID,
		ActorUserID:     row.ActorUserID,
		ActorUsername:   row.ActorUsername,
		Question:        row.Question,
		Answer:          row.Answer,
		Status:          row.Status,
		Blocked:         row.Blocked,
		Error:           row.Error,
		FeedbackRating:  row.FeedbackRating,
		FeedbackComment: row.FeedbackComment,
		FeedbackAt:      row.FeedbackAt,
		CreatedAt:       row.CreatedAt,
		CompletedAt:     row.CompletedAt,
	}
}

func (s *Store) UpdateQARunFeedback(ctx context.Context, id int64, actor User, rating int, comment string) error {
	if id == 0 {
		return fmt.Errorf("qa run id required")
	}
	if rating > 0 {
		rating = 1
	} else if rating < 0 {
		rating = -1
	}
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) > MaxFeedbackCommentLen {
		// Feedback comments over MaxFeedbackCommentLen runes are silently
		// truncated. UX choice: don't reject the user's submission for verbosity.
		comment = string([]rune(comment)[:MaxFeedbackCommentLen])
	}
	q := s.gdb.WithContext(ctx).Model(&DBQARun{}).Where("id = ?", id)
	if normalizeRole(actor.Role) != "admin" {
		q = q.Where("actor_user_id = ?", actor.ID)
	}
	q = q.Where("feedback_rating = 0")
	res := q.Updates(map[string]any{"feedback_rating": rating, "feedback_comment": comment, "feedback_at": time.Now().UTC()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) FeedbackSummary(ctx context.Context) (FeedbackSummary, error) {
	base := s.gdb.WithContext(ctx).Model(&DBQARun{})
	countWhere := func(cond string, args ...any) (int, error) {
		var n int64
		q := base.Session(&gorm.Session{})
		if cond != "" {
			q = q.Where(cond, args...)
		}
		if err := q.Count(&n).Error; err != nil {
			return 0, err
		}
		return int(n), nil
	}
	var err error
	summary := FeedbackSummary{}
	if summary.TotalRuns, err = countWhere(""); err != nil {
		return summary, err
	}
	if summary.CompletedRuns, err = countWhere("status = ? AND blocked = false", "completed"); err != nil {
		return summary, err
	}
	if summary.FailedRuns, err = countWhere("status = ?", "failed"); err != nil {
		return summary, err
	}
	if summary.BlockedRuns, err = countWhere("blocked = true"); err != nil {
		return summary, err
	}
	if summary.RatedRuns, err = countWhere("feedback_rating != 0"); err != nil {
		return summary, err
	}
	if summary.HelpfulRuns, err = countWhere("feedback_rating > 0"); err != nil {
		return summary, err
	}
	if summary.UnhelpfulRuns, err = countWhere("feedback_rating < 0"); err != nil {
		return summary, err
	}
	if summary.RatedRuns > 0 {
		summary.SatisfactionRate = float64(summary.HelpfulRuns) / float64(summary.RatedRuns) * 100
	}
	var recent []DBQARun
	if err := s.gdb.WithContext(ctx).Where("feedback_rating != 0").Order("feedback_at DESC, id DESC").Limit(10).Find(&recent).Error; err != nil {
		return summary, err
	}
	summary.RecentFeedback = make([]QARun, 0, len(recent))
	for _, row := range recent {
		summary.RecentFeedback = append(summary.RecentFeedback, qaRunFromDB(row))
	}
	return summary, nil
}
