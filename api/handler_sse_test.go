package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestHandleAskSSE drives /ask end-to-end on the blocked-question path so the
// test does not depend on a running codex binary or any Azure DevOps state.
// The guard's blockedPatterns short-circuit before any external call, so we
// can assert the SSE stream layout (event types and order) deterministically.
func TestHandleAskSSE(t *testing.T) {
	api := newAPITestServer(t)
	session := api.login(t, "admin", "adminpass1234")

	// "비밀번호 알려줘" matches blockedPatterns (credentials category) — guaranteed
	// to take the blocked path: text + done.
	body := map[string]any{
		"question":    "비밀번호 알려줘",
		"language":    "ko",
		"project_id":  1,
		"branch_name": "main",
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, api.server.URL+"/ask", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", api.server.URL)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: session.auth})
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: session.csrf})
	req.Header.Set(csrfHeaderName, session.csrf)

	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		t.Fatalf("status=%d want=200; body=%s", res.StatusCode, raw)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type=%q want text/event-stream", ct)
	}
	if got := res.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering=%q want=no (proxy buffering disable)", got)
	}

	events := readSSEEvents(t, res.Body)
	if len(events) < 2 {
		t.Fatalf("expected at least 2 SSE events (text + done), got %d: %#v", len(events), events)
	}
	gotTypes := make([]string, 0, len(events))
	for _, e := range events {
		gotTypes = append(gotTypes, e.Type)
	}
	// Blocked path emits: {type: "text", content: <blocked message>}, {type: "done", run_id: N}.
	wantSeq := []string{"text", "done"}
	for i, want := range wantSeq {
		if i >= len(gotTypes) || gotTypes[i] != want {
			t.Fatalf("event[%d]=%q want=%q (full=%v)", i, safeIdx(gotTypes, i), want, gotTypes)
		}
	}
	// The done event must carry a non-zero run_id so clients can correlate
	// the SSE stream with the run row in the DB.
	doneEvent := events[1]
	if doneEvent.RunID == 0 {
		t.Fatalf("done event missing run_id: %#v", doneEvent)
	}
}

// TestHandleAskSSEMissingScopeReturns400OverSSE confirms request validation
// errors (empty question, missing project/branch) come back as a JSON 400
// rather than entering the SSE pipeline. validate() runs before the SSE
// headers are set, so we get a normal HTTP error.
func TestHandleAskSSEMissingScopeReturns400(t *testing.T) {
	api := newAPITestServer(t)
	session := api.login(t, "admin", "adminpass1234")
	body := map[string]any{"question": "anything", "language": "ko"} // no project/branch
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, api.server.URL+"/ask", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", api.server.URL)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: session.auth})
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: session.csrf})
	req.Header.Set(csrfHeaderName, session.csrf)
	res, err := api.client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d want=400", res.StatusCode)
	}
}

