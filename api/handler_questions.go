package api

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
)

func (h *handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	conn, ok, err := h.store.GetConnection(r.Context())
	if err != nil {
		// /health degrades gracefully: report no connection rather than 500.
		log.Printf("health: GetConnection err=%v", err)
	}
	codexPath, codexErr := exec.LookPath("codex")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":                 "ok",
		"app":                    h.cfg.AppName,
		"db":                     h.cfg.DBPath,
		"codex_model":            h.cfg.CodexModel,
		"codex_reasoning_effort": h.cfg.CodexReasoningEffort,
		"codex_available":        codexErr == nil,
		"codex_path":             codexPath,
		"codex_timeout_secs":     int(h.cfg.CodexTimeout.Seconds()),
		"codex_uses_openai_key":  os.Getenv("CODEX_ALLOW_OPENAI_API_KEY") == "1",
		"provider":               normalizeProvider(conn.Provider),
		"provider_label":         providerLabel(conn.Provider),
		"source_configured":      ok && conn.Organization != "" && conn.HasPAT,
		"azure_configured":       ok && conn.Organization != "" && conn.HasPAT,
		"azure_organization":     conn.Organization,
		"azure_last_checked":     conn.LastCheckedAt,
		"azure_status":           conn.Status,
		"max_snippets":           h.cfg.MaxSnippets,
		"max_context_chars":      h.cfg.MaxContextChars,
		"workspace_cache_dir":    h.cfg.WorkspaceCacheDir,
		"workspace_max_files":    h.cfg.MaxWorkspaceFiles,
		"openai_api_key_used":    os.Getenv("CODEX_ALLOW_OPENAI_API_KEY") == "1",
	})
}

func (h *handler) handleAsk(w http.ResponseWriter, r *http.Request, user User) {
	if _, ok := w.(http.Flusher); !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if !sameOriginRequest(r, origin) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
	}
	var req askRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxAskJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.normalize()
	if err := req.validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	send := newSSEWriter(w)
	h.questions.Answer(r.Context(), user, req, h.realIP(r), send)
}

// sameOriginRequest verifies the supplied Origin header matches the request's
// Host. It tolerates the common https/http schemes and the [host]:port form;
// any mismatch is treated as cross-origin so /ask cannot be issued from a
// third-party document via fetch.
func sameOriginRequest(r *http.Request, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (h *handler) handleRepositorySummary(w http.ResponseWriter, r *http.Request, user User) {
	totalRepos, err := h.store.ListRepositories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	repos, err := h.store.ListQuestionRepositories(r.Context(), user, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	samples := make([]map[string]string, 0, 5)
	for _, repo := range repos {
		if len(samples) < 5 {
			samples = append(samples, map[string]string{
				"project_name": repo.ProjectName,
				"repo_name":    repo.Name,
				"branch":       repo.DefaultBranch,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total_count":          len(totalRepos),
		"enabled_count":        len(repos),
		"sample_repositories":  samples,
		"has_enabled_sources":  len(repos) > 0,
		"can_answer_questions": len(repos) > 0,
	})
}

func (h *handler) handleQuestionAccess(w http.ResponseWriter, r *http.Request, user User) {
	scope, err := h.store.BuildQuestionAccess(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, scope)
}

func (h *handler) handleDashboardSummary(w http.ResponseWriter, r *http.Request, user User) {
	conn, _, connErr := h.store.GetConnection(r.Context())
	if connErr != nil {
		// dashboard is read-only; surface the underlying error in logs but still
		// render the summary with a placeholder provider label.
		log.Printf("dashboard: GetConnection err=%v", connErr)
	}
	repos, err := h.store.ListRepositories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	scope, err := h.store.BuildQuestionAccess(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	feedback, err := h.store.FeedbackSummary(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	enabled := 0
	for _, repo := range repos {
		if repo.Enabled {
			enabled++
		}
	}
	codexPath, codexErr := exec.LookPath("codex")
	_ = codexPath
	writeJSON(w, http.StatusOK, DashboardSummary{
		ProviderLabel:        providerLabel(conn.Provider),
		CodexModel:           h.cfg.CodexModel,
		CodexReasoningEffort: h.cfg.CodexReasoningEffort,
		CodexAvailable:       codexErr == nil,
		TotalRepositories:    len(repos),
		EnabledRepos:         enabled,
		AccessibleProjects:   scope.ProjectCount,
		AccessibleRepos:      scope.RepositoryCount,
		AccessibleBranches:   scope.BranchCount,
		Feedback:             feedback,
	})
}
