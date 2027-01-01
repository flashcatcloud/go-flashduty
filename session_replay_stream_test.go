package flashduty

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSegmentsStream(t *testing.T) {
	// A single line parses as a JSON object, so it must not be taken for an empty envelope.
	const segment = `{"records":[{"type":4}]}` + "\n"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rum/session-replay/segments" {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "url_mode") {
			t.Errorf("request body = %s, want streaming mode", body)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("X-Search-After-Ctx", "next")
		_, _ = io.WriteString(w, segment)
	})

	req := &RUMSessionReplaySegmentsRequest{SessionID: "s1", URLMode: true}
	rc, resp, err := c.SessionReplay.SegmentsStream(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	if got, _ := io.ReadAll(rc); string(got) != segment {
		t.Errorf("stream = %q, want %q", got, segment)
	}
	if resp.SearchAfterCtx != "next" {
		t.Errorf("SearchAfterCtx = %q", resp.SearchAfterCtx)
	}
	if !req.URLMode {
		t.Error("the caller's request was changed")
	}
}

func TestSegmentsStreamError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"code":"InvalidParameter","message":"Invalid session_id"}}`)
	})
	rc, _, err := c.SessionReplay.SegmentsStream(context.Background(), &RUMSessionReplaySegmentsRequest{SessionID: "x"})
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Code != "InvalidParameter" || rc != nil {
		t.Fatalf("rc = %v, err = %v", rc, err)
	}
}
