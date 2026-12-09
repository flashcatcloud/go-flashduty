package main

import "testing"

func TestPluralInitialismStaysWhole(t *testing.T) {
	cases := map[string]string{
		"StatusPageURLs":        "StatusPageURLs",
		"urls":                  "URLs",
		"AlertListByIDsRequest": "AlertListByIDsRequest",
		"HTTPServer":            "HTTPServer",
	}
	for in, want := range cases {
		if got := goName(in); got != want {
			t.Errorf("goName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiagnosticsNamesSurviveAgentRetirement(t *testing.T) {
	names := methodNames("Monitors/Diagnostics", []string{"monit-read-query-data", "monit-read-query-diagnose"}, nil)
	if names["monit-read-query-data"] != "QueryData" || names["monit-read-query-diagnose"] != "QueryDiagnose" {
		t.Fatalf("supported method names changed: %v", names)
	}
}

func TestChangeNamesKeepListAlongsideWrites(t *testing.T) {
	names := methodNames("On-call/Changes", []string{"change-read-list", "change-read-info", "change-write-create", "change-write-update"}, nil)
	want := map[string]string{"change-read-list": "List", "change-read-info": "Info", "change-write-create": "Create", "change-write-update": "Update"}
	for id, name := range want {
		if names[id] != name {
			t.Fatalf("%s = %s, want %s (all: %v)", id, names[id], name, names)
		}
	}
}

func TestDashboardTagsGenerateDistinctServices(t *testing.T) {
	if got := serviceName("Monitors/Dashboards"); got != "Dashboards" {
		t.Fatalf("Monitors service = %s, the published name must not change", got)
	}
	if got := serviceName("RUM/Dashboards"); got != "RumDashboards" {
		t.Fatalf("RUM service = %s", got)
	}
}

func TestLockedNameSurvivesNewSibling(t *testing.T) {
	// Alone, the operation is named List; a sibling would shrink the shared
	// prefix and rename it LicenseList without the lock.
	locked := map[string]string{"oncall-license-read-license-list": "List"}
	names := methodNames("On-call/Licenses", []string{"oncall-license-read-license-list", "oncall-license-read-request-info"}, locked)
	if names["oncall-license-read-license-list"] != "List" || names["oncall-license-read-request-info"] != "RequestInfo" {
		t.Fatalf("names = %v", names)
	}
}

func TestNewOperationAvoidsLockedName(t *testing.T) {
	locked := map[string]string{"im-war-room-enabled-list": "List"}
	names := methodNames("On-call/IM integrations", []string{"im-war-room-enabled-list", "im-list"}, locked)
	if names["im-war-room-enabled-list"] != "List" || names["im-list"] != "ImList" {
		t.Fatalf("names = %v", names)
	}
}

func TestDedupeSuffixSkipsTakenNames(t *testing.T) {
	// im-list computes List; List and its full name ImList are locked, and so
	// is List1, so the suffix must move on to List2.
	locked := map[string]string{"im-war-room-enabled-list": "List", "im-a-list": "ImList", "im-b-list": "List1"}
	names := methodNames("On-call/IM integrations", []string{"im-a-list", "im-b-list", "im-list", "im-war-room-enabled-list"}, locked)
	if names["im-list"] != "List2" {
		t.Fatalf("names = %v", names)
	}
}