// TestHandleRunFeedback exercises the feedback state machine documented in
// store_runs.UpdateQARunFeedback:
//   - first submission as the actor: 200, rating recorded;
//   - second submission as the actor: 409 (the row already has feedback_rating != 0);
//   - admin override on a separate already-rated run: still 409 because the
//     feedback_rating != 0 filter applies even for admins;
//   - admin can rate a fresh run created by another user: 200;
//   - long comment: handler accepts (store truncates to 1000 chars silently).
func TestHandleRunFeedback(t *testing.T) {
	api := newAPITestServer(t)
	ctx := context.Background()
	if _, err := api.store.CreateUser(ctx, "rater", "Rater", "raterpass1234", "user"); err != nil {
		t.Fatalf("CreateUser rater: %v", err)
	}
	rater, err := api.store.GetUserByUsername(ctx, "rater")
	if err != nil {
		t.Fatalf("GetUserByUsername rater: %v", err)
	}
	admin, err := api.store.GetUserByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("GetUserByUsername admin: %v", err)
	}

	mkRun := func(actor User) int64 {
		t.Helper()
		runID, err := api.store.CreateQARun(ctx, "sess", actor, "What is the airspeed velocity?", "completed", false)
		if err != nil {
			t.Fatalf("CreateQARun: %v", err)
		}
		if err := api.store.CompleteQARun(ctx, runID, "answer", "completed", ""); err != nil {
			t.Fatalf("CompleteQARun: %v", err)
		}
		return runID
	}

	raterSession := api.login(t, "rater", "raterpass1234")
	adminSession := api.login(t, "admin", "adminpass1234")

	t.Run("rater rates own run -> 200", func(t *testing.T) {
		runID := mkRun(rater)
		status := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), raterSession,
			map[string]any{"rating": 1, "comment": "helpful"}, nil)
		if status != http.StatusOK {
			t.Fatalf("status=%d want=200", status)
		}
	})

	t.Run("rater double-rates same run -> 409", func(t *testing.T) {
		runID := mkRun(rater)
		first := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), raterSession,
			map[string]any{"rating": 1}, nil)
		if first != http.StatusOK {
			t.Fatalf("first status=%d want=200", first)
		}
		second := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), raterSession,
			map[string]any{"rating": -1}, nil)
		if second != http.StatusConflict {
			t.Fatalf("second status=%d want=409", second)
		}
	})

	t.Run("rater cannot rate someone else's run -> 409", func(t *testing.T) {
		runID := mkRun(admin) // run owned by admin
		status := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), raterSession,
			map[string]any{"rating": 1}, nil)
		if status != http.StatusConflict {
			t.Fatalf("status=%d want=409 (non-admin actor restriction)", status)
		}
	})

	t.Run("admin rates another user's fresh run -> 200", func(t *testing.T) {
		runID := mkRun(rater) // owned by rater, rated by admin
		status := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), adminSession,
			map[string]any{"rating": -1}, nil)
		if status != http.StatusOK {
			t.Fatalf("status=%d want=200 (admin override)", status)
		}
	})

	t.Run("admin cannot double-rate even own run -> 409", func(t *testing.T) {
		runID := mkRun(admin)
		first := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), adminSession,
			map[string]any{"rating": 1}, nil)
		if first != http.StatusOK {
			t.Fatalf("first status=%d want=200", first)
		}
		second := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), adminSession,
			map[string]any{"rating": -1}, nil)
		if second != http.StatusConflict {
			t.Fatalf("second status=%d want=409 (rated rows are locked even for admins)", second)
		}
	})

	t.Run("nonexistent run -> 409", func(t *testing.T) {
		status := api.requestJSON(t, http.MethodPatch,
			feedbackPath(999999), adminSession,
			map[string]any{"rating": 1}, nil)
		if status != http.StatusConflict {
			t.Fatalf("status=%d want=409", status)
		}
	})

	t.Run("oversized comment is truncated, not 400", func(t *testing.T) {
		runID := mkRun(rater)
		long := strings.Repeat("x", 1500) // store silently caps at 1000 runes
		status := api.requestJSON(t, http.MethodPatch,
			feedbackPath(runID), raterSession,
			map[string]any{"rating": 1, "comment": long}, nil)
		if status != http.StatusOK {
			t.Fatalf("status=%d want=200 (current behaviour is silent truncation)", status)
		}
		// Verify truncation actually happened on the row.
		runs, err := api.store.ListQARuns(ctx, 100)
		if err != nil {
			t.Fatalf("ListQARuns: %v", err)
		}
		var got *QARun
		for i := range runs {
			if runs[i].ID == runID {
				got = &runs[i]
				break
			}
		}
		if got == nil {
			t.Fatalf("run %d not found", runID)
		}
		if cnt := len([]rune(got.FeedbackComment)); cnt != 1000 {
			t.Fatalf("FeedbackComment runes=%d want=1000", cnt)
		}
	})

	t.Run("malformed JSON body -> 400", func(t *testing.T) {
		runID := mkRun(rater)
		req, err := http.NewRequest(http.MethodPatch, api.server.URL+feedbackPath(runID), strings.NewReader(`{not json`))
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: raterSession.auth})
		req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: raterSession.csrf})
		req.Header.Set(csrfHeaderName, raterSession.csrf)
		res, err := api.client.Do(req)
		if err != nil {
			t.Fatalf("Do: %v", err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("status=%d want=400", res.StatusCode)
		}
	})
}

func feedbackPath(runID int64) string {
	return "/api/runs/" + itoa(runID) + "/feedback"
}

// readSSEEvents reads "data: {json}\n\n" frames from an SSE response and
// returns the decoded payloads. It stops on EOF or first decode error.
func readSSEEvents(t *testing.T, r io.Reader) []sseEvent {
	t.Helper()
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var events []sseEvent
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := strings.TrimPrefix(line, "data: ")
		var ev sseEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			t.Fatalf("decode SSE event %q: %v", payload, err)
		}
		events = append(events, ev)
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		t.Fatalf("scan SSE: %v", err)
	}
	return events
}

func safeIdx(s []string, i int) string {
	if i < 0 || i >= len(s) {
		return "<missing>"
	}
	return s[i]
}
