package flashduty

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Call sends one Open API request with a raw JSON body and returns the raw
// `data` of the response envelope, for programs that drive operations from
// the OpenAPI table (package openapi) rather than the typed services. Build
// path and body with openapi.Operation.Request. path is relative to the
// client's base URL and must start with "/". body is sent as is (empty sends
// no body), so integers wider than 2^53 keep every digit; pass nil for GET.
//
// Errors are those of the typed methods (*ErrorResponse, *RateLimitError). An
// operation that answers with a file (CSV export, archive) returns nil data
// and the bytes on Response.Raw; an empty result is nil or JSON null.
func (c *Client) Call(ctx context.Context, method, path string, body json.RawMessage) (json.RawMessage, *Response, error) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return nil, nil, fmt.Errorf("flashduty: Call path %q must be relative to the base URL and start with a single /", path)
	}
	var in any
	if len(body) > 0 {
		in = body
	}
	var data json.RawMessage
	resp, err := c.doMethod(ctx, method, path, in, &data)
	return data, resp, err
}
