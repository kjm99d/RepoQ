package api

import (
	"io/fs"
	"net/http"
)

// Handler is the top-level HTTP handler that wires routing, middleware, and
// service dependencies for the RepoQ API. Construct with newHandler.
type handler struct {
	cfg        AppConfig
	store      *Store
	questions  *AskService
	sourceSync *SourceSyncService
	branches   *SourceBranchService
	webFS      fs.FS
	loginRate  *loginRateLimiter
}

func newHandler(cfg AppConfig, store *Store, webFS fs.FS) *handler {
	if webFS == nil {
		webFS = defaultWebFS
	}
	return &handler{
		cfg:        cfg,
		store:      store,
		questions:  NewDefaultAskService(cfg, store),
		sourceSync: NewSourceSyncService(store),
		branches:   NewSourceBranchService(store),
		webFS:      webFS,
		loginRate:  newLoginRateLimiter(),
	}
}

func (h *handler) routes(mux *http.ServeMux) {
	assets := http.FileServer(http.FS(h.webFS))
	mux.Handle("GET /assets/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		assets.ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /login", h.servePublicApp)
	mux.HandleFunc("POST /login", h.handleLogin)
	mux.HandleFunc("POST /logout", h.requireCSRF(h.handleLogout))
	mux.HandleFunc("GET /", h.requireAuth(h.serveApp))
	mux.HandleFunc("GET /admin", h.requireAdmin(h.serveApp))
	mux.HandleFunc("GET /logs", h.requireAdmin(h.serveApp))
	mux.HandleFunc("GET /health", h.handleHealth)

	mux.HandleFunc("GET /api/me", h.requireAuth(h.handleMe))
	mux.HandleFunc("PUT /api/me/password", h.requireCSRF(h.requireAuth(h.handlePasswordChange)))
	mux.HandleFunc("GET /api/repositories/summary", h.requireAuth(h.handleRepositorySummary))
	mux.HandleFunc("GET /api/question-access", h.requireAuth(h.handleQuestionAccess))
	mux.HandleFunc("GET /api/dashboard-summary", h.requireAuth(h.handleDashboardSummary))
	mux.HandleFunc("PATCH /api/runs/", h.requireCSRF(h.requireAuth(h.handleRunFeedback)))
	mux.HandleFunc("POST /ask", h.requireCSRF(h.requireAuth(h.handleAsk)))
	mux.HandleFunc("POST /api/questions", h.requireCSRF(h.requireAuth(h.handleAsk)))
	mux.HandleFunc("GET /api/logs", h.requireAdmin(h.handleRunsAPI))
	mux.HandleFunc("GET /admin/api/runs", h.requireAdmin(h.handleRunsPageAPI))
	mux.HandleFunc("GET /admin/api/feedback-summary", h.requireAdmin(h.handleFeedbackSummary))

	mux.HandleFunc("GET /admin/api/connection", h.requireAdmin(h.handleConnectionGet))
	mux.HandleFunc("PUT /admin/api/connection", h.requireCSRF(h.requireAdmin(h.handleConnectionPut)))
	mux.HandleFunc("POST /admin/api/sync", h.requireCSRF(h.requireAdmin(h.handleAzureSync)))
	mux.HandleFunc("GET /admin/api/projects", h.requireAdmin(h.handleProjectsList))
	mux.HandleFunc("GET /admin/api/repositories", h.requireAdmin(h.handleRepositoriesList))
	mux.HandleFunc("PATCH /admin/api/repositories/", h.requireCSRF(h.requireAdmin(h.handleRepositoryPatch)))
	mux.HandleFunc("GET /admin/api/repositories/", h.requireAdmin(h.handleRepositoryBranches))
	mux.HandleFunc("GET /admin/api/users", h.requireAdmin(h.handleUsersList))
	mux.HandleFunc("POST /admin/api/users", h.requireCSRF(h.requireAdmin(h.handleUserCreate)))
	mux.HandleFunc("PUT /admin/api/users/", h.requireCSRF(h.requireAdmin(h.handleUserGroupsPut)))
	mux.HandleFunc("GET /admin/api/groups", h.requireAdmin(h.handleGroupsList))
	mux.HandleFunc("POST /admin/api/groups", h.requireCSRF(h.requireAdmin(h.handleGroupCreate)))
	mux.HandleFunc("PATCH /admin/api/groups/", h.requireCSRF(h.requireAdmin(h.handleGroupPatch)))
	mux.HandleFunc("DELETE /admin/api/groups/", h.requireCSRF(h.requireAdmin(h.handleGroupDelete)))
	mux.HandleFunc("PUT /admin/api/groups/", h.requireCSRF(h.requireAdmin(h.handleGroupRepositoriesPut)))
}
