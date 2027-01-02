package flashduty

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestServiceAlertAttribution(t *testing.T) {
	const payload = `{
 "firing_count":1,"highest_severity":"Warning","related_only_count":1,
 "ambiguous_jobs":["worker"],"items":[
   {"severity":"Warning"},
   {"severity":"Critical","related_only_reasons":["namespace","environment"]}
 ]}`
	var details O11yServiceInfoAlerts
	var summary O11yAlertServiceAlertCount
	var alerts O11yServiceAlerts
	for _, out := range []any{&details, &summary, &alerts} {
		if err := json.Unmarshal([]byte(payload), out); err != nil {
			t.Fatal(err)
		}
	}
	if summary.FiringCount != 1 || summary.HighestSeverity != "Warning" || summary.RelatedOnlyCount != 1 ||
		!slices.Equal(summary.AmbiguousJobs, []string{"worker"}) {
		t.Fatalf("unexpected alert summary: %+v", summary)
	}
	if alerts.RelatedOnlyCount != summary.RelatedOnlyCount || details.RelatedOnlyCount != summary.RelatedOnlyCount ||
		!slices.Equal(alerts.AmbiguousJobs, summary.AmbiguousJobs) || !slices.Equal(details.AmbiguousJobs, summary.AmbiguousJobs) {
		t.Fatalf("inconsistent alert attribution: %+v %+v", alerts, details)
	}
	if len(details.Items) != 2 || len(details.Items[0].RelatedOnlyReasons) != 0 ||
		!slices.Equal(details.Items[1].RelatedOnlyReasons, []string{"namespace", "environment"}) {
		t.Fatalf("unexpected service alert details: %+v", details.Items)
	}
}

func TestServiceInfoNamespacePresence(t *testing.T) {
	empty, named := "", "shop"
	for _, ns := range []*string{nil, &empty, &named} {
		req := O11yServiceInfoRequest{ServiceName: "checkout", ServiceNamespace: ns}
		if ns != nil {
			req.Mode = "overview"
		}
		data, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatal(err)
		}
		got, present := body["service_namespace"]
		if present != (ns != nil) || (ns != nil && got != *ns) {
			t.Errorf("service_namespace not preserved: %s", data)
		}
	}
}
