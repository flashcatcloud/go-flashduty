package flashduty

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
)

func TestCallKeepsWideIntegers(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotMethod, gotPath, gotBody = r.Method, r.URL.RequestURI(), string(b)
		_, _ = io.WriteString(w, `{"request_id":"r1","data":{"total":1,"items":[{"person_id":8921679968532889}]}}`)
	})
	data, resp, err := c.Call(context.Background(), http.MethodPost, "/person/infos", json.RawMessage(`{"person_ids":[8921679968532889]}`))
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || gotBody != `{"person_ids":[8921679968532889]}` {
		t.Errorf("sent %s %s", gotMethod, gotBody)
	}
	if want := "/person/infos"; len(gotPath) < len(want) || gotPath[:len(want)] != want {
		t.Errorf("path = %s", gotPath)
	}
	if string(data) != `{"total":1,"items":[{"person_id":8921679968532889}]}` {
		t.Errorf("data = %s", data)
	}
	if resp.RequestID != "r1" || resp.Total != 1 {
		t.Errorf("resp = %+v", resp)
	}
}

func TestCallGetAndFile(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Query().Get("page_id") != "7" || r.ContentLength > 0 {
			t.Errorf("got %s %s (content length %d)", r.Method, r.URL, r.ContentLength)
		}
		w.Header().Set("Content-Type", "text/csv")
		_, _ = io.WriteString(w, "id,title\n1,a\n")
	})
	data, resp, err := c.Call(context.Background(), http.MethodGet, "/status-page/info?page_id=7", nil)
	if err != nil || data != nil || string(resp.Raw) != "id,title\n1,a\n" {
		t.Errorf("data %s raw %q err %v", data, resp.Raw, err)
	}
}

func TestCallAPIError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"request_id":"r2","error":{"code":"InvalidParameter","message":"bad window"}}`)
	})
	_, _, err := c.Call(context.Background(), http.MethodPost, "/incident/list", json.RawMessage(`{}`))
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Code != "InvalidParameter" || apiErr.RequestID != "r2" {
		t.Errorf("err = %v", err)
	}
}

func TestCallRejectsAbsolutePath(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("request sent to %s", r.URL)
	})
	for _, p := range []string{"https://other.example/x", "//other.example/x", "incident/list"} {
		if _, _, err := c.Call(context.Background(), http.MethodPost, p, json.RawMessage(`{}`)); err == nil {
			t.Errorf("Call(%q): want error", p)
		}
	}
}
