package api

import (
	"net/http"
	"time"
)

// statusRecorder captures the response status so the access-log middleware can
// emit it after next.ServeHTTP returns.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Flush forwards to the underlying http.Flusher when the response writer
// supports streaming (the SSE handler relies on this).
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// withAccessLog wraps a handler with structured slog access logging.
// Method, path, status, duration, request id, and user id are emitted on
// every response.
func (h *handler) withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		userID := int64(0)
		if u, ok := h.currentUser(r); ok {
			userID = u.ID
		}
		LoggerFromContext(r.Context()).Info("http_request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(started).Milliseconds(),
			"user_id", userID,
			"remote", h.realIP(r),
		)
	})
}
