package flashduty

// AutomationRuleUpdateRequest updates mutable fields on an Automation rule.
// Pointer fields preserve partial-update semantics: nil means leave unchanged,
// while a non-nil zero value is sent to the API.
type AutomationRuleUpdateRequest struct {
	// Target rule ID.
	RuleID string `json:"rule_id,omitempty" toon:"rule_id,omitempty"`
	// New rule name.
	Name *string `json:"name,omitempty" toon:"name,omitempty"`
	// Whether the rule is enabled.
	Enabled *bool `json:"enabled,omitempty" toon:"enabled,omitempty"`
	// Run cadence. Supports 4 fields (`hour day month weekday`, minute defaults to 0) and 5 fields (`minute hour day month weekday`).
	CronExpr *string `json:"cron_expr,omitempty" toon:"cron_expr,omitempty"`
	// IANA timezone `cron_expr` is evaluated in. The server must be able to load
	// the name; an invalid value is rejected. Nil leaves the stored timezone
	// unchanged, including a legacy empty string. An explicit empty string is
	// stored as UTC, not reset to the account default.
	Timezone *string `json:"timezone,omitempty" toon:"timezone,omitempty"`
	// Whether the schedule trigger is enabled.
	ScheduleTriggerEnabled *bool `json:"schedule_trigger_enabled,omitempty" toon:"schedule_trigger_enabled,omitempty"`
	// New task prompt.
	Prompt *string `json:"prompt,omitempty" toon:"prompt,omitempty"`
	// New model for every run: lite, pro or max. A pointer to "" restores the
	// deployment default; nil keeps the current model.
	Model *string `json:"model,omitempty" toon:"model,omitempty"`
	// Runtime environment kind. Omit or send an empty value for automatic selection.
	EnvironmentKind *string `json:"environment_kind,omitempty" toon:"environment_kind,omitempty"`
	// BYOC Runner ID.
	EnvironmentID *string `json:"environment_id,omitempty" toon:"environment_id,omitempty"`
	// Whether the HTTP POST trigger is enabled. Sending true creates one when missing.
	HTTPPostTriggerEnabled *bool `json:"http_post_trigger_enabled,omitempty" toon:"http_post_trigger_enabled,omitempty"`
	// Whether to rotate the HTTP POST trigger token. The new token is returned only in this response.
	RotateHTTPPostTriggerToken bool `json:"rotate_http_post_trigger_token,omitempty" toon:"rotate_http_post_trigger_token,omitempty"`
	// Whether the on-call incident trigger is enabled. Sending true creates it when missing and channel IDs are provided.
	OncallIncidentTriggerEnabled *bool `json:"oncall_incident_trigger_enabled,omitempty" toon:"oncall_incident_trigger_enabled,omitempty"`
	// On-call channel IDs whose new incidents can trigger this rule.
	OncallIncidentChannelIDs *[]int64 `json:"oncall_incident_channel_ids,omitempty" toon:"oncall_incident_channel_ids,omitempty"`
	// Incident conditions of the on-call incident trigger: groups are OR'ed and
	// conditions in a group are AND'ed. Nil leaves them unchanged; a pointer to
	// an empty slice clears them, so every incident in the channels matches.
	OncallIncidentFilters *[][]AutomationIncidentFilterCondition `json:"oncall_incident_filters,omitempty" toon:"oncall_incident_filters,omitempty"`
	// Whether the AI SRE war room trigger is enabled. Sending true creates it when missing and channel IDs are provided.
	WarRoomTriggerEnabled *bool `json:"war_room_trigger_enabled,omitempty" toon:"war_room_trigger_enabled,omitempty"`
	// Channel (collaboration space) IDs whose new AI SRE war rooms can trigger this rule.
	WarRoomChannelIDs *[]int64 `json:"war_room_channel_ids,omitempty" toon:"war_room_channel_ids,omitempty"`
	// Incident conditions of the war room trigger, in the same form as
	// OncallIncidentFilters. Nil leaves them unchanged; a pointer to an empty
	// slice clears them.
	WarRoomFilters *[][]AutomationIncidentFilterCondition `json:"war_room_filters,omitempty" toon:"war_room_filters,omitempty"`
}
