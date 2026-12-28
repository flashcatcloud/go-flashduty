package main

import (
	"strings"
	"testing"
)

func TestGoTypeOfStringWithLengthAlternatives(t *testing.T) {
	g := newTestGen(nil)
	schema := map[string]any{
		"type": "string",
		"anyOf": []any{
			map[string]any{"maxLength": 0},
			map[string]any{"minLength": 2},
		},
	}
	got := g.goTypeOf(schema, "Name")
	if got != "string" {
		t.Fatalf("type = %s, want string", got)
	}
}

// newTestGen returns a Gen with every map field initialized, mirroring run()'s
// construction, so g.queue (invoked while resolving inline nullable objects)
// and g.isStructSchema (which walks g.schemas for $ref targets) don't panic
// on a nil map write/read.
func newTestGen(schemas map[string]any) *Gen {
	return &Gen{
		schemas:    schemas,
		emptyTypes: map[string]bool{},
		queued:     map[string]bool{},
		synth:      map[string]any{},
		reqGoNames: map[string]bool{},
		reqSynth:   map[string]bool{},
	}
}

// TestEmitStructPointerWrapsNullableRefField is the load-bearing proof for the
// nullable-$ref-field fix: a response-side struct field whose schema is a
// `$ref` to an object type, marked `nullable: true` (the only spelling this
// org's OpenAPI can give a struct field — see isNullable's doc comment),
// must generate as a pointer. Before the fix, isNullable ignored the boolean
// `nullable` marker entirely and goTypeOf's $ref branch never consulted
// nullability at all, so this field generated as a bare value type: decoding
// a real `null` from the API silently produced a zero-value TargetGroup{},
// indistinguishable from a legitimate all-zero-fields object.
func TestEmitStructPointerWrapsNullableRefField(t *testing.T) {
	g := newTestGen(map[string]any{
		"TargetGroup": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"kind": map[string]any{"type": "string"},
			},
		},
	})

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target": map[string]any{
				"$ref":        "#/components/schemas/TargetGroup",
				"nullable":    true,
				"description": "Resolved target. Null when it could not be resolved.",
			},
			"fallback_target": map[string]any{
				"$ref": "#/components/schemas/TargetGroup",
			},
		},
	}

	src := g.emitStruct("ResponseLike", schema)

	if !strings.Contains(src, "Target *TargetGroup") {
		t.Fatalf("nullable $ref field did not pointer-wrap; got:\n%s", src)
	}
	if !strings.Contains(src, "FallbackTarget TargetGroup") || strings.Contains(src, "FallbackTarget *TargetGroup") {
		t.Fatalf("non-nullable $ref field was unexpectedly pointer-wrapped (or missing); got:\n%s", src)
	}
}

// TestIsNullableRecognizesBothMarkerForms locks in the two nullability
// spellings this org's OpenAPI uses: the 3.1 union `type: ["T", "null"]`
// (every nullable scalar field) and the 3.0 boolean `nullable: true` (used
// for object fields, since $ref/inline-object siblings can't carry a type
// array with a meaningful non-null member naming the $ref). Before the fix,
// only the union form was recognized.
func TestIsNullableRecognizesBothMarkerForms(t *testing.T) {
	cases := map[string]map[string]any{
		"union form (scalar)":   {"type": []any{"integer", "null"}},
		"boolean form (object)": {"type": "object", "nullable": true},
	}
	for name, s := range cases {
		if !isNullable(s) {
			t.Errorf("%s: isNullable = false, want true", name)
		}
	}
	if isNullable(map[string]any{"type": "object"}) {
		t.Error("plain object schema: isNullable = true, want false")
	}
}

// TestEmitStructInlineNullableObjectPointerWraps exercises the other spelling
// a nullable struct field can take: an inline (non-$ref) object schema using
// the 3.1 `type: ["object", "null"]` union form. A struct-shaped inline
// field using this form must pointer-wrap exactly like the $ref case.
func TestEmitStructInlineNullableObjectPointerWraps(t *testing.T) {
	g := newTestGen(map[string]any{})

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target": map[string]any{
				"type": []any{"object", "null"},
				"properties": map[string]any{
					"kind": map[string]any{"type": "string"},
				},
			},
		},
	}

	src := g.emitStruct("ToolResponseLike", schema)
	if !strings.Contains(src, "Target *ToolResponseLikeTarget") {
		t.Fatalf("inline nullable object field did not pointer-wrap; got:\n%s", src)
	}
}

