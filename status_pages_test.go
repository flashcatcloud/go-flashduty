package flashduty

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

// A custom link carries an object-valued i18n next to its string fields.
func TestStatusPagesInfoDecodesCustomLinkI18n(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status-page/info" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"page_id":1,"name":"Status","custom_links":[{"id":"01M88WKT4EPAPEXJ3NGPSRNN08","key":"Terms","value":"https://example.com/terms","i18n":{"zh":{"key":"服务条款"},"en":{"key":"Terms","value":"https://example.com/terms"}}}]}}`))
	})

	out, _, err := client.StatusPages.Info(context.Background(), &StatusPagesInfoRequest{PageID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.CustomLinks) != 1 {
		t.Fatalf("custom_links = %#v", out.CustomLinks)
	}
	link := out.CustomLinks[0]
	if link.ID != "01M88WKT4EPAPEXJ3NGPSRNN08" || link.Key != "Terms" || link.I18n["zh"].Key != "服务条款" || link.I18n["en"].Value != "https://example.com/terms" {
		t.Errorf("link = %#v", link)
	}
}

// Page i18n entries merge on update: an empty string clears a field, an
// absent key keeps it, so "" must reach the wire.
func TestStatusPagesUpdateSendsEmptyI18nField(t *testing.T) {
	var got map[string]any
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/status-page/update" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":null}`))
	})

	_, err := client.StatusPages.Update(context.Background(), &UpdateStatusPageRequest{
		PageID: 1,
		I18n:   map[string]UpdateStatusPageRequestI18nValue{"en": {PageHeader: String("")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"page_id": float64(1),
		"i18n":    map[string]any{"en": map[string]any{"page_header": ""}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %#v\nwant   %#v", got, want)
	}
}
