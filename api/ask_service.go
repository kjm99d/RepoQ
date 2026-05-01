package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// maxAskQuestionLen is the maximum allowed rune length for a question.
// Requests exceeding this are rejected before any store or codex call.
const maxAskQuestionLen = 4000

// Sentinel errors returned by AskService.Answer when the incoming request
// fails basic validation before any store or codex call is made.
var (
	errAskQuestionRequired = errors.New("question is required")
	errAskScopeRequired    = errors.New("project and branch are required")
	errAskQuestionTooLong  = errors.New("question too long")
)

type askRequest struct {
	Question   string `json:"question"`
	SessionID  string `json:"session_id"`
	Language   string `json:"language"`
	ProjectID  int64  `json:"project_id"`
	BranchName string `json:"branch_name"`
}

func (r *askRequest) normalize() {
	r.Question = strings.TrimSpace(r.Question)
	r.Language = normalizeUILanguage(r.Language)
	r.BranchName = strings.TrimSpace(r.BranchName)
}

func (r askRequest) validate() error {
	if strings.TrimSpace(r.Question) == "" {
		return errAskQuestionRequired
	}
	if utf8.RuneCountInString(r.Question) > maxAskQuestionLen {
		return errAskQuestionTooLong
	}
	if r.ProjectID <= 0 || strings.TrimSpace(r.BranchName) == "" {
		return errAskScopeRequired
	}
	return nil
}

type askEventSink func(sseEvent)

type askStore interface {
	CreateQARun(ctx context.Context, sessionID string, actor User, question, status string, blocked bool) (int64, error)
	CompleteQARun(ctx context.Context, id int64, answer, status, errText string) error
	AddSources(ctx context.Context, runID int64, sources []SourceSnippet) error
	ListQuestionRepositoryRefsByBranch(ctx context.Context, user User, projectID int64, branchName string) ([]RepositoryRef, error)
	GetConnection(ctx context.Context) (AzureConnection, bool, error)
	UserAnswerInstructions(ctx context.Context, user User) (string, error)
}

type workspaceSynchronizer interface {
	Sync(ctx context.Context, refs []RepositoryRef) (WorkspaceContext, error)
}

type sourceRetriever interface {
	RetrieveFromWorkspace(question string, workspace WorkspaceContext) []SourceSnippet
	RetrieveFromRepositoryRefs(ctx context.Context, question string, refs []RepositoryRef) ([]SourceSnippet, error)
}

type answerRunner interface {
	RunInWorkspace(ctx context.Context, workspaceDir, prompt string) (string, error)
}

// AskService owns the Q&A use-case. HTTP handlers should only decode requests,
// encode events, and delegate here. Keeping this workflow outside handler.go
// keeps routing open for extension and makes the business path testable through
// small interfaces instead of concrete Store/Retriever/CodexRunner types.
type AskService struct {
	cfg       AppConfig
	store     askStore
	workspace workspaceSynchronizer
	retriever sourceRetriever
	codex     answerRunner
}

func NewAskService(cfg AppConfig, store askStore, workspace workspaceSynchronizer, retriever sourceRetriever, codex answerRunner) *AskService {
	return &AskService{
		cfg:       cfg,
		store:     store,
		workspace: workspace,
		retriever: retriever,
		codex:     codex,
	}
}

func NewDefaultAskService(cfg AppConfig, store *Store) *AskService {
	return NewAskService(
		cfg,
		store,
		NewWorkspaceManager(store, cfg),
		NewRetriever(store, cfg),
		NewCodexRunner(cfg),
	)
}

