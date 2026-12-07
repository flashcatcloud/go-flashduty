// Package openapi is the Flashduty Open API operation table, read from the
// OpenAPI document vendored with this module (openapi.en.json, synced from
// flashduty-docs).
//
// Programs that expose the whole API generically — the Flashduty MCP server
// registers one tool per operation, the CLI generator one command per
// operation — read names, access, input schemas and request shapes from here,
// so every surface names and gates an operation the same way. Call an
// operation with [Operation.Request] and flashduty.Client.Call.
//
// The document is embedded, so only programs that import this package carry
// it.
package openapi

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
)

//go:embed openapi.en.json
var specJSON []byte

// Access says whether an operation only reads or also changes data, from the
// operation's x-flashduty-access marker.
type Access string

const (
	Read  Access = "read"
	Write Access = "write"
)

// Operation is one Open API operation.
type Operation struct {
	// Name is Group and Verb joined by "_" (incident_alert-list), the MCP tool
	// name. It is unique across the table and matches ^[a-z0-9_-]{1,64}$.
	Name string
	// Group and Verb are the CLI command path: the first path segment, and the
	// remaining segments hyphen-joined (/incident/alert/list → incident,
	// alert-list). A single-segment path uses that segment as both.
	Group, Verb string

	Method string // GET or POST
	Path   string // as in the document, with {param} placeholders
	Tag    string // first tag, e.g. "On-call/Incidents"
	Access Access

	Summary     string
	Description string // one-line description
	// Usage is the "## Usage" section of the operation's documentation page
	// (behavior, limits, paging); empty when the page has none.
	Usage string
	// Permissions lists the roles that may call the operation, as the
	// documentation page states them; empty when the page has none.
	Permissions string
	Deprecated  bool

	// Input is the JSON Schema of the arguments object: the JSON request body
	// for operations that take one, otherwise an object of the query and path
	// parameters. References are inlined, a recursive reference becomes
	// {"type":"object"}, and examples and x- extensions are dropped.
	Input json.RawMessage
	// Params are the operation's query, path and header parameters.
	Params []Param
	// RequestTypes and ResponseTypes are the media types of the request body
	// and the 200 response ("application/json", "multipart/form-data",
	// "text/csv", "application/x-ndjson", ...). RequestTypes is empty when the
	// operation takes no body.
	RequestTypes, ResponseTypes []string

	// TimeRange is the start/end time pair among the arguments, nil when there
	// is none or more than one.
	TimeRange *TimeRange
}

// Param is one query, path or header parameter.
type Param struct {
	Name     string
	In       string // query, path or header
	Required bool
}

var (
	loadOnce sync.Once
	ops      []Operation
	byName   map[string]*Operation
	errLoad  error
)

// Operations returns every operation, sorted by Name. The slice is shared;
// callers must not modify it.
func Operations() ([]Operation, error) {
	loadOnce.Do(func() { ops, byName, errLoad = load(specJSON) })
	return ops, errLoad
}

// Lookup returns the operation with the given Name.
func Lookup(name string) (*Operation, bool) {
	if _, err := Operations(); err != nil {
		return nil, false
	}
	op, ok := byName[name]
	return op, ok
}

type document struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]any `json:"schemas"`
	} `json:"components"`
}

