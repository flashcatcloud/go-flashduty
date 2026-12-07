package openapi

import "strings"

// TimeRange is a request's start/end time pair: two Unix timestamps of one
// unit whose names differ only in a start/end word (start_time/end_time,
// from_ms/to_ms, started_after_ms/started_before_ms).
type TimeRange struct {
	// Container is the top-level object property holding the pair ("time",
	// "execution"); "" when the pair is top-level.
	Container  string
	Start, End string // property names
	Millis     bool   // Unix milliseconds rather than seconds
}

// rangeEnd maps a start-of-window name word to its end-of-window counterpart.
var rangeEnd = map[string]string{"start": "end", "from": "to", "after": "before"}

// timeRangeOf finds the one start/end pair of an operation's (inlined) body
// schema, among its top-level properties or the properties of one top-level
// object property. It returns nil when there is no pair or more than one (no
// basis to pick), and for create and update operations, whose time pairs are
// stored schedules (silence windows, maintenance slots) rather than a window
// to read over.
func timeRangeOf(path string, body map[string]any) *TimeRange {
	if strings.HasSuffix(path, "/create") || strings.HasSuffix(path, "/update") {
		return nil
	}
	top := properties(body)
	found := pairs(top)
	for name, v := range top {
		child, _ := v.(map[string]any)
		if child == nil || !hasType(child, "object") {
			continue
		}
		for _, r := range pairs(properties(child)) {
			r.Container = name
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		return nil
	}
	return &found[0]
}

// pairs returns the start/end timestamp pairs among sibling properties.
func pairs(props map[string]any) []TimeRange {
	unit := map[string]string{}
	for name, v := range props {
		s, _ := v.(map[string]any)
		if s == nil || !hasType(s, "integer") {
			continue
		}
		desc, _ := s["description"].(string)
		switch {
		case isUnixSeconds(name, desc):
			unit[name] = "s"
		case isUnixMillis(desc):
			unit[name] = "ms"
		}
	}
	var out []TimeRange
	for name, u := range unit {
		if end := endName(name); end != "" && unit[end] == u {
			out = append(out, TimeRange{Start: name, End: end, Millis: u == "ms"})
		}
	}
	return out
}

// isUnixSeconds reports whether an integer property is a Unix-seconds
// timestamp: its description says Unix/epoch seconds, or its name is start or
// end, or *_at_*_seconds.
func isUnixSeconds(name, desc string) bool {
	d := strings.ToLower(desc)
	if strings.Contains(d, "millisecond") {
		return false
	}
	if (strings.Contains(d, "unix") || strings.Contains(d, "epoch")) && strings.Contains(d, "second") {
		return true
	}
	n := strings.ToLower(name)
	if n == "start" || n == "end" {
		return true
	}
	return strings.HasSuffix(n, "_seconds") && strings.Contains(n, "_at_")
}

// isUnixMillis reports whether an integer property is a Unix-milliseconds
// timestamp. A millisecond duration ("bucket width in milliseconds") names no
// unix/epoch/timestamp and is excluded.
func isUnixMillis(desc string) bool {
	d := strings.ToLower(desc)
	return strings.Contains(d, "millisecond") &&
		(strings.Contains(d, "unix") || strings.Contains(d, "epoch") || strings.Contains(d, "timestamp"))
}

// endName is the end-of-window counterpart of a start-of-window property name,
// or "" when the name has no start word.
func endName(name string) string {
	words := strings.Split(name, "_")
	for i, w := range words {
		if e, ok := rangeEnd[w]; ok {
			words[i] = e
			return strings.Join(words, "_")
		}
	}
	return ""
}

// properties returns a schema's properties, merged over its allOf members.
func properties(s map[string]any) map[string]any {
	out := map[string]any{}
	if all, ok := s["allOf"].([]any); ok {
		for _, m := range all {
			if ms, ok := m.(map[string]any); ok {
				for k, v := range properties(ms) {
					out[k] = v
				}
			}
		}
	}
	if props, ok := s["properties"].(map[string]any); ok {
		for k, v := range props {
			out[k] = v
		}
	}
	return out
}

// hasType reports whether a schema's type is, or includes, t.
func hasType(s map[string]any, t string) bool {
	switch v := s["type"].(type) {
	case string:
		return v == t
	case []any:
		for _, e := range v {
			if e == t {
				return true
			}
		}
	}
	return t == "object" && s["properties"] != nil
}
