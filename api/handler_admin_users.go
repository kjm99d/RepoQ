package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
)

func (h *handler) handleUsersList(w http.ResponseWriter, r *http.Request, user User) {
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *handler) handleUserCreate(w http.ResponseWriter, r *http.Request, user User) {
	var req struct {
		Username    string  `json:"username"`
		DisplayName string  `json:"display_name"`
		Password    string  `json:"password"`
		Role        string  `json:"role"`
		GroupIDs    []int64 `json:"group_ids"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	created, err := h.store.CreateUser(r.Context(), req.Username, req.DisplayName, req.Password, req.Role)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(req.GroupIDs) > 0 {
		if err := h.store.SetUserGroups(r.Context(), created.ID, req.GroupIDs); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		ids, listErr := h.store.ListUserGroupIDs(r.Context(), created.ID)
		if listErr != nil {
			log.Printf("post-create ListUserGroupIDs user_id=%d err=%v", created.ID, listErr)
		}
		created.GroupIDs = ids
	}
	writeAudit(r.Context(), h.store, auditUserActor(user), "admin.user_create", "user", strconv.FormatInt(created.ID, 10), map[string]any{"username": created.Username, "role": created.Role})
	writeJSON(w, http.StatusCreated, created)
}

func (h *handler) handleUserGroupsPut(w http.ResponseWriter, r *http.Request, user User) {
	id, rest, err := parseIDPath(r.URL.Path, "/admin/api/users/")
	if err != nil {
		writePathIDError(w, r, err)
		return
	}
	if rest != "/groups" {
		http.NotFound(w, r)
		return
	}
	var req struct {
		GroupIDs []int64 `json:"group_ids"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.store.SetUserGroups(r.Context(), id, req.GroupIDs); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeAudit(r.Context(), h.store, auditUserActor(user), "admin.user_groups_set", "user", strconv.FormatInt(id, 10), map[string]any{"group_ids": req.GroupIDs})
	updated, err := h.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	updated.PasswordHash = ""
	ids, listErr := h.store.ListUserGroupIDs(r.Context(), id)
	if listErr != nil {
		log.Printf("user-groups-put ListUserGroupIDs user_id=%d err=%v", id, listErr)
	}
	updated.GroupIDs = ids
	writeJSON(w, http.StatusOK, updated)
}
