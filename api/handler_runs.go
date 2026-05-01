package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

func (h *handler) handleRunFeedback(w http.ResponseWriter, r *http.Request, user User) {
	id, rest, err := parseIDPath(r.URL.Path, "/api/runs/")
	if err != nil {
		writePathIDError(w, r, err)
		return
	}
	if rest != "/feedback" {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Rating  int    `json:"rating"`
		Comment string `json:"comment"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.store.UpdateQARunFeedback(r.Context(), id, user, req.Rating, req.Comment); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusConflict, fmt.Errorf("feedback already submitted or run not found"))
			return
		}
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) handleFeedbackSummary(w http.ResponseWriter, r *http.Request, user User) {
	summary, err := h.store.FeedbackSummary(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *handler) handleRunsAPI(w http.ResponseWriter, r *http.Request, user User) {
	limit, err := parseNonNegativeInt(r.URL.Query().Get("limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("limit: %w", err))
		return
	}
	runs, listErr := h.store.ListQARuns(r.Context(), limit)
	if listErr != nil {
		writeError(w, http.StatusInternalServerError, listErr)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

func (h *handler) handleRunsPageAPI(w http.ResponseWriter, r *http.Request, user User) {
	limit, err := parseNonNegativeInt(r.URL.Query().Get("limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("limit: %w", err))
		return
	}
	offset, err := parseNonNegativeInt(r.URL.Query().Get("offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("offset: %w", err))
		return
	}
	query := r.URL.Query().Get("q")
	status := r.URL.Query().Get("status")
	runs, total, listErr := h.store.ListQARunsPage(r.Context(), limit, offset, query, status)
	if listErr != nil {
		writeError(w, http.StatusInternalServerError, listErr)
		return
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs, "total": total, "limit": limit, "offset": offset})
}

// parseNonNegativeInt parses a query-string integer where empty means "use the
// store's default" (returned as 0). Negative values and non-numeric values are
// rejected with a 400-eligible error so we never silently coerce garbage to 0.
func parseNonNegativeInt(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("not a number: %q", raw)
	}
	if n < 0 {
		return 0, fmt.Errorf("must be >= 0, got %d", n)
	}
	return n, nil
}
