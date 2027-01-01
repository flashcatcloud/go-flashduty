package flashduty

import (
	"encoding/json"
	"testing"
)

// Omission preserves an existing owner, while an explicit zero removes the grant.
func TestFolderOwnerPresence(t *testing.T) {
	zero := uint64(0)
	for _, tc := range []struct {
		name    string
		request any
		want    string
	}{
		{"default on create", O11yFolderCreateRequest{Name: "Services"}, ""},
		{"team only on create", O11yFolderCreateRequest{Name: "Services", OwnerID: &zero}, "0"},
		{"preserve on update", O11yFolderUpdateRequest{FolderID: 1, Version: 2, Name: "Services"}, ""},
		{"clear on update", O11yFolderUpdateRequest{FolderID: 1, Version: 2, Name: "Services", OwnerID: &zero}, "0"},
		{"clear on transfer", O11yFolderTransferRequest{FromOwnerID: 42, OwnerID: 0, Items: []O11yFolderTransferItem{{FolderID: 1, Version: 2}}}, "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.request)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["owner_id"]); got != tc.want {
				t.Fatalf("owner_id = %q, want %q", got, tc.want)
			}
		})
	}
}
