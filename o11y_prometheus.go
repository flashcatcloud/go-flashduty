package flashduty

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// O11yPrometheusResponse holds a native Prometheus HTTP API response returned
// by Observability /o11y/api/v1/* endpoints. Unlike standard Flashduty APIs,
// these endpoints return Prometheus's native envelope ({status, data, errorType,
// error, warnings}) rather than {request_id, error, data}.
type O11yPrometheusResponse struct {
	Status    string          `json:"status"`
	Data      json.RawMessage `json:"data,omitempty"`
	ErrorType string          `json:"errorType,omitempty"`
	Error     string          `json:"error,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Warnings  []string        `json:"warnings,omitempty"`
}

func (c *Client) doO11yPrometheus(ctx context.Context, path string, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	httpReq, err := c.newRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, nil, err
	}
	if len(query) > 0 {
		q := httpReq.URL.Query()
		for k, vals := range query {
			for _, v := range vals {
				q.Add(k, v)
			}
		}
		httpReq.URL.RawQuery = q.Encode()
	}

	httpResp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, nil, fmt.Errorf("flashduty: request to %s failed: %v", sanitizeURL(httpReq.URL), sanitizeError(err))
	}
	defer func() { _ = httpResp.Body.Close() }()

	resp := &Response{
		Response:  httpResp,
		RequestID: httpResp.Header.Get("Flashcat-Request-Id"),
		RateLimit: parseRateLimit(httpResp.Header),
	}

	raw, err := io.ReadAll(io.LimitReader(httpResp.Body, maxResponseBodySize))
	if err != nil {
		return nil, resp, fmt.Errorf("flashduty: reading response body: %w", err)
	}

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		apiErr := &ErrorResponse{Response: httpResp, Message: strings.TrimSpace(string(raw)), RequestID: resp.RequestID}
		return nil, resp, asAPIError(apiErr, resp.RateLimit)
	}

	var out O11yPrometheusResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, resp, fmt.Errorf("flashduty: decoding prometheus response: %w", err)
	}
	if out.Status == "error" {
		msg := out.Error
		if out.ErrorType != "" {
			msg = out.ErrorType + ": " + msg
		}
		apiErr := &ErrorResponse{Response: httpResp, Message: msg, RequestID: resp.RequestID}
		return &out, resp, asAPIError(apiErr, resp.RateLimit)
	}
	return &out, resp, nil
}

// QueryPromQL executes an instant PromQL query against Observability metrics.
// API: GET /o11y/api/v1/query (o11y-metric-promql-read-query).
func (s *O11yMetricsService) QueryPromQL(ctx context.Context, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/query", query)
}

// QueryRangePromQL executes a range PromQL query against Observability metrics.
// API: GET /o11y/api/v1/query_range (o11y-metric-promql-read-query-range).
func (s *O11yMetricsService) QueryRangePromQL(ctx context.Context, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/query_range", query)
}

// LabelsPromQL lists metric label names.
// API: GET /o11y/api/v1/labels (o11y-metric-promql-read-labels).
func (s *O11yMetricsService) LabelsPromQL(ctx context.Context, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/labels", query)
}

// LabelValuesPromQL lists values for a metric label name.
// API: GET /o11y/api/v1/label/{name}/values (o11y-metric-promql-read-label-values).
func (s *O11yMetricsService) LabelValuesPromQL(ctx context.Context, labelName string, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	labelName = strings.TrimSpace(labelName)
	if labelName == "" {
		return nil, nil, fmt.Errorf("flashduty: label name is required")
	}
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/label/"+url.PathEscape(labelName)+"/values", query)
}

// SeriesPromQL lists time series matching one or more label matchers.
// API: GET /o11y/api/v1/series (o11y-metric-promql-read-series).
func (s *O11yMetricsService) SeriesPromQL(ctx context.Context, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/series", query)
}

// MetadataPromQL lists metric metadata.
// API: GET /o11y/api/v1/metadata (o11y-metric-promql-read-metadata).
func (s *O11yMetricsService) MetadataPromQL(ctx context.Context, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/metadata", query)
}

// QueryExemplarsPromQL queries exemplars for a PromQL expression.
// API: GET /o11y/api/v1/query_exemplars (o11y-metric-promql-read-query-exemplars).
func (s *O11yMetricsService) QueryExemplarsPromQL(ctx context.Context, query url.Values) (*O11yPrometheusResponse, *Response, error) {
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/query_exemplars", query)
}

// BuildInfoPromQL returns Prometheus-compatible build information.
// API: GET /o11y/api/v1/status/buildinfo (o11y-metric-promql-read-buildinfo).
func (s *O11yMetricsService) BuildInfoPromQL(ctx context.Context) (*O11yPrometheusResponse, *Response, error) {
	return s.client.doO11yPrometheus(ctx, "/o11y/api/v1/status/buildinfo", nil)
}
