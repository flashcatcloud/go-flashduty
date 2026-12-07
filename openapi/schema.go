package openapi

import (
	"slices"
	"strings"
)

// inliner expands a schema's $refs against the document's components.
type inliner struct{ schemas map[string]any }

// inline returns a deep copy of s with every "#/components/schemas/X" $ref
// replaced by X's (inlined) schema. Keywords beside a $ref (OpenAPI 3.1 lets a
// description sit next to one) override the target's. A reference back into a
// schema already being expanded becomes {"type":"object"} plus the keywords
// beside the reference. example, examples and x- extensions are dropped: they document
// the reference pages, not the arguments a caller sends.
func (in inliner) inline(s map[string]any) map[string]any {
	return in.expand(s, map[string]bool{})
}

// object returns an inlined body schema as one object schema: a root that is
// only an allOf of object schemas (a shared filter envelope plus the
// operation's own fields) becomes a single object holding the members'
// properties and required lists, since MCP tool inputs must be
// {"type":"object"} at the root.
func object(s map[string]any) map[string]any {
	all, ok := s["allOf"].([]any)
	if !ok || s["properties"] != nil {
		if s["type"] == nil {
			s["type"] = "object"
		}
		return s
	}
	out := map[string]any{"type": "object"}
	props := map[string]any{}
	var required []any
	for _, m := range all {
		ms, _ := m.(map[string]any)
		if ms == nil {
			continue
		}
		ms = object(ms)
		for k, v := range ms {
			switch k {
			case "properties":
				for name, sub := range v.(map[string]any) {
					props[name] = sub
				}
			case "required":
				for _, r := range v.([]any) {
					if !slices.Contains(required, r) {
						required = append(required, r)
					}
				}
			case "type":
			default:
				if _, set := out[k]; !set {
					out[k] = v
				}
			}
		}
	}
	for k, v := range s {
		if k != "allOf" {
			out[k] = v
		}
	}
	out["type"] = "object"
	out["properties"] = props
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func (in inliner) expand(s map[string]any, active map[string]bool) map[string]any {
	out := map[string]any{}
	if ref, ok := s["$ref"].(string); ok {
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		target, _ := in.schemas[name].(map[string]any)
		if active[name] || target == nil {
			out["type"] = "object"
		} else {
			active[name] = true
			out = in.expand(target, active)
			delete(active, name)
		}
	}
	for k, v := range s {
		if k == "$ref" || k == "example" || k == "examples" || strings.HasPrefix(k, "x-") {
			continue
		}
		out[k] = in.value(k, v, active)
	}
	return out
}

// value copies one keyword's value, expanding the schemas it holds.
func (in inliner) value(key string, v any, active map[string]bool) any {
	switch key {
	case "properties", "patternProperties", "$defs", "definitions":
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		out := make(map[string]any, len(m))
		for name, sub := range m {
			out[name] = in.schemaValue(sub, active)
		}
		return out
	case "enum", "const", "default", "required", "type":
		return v
	}
	switch t := v.(type) {
	case map[string]any:
		return in.expand(t, active)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = in.schemaValue(e, active)
		}
		return out
	}
	return v
}

func (in inliner) schemaValue(v any, active map[string]bool) any {
	if m, ok := v.(map[string]any); ok {
		return in.expand(m, active)
	}
	return v
}