type rawOperation struct {
	Tags        []string `json:"tags"`
	Summary     string   `json:"summary"`
	Description string   `json:"description"`
	Deprecated  bool     `json:"deprecated"`
	Access      Access   `json:"x-flashduty-access"`
	Mint        struct {
		Content string `json:"content"`
	} `json:"x-mint"`
	Parameters  []rawParam `json:"parameters"`
	RequestBody struct {
		Content map[string]struct {
			Schema map[string]any `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
	Responses map[string]struct {
		Content map[string]json.RawMessage `json:"content"`
	} `json:"responses"`
}

type rawParam struct {
	Name        string         `json:"name"`
	In          string         `json:"in"`
	Required    bool           `json:"required"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema"`
}

// required is true for a path parameter whatever the document says.
func (p rawParam) required() bool { return p.Required || p.In == "path" }

func load(data []byte) ([]Operation, map[string]*Operation, error) {
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("openapi: parsing document: %w", err)
	}
	in := inliner{schemas: doc.Components.Schemas}
	var out []Operation
	for path, item := range doc.Paths {
		for method, raw := range item {
			m := strings.ToUpper(method)
			if m != "GET" && m != "POST" {
				continue
			}
			var ro rawOperation
			if err := json.Unmarshal(raw, &ro); err != nil {
				return nil, nil, fmt.Errorf("openapi: %s %s: %w", m, path, err)
			}
			op, err := build(in, m, path, &ro)
			if err != nil {
				return nil, nil, fmt.Errorf("openapi: %s %s: %w", m, path, err)
			}
			out = append(out, op)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	idx := make(map[string]*Operation, len(out))
	for i := range out {
		if prev, dup := idx[out[i].Name]; dup {
			return nil, nil, fmt.Errorf("openapi: %s %s and %s %s share the name %s",
				prev.Method, prev.Path, out[i].Method, out[i].Path, out[i].Name)
		}
		idx[out[i].Name] = &out[i]
	}
	return out, idx, nil
}

func build(in inliner, method, path string, ro *rawOperation) (Operation, error) {
	if ro.Access != Read && ro.Access != Write {
		return Operation{}, fmt.Errorf("x-flashduty-access is %q, want read or write", ro.Access)
	}
	group, verb := CommandPath(path)
	op := Operation{
		Name:        group + "_" + verb,
		Group:       group,
		Verb:        verb,
		Method:      method,
		Path:        path,
		Access:      ro.Access,
		Summary:     ro.Summary,
		Description: ro.Description,
		Usage:       section(ro.Mint.Content, "Usage"),
		Permissions: permissions(ro.Mint.Content),
		Deprecated:  ro.Deprecated,
	}
	if len(ro.Tags) > 0 {
		op.Tag = ro.Tags[0]
	}
	op.RequestTypes = slices.Sorted(maps.Keys(ro.RequestBody.Content))
	op.ResponseTypes = slices.Sorted(maps.Keys(ro.Responses["200"].Content))

	var input map[string]any
	if body, ok := ro.RequestBody.Content["application/json"]; ok && body.Schema != nil {
		input = object(in.inline(body.Schema))
	} else {
		props := map[string]any{}
		var required []string
		for _, p := range ro.Parameters {
			if p.In != "query" && p.In != "path" {
				continue
			}
			s := in.inline(p.Schema)
			if p.Description != "" {
				s["description"] = p.Description
			}
			props[p.Name] = s
			if p.required() {
				required = append(required, p.Name)
			}
		}
		input = map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			input["required"] = required
		}
	}
	op.TimeRange = timeRangeOf(path, input)
	for _, p := range ro.Parameters {
		op.Params = append(op.Params, Param{Name: p.Name, In: p.In, Required: p.required()})
	}
	b, err := json.Marshal(input)
	if err != nil {
		return Operation{}, err
	}
	op.Input = b
	return op, nil
}

// CommandPath returns the CLI command path of an API path: the first segment,
// and the remaining segments hyphen-joined, each in kebab case
// (/alert-event/list → alert-event, list; /incident/alert/list → incident,
// alert-list; /status-page/list → status-page, list). A single-segment path
// uses that segment as both.
func CommandPath(path string) (group, verb string) {
	var segs []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			segs = append(segs, kebab(s))
		}
	}
	if len(segs) == 0 {
		return "", ""
	}
	if len(segs) == 1 {
		return segs[0], segs[0]
	}
	return segs[0], strings.Join(segs[1:], "-")
}

// section returns the body of a "## <title>" section of a Markdown page,
// trimmed; "" when the page has no such section.
func section(md, title string) string {
	head := "## " + title + "\n"
	i := strings.Index(md, head)
	if i < 0 {
		return ""
	}
	body := md[i+len(head):]
	if j := strings.Index(body, "\n## "); j >= 0 {
		body = body[:j]
	}
	return strings.TrimSpace(body)
}

// permissions returns the value cell of the "| Permissions | ... |" row of
// the page's Restrictions table, with Markdown bold removed.
func permissions(md string) string {
	for _, line := range strings.Split(section(md, "Restrictions"), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) >= 4 && strings.TrimSpace(cells[1]) == "Permissions" {
			return strings.ReplaceAll(strings.TrimSpace(cells[2]), "**", "")
		}
	}
	return ""
}

// kebab lowercases an identifier's words (kebab, snake or camelCase input)
// and joins them with '-'. It is the CLI generator's naming rule.
func kebab(s string) string {
	var words []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}) {
		words = append(words, splitCamel(part)...)
	}
	return strings.Join(words, "-")
}

func splitCamel(s string) []string {
	runes := []rune(s)
	isUpper := func(r rune) bool { return r >= 'A' && r <= 'Z' }
	isLower := func(r rune) bool { return r >= 'a' && r <= 'z' }
	var words []string
	start := 0
	for i := 1; i < len(runes); i++ {
		prev, cur := runes[i-1], runes[i]
		if (isLower(prev) && isUpper(cur)) ||
			(isUpper(prev) && isUpper(cur) && i+1 < len(runes) && isLower(runes[i+1])) {
			words = append(words, strings.ToLower(string(runes[start:i])))
			start = i
		}
	}
	return append(words, strings.ToLower(string(runes[start:])))
}
