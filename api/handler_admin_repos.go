package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

func (h *handler) handleConnectionGet(w http.ResponseWriter, r *http.Request, user User) {
	conn, ok, err := h.store.GetConnection(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false})
		return
	}
	writeJSON(w, http.StatusOK, conn)
}

func (h *handler) handleConnectionPut(w http.ResponseWriter, r *http.Request, user User) {
	var req struct {
		Provider     string `json:"provider"`
		Organization string `json:"organization"`
		PAT          string `json:"pat"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Organization) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "organization/owner is required"})
		return
	}
	if err := h.store.UpsertProviderConnection(r.Context(), req.Provider, req.Organization, req.PAT); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeAudit(r.Context(), h.store, auditUserActor(user), "admin.connection_upsert", "connection", "", map[string]any{"provider": normalizeProvider(req.Provider), "organization": req.Organization})
	conn, _, err := h.store.GetConnection(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, conn)
}

func (h *handler) handleAzureSync(w http.ResponseWriter, r *http.Request, user User) {
	result, err := h.sourceSync.Sync(r.Context())
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, ErrSourceConnectionNotConfigured):
			status = http.StatusBadRequest
		case errors.Is(err, ErrSourceProviderFailed):
			status = http.StatusBadGateway
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *handler) handleProjectsList(w http.ResponseWriter, r *http.Request, user User) {
	projects, err := h.store.ListProjects(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (h *handler) handleRepositoriesList(w http.ResponseWriter, r *http.Request, user User) {
	repos, err := h.store.ListRepositories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, repos)
}

func (h *handler) handleRepositoryPatch(w http.ResponseWriter, r *http.Request, user User) {
	id, rest, err := parseIDPath(r.URL.Path, "/admin/api/repositories/")
	if err != nil {
		writePathIDError(w, r, err)
		return
	}
	if rest != "" {
		http.NotFound(w, r)
		return
	}
	var patch RepositoryUpdate
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	patch.ID = id
	if err := h.store.UpdateRepository(r.Context(), patch); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeAudit(r.Context(), h.store, auditUserActor(user), "admin.repository_update", "repository", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) handleRepositoryBranches(w http.ResponseWriter, r *http.Request, user User) {
	id, rest, err := parseIDPath(r.URL.Path, "/admin/api/repositories/")
	if err != nil {
		writePathIDError(w, r, err)
		return
	}
	if rest != "/branches" {
		http.NotFound(w, r)
		return
	}
	result, err := h.branches.Refresh(r.Context(), id)
	if err != nil {
		cached, cacheErr := h.store.ListBranches(r.Context(), id)
		if cacheErr != nil {
			writeError(w, http.StatusInternalServerError, cacheErr)
			return
		}
		if len(cached) > 0 {
			w.Header().Set("X-RepoQ-Branch-Source", "cache")
			writeJSON(w, http.StatusOK, cached)
			return
		}
		writeError(w, http.StatusBadGateway, err)
		return
	}
	w.Header().Set("X-RepoQ-Branch-Source", result.Source)
	writeJSON(w, http.StatusOK, result.Branches)
}
