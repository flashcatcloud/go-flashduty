package flashduty

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestNotificationTemplatesUpdateIncidentCardFootersWireFormat verifies the exact
// JSON request bytes sent over HTTP for /template/update:
//   - nil map omits incident_card_footers (untouched on PATCH)
//   - non-nil empty map serializes literal {} (clear all channels)
//   - explicit false values for pin_ai_sre and keep_latest_activity are serialized
//   - nil bool pointers are omitted
func TestNotificationTemplatesUpdateIncidentCardFootersWireFormat(t *testing.T) {
	cases := []struct {
		name     string
		req      *TemplateUpdateRequest
		wantJSON string
	}{
		{
			name: "nil map omitted",
			req: &TemplateUpdateRequest{
				TemplateID:   "6605a1b2c3d4e5f6a7b8c9d0",
				TemplateName: "Prod",
			},
			wantJSON: `{"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
		{
			name: "empty non-nil map sends literal empty object",
			req: &TemplateUpdateRequest{
				TemplateID:          "6605a1b2c3d4e5f6a7b8c9d0",
				TemplateName:        "Prod",
				IncidentCardFooters: IncidentCardFooters{},
			},
			wantJSON: `{"incident_card_footers":{},"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
		{
			name: "explicit false booleans serialized",
			req: &TemplateUpdateRequest{
				TemplateID:   "6605a1b2c3d4e5f6a7b8c9d0",
				TemplateName: "Prod",
				IncidentCardFooters: IncidentCardFooters{
					"feishu_app": {
						Mode:               "pinned_comment",
						PinAISre:           Bool(false),
						PinCommentTypeIDs:  []string{"6605a1b2c3d4e5f6a7b8c9d1"},
						KeepLatestActivity: Bool(false),
					},
					"slack_app": {
						Mode: "hidden",
					},
				},
			},
			wantJSON: `{"incident_card_footers":{"feishu_app":{"keep_latest_activity":false,"mode":"pinned_comment","pin_ai_sre":false,"pin_comment_type_ids":["6605a1b2c3d4e5f6a7b8c9d1"]},"slack_app":{"mode":"hidden"}},"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBody string
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/template/update" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				b, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				gotBody = strings.TrimSpace(string(b))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"data":{}}`))
			})

			if _, err := client.NotificationTemplates.WriteUpdate(context.Background(), tc.req); err != nil {
				t.Fatal(err)
			}
			if gotBody != tc.wantJSON {
				t.Errorf("wire JSON = %s\nwant      = %s", gotBody, tc.wantJSON)
			}
		})
	}
}

func TestNotificationTemplatesCreateIncidentCardFootersWireFormat(t *testing.T) {
	var gotBody string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/template/create" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		gotBody = strings.TrimSpace(string(b))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod"}}`))
	})

	_, _, err := client.NotificationTemplates.WriteCreate(context.Background(), &TemplateCreateRequest{
		TemplateName: "Prod",
		IncidentCardFooters: IncidentCardFooters{
			"zoom_app": {
				Mode:               "pinned_comment",
				PinAISre:           Bool(false),
				KeepLatestActivity: Bool(true),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"incident_card_footers":{"zoom_app":{"keep_latest_activity":true,"mode":"pinned_comment","pin_ai_sre":false}},"template_name":"Prod"}`
	if gotBody != want {
		t.Errorf("wire JSON = %s\nwant      = %s", gotBody, want)
	}
}

func TestNotificationTemplatesPreviewIncidentCardFootersAndElements(t *testing.T) {
	var gotBody string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/template/preview" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		gotBody = strings.TrimSpace(string(b))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"success":true,"content":"body","message":"","size_bytes":4,"size_limit_bytes":30720,"card":{"title":"Incident","elements":[{"type":"template"},{"type":"footer_pinned","label":"AI SRE","content":"Root cause identified"},{"type":"divider"},{"type":"footer_note","content":"Alice acknowledged"}]}}}`))
	})

	out, _, err := client.NotificationTemplates.ReadPreview(context.Background(), &PreviewTemplateRequest{
		Type:         "feishu_app",
		PreviewStage: "normal_comment",
		IncidentCardFooters: IncidentCardFooters{
			"feishu_app": {
				Mode:               "pinned_comment",
				PinAISre:           Bool(false),
				KeepLatestActivity: Bool(false),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"incident_card_footers":{"feishu_app":{"keep_latest_activity":false,"mode":"pinned_comment","pin_ai_sre":false}},"preview_stage":"normal_comment","type":"feishu_app"}`
	if gotBody != want {
		t.Errorf("wire JSON = %s\nwant      = %s", gotBody, want)
	}
	if out.Card.Title != "Incident" || len(out.Card.Elements) != 4 {
		t.Fatalf("card = %#v", out.Card)
	}
	if got := out.Card.Elements[1]; got.Type != "footer_pinned" || got.Label != "AI SRE" || got.Content != "Root cause identified" {
		t.Errorf("footer_pinned element = %#v", got)
	}
	if got := out.Card.Elements[3]; got.Type != "footer_note" || got.Content != "Alice acknowledged" {
		t.Errorf("footer_note element = %#v", got)
	}
}

func TestNotificationTemplatesInfoDecodesIncidentCardFootersFalseBooleans(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/template/info" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"template_id":"6605a1b2c3d4e5f6a7b8c9d0","template_name":"Prod","incident_card_footers":{"feishu_app":{"mode":"pinned_comment","pin_ai_sre":false,"pin_comment_type_ids":["6605a1b2c3d4e5f6a7b8c9d1"],"keep_latest_activity":false}}}}`))
	})

	item, _, err := client.NotificationTemplates.ReadInfo(context.Background(), &TemplateIDRequest{
		TemplateID: "6605a1b2c3d4e5f6a7b8c9d0",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg, ok := item.IncidentCardFooters["feishu_app"]
	if !ok {
		t.Fatalf("missing feishu_app footer config: %#v", item.IncidentCardFooters)
	}
	if cfg.Mode != "pinned_comment" {
		t.Errorf("mode = %q, want pinned_comment", cfg.Mode)
	}
	if cfg.PinAISre == nil || *cfg.PinAISre {
		t.Errorf("PinAISre = %v, want non-nil false", cfg.PinAISre)
	}
	if cfg.KeepLatestActivity == nil || *cfg.KeepLatestActivity {
		t.Errorf("KeepLatestActivity = %v, want non-nil false", cfg.KeepLatestActivity)
	}
	if len(cfg.PinCommentTypeIDs) != 1 || cfg.PinCommentTypeIDs[0] != "6605a1b2c3d4e5f6a7b8c9d1" {
		t.Errorf("PinCommentTypeIDs = %#v", cfg.PinCommentTypeIDs)
	}
}
