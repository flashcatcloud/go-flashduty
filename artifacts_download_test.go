package flashduty

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestArtifactDownloadReturnsFileBytesVerbatim(t *testing.T) {
	// A JSON file shaped like an error envelope: the typed path would decode it
	// as an API error; Download must hand it back untouched.
	file := []byte(`{"error":{"code":"InvalidParameter","message":"not an API error"}}`)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/safari/artifact/stream" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("t") != "TOK" || q.Get("mode") != "download" || q.Get("app_key") != "KEY" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="data.json"`)
		_, _ = w.Write(file)
	})

	rc, resp, err := c.Artifacts.Download(context.Background(), "TOK")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	defer func() { _ = rc.Close() }()
	got, _ := io.ReadAll(rc)
	if !bytes.Equal(got, file) {
		t.Fatalf("body = %q, want %q", got, file)
	}
	if cd := resp.Header.Get("Content-Disposition"); cd != `attachment; filename="data.json"` {
		t.Fatalf("Content-Disposition = %q", cd)
	}
}

func TestArtifactDownloadIsNotCappedBySizeOrClientTimeout(t *testing.T) {
	// Five chunks 30ms apart: the whole transfer outlasts the 100ms Timeout,
	// but no single read waits that long, so the download must finish.
	big := bytes.Repeat([]byte("x"), maxResponseBodySize+1024)
	chunk := len(big) / 5
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i < 5; i++ {
			end := (i + 1) * chunk
			if i == 4 {
				end = len(big)
			}
			_, _ = w.Write(big[i*chunk : end])
			w.(http.Flusher).Flush()
			time.Sleep(30 * time.Millisecond)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient("KEY", WithBaseURL(srv.URL), WithLogger(noopLogger{}), WithTimeout(100*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}

	rc, _, err := c.Artifacts.Download(context.Background(), "TOK")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	defer func() { _ = rc.Close() }()
	n, err := io.Copy(io.Discard, rc)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if n != int64(len(big)) {
		t.Fatalf("read %d bytes, want %d", n, len(big))
	}
}

func TestArtifactDownloadStallTimesOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("first"))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient("KEY", WithBaseURL(srv.URL), WithLogger(noopLogger{}), WithTimeout(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}

	rc, _, err := c.Artifacts.Download(context.Background(), "TOK")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	defer func() { _ = rc.Close() }()
	start := time.Now()
	_, err = io.Copy(io.Discard, rc)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want a stall wrapping context.DeadlineExceeded", err)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("stall detected after %s", d)
	}
}

func TestArtifactDownloadSlowConsumerIsNotAStall(t *testing.T) {
	// The caller pauses longer than the Timeout between reads; only time
	// blocked in Read counts, so the download must still finish.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("abc"))
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient("KEY", WithBaseURL(srv.URL), WithLogger(noopLogger{}), WithTimeout(50*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}

	rc, _, err := c.Artifacts.Download(context.Background(), "TOK")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	defer func() { _ = rc.Close() }()
	var got []byte
	buf := make([]byte, 1)
	for {
		time.Sleep(80 * time.Millisecond)
		n, err := rc.Read(buf)
		got = append(got, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read: %v", err)
		}
	}
	if string(got) != "abc" {
		t.Fatalf("body = %q", got)
	}
}

func TestArtifactDownloadCallerCancelIsNotAStall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("first"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient("KEY", WithBaseURL(srv.URL), WithLogger(noopLogger{}), WithTimeout(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	rc, _, err := c.Artifacts.Download(ctx, "TOK")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	defer func() { _ = rc.Close() }()
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err = io.Copy(io.Discard, rc)
	if !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestArtifactDownloadErrorHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // connection refused: the transport error carries the URL
	c, err := NewClient("KEY", WithBaseURL(srv.URL), WithLogger(noopLogger{}))
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = c.Artifacts.Download(context.Background(), "SIGNEDTOKEN")
	if err == nil {
		t.Fatal("want an error")
	}
	if msg := err.Error(); strings.Contains(msg, "SIGNEDTOKEN") || strings.Contains(msg, "KEY&") {
		t.Fatalf("error leaks a credential: %s", msg)
	}
}

func TestArtifactDownloadSurfacesErrorEnvelope(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusGone)
		_, _ = io.WriteString(w, `{"request_id":"RID","error":{"code":"ResourceNotFound","message":"runner offline"}}`)
	})

	rc, _, err := c.Artifacts.Download(context.Background(), "TOK")
	if rc != nil {
		t.Fatal("want nil ReadCloser on error")
	}
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Message != "runner offline" || apiErr.RequestID != "RID" {
		t.Fatalf("err = %#v", err)
	}
}
