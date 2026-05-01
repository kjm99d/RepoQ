package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
)

// sseEvent is the JSON payload pushed over the /ask SSE stream. It lives in
// its own file because no other package or handler emits it; keeping the
// struct here (private) instead of in types.go avoids polluting the domain
// type surface with transport-only fields.
type sseEvent struct {
	Type    string          `json:"type"`
	Content string          `json:"content,omitempty"`
	Error   string          `json:"error,omitempty"`
	Sources []SourceSnippet `json:"sources,omitempty"`
	RunID   int64           `json:"run_id,omitempty"`
}

// newSSEWriter returns a closure that captures w and flusher. The closure
// MUST be called only from within the request handler goroutine — calling
// it after the handler returns will panic on the captured ResponseWriter.
func newSSEWriter(w http.ResponseWriter) func(sseEvent) {
	flusher, _ := w.(http.Flusher)
	return func(e sseEvent) {
		data, err := json.Marshal(e)
		if err != nil {
			slog.Warn("sse_marshal_failed", "type", e.Type, "err", err)
			return
		}
		fmt.Fprintf(w, "data: %s\n\n", data)
		if flusher != nil {
			flusher.Flush()
		}
	}
}
