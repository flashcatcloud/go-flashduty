package flashduty

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCall_NativePrometheusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Flashcat-Request-Id", "req-prom-400")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"status":"error","errorType":"bad_data","error":"parse error: unexpected end of input"}`))
	}))
	defer srv.Close()

	c, err := NewClient("test-key", WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	_, _, err = c.Call(context.Background(), http.MethodGet, "/o11y/api/v1/query?query=up%7B", nil)
	if err == nil {
		t.Fatal("expected error for native Prometheus 400 response, got nil")
	}
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *ErrorResponse, got %T: %v", err, err)
	}
	if apiErr.Code != "bad_data" {
		t.Errorf("Code = %q, want %q", apiErr.Code, "bad_data")
	}
	if apiErr.Message != "parse error: unexpected end of input" {
		t.Errorf("Message = %q, want parse error", apiErr.Message)
	}
	if apiErr.RequestID != "req-prom-400" {
		t.Errorf("RequestID = %q, want req-prom-400", apiErr.RequestID)
	}
}
