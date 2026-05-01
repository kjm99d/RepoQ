package api

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func (h *handler) handleGroupsList(w http.ResponseWriter, r *http.Request, user User) {
	groups, err := h.store.ListGroups(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

func (h *handler) handleGroupCreate(w http.ResponseWriter, r *http.Request, user User) {
	var req struct {
		ParentID    int64  `json:"parent_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	group, err := h.store.CreateGroup(r.Context(), req.ParentID, req.Name, req.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeAudit(r.Context(), h.store, auditUserActor(user), "admin.group_create", "group", strconv.FormatInt(group.ID, 10), map[string]any{"name": group.Name})
	writeJSON(w, http.StatusCreated, group)
}

func (h *handler) handleGroupPatch(w http.ResponseWriter, r *http.Request, user User) {
	id, rest, err := parseIDPath(r.URL.Path, "/admin/api/groups/")
	if err != nil {
		writePathIDError(w, r, err)
		return
	}
	if rest != "" {
		http.NotFound(w, r)
		return
	}
	var req struct {
		ParentID           *int64  `json:"parent_id"`
		Name               *string `json:"name"`
		Description        *string `json:"description"`
		AnswerInstructions *string `json:"answer_instructions"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	group, err := h.store.UpdateGroup(r.Context(), id, req.ParentID, req.Name, req.Description, req.AnswerInstructions)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeAudit(r.Context(), h.store, auditUserActor(user), "admin.group_update", "group", strconv.FormatInt(group.ID, 10), map[string]any{"name": group.Name})
	writeJSON(w, http.StatusOK, group)
}

func (h *handler) handleGroupDelete(w http.ResponseWriter, r *http.Request, user User) {
	id, rest, err := parseIDPath(r.URL.Path, "/admin/api/groups/")
	if err != nil {
		writePathIDError(w, r, err)
		return
	}
	if rest != "" {
		http.NotFound(w, r)
		return
	}
	if err := h.store.DeleteGroup(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeAudit(r.Context(), h.store, auditUserActor(user), "admin.group_delete", "group", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) handleGroupRepositoriesPut(w http.ResponseWriter, r *http.Request, user User) {
	id, rest, err := parseIDPath(r.URL.Path, "/admin/api/groups/")
	if err != nil {
		writePathIDError(w, r, err)
		return
	}
	switch rest {
	case "/repository-branches":
		var req struct {
			Accesses []GroupRepositoryBranchAccess `json:"accesses"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.store.SetGroupRepositoryBranchAccess(r.Context(), id, req.Accesses); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeAudit(r.Context(), h.store, auditUserActor(user), "admin.group_repository_branches_set", "group", strconv.FormatInt(id, 10), map[string]any{"count": len(req.Accesses)})
	default:
		http.NotFound(w, r)
		return
	}
	group, err := h.store.GetGroup(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, group)
}