// TestEmitStructNullableScalarResponseFieldStaysValue guards the deliberate,
// unchanged policy for nullable *scalar* response fields (see the comment
// above the inReq-gated pointerization in emitStruct): a nullable scalar on
// the response side stays a bare value type — decoding null yields the zero
// value, which the team accepted as an acceptable ambiguity for scalars only.
// The struct fix must not broaden that policy.
func TestEmitStructNullableScalarResponseFieldStaysValue(t *testing.T) {
	g := newTestGen(map[string]any{})

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"status": map[string]any{"type": []any{"integer", "null"}},
		},
	}

	src := g.emitStruct("ScheduleItemLike", schema)
	if !strings.Contains(src, "Status int64") || strings.Contains(src, "Status *int64") {
		t.Fatalf("nullable scalar response field changed from the documented value-type policy; got:\n%s", src)
	}
}

func TestEmitStructNullableOptionalResponseFieldUsesSinglePointer(t *testing.T) {
	g := newTestGen(map[string]any{
		"TargetGroup": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"kind": map[string]any{"type": "string"},
			},
		},
	})

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target": map[string]any{
				"$ref":                         "#/components/schemas/TargetGroup",
				"nullable":                     true,
				"x-flashduty-preserve-absence": true,
			},
		},
	}

	src := g.emitStruct("ResponseLike", schema)
	if !strings.Contains(src, "Target *TargetGroup") || strings.Contains(src, "Target **TargetGroup") {
		t.Fatalf("nullable optional response field must use exactly one pointer; got:\n%s", src)
	}
}

func TestEmitStructRequiredRequestScalarDoesNotOmitZero(t *testing.T) {
	g := newTestGen(map[string]any{})
	g.reqGoNames["ResetRequest"] = true

	schema := map[string]any{
		"type":     "object",
		"required": []any{"expected_revision"},
		"properties": map[string]any{
			"expected_revision": map[string]any{
				"type":    "integer",
				"minimum": 0,
			},
		},
	}

	src := g.emitStruct("ResetRequest", schema)
	if !strings.Contains(src, `ExpectedRevision int64 `+"`"+`json:"expected_revision" toon:"expected_revision"`+"`") {
		t.Fatalf("required request scalar must keep its zero value on the wire; got:\n%s", src)
	}
}

func TestEmitStructRequiredNullableRequestScalarOmitsNil(t *testing.T) {
	g := newTestGen(map[string]any{})
	g.reqGoNames["ResetRequest"] = true

	schema := map[string]any{
		"type":     "object",
		"required": []any{"expected_revision"},
		"properties": map[string]any{
			"expected_revision": map[string]any{
				"type":    []any{"integer", "null"},
				"minimum": 0,
			},
		},
	}

	src := g.emitStruct("ResetRequest", schema)
	if !strings.Contains(src, `ExpectedRevision *int64 `+"`"+`json:"expected_revision,omitempty" toon:"expected_revision,omitempty"`+"`") {
		t.Fatalf("required nullable request scalar must distinguish nil from a present zero; got:\n%s", src)
	}
}

func TestEmitStructOptionalNullableRequestBoolPreservesFalse(t *testing.T) {
	g := newTestGen(map[string]any{})
	g.reqGoNames["NotifyRequest"] = true

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"follow_preference": map[string]any{
				"type": []any{"boolean", "null"},
			},
		},
	}

	src := g.emitStruct("NotifyRequest", schema)
	if !strings.Contains(src, `FollowPreference *bool `+"`"+`json:"follow_preference,omitempty" toon:"follow_preference,omitempty"`+"`") {
		t.Fatalf("optional nullable request bool must preserve explicit false; got:\n%s", src)
	}
}

func TestMergeAllOfKeepsRequiredRequestFields(t *testing.T) {
	g := newTestGen(map[string]any{
		"BaseRequest": map[string]any{
			"type":     "object",
			"required": []any{"base_count"},
			"properties": map[string]any{
				"base_count": map[string]any{"type": "integer"},
			},
		},
	})
	g.reqGoNames["CombinedRequest"] = true

	merged := g.mergeAllOf(map[string]any{
		"allOf": []any{
			map[string]any{"$ref": "#/components/schemas/BaseRequest"},
			map[string]any{
				"type":     "object",
				"required": []any{"label"},
				"properties": map[string]any{
					"label": map[string]any{"type": "string"},
				},
			},
		},
	})

	src := g.emitStruct("CombinedRequest", merged)
	for _, want := range []string{
		`BaseCount int64 ` + "`" + `json:"base_count" toon:"base_count"` + "`",
		`Label string ` + "`" + `json:"label" toon:"label"` + "`",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("allOf required request field missing its wire requirement %q; got:\n%s", want, src)
		}
	}
}

