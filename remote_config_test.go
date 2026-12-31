package flashduty

import (
	"encoding/json"
	"testing"
)

// A configuration that is read, edited and published again must say the same
// thing: a knob the server leaves out is unset, not zero, and an explicit
// enabled=false is not a missing one.
func TestRemoteConfigRoundTrip(t *testing.T) {
	for _, body := range []string{
		`{"default":{"sessionSampleRate":20},"enabled":false}`,
		`{"default":{"sessionSampleRate":0},"enabled":true}`,
	} {
		var config RemoteConfig
		if err := json.Unmarshal([]byte(body), &config); err != nil {
			t.Fatal(err)
		}
		if got, _ := json.Marshal(config); string(got) != body {
			t.Errorf("round trip = %s, want %s", got, body)
		}
	}
}
