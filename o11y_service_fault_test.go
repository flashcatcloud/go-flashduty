package flashduty

import (
	"encoding/json"
	"testing"
)

func TestServiceFaultCoverage(t *testing.T) {
	var series O11yServiceREDSeries
	if err := json.Unmarshal([]byte(`{"server_fault_rate":[0,null,0.25],"error_rate":[1,null,0]}`), &series); err != nil {
		t.Fatal(err)
	}
	if len(series.ErrorRate) != 3 || series.ErrorRate[1] != nil || series.ErrorRate[2] == nil || *series.ErrorRate[2] != 0 {
		t.Fatalf("unexpected span error series: %v", series.ErrorRate)
	}
	vals := series.ServerFaultRate
	if len(vals) != 3 || vals[0] == nil || *vals[0] != 0 || vals[1] != nil || vals[2] == nil || *vals[2] != 0.25 {
		t.Fatalf("unexpected server fault series: %v", vals)
	}
	var groups []O11yTraceREDGroup
	if err := json.Unmarshal([]byte(`[{"error_rate":1,"fault_classification":"complete","server_fault_rate":0},{"error_rate":1,"fault_classification":"partial"}]`), &groups); err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[0].ServerFaultRate == nil || *groups[0].ServerFaultRate != 0 || groups[1].ServerFaultRate != nil {
		t.Fatalf("unexpected server fault rates: %+v", groups)
	}
}