func TestMergeAllOfMergesObjectOneOfBranches(t *testing.T) {
	g := &Gen{schemas: map[string]any{
		"LogResult": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pattern_evidence": map[string]any{"type": "array"},
			},
		},
		"MetricResult": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"series_evidence": map[string]any{"type": "array"},
			},
		},
	}}

	merged := g.mergeAllOf(map[string]any{
		"oneOf": []any{
			map[string]any{"$ref": "#/components/schemas/LogResult"},
			map[string]any{"$ref": "#/components/schemas/MetricResult"},
		},
	})
	properties := asMap(merged["properties"])

	if properties["pattern_evidence"] == nil {
		t.Fatal("oneOf log branch field was not merged")
	}
	if properties["series_evidence"] == nil {
		t.Fatal("oneOf metric branch field was not merged")
	}
}

func TestMergeAllOfMarksOptionalOneOfProperties(t *testing.T) {
	g := &Gen{schemas: map[string]any{
		"LogResult": map[string]any{
			"type":     "object",
			"required": []any{"method", "pattern_evidence"},
			"properties": map[string]any{
				"method":           map[string]any{"type": "string"},
				"pattern_evidence": map[string]any{"type": "array"},
			},
		},
		"MetricResult": map[string]any{
			"type":     "object",
			"required": []any{"method", "series_evidence"},
			"properties": map[string]any{
				"method":          map[string]any{"type": "string"},
				"series_evidence": map[string]any{"type": "array"},
			},
		},
	}}

	merged := g.mergeAllOf(map[string]any{
		"oneOf": []any{
			map[string]any{"$ref": "#/components/schemas/LogResult"},
			map[string]any{"$ref": "#/components/schemas/MetricResult"},
		},
	})

	if optional, _ := merged["x-generator-optional-response"].(bool); !optional {
		t.Fatal("oneOf object merge did not preserve optional-response metadata")
	}
	if got := asSlice(merged["required"]); len(got) != 1 || got[0] != "method" {
		t.Fatalf("required oneOf intersection = %#v, want [method]", got)
	}
}

// TestEmitStructPreserveAbsenceRequestObjectPointerWraps pins the request-side
// x-flashduty-preserve-absence contract: an optional object the server branches
// on by presence must generate as a pointer, so an explicitly-sent all-zero
// object (e.g. disabling alerting) still serializes.
func TestEmitStructPreserveAbsenceRequestObjectPointerWraps(t *testing.T) {
	g := newTestGen(map[string]any{
		"Alerting": map[string]any{
			"type":       "object",
			"properties": map[string]any{"enabled": map[string]any{"type": "boolean"}},
		},
	})
	g.reqGoNames["UpdateRequest"] = true

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"alerting": map[string]any{
				"$ref":                         "#/components/schemas/Alerting",
				"x-flashduty-preserve-absence": true,
			},
		},
	}

	src := g.emitStruct("UpdateRequest", schema)
	if !strings.Contains(src, "Alerting *Alerting `json:\"alerting,omitempty\" toon:\"alerting,omitempty\"`") {
		t.Fatalf("preserve-absence request object must generate as a pointer; got:\n%s", src)
	}
}

// TestEmitStructOptionalFlattenedOneOfRequestFieldOmitsZero covers an optional
// request field whose $ref target is a oneOf of object arms. emitModels
// flattens that oneOf into one struct, so the field is a bare struct value and
// needs `,omitzero`: `,omitempty` never drops a struct, and the unset field
// would reach the wire as an object holding only an empty discriminator.
func TestEmitStructOptionalFlattenedOneOfRequestFieldOmitsZero(t *testing.T) {
	g := newTestGen(map[string]any{
		"PromQuery": map[string]any{
			"type":     "object",
			"required": []any{"kind"},
			"properties": map[string]any{
				"kind":   map[string]any{"type": "string"},
				"metric": map[string]any{"type": "string"},
			},
		},
		"LogsQuery": map[string]any{
			"type":     "object",
			"required": []any{"kind"},
			"properties": map[string]any{
				"kind":  map[string]any{"type": "string"},
				"field": map[string]any{"type": "string"},
			},
		},
		"VariableQuery": map[string]any{
			"oneOf": []any{
				map[string]any{"$ref": "#/components/schemas/PromQuery"},
				map[string]any{"$ref": "#/components/schemas/LogsQuery"},
			},
		},
	})
	g.reqGoNames["Variable"] = true

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"variable_query": map[string]any{"$ref": "#/components/schemas/VariableQuery"},
		},
	}

	src := g.emitStruct("Variable", schema)
	if !strings.Contains(src, "VariableQuery VariableQuery `json:\"variable_query,omitzero\"") {
		t.Fatalf("optional flattened-oneOf request field must use omitzero; got:\n%s", src)
	}
}

