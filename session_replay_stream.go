package flashduty

import (
	"context"
	"io"
	"net/http"
)

// SegmentsStream streams a page of a session's replay segments as
// newline-delimited JSON, one decompressed segment per line. It is Segments with
// URLMode off; req.URLMode is ignored.
//
// Segments can be tens of megabytes each, so the live HTTP response body is
// returned, never buffered. The caller owns the io.ReadCloser and MUST Close it.
// Response.SearchAfterCtx is the cursor of the next page, "" on the last one.
//
// On a non-2xx status the JSON error envelope is surfaced as a typed error
// (*ErrorResponse, or *RateLimitError on 429) with a nil ReadCloser.
//
// API: POST /rum/session-replay/segments (rum-session-replay-read-segments).
func (s *SessionReplayService) SegmentsStream(ctx context.Context, req *RUMSessionReplaySegmentsRequest) (io.ReadCloser, *Response, error) {
	stream := *req
	stream.URLMode = false
	body, resp, err := s.client.openStream(ctx, http.MethodPost, "/rum/session-replay/segments", "application/x-ndjson", &stream, s.client.client.Timeout)
	if err != nil {
		return nil, resp, err
	}
	resp.SearchAfterCtx = resp.Header.Get("X-Search-After-Ctx")
	return body, resp, nil
}
