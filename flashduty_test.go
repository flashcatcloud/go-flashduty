package flashduty

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// noopLogger keeps test output clean.
type noopLogger struct{}

func (noopLogger) Debug(string, ...any) {}
func (noopLogger) Info(string, ...any)  {}
func (noopLogger) Warn(string, ...any)  {}
func (noopLogger) Error(string, ...any) {}

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := NewClient("KEY", WithBaseURL(srv.URL), WithLogger(noopLogger{}))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewRequestBuildsPostWithAppKeyAndJSON(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))
	req, err := c.newRequest(context.Background(), http.MethodPost, "/incident/list", map[string]any{"p": 1})
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != http.MethodPost {
		t.Fatalf("method = %s", req.Method)
	}
	if got := req.URL.Query().Get("app_key"); got != "KEY" {
		t.Fatalf("app_key = %q", got)
	}
	if req.URL.Path != "/incident/list" {
		t.Fatalf("path = %s", req.URL.Path)
	}
	if ct := req.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %s", ct)
	}
	body, _ := io.ReadAll(req.Body)
	if !strings.Contains(string(body), `"p":1`) {
		t.Fatalf("body = %s", body)
	}
}

// TestOptionalObjectRequestFieldOmitsWhenUnset guards against a codegen
// regression: encoding/json's `,omitempty` never drops a bare struct value
// (only false/0/""/nil-slice/nil-map/nil-pointer count as "empty"), so an
// unset optional object request field used to always be sent as `{}`. For
// CreateSilenceRuleRequest.TimeFilter this made a recurring-only silence rule
// (TimeFilters set, TimeFilter unset) impossible: the server's binding
// validates StartTime/EndTime with `gt=0` whenever "time_filter" is present
// in the payload at all. The generator now emits `,omitzero` for optional
// struct-typed request fields, which correctly drops the zero value.
func TestOptionalObjectRequestFieldOmitsWhenUnset(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))

	req, err := c.newRequest(context.Background(), http.MethodPost, "/silence-rule/create", &CreateSilenceRuleRequest{
		RuleName: "recurring only",
		TimeFilters: []TimeFilter{
			{Start: "09:00", End: "18:00"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(req.Body)
	if strings.Contains(string(body), `"time_filter"`) {
		t.Fatalf("unset TimeFilter must be omitted from the wire, got body = %s", body)
	}
	if !strings.Contains(string(body), `"time_filters"`) {
		t.Fatalf("TimeFilters must be present, got body = %s", body)
	}

	req, err = c.newRequest(context.Background(), http.MethodPost, "/silence-rule/create", &CreateSilenceRuleRequest{
		RuleName:   "one-off only",
		TimeFilter: OnceTimeFilter{StartTime: 1000, EndTime: 2000},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(req.Body)
	if !strings.Contains(string(body), `"time_filter"`) {
		t.Fatalf("set TimeFilter must be present on the wire, got body = %s", body)
	}
}

// TestDashboardVariableOmitsUnsetVariableQuery guards the flattened-oneOf case
// of the rule above: DashboardVariable is one struct for the datasource,
// custom, and query arms, and only the query arm carries variable_query. The
// backend rejects unknown fields per arm, so a datasource variable sent with
// `"variable_query":{"kind":""}` fails the whole dashboard create, update, or
// panel preview.
func TestDashboardVariableOmitsUnsetVariableQuery(t *testing.T) {
	body, err := json.Marshal(DashboardVariable{
		Kind:           "datasource",
		Name:           "metrics_ds",
		DatasourceType: "prometheus",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `"variable_query"`) {
		t.Fatalf("unset VariableQuery must be omitted from the wire, got %s", body)
	}

	body, err = json.Marshal(DashboardVariable{
		Kind:          "query",
		Name:          "service",
		VariableQuery: DashboardVariableQuery{Kind: "prometheus", Metric: "up", Label: "job"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"variable_query":{`) {
		t.Fatalf("set VariableQuery must be present on the wire, got %s", body)
	}
}

// TestResetPostMortemContentSendsZeroExpectedRevision guards a codegen
// contract: expected_revision is a required field where 0 is a valid value
// (first write to a never-saved document, per the spec's minimum: 0), so it
// must reach the wire even when zero. The spec models it as
// type: ["integer", "null"], which the generator rewrites to a pointer — a
// nil pointer means "unset" and is omitted, while Int64(0) is sent.
func TestResetPostMortemContentSendsZeroExpectedRevision(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))

	req, err := c.newRequest(context.Background(), http.MethodPost, "/incident/post-mortem/content/reset", &ResetPostMortemContentRequest{
		PostMortemID:     "pm_x",
		Markdown:         "## impact",
		ExpectedRevision: Int64(0),
		IdempotencyKey:   "key-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(req.Body)
	if !strings.Contains(string(body), `"expected_revision":0`) {
		t.Fatalf("ExpectedRevision=Int64(0) must be sent on the wire, got body = %s", body)
	}

	req, err = c.newRequest(context.Background(), http.MethodPost, "/incident/post-mortem/content/reset", &ResetPostMortemContentRequest{
		PostMortemID:   "pm_x",
		Markdown:       "## impact",
		IdempotencyKey: "key-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(req.Body)
	if strings.Contains(string(body), `"expected_revision"`) {
		t.Fatalf("nil ExpectedRevision must be omitted from the wire, got body = %s", body)
	}
}

func TestIncidentNotificationOverridePreservesExplicitFalse(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))

	tests := []struct {
		name       string
		path       string
		body       any
		notifyPath []string
	}{
		{
			name: "create incident",
			path: "/incident/create",
			body: &CreateIncidentRequest{
				IncidentSeverity: "Critical",
				AssignedTo: CreateIncidentRequestAssignedTo{
					PersonIDs: []int64{1},
					Notify: CreateIncidentRequestAssignedToNotify{
						FollowPreference: Bool(false),
						PersonalChannels: []string{"sms"},
					},
				},
			},
			notifyPath: []string{"assigned_to", "notify"},
		},
		{
			name: "add responder",
			path: "/incident/responder/add",
			body: &AddIncidentResponderRequest{
				IncidentID: "0123456789abcdef01234567",
				PersonIDs:  []int64{1},
				Notify: AddIncidentResponderRequestNotify{
					FollowPreference: Bool(false),
					PersonalChannels: []string{"sms"},
				},
			},
			notifyPath: []string{"notify"},
		},
		{
			name: "assign incident",
			path: "/incident/assign",
			body: &AssignIncidentRequest{
				IncidentID: "0123456789abcdef01234567",
				AssignedTo: AssignedTo{
					PersonIDs: []int64{1},
					Notify: AssignedToNotify{
						FollowPreference: Bool(false),
						PersonalChannels: []string{"sms"},
					},
				},
			},
			notifyPath: []string{"assigned_to", "notify"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := c.newRequest(context.Background(), http.MethodPost, tt.path, tt.body)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatal(err)
			}

			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			notify := payload
			for _, key := range tt.notifyPath {
				value, ok := notify[key].(map[string]any)
				if !ok {
					t.Fatalf("%s is missing from request body: %s", key, body)
				}
				notify = value
			}
			follow, ok := notify["follow_preference"]
			if !ok || follow != false {
				t.Fatalf("follow_preference = %#v, present = %t, body = %s", follow, ok, body)
			}
		})
	}
}

func TestIncidentNotificationOverrideOmitsUnsetPreference(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))
	req, err := c.newRequest(context.Background(), http.MethodPost, "/incident/create", &CreateIncidentRequest{
		IncidentSeverity: "Critical",
		AssignedTo: CreateIncidentRequestAssignedTo{
			PersonIDs: []int64{1},
			Notify: CreateIncidentRequestAssignedToNotify{
				PersonalChannels: []string{"sms"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `"follow_preference"`) {
		t.Fatalf("nil FollowPreference must be omitted from the wire, got body = %s", body)
	}
}

func TestCustomFieldValuesReachTheWire(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))
	values := CustomFieldValues{"region": "cn-beijing", "impact_users": float64(42), "tags": []any{"db"}}

	tests := []struct {
		name  string
		path  string
		body  any
		field string
	}{
		{"create incident", "/incident/create", &CreateIncidentRequest{IncidentSeverity: "Critical", Fields: values}, "fields"},
		{"ack incident", "/incident/ack", &AckIncidentRequest{CustomFields: values}, "custom_fields"},
		{"resolve incident", "/incident/resolve", &ResolveIncidentRequest{CustomFields: values}, "custom_fields"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := c.newRequest(context.Background(), http.MethodPost, tt.path, tt.body)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			got, _ := payload[tt.field].(map[string]any)
			if !reflect.DeepEqual(got, map[string]any(values)) {
				t.Fatalf("%s = %#v, want %#v (body = %s)", tt.field, payload[tt.field], values, body)
			}
		})
	}
}

func TestNewRequestAppliesHookAndHeaders(t *testing.T) {
	c, _ := NewClient("KEY",
		WithRequestHeaders(map[string][]string{"X-Static": {"s"}}),
		WithRequestHook(func(r *http.Request) { r.Header.Set("X-Hook", "h") }),
		WithLogger(noopLogger{}),
	)
	req, _ := c.newRequest(context.Background(), http.MethodPost, "/x", nil)
	if req.Header.Get("X-Static") != "s" || req.Header.Get("X-Hook") != "h" {
		t.Fatalf("headers not applied: %+v", req.Header)
	}
}

func TestDoDecodesDataAndPagination(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Flashcat-Request-Id", "RID1")
		_, _ = io.WriteString(w, `{"request_id":"RID1","data":{"total":2,"has_next_page":true,"search_after_ctx":"cur","items":[{"incident_id":"i1"}]}}`)
	})
	var out struct {
		Items []struct {
			IncidentID string `json:"incident_id"`
		} `json:"items"`
	}
	resp, err := c.do(context.Background(), "/incident/list", map[string]any{}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if resp.RequestID != "RID1" || resp.Total != 2 || !resp.HasNextPage || resp.SearchAfterCtx != "cur" {
		t.Fatalf("response meta = %+v", resp)
	}
	if len(out.Items) != 1 || out.Items[0].IncidentID != "i1" {
		t.Fatalf("data not decoded: %+v", out)
	}
}

func TestDoMapsEnvelopeError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"request_id":"RID2","error":{"code":"incident_not_found","message":"nope"}}`)
	})
	_, err := c.do(context.Background(), "/incident/info", map[string]any{}, nil)
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Code != "incident_not_found" || apiErr.RequestID != "RID2" {
		t.Fatalf("expected mapped ErrorResponse, got %v", err)
	}
}

func TestDoMapsNon2xx(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = io.WriteString(w, `{"error":{"code":"internal","message":"boom"}}`)
	})
	_, err := c.do(context.Background(), "/x", map[string]any{}, nil)
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Response.StatusCode != 500 {
		t.Fatalf("expected 500 ErrorResponse, got %v", err)
	}
}

func TestDoEmptyBodySuccess(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"request_id":"RID3"}`)
	})
	resp, err := c.do(context.Background(), "/incident/ack", map[string]any{}, nil)
	if err != nil || resp.RequestID != "RID3" {
		t.Fatalf("empty-data success failed: err=%v resp=%+v", err, resp)
	}
}

func TestDoPreservesSingleLineNDJSONDownload(t *testing.T) {
	want := `{"service":"api","body":"hello"}` + "\n"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = io.WriteString(w, want)
	})
	resp, err := c.do(context.Background(), "/o11y/log/export/task/download", map[string]any{}, nil)
	if err != nil {
		t.Fatalf("single-line NDJSON download failed: %v", err)
	}
	if string(resp.Raw) != want {
		t.Fatalf("resp.Raw = %q, want %q", string(resp.Raw), want)
	}
}

func TestDoTreatsOKCodeAsSuccess(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		// Some success envelopes carry error.code "OK" rather than a null error.
		_, _ = io.WriteString(w, `{"request_id":"RID","error":{"code":"OK","message":""},"data":{"items":[{"incident_id":"i1"}]}}`)
	})
	var out struct {
		Items []struct {
			IncidentID string `json:"incident_id"`
		} `json:"items"`
	}
	resp, err := c.do(context.Background(), "/incident/list", map[string]any{}, &out)
	if err != nil {
		t.Fatalf("OK code must be treated as success, got %v", err)
	}
	if len(out.Items) != 1 || out.Items[0].IncidentID != "i1" || resp.RequestID != "RID" {
		t.Fatalf("data not decoded on OK envelope: out=%+v resp=%+v", out, resp)
	}
}

// TestDoReportsIntermediaryOnNon2xxNonJSONBody verifies that a non-JSON
// gateway timeout returns actionable diagnostics without echoing the
// untrusted response body.
func TestDoReportsIntermediaryOnNon2xxNonJSONBody(t *testing.T) {
	marker := strings.Repeat("sensitive-", 2)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
		_, _ = io.WriteString(w, `<html><body>request /incident/list?app_key=`+marker+` timed out</body></html>`)
	})
	_, err := c.do(context.Background(), "/incident/list", map[string]any{}, nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	for _, want := range []string{"HTTP 504", "intermediary", "no request id", "gateway/proxy timeout"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error message = %q, want it to contain %q", msg, want)
		}
	}
	if strings.Contains(msg, marker) || strings.Contains(msg, "incident/list") {
		t.Fatalf("error message exposed the untrusted response body: %q", msg)
	}
	if strings.Contains(msg, "malformed response") {
		t.Fatalf("error message = %q, must not use the old malformed-response wording", msg)
	}
}

// TestDoReportsIntermediaryWithRequestID covers the case where the
// intermediary (or an upstream hop before it) did forward a request id.
func TestDoReportsIntermediaryWithRequestID(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Flashcat-Request-Id", "RID-504")
		w.WriteHeader(http.StatusGatewayTimeout)
		_, _ = io.WriteString(w, "<html>timeout</html>")
	})
	_, err := c.do(context.Background(), "/incident/list", map[string]any{}, nil)
	if err == nil || !strings.Contains(err.Error(), "request id RID-504") {
		t.Fatalf("expected error to include the forwarded request id, got %v", err)
	}
}

// TestDoMapsNon2xxJSONEnvelopeUnaffectedByGatewaySplit confirms a real 504
// bearing a normal JSON error envelope is completely unaffected by the new
// non-JSON/intermediary branch: it still maps to *ErrorResponse as before.
func TestDoMapsNon2xxJSONEnvelopeUnaffectedByGatewaySplit(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Flashcat-Request-Id", "RID4")
		w.WriteHeader(http.StatusGatewayTimeout)
		_, _ = io.WriteString(w, `{"request_id":"RID4","error":{"code":"timeout","message":"upstream took too long"}}`)
	})
	_, err := c.do(context.Background(), "/incident/list", map[string]any{}, nil)
	var apiErr *ErrorResponse
	if !errors.As(err, &apiErr) || apiErr.Code != "timeout" || apiErr.Response.StatusCode != http.StatusGatewayTimeout || apiErr.RequestID != "RID4" {
		t.Fatalf("expected mapped ErrorResponse for JSON envelope, got %v", err)
	}
}

// TestDoExposesNonJSONBodyAsRaw also guards the 2xx branch against the
// non-2xx/intermediary-error split above: a non-JSON body on success must
// keep returning Response.Raw with no error, never the new gateway message.
func TestDoExposesNonJSONBodyAsRaw(t *testing.T) {
	const csv = "id,title\n1,boom\n2,bam\n"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, csv)
	})
	resp, err := c.do(context.Background(), "/insight/incident/export", map[string]any{}, nil)
	if err != nil {
		t.Fatalf("non-JSON success body must not error, got %v", err)
	}
	if string(resp.Raw) != csv {
		t.Fatalf("Response.Raw = %q, want the CSV body", resp.Raw)
	}
}

func TestDoReturnsRateLimitErrorOn429(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(429)
		_, _ = io.WriteString(w, `{"error":{"code":"rate_limited","message":"slow down"}}`)
	})
	resp, err := c.do(context.Background(), "/incident/list", map[string]any{}, nil)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("expected *RateLimitError, got %T: %v", err, err)
	}
	if rl.RetryAfter != 30*time.Second {
		t.Fatalf("RetryAfter = %s, want 30s", rl.RetryAfter)
	}
	var generic *ErrorResponse
	if !errors.As(err, &generic) || generic.Code != "rate_limited" {
		t.Fatalf("RateLimitError must unwrap to *ErrorResponse")
	}
	if resp.RateLimit.RetryAfter != 30*time.Second || resp.RateLimit.Remaining != 0 {
		t.Fatalf("Response.RateLimit not populated: %+v", resp.RateLimit)
	}
}

// lookup walks a decoded JSON body along path and reports the value at the end
// of it, plus whether every segment existed.
func lookup(payload map[string]any, path ...string) (any, bool) {
	var cur any = payload
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = obj[key]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// Fields whose zero value carries meaning are generated as pointers so the
// caller can send it. Sending the zero value must put the key on the wire.
func TestNullableRequestFieldsSendExplicitZero(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))

	tests := []struct {
		name string
		path string
		body any
		at   []string
		want any
	}{
		{
			name: "rum application update clears is_private",
			path: "/rum/application/update",
			body: &RUMApplicationUpdateRequest{ApplicationID: "app-1", IsPrivate: Bool(false)},
			at:   []string{"is_private"},
			want: false,
		},
		{
			name: "rum application update re-enables geo inference",
			path: "/rum/application/update",
			body: &RUMApplicationUpdateRequest{ApplicationID: "app-1", NoGeo: Bool(false)},
			at:   []string{"no_geo"},
			want: false,
		},
		{
			name: "rum application update re-enables ip collection",
			path: "/rum/application/update",
			body: &RUMApplicationUpdateRequest{ApplicationID: "app-1", NoIP: Bool(false)},
			at:   []string{"no_ip"},
			want: false,
		},
		{
			// A minimal alerting override is entirely zero-valued apart from
			// Enabled; the container pointer keeps an all-zero object on the
			// wire so the server replaces the stored config instead of
			// leaving it unchanged.
			name: "rum application update disables alerting",
			path: "/rum/application/update",
			body: &RUMApplicationUpdateRequest{ApplicationID: "app-1", Alerting: &RUMApplicationAlerting{Enabled: false}},
			at:   []string{"alerting", "enabled"},
			want: false,
		},
		{
			name: "rum field list selects non-facet fields",
			path: "/rum/field/list",
			body: &RUMFieldListRequest{IsFacet: Bool(false)},
			at:   []string{"is_facet"},
			want: false,
		},
		{
			name: "schedule notifies exactly at shift start",
			path: "/schedule/create",
			body: &ScheduleUpsertRequest{Notify: &ScheduleNotify{AdvanceInTime: Int64(0)}},
			at:   []string{"notify", "advance_in_time"},
			want: float64(0),
		},
		{
			name: "template update turns the feishu card table off",
			path: "/template/update",
			body: &TemplateUpdateRequest{TemplateID: "t-1", TemplateName: "t", FeishuAppCardV2TableEnabled: Bool(false)},
			at:   []string{"feishu_app_card_v2_table_enabled"},
			want: false,
		},
		{
			// Clearing a channel is an explicit empty string. It must survive
			// the encoder: dropping it would silently mean "leave as is".
			name: "template update clears a channel",
			path: "/template/update",
			body: &TemplateUpdateRequest{TemplateID: "t-1", TemplateName: "t", DingtalkApp: String("")},
			at:   []string{"dingtalk_app"},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := c.newRequest(context.Background(), http.MethodPost, tt.path, tt.body)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			got, ok := lookup(payload, tt.at...)
			if !ok {
				t.Fatalf("%s missing from request body: %s", strings.Join(tt.at, "."), body)
			}
			if got != tt.want {
				t.Fatalf("%s = %#v, want %#v, body = %s", strings.Join(tt.at, "."), got, tt.want, body)
			}
		})
	}
}

// A nil pointer must stay off the wire so the server leaves the field alone.
func TestNullableRequestFieldsOmitUnsetValues(t *testing.T) {
	c, _ := NewClient("KEY", WithBaseURL("https://api.flashcat.cloud"), WithLogger(noopLogger{}))

	tests := []struct {
		name    string
		path    string
		body    any
		absent  []string
		present []string
	}{
		{
			name:    "rum application update leaves privacy toggles alone",
			path:    "/rum/application/update",
			body:    &RUMApplicationUpdateRequest{ApplicationID: "app-1", ApplicationName: String("renamed")},
			absent:  []string{`"is_private"`, `"no_geo"`, `"no_ip"`, `"alerting"`},
			present: []string{`"application_name":"renamed"`},
		},
		{
			name:    "rum field list returns every field",
			path:    "/rum/field/list",
			body:    &RUMFieldListRequest{Scopes: []string{"session"}},
			absent:  []string{`"is_facet"`},
			present: []string{`"scopes"`},
		},
		{
			// An update that touches one channel must not carry the others:
			// on the wire, a channel that is present is a channel that gets
			// written.
			name: "template update carries only the channel it changes",
			path: "/template/update",
			body: &TemplateUpdateRequest{TemplateID: "t-1", TemplateName: "t", Feishu: String("{{ .title }}")},
			absent: []string{
				`"feishu_app_card_v2_table_enabled"`, `"description"`, `"team_id"`,
				`"email"`, `"sms"`, `"voice"`, `"dingtalk"`, `"wecom"`, `"feishu_app"`,
				`"dingtalk_app"`, `"wecom_app"`, `"slack_app"`, `"teams_app"`,
				`"telegram"`, `"slack"`, `"zoom"`,
			},
			present: []string{`"template_id":"t-1"`, `"feishu":"{{ .title }}"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := c.newRequest(context.Background(), http.MethodPost, tt.path, tt.body)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range tt.absent {
				if strings.Contains(string(body), key) {
					t.Fatalf("unset %s must be omitted from the wire, got body = %s", key, body)
				}
			}
			for _, key := range tt.present {
				if !strings.Contains(string(body), key) {
					t.Fatalf("%s missing from request body: %s", key, body)
				}
			}
		})
	}
}

// TestMappingDataWriteUploadSendsMultipart pins the hand-written upload path:
// schema_id/do_not_truncate_first ride the query string, the CSV rides a
// multipart "file" part, and the JSON envelope response is unwrapped.
func TestMappingDataWriteUploadSendsMultipart(t *testing.T) {
	const csv = "source,result\na,b\n"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		q := r.URL.Query()
		if got := q.Get("app_key"); got != "KEY" {
			t.Errorf("app_key = %q, want KEY", got)
		}
		if got := q.Get("schema_id"); got != "665f1a2b3c4d5e6f7a8b9c01" {
			t.Errorf("schema_id = %q", got)
		}
		if got := q.Get("do_not_truncate_first"); got != "TRUE" {
			t.Errorf("do_not_truncate_first = %q, want TRUE", got)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/form-data; boundary=") {
			t.Errorf("Content-Type = %q, want multipart/form-data", ct)
			return
		}
		mr, err := r.MultipartReader()
		if err != nil {
			t.Errorf("MultipartReader: %v", err)
			return
		}
		part, err := mr.NextPart()
		if err != nil {
			t.Errorf("NextPart: %v", err)
			return
		}
		if part.FormName() != "file" || part.FileName() != "data.csv" {
			t.Errorf("part = %q/%q, want file/data.csv", part.FormName(), part.FileName())
		}
		data, _ := io.ReadAll(part)
		if string(data) != csv {
			t.Errorf("file content = %q, want the CSV body", data)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"request_id":"RID-UP","data":{}}`)
	})

	resp, err := c.AlertEnrichment.MappingDataWriteUpload(context.Background(), &MappingDataUploadRequest{
		SchemaID:           "665f1a2b3c4d5e6f7a8b9c01",
		DoNotTruncateFirst: true,
		File:               strings.NewReader(csv),
		Filename:           "data.csv",
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if resp.RequestID != "RID-UP" {
		t.Fatalf("RequestID = %q, want RID-UP", resp.RequestID)
	}
}

func TestMappingDataWriteUploadRequiresFile(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("server must not be hit when the request is invalid")
	})
	if _, err := c.AlertEnrichment.MappingDataWriteUpload(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil request")
	}
	if _, err := c.AlertEnrichment.MappingDataWriteUpload(context.Background(), &MappingDataUploadRequest{SchemaID: "x"}); err == nil {
		t.Fatal("expected error for nil File")
	}
}

// TestSkillsWriteUploadSendsMultipartForm pins the hand-written skill upload:
// team_id/replace/skill_id ride as form fields beside the "file" part, and the
// typed SkillItem response is decoded from the envelope.
func TestSkillsWriteUploadSendsMultipartForm(t *testing.T) {
	const archive = "fake-zip-bytes"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := q.Get("app_key"); got != "KEY" {
			t.Errorf("app_key = %q, want KEY", got)
		}
		mr, err := r.MultipartReader()
		if err != nil {
			t.Errorf("MultipartReader: %v", err)
			return
		}
		form := map[string]string{}
		var fileName, fileBody string
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Errorf("NextPart: %v", err)
				return
			}
			data, _ := io.ReadAll(part)
			if part.FormName() == "file" {
				fileName, fileBody = part.FileName(), string(data)
			} else {
				form[part.FormName()] = string(data)
			}
		}
		if fileName != "my-skill.zip" || fileBody != archive {
			t.Errorf("file part = %q/%q", fileName, fileBody)
		}
		if form["team_id"] != "42" || form["replace"] != "true" || form["skill_id"] != "skill-1" {
			t.Errorf("form fields = %v", form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"request_id":"RID-SK","data":{"skill_id":"skill-1","skill_name":"demo"}}`)
	})

	item, resp, err := c.Skills.WriteUpload(context.Background(), &SkillUploadRequest{
		File:     strings.NewReader(archive),
		Filename: "my-skill.zip",
		TeamID:   42,
		Replace:  true,
		SkillID:  "skill-1",
	})
	if err != nil {
		t.Fatalf("skill upload: %v", err)
	}
	if resp.RequestID != "RID-SK" || item.SkillName != "demo" {
		t.Fatalf("got %+v / %+v", item, resp)
	}
}
