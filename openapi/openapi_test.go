package openapi

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func mustLookup(t *testing.T, name string) *Operation {
	t.Helper()
	op, ok := Lookup(name)
	if !ok {
		t.Fatalf("operation %s not found", name)
	}
	return op
}

func TestOperationsTable(t *testing.T) {
	ops, err := Operations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) < 400 {
		t.Fatalf("got %d operations, want the whole document (400+)", len(ops))
	}
	nameRE := regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
	for _, op := range ops {
		if !nameRE.MatchString(op.Name) {
			t.Errorf("%s %s: name %q is not a valid tool name", op.Method, op.Path, op.Name)
		}
		if op.Access != Read && op.Access != Write {
			t.Errorf("%s: access %q", op.Name, op.Access)
		}
		if op.Summary == "" || op.Tag == "" {
			t.Errorf("%s: missing summary or tag", op.Name)
		}
		var schema map[string]any
		if err := json.Unmarshal(op.Input, &schema); err != nil {
			t.Fatalf("%s: input schema: %v", op.Name, err)
		}
		if !hasType(schema, "object") {
			t.Errorf("%s: input schema is not an object: %s", op.Name, op.Input)
		}
		for _, bad := range []string{`"$ref"`, `"example"`, `"x-`} {
			if bytes.Contains(op.Input, []byte(bad)) {
				t.Errorf("%s: input schema still holds %s", op.Name, bad)
			}
		}
	}
}

func TestCommandPath(t *testing.T) {
	for _, tc := range []struct{ path, group, verb string }{
		{"/incident/list", "incident", "list"},
		{"/incident/alert/list", "incident", "alert-list"},
		{"/alert-event/list", "alert-event", "list"},
		{"/status-page/change/active/list", "status-page", "change-active-list"},
		{"/insight/channel", "insight", "channel"},
		{"/monit/prometheus/api/v1/label/{label_name}/values", "monit", "prometheus-api-v1-label-label-name-values"},
		{"/safari/a2aAgent/list", "safari", "a2a-agent-list"},
	} {
		g, v := CommandPath(tc.path)
		if g != tc.group || v != tc.verb {
			t.Errorf("CommandPath(%q) = %q, %q; want %q, %q", tc.path, g, v, tc.group, tc.verb)
		}
	}
}

func TestOperationFields(t *testing.T) {
	op := mustLookup(t, "incident_list")
	if op.Method != "POST" || op.Path != "/incident/list" || op.Access != Read {
		t.Fatalf("incident_list = %s %s %s", op.Method, op.Path, op.Access)
	}
	if !strings.Contains(op.Usage, "31 days") || strings.Contains(op.Usage, "Rate limits") {
		t.Errorf("usage should be the Usage section only:\n%s", op.Usage)
	}
	if !strings.Contains(op.Permissions, "Incidents Read") || strings.Contains(op.Permissions, "**") {
		t.Errorf("permissions = %q", op.Permissions)
	}
	if got := mustLookup(t, "incident_ack").Access; got != Write {
		t.Errorf("incident_ack access = %s, want write", got)
	}
	exp := mustLookup(t, "rum_issue-export")
	if len(exp.ResponseTypes) != 1 || exp.ResponseTypes[0] != "text/csv" {
		t.Errorf("rum_issue-export response types = %v", exp.ResponseTypes)
	}
}

func TestTimeRange(t *testing.T) {
	for _, tc := range []struct {
		name string
		want *TimeRange
	}{
		{"incident_list", &TimeRange{Start: "start_time", End: "end_time"}},
		{"schedule_list", &TimeRange{Start: "start", End: "end"}},
		{"monit_dashboard-panel-run", &TimeRange{Container: "time", Start: "from_ms", End: "to_ms", Millis: true}},
		{"safari_automation-run-list", &TimeRange{Start: "started_after_ms", End: "started_before_ms", Millis: true}},
		{"status-page_change-list", &TimeRange{Start: "start_at_seconds", End: "end_at_seconds"}},
		{"incident_post-mortem-list", &TimeRange{Start: "created_at_start_seconds", End: "created_at_end_seconds"}},
		// create/update time pairs are stored schedules, not a read window.
		{"channel_silence-rule-create", nil},
		{"incident_ack", nil},
	} {
		op, ok := Lookup(tc.name)
		if !ok {
			t.Errorf("%s not found", tc.name)
			continue
		}
		got := op.TimeRange
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("%s time range = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestInlineCycle(t *testing.T) {
	in := inliner{schemas: map[string]any{
		"Node": map[string]any{
			"type":    "object",
			"example": map[string]any{},
			"properties": map[string]any{
				"name":     map[string]any{"type": "string", "x-order": 1},
				"children": map[string]any{"type": "array", "items": map[string]any{"$ref": "#/components/schemas/Node", "description": "child"}},
			},
		},
	}}
	got, _ := json.Marshal(in.inline(map[string]any{"$ref": "#/components/schemas/Node", "description": "root"}))
	want := `{"description":"root","properties":{"children":{"items":{"description":"child","type":"object"},"type":"array"},"name":{"type":"string"}},"type":"object"}`
	if string(got) != want {
		t.Errorf("inline =\n%s\nwant\n%s", got, want)
	}
}

func decodeArgs(t *testing.T, s string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRequest(t *testing.T) {
	// A person ID past 2^53 must reach the body digit for digit.
	path, body, err := mustLookup(t, "incident_list").Request(decodeArgs(t, `{"responder_ids":[8921679968532889],"p":1}`))
	if err != nil || path != "/incident/list" || string(body) != `{"p":1,"responder_ids":[8921679968532889]}` {
		t.Errorf("POST = %q %s %v", path, body, err)
	}
	if _, body, _ := mustLookup(t, "incident_list").Request(nil); string(body) != `{}` {
		t.Errorf("empty POST body = %s, want {}", body)
	}

	sub := mustLookup(t, "status-page_subscriber-list")
	path, body, err = sub.Request(decodeArgs(t, `{"page_id":8921679968532889,"component_ids":"a,b","p":2}`))
	if err != nil || body != nil || path != "/status-page/subscriber/list?component_ids=a%2Cb&p=2&page_id=8921679968532889" {
		t.Errorf("GET = %q %s %v", path, body, err)
	}
	if _, _, err := sub.Request(decodeArgs(t, `{"component_ids":"a"}`)); err == nil || !strings.Contains(err.Error(), "page_id") {
		t.Errorf("missing required page_id: err = %v", err)
	}
	if _, _, err := sub.Request(decodeArgs(t, `{"page_id":1,"bogus":1}`)); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("unknown GET parameter: err = %v", err)
	}
	if _, _, err := sub.Request(decodeArgs(t, `{"page_id":[1]}`)); err == nil {
		t.Error("array query value: want error")
	}
}

func TestRequestRejectsMultipart(t *testing.T) {
	if _, _, err := mustLookup(t, "safari_skill-upload").Request(map[string]any{"x": 1}); err == nil || !strings.Contains(err.Error(), "multipart") {
		t.Errorf("multipart upload: err = %v", err)
	}
}
