package flashduty

import (
	"encoding/json"
	"testing"
)

func TestServiceEntryFilters(t *testing.T) {
	for _, input := range []string{
		`{}`,
		`{"operation_kind":"server"}`,
		`{"operation_kind":"consumer","operation":"process"}`,
		`{"operation_kind":null,"operation":""}`,
	} {
		for _, dst := range []any{&O11yAlertServiceConfig{}, &O11ySLOServiceSource{}} {
			var want, got map[string]any
			if err := json.Unmarshal([]byte(input), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(input), dst); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(dst)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"operation_kind", "operation"} {
				if v, ok := got[key]; v != want[key] || ok != (want[key] != nil) {
					t.Errorf("%T %s: unexpected %s in %s", dst, input, key, data)
				}
			}
		}
	}
}
