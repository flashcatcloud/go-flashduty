package flashduty

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// uploadFile streams a multipart/form-data POST: the file rides the "file"
// form part (both upload endpoints use that part name), fields carry the
// remaining form values, and query carries extra query parameters (app_key is
// added here like on every other request). The body streams through an io.Pipe
// so large archives never buffer in memory. Response handling goes through
// processResponse, so envelope errors and typed data behave exactly as on the
// generated JSON path; pass out=nil when the endpoint returns no data payload.
func (c *Client) uploadFile(ctx context.Context, path string, query url.Values, fields map[string]string, filename string, file io.Reader, out any) (*Response, error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		// WriteField before CreateFormFile: multipart parts are positional,
		// and some servers stop reading once they have seen every part they
		// know. Sort keys so the wire order is deterministic.
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var err error
		for _, k := range keys {
			if err = mw.WriteField(k, fields[k]); err != nil {
				break
			}
		}
		if err == nil {
			var part io.Writer
			part, err = mw.CreateFormFile("file", filename)
			if err == nil {
				_, err = io.Copy(part, file)
			}
		}
		if cerr := mw.Close(); err == nil {
			err = cerr
		}
		// CloseWithError surfaces a writer-side failure to the HTTP client as
		// a body-read error on the request.
		_ = pw.CloseWithError(err)
	}()

	rel, err := url.Parse(strings.TrimPrefix(path, "/"))
	if err != nil {
		return nil, fmt.Errorf("flashduty: invalid path %q: %w", path, err)
	}
	u := c.BaseURL.ResolveReference(rel)
	q := u.Query()
	c.authQuery(q)
	for k, vs := range query {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()

	// The client's Timeout bounds a whole exchange, body included, so a file
	// larger than Timeout times the uplink rate could never finish. An upload
	// uses Timeout as an inactivity limit instead: every read of the body
	// pushes the deadline forward, and once the body is sent the same window
	// bounds the wait for the response.
	client := *c.client
	client.Timeout = 0
	idle := c.client.Timeout
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	// The transport waits for its body read to return before Do does; a
	// source that blocks would hold it there past any deadline.
	stop := context.AfterFunc(ctx, func() { _ = pr.CloseWithError(context.Cause(ctx)) })
	defer stop()
	var body io.ReadCloser = pr
	var errStalled error
	if idle > 0 {
		// Wrapping DeadlineExceeded keeps errors.Is and net.Error.Timeout
		// matching, as they did for the client's own Timeout.
		errStalled = fmt.Errorf("flashduty: upload to %s made no progress for %s: %w", sanitizeURL(u), idle, context.DeadlineExceeded)
		timer := time.AfterFunc(idle, func() { cancel(errStalled) })
		defer timer.Stop()
		body = &progressReader{ReadCloser: pr, progress: func() { timer.Reset(idle) }}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), body)
	if err != nil {
		return nil, fmt.Errorf("flashduty: building upload request: %w", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	c.authHeader(req)
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	for k, vs := range c.requestHeaders {
		for _, v := range vs {
			req.Header.Set(k, v)
		}
	}
	if c.requestHook != nil {
		c.requestHook(req)
	}

	c.logger.Info("flashduty request",
		"method", http.MethodPost,
		"url", sanitizeURL(u),
		"body", "<multipart "+filename+">",
	)

	httpResp, err := client.Do(req)
	var resp *Response
	if err == nil {
		defer func() { _ = httpResp.Body.Close() }()
		resp, err = c.processResponse(httpResp, out)
	} else {
		err = fmt.Errorf("flashduty: request to %s failed: %v", sanitizeURL(req.URL), sanitizeError(err))
	}
	if err != nil && errStalled != nil && errors.Is(context.Cause(ctx), errStalled) {
		return resp, errStalled
	}
	return resp, err
}

// progressReader calls progress after every read that returns data or ends
// the body. It keeps the pipe's Close so a failed request still ends the
// multipart writer goroutine.
type progressReader struct {
	io.ReadCloser
	progress func()
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.ReadCloser.Read(b)
	if n > 0 || err == io.EOF {
		p.progress()
	}
	return n, err
}