// TestOpClassificationPredicates pins the three-way split of non-standard
// operations: ndjson streams and non-JSON request bodies are hand-written,
// while bounded binary downloads generate ordinary raw methods.
func TestOpClassificationPredicates(t *testing.T) {
	opWithResp := func(contentType string) map[string]any {
		return map[string]any{
			"responses": map[string]any{
				"200": map[string]any{
					"content": map[string]any{contentType: map[string]any{}},
				},
			},
		}
	}

	jsonOp := opWithResp("application/json")
	if isStreamingOp(jsonOp) || isBinaryDownloadOp(jsonOp) {
		t.Error("JSON op must be neither streaming nor binary download")
	}
	ndjsonOp := opWithResp("application/x-ndjson")
	if !isStreamingOp(ndjsonOp) || isBinaryDownloadOp(ndjsonOp) {
		t.Error("ndjson op must be streaming, not binary download")
	}
	for _, ct := range []string{"application/octet-stream", "text/csv"} {
		op := opWithResp(ct)
		if isStreamingOp(op) || !isBinaryDownloadOp(op) {
			t.Errorf("%s op must be a binary download, not streaming", ct)
		}
	}

	multipartOp := map[string]any{
		"requestBody": map[string]any{
			"content": map[string]any{"multipart/form-data": map[string]any{}},
		},
	}
	if !needsHandWrittenOperation(multipartOp) {
		t.Error("multipart request body must route to a hand-written method")
	}
	jsonReqOp := map[string]any{
		"requestBody": map[string]any{
			"content": map[string]any{"application/json": map[string]any{}},
		},
	}
	if needsHandWrittenOperation(jsonReqOp) {
		t.Error("JSON request body must stay on the generated path")
	}
}

// A nullable reference spelled as a union must generate the same pointer as
// `$ref` + `nullable: true`, not the `any` of a polymorphic field.
func TestNullableUnionOfRefBecomesPointer(t *testing.T) {
	for _, key := range []string{"oneOf", "anyOf"} {
		t.Run(key, func(t *testing.T) {
			schema := map[string]any{
				"properties": map[string]any{
					"notify": map[string]any{
						key: []any{
							map[string]any{"$ref": "#/components/schemas/Notify"},
							map[string]any{"type": "null"},
						},
						"description": "Kept from the union.",
					},
					"either": map[string]any{
						key: []any{
							map[string]any{"$ref": "#/components/schemas/Notify"},
							map[string]any{"$ref": "#/components/schemas/Other"},
						},
					},
				},
			}
			g := newTestGen(map[string]any{
				"Notify": map[string]any{"type": "object", "properties": map[string]any{"by": map[string]any{"type": "string"}}},
				"Other":  map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}},
			})
			unwrapNullableUnions(schema)
			src := g.emitStruct("Parent", schema)
			if !strings.Contains(src, "Notify *Notify") {
				t.Fatalf("nullable union did not become a pointer; got:\n%s", src)
			}
			if !strings.Contains(src, "Either any") {
				t.Fatalf("a real union must stay any; got:\n%s", src)
			}
			if !strings.Contains(src, "Kept from the union.") {
				t.Fatalf("union description lost; got:\n%s", src)
			}
		})
	}
}

// A field typed differently across oneOf arms cannot be one Go type: picking an
// arm fails to decode every other arm.
func TestOneOfFieldTypedDifferentlyByArmBecomesAny(t *testing.T) {
	g := newTestGen(map[string]any{
		"Table": map[string]any{"type": "object", "properties": map[string]any{
			"sort":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"title": map[string]any{"type": "string"},
		}},
		"Bar": map[string]any{"type": "object", "properties": map[string]any{
			"sort":  map[string]any{"type": "string"},
			"title": map[string]any{"type": "string"},
		}},
	})
	merged := g.mergeAllOf(map[string]any{"oneOf": []any{
		map[string]any{"$ref": "#/components/schemas/Table"},
		map[string]any{"$ref": "#/components/schemas/Bar"},
	}})
	src := g.emitStruct("Viz", merged)
	if !strings.Contains(src, "Sort any") {
		t.Fatalf("conflicting field must be any; got:\n%s", src)
	}
	if !strings.Contains(src, "Title *string") {
		t.Fatalf("agreeing field must keep its type; got:\n%s", src)
	}
}

