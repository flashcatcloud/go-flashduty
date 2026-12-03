package flashduty

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// slowReader yields its chunks one at a time with a pause before each.
type slowReader struct {
	chunks []string
	pause  time.Duration
}

func (s *slowReader) Read(b []byte) (int, error) {
	if len(s.chunks) == 0 {
		return 0, io.EOF
	}
	time.Sleep(s.pause)
	n := copy(b, s.chunks[0])
	s.chunks[0] = s.chunks[0][n:]
	if s.chunks[0] == "" {
		s.chunks = s.chunks[1:]
	}
	return n, nil
}

// blockingReader never returns until release is closed.
type blockingReader struct{ release chan struct{} }

func (b blockingReader) Read([]byte) (int, error) {
	<-b.release
	return 0, io.EOF
}

func uploadTestClient(t *testing.T, timeout time.Duration) *Client {
	t.Helper()
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, `{"request_id":"r1","data":{"object_key":"k","attachment_id":"att_1"}}`)
	})
	WithTimeout(timeout)(c)
	return c
}

// An upload that keeps moving outlives the client timeout: the timeout limits
// inactivity, not the whole transfer.
func TestUploadFileOutlivesTimeoutWhileProgressing(t *testing.T) {
	c := uploadTestClient(t, 400*time.Millisecond)
	file := &slowReader{chunks: strings.Split("abcdefghijklmnopqrst", ""), pause: 50 * time.Millisecond}

	start := time.Now()
	att, _, err := c.Sessions.UploadAttachment(context.Background(), &SessionAttachmentUploadRequest{
		SessionID: "s1", Filename: "slow.txt", File: file,
	})
	if err != nil {
		t.Fatalf("UploadAttachment: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("upload took %s; the test needs it to outlast the 400ms timeout", elapsed)
	}
	if att.ObjectKey != "k" {
		t.Errorf("object_key = %q", att.ObjectKey)
	}
}

// An upload the server stops reading fails once the timeout passes.
func TestUploadFileFailsWhenTheServerStopsReading(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		<-r.Context().Done()
		_ = conn.Close()
	})
	WithTimeout(200 * time.Millisecond)(c)

	_, _, err := c.Sessions.UploadAttachment(context.Background(), &SessionAttachmentUploadRequest{
		SessionID: "s1", Filename: "big.bin", File: io.LimitReader(zeros{}, 256<<20),
	})
	if err == nil || !strings.Contains(err.Error(), "made no progress for 200ms") {
		t.Fatalf("err = %v, want a no-progress error", err)
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) {
	clear(b)
	return len(b), nil
}

// An upload whose source stops producing fails once the timeout passes.
func TestUploadFileFailsWhenStalled(t *testing.T) {
	c := uploadTestClient(t, 200*time.Millisecond)
	file := blockingReader{release: make(chan struct{})}
	t.Cleanup(func() { close(file.release) })

	start := time.Now()
	_, _, err := c.Sessions.UploadAttachment(context.Background(), &SessionAttachmentUploadRequest{
		SessionID: "s1", Filename: "stuck.txt", File: file,
	})
	if err == nil || !strings.Contains(err.Error(), "made no progress for 200ms") {
		t.Fatalf("err = %v, want a no-progress error", err)
	}
	var netErr net.Error
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Errorf("err = %v, want it to read as a timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("stalled upload returned after %s", elapsed)
	}
}