// Answer drives the full Q&A pipeline and emits SSE events via send.
// SSE writes are synchronous: a slow client backpressures the entire pipeline
// (workspace sync → retrieval → codex exec). Acceptable for the current
// single-user use case; for multi-tenant deployments, buffer events via a
// chan sseEvent so the pipeline is not blocked by a lagging consumer.
func (s *AskService) Answer(ctx context.Context, user User, req askRequest, clientIP string, send askEventSink) {
	if send == nil {
		send = func(sseEvent) {}
	}
	req.normalize()
	if err := req.validate(); err != nil {
		send(sseEvent{Type: "error", Error: err.Error()})
		return
	}

	if isMalicious(req.Question) {
		runID, _ := s.store.CreateQARun(ctx, req.SessionID, user, req.Question, "blocked", true)
		blockedAnswer := blockedMessageForLanguage(req.Language)
		_ = s.store.CompleteQARun(ctx, runID, blockedAnswer, "blocked", "")
		// run_id alone is sufficient for forensics — the run row contains the question text.
		LoggerFromContext(ctx).Warn("blocked_question", "ip", clientIP, "run_id", runID)
		send(sseEvent{Type: "text", Content: blockedAnswer})
		send(sseEvent{Type: "done", RunID: runID})
		return
	}

	runID, err := s.store.CreateQARun(ctx, req.SessionID, user, req.Question, "running", false)
	if err != nil {
		send(sseEvent{Type: "error", Error: "failed to create run"})
		return
	}

	refs, err := s.store.ListQuestionRepositoryRefsByBranch(ctx, user, req.ProjectID, req.BranchName)
	if err != nil {
		s.failRun(ctx, runID, err.Error(), send)
		return
	}
	branchLabel := selectedBranchLabelForLanguage(refs, req.Language)
	scopeLabel := selectedRepositoryScopeLabelForLanguage(refs, req.Language)
	if len(refs) == 0 {
		answer := emptyScopeAnswer(branchLabel, req.Language)
		s.completeRun(ctx, runID, answer, send)
		return
	}

	LoggerFromContext(ctx).Debug("ask_phase", "phase", "sync_workspace", "run_id", runID)
	send(sseEvent{Type: "status", Content: fmt.Sprintf(localizedAskMessage("sync_workspace", req.Language), branchLabel, scopeLabel)})
	workspace, workspaceErr := s.workspace.Sync(ctx, refs)
	var sources []SourceSnippet
	if workspaceErr == nil {
		LoggerFromContext(ctx).Debug("ask_phase", "phase", "local_search", "run_id", runID)
		send(sseEvent{Type: "status", Content: localizedAskMessage("local_search", req.Language)})
		sources = s.retriever.RetrieveFromWorkspace(req.Question, workspace)
	}

	if len(sources) == 0 {
		conn, _, _ := s.store.GetConnection(ctx)
		LoggerFromContext(ctx).Debug("ask_phase", "phase", "provider_search", "run_id", runID)
		send(sseEvent{Type: "status", Content: fmt.Sprintf(localizedAskMessage("provider_search", req.Language), branchLabel, providerLabel(conn.Provider))})
		var retrieveErr error
		sources, retrieveErr = s.retriever.RetrieveFromRepositoryRefs(ctx, req.Question, refs)
		if retrieveErr != nil && workspaceErr != nil {
			msg := fmt.Sprintf("workspace sync failed: %v; Azure search failed: %v", workspaceErr, retrieveErr)
			s.failRun(ctx, runID, msg, send)
			return
		}
	}

	if len(sources) > 0 {
		_ = s.store.AddSources(ctx, runID, sources)
		send(sseEvent{Type: "sources", Sources: sources})
	}
	if len(sources) == 0 && workspaceErr != nil {
		answer := noSourcesAnswerForLanguage(branchLabel, scopeLabel, len(refs), req.Language)
		s.completeRun(ctx, runID, answer, send)
		return
	}

	teamInstructions, err := s.store.UserAnswerInstructions(ctx, user)
	if err != nil {
		s.failRun(ctx, runID, err.Error(), send)
		return
	}
	repositoryInstructions := BuildRepositoryInstructions(refs)
	codexPrompt := BuildCodexPrompt(req.Question, sources, teamInstructions, repositoryInstructions, req.Language)
	codexWorkspace := ""
	if workspaceErr == nil {
		codexWorkspace = workspace.Root
		codexPrompt = BuildWorkspaceCodexPrompt(req.Question, sources, workspace, teamInstructions, repositoryInstructions, req.Language)
	}
	LoggerFromContext(ctx).Debug("ask_phase", "phase", "codex_analyzing", "run_id", runID)
	send(sseEvent{Type: "status", Content: localizedAskMessage("codex_analyzing", req.Language)})

	codexCtx, cancel := context.WithTimeout(ctx, s.cfg.CodexTimeout)
	defer cancel()
	answer, err := s.codex.RunInWorkspace(codexCtx, codexWorkspace, codexPrompt)
	persistCtx := context.WithoutCancel(ctx)
	if err != nil {
		msg := err.Error()
		_ = s.store.CompleteQARun(persistCtx, runID, "", "failed", msg)
		send(sseEvent{Type: "error", Error: msg})
		return
	}
	_ = s.store.CompleteQARun(persistCtx, runID, answer, "completed", "")
	send(sseEvent{Type: "text", Content: answer})
	send(sseEvent{Type: "done", RunID: runID})
}

func (s *AskService) failRun(ctx context.Context, runID int64, msg string, send askEventSink) {
	_ = s.store.CompleteQARun(ctx, runID, "", "failed", msg)
	send(sseEvent{Type: "error", Error: msg})
}

func (s *AskService) completeRun(ctx context.Context, runID int64, answer string, send askEventSink) {
	_ = s.store.CompleteQARun(ctx, runID, answer, "completed", "")
	send(sseEvent{Type: "text", Content: answer})
	send(sseEvent{Type: "done", RunID: runID})
}
