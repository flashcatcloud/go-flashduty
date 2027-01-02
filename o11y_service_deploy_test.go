package flashduty

import (
	"encoding/json"
	"testing"
)

func TestServiceInfoRegressionBaseline(t *testing.T) {
	const payload = `{
		"version":{"deploys":[{"service_version":"v3","previous_version":"v2","env":"prod"}]},
		"health":{
			"insights":[{"kind":"alerts_firing","firing_count":1}],
			"diagnostics":[{"kind":"deploy_regression","service_version":"v3","baseline_version":"v1",
				"baseline_share":0.9,"comparison_mode":"overlap","env":"prod","current":800,"previous":50}]
		}
	}`
	var got O11yServiceInfoResponse
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Version.Deploys) != 1 || got.Version.Deploys[0].PreviousVersion != "v2" {
		t.Fatalf("unexpected timeline: %+v", got.Version.Deploys)
	}
	if len(got.Health.Diagnostics) != 1 || len(got.Health.Insights) != 1 {
		t.Fatalf("unexpected health: %+v", got.Health)
	}
	d := got.Health.Diagnostics[0]
	if d.ServiceVersion != "v3" || d.BaselineVersion == nil || *d.BaselineVersion != "v1" ||
		d.BaselineShare == nil || *d.BaselineShare != 0.9 || d.Env == nil || *d.Env != "prod" ||
		d.ComparisonMode == nil || *d.ComparisonMode != "overlap" || d.Current != 800 || d.Previous != 50 {
		t.Fatalf("unexpected regression: %+v", d)
	}
	i := got.Health.Insights[0]
	if i.Env != nil || i.BaselineVersion != nil || i.BaselineShare != nil || i.ComparisonMode != nil {
		t.Fatalf("unexpected deployment fields on alert insight: %+v", i)
	}
}