// An object with fixed properties keeps its struct even when
// additionalProperties types the extra keys: a map of the extras' type would
// reject a property of another type (a custom link's object-valued `i18n`
// next to string extras failed to decode as map[string]string).
func TestGoTypeOfPropertiesWinOverTypedAdditionalProperties(t *testing.T) {
	g := newTestGen(nil)
	link := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key": map[string]any{"type": "string"},
			"i18n": map[string]any{
				"type":                 "object",
				"additionalProperties": map[string]any{"type": "object", "properties": map[string]any{"key": map[string]any{"type": "string"}}},
			},
		},
		"additionalProperties": map[string]any{"type": "string"},
	}
	if got := g.goTypeOf(link, "Link"); got != "Link" {
		t.Fatalf("type = %s, want struct Link", got)
	}
	if !g.isStructSchema(link) {
		t.Fatal("isStructSchema = false, want true to match goTypeOf")
	}
	extrasOnly := map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}
	if got := g.goTypeOf(extrasOnly, "Labels"); got != "map[string]string" {
		t.Fatalf("type = %s, want map[string]string", got)
	}
}

// Named map schemas referenced via $ref (like IncidentCardFooters) must get
// `,omitzero` when nullable or marked x-flashduty-preserve-absence, so nil stays
// absent while an explicit empty map serializes as `{}` instead of being dropped
// by `,omitempty`.
func TestEmitStructNamedMapRefPreserveAbsenceUsesOmitZero(t *testing.T) {
	g := newTestGen(map[string]any{
		"FooterConfig": map[string]any{
			"type":     "object",
			"required": []any{"mode"},
			"properties": map[string]any{
				"mode":       map[string]any{"type": "string"},
				"pin_ai_sre": map[string]any{"type": "boolean", "x-flashduty-preserve-absence": true},
			},
		},
		"Footers": map[string]any{
			"type": "object",
			"additionalProperties": map[string]any{
				"$ref": "#/components/schemas/FooterConfig",
			},
		},
	})
	g.reqGoNames["TemplateUpdateLike"] = true
	g.reqGoNames["FooterConfig"] = true

	updateSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"incident_card_footers": map[string]any{
				"oneOf": []any{
					map[string]any{"$ref": "#/components/schemas/Footers"},
					map[string]any{"type": "null"},
				},
				"x-flashduty-preserve-absence": true,
			},
		},
	}
	unwrapNullableUnions(updateSchema)

	updateSrc := g.emitStruct("TemplateUpdateLike", updateSchema)
	wantMap := "IncidentCardFooters Footers `json:\"incident_card_footers,omitzero\" toon:\"incident_card_footers,omitempty\"`"
	if !strings.Contains(updateSrc, wantMap) {
		t.Fatalf("named map ref with preserve-absence must use omitzero;\nwant: %s\ngot:\n%s", wantMap, updateSrc)
	}

	cfgSrc := g.emitStruct("FooterConfig", asMap(g.schemas["FooterConfig"]))
	wantBool := "PinAISre *bool `json:\"pin_ai_sre,omitempty\" toon:\"pin_ai_sre,omitempty\"`"
	if !strings.Contains(cfgSrc, wantBool) {
		t.Fatalf("preserve-absence bool must generate as *bool;\nwant: %s\ngot:\n%s", wantBool, cfgSrc)
	}
}

func TestTypeStrMultiTypeAndSkewDuration(t *testing.T) {
	if got := typeStr(map[string]any{"type": []any{"string", "number", "boolean", "object", "array", "null"}}); got != "" {
		t.Fatalf("multi-type union typeStr = %q, want empty (any)", got)
	}
	if got := typeStr(map[string]any{"type": []any{"integer", "string", "null"}}); got != "integer" {
		t.Fatalf("integer|string union typeStr = %q, want integer", got)
	}
	if got := timestampType("Timestamp skew relative to receive time in nanoseconds."); got != "" {
		t.Fatalf("skew duration timestampType = %q, want empty (int64)", got)
	}
	g := newTestGen(nil)
	gotMap := g.goTypeOf(map[string]any{
		"type":                 "object",
		"additionalProperties": map[string]any{"type": []any{"boolean", "null"}},
	}, "Formats")
	if gotMap != "map[string]*bool" {
		t.Fatalf("nullable boolean map = %q, want map[string]*bool", gotMap)
	}
}
