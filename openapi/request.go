package openapi

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Request turns an arguments object into the path and JSON body to send with
// flashduty.Client.Call. Path parameters are substituted into the path and
// query parameters go to the query string; the remaining arguments are the
// JSON body ({} when none remain), which a GET operation does not take.
// Header parameters (one optional X-DSID today) and operations whose body is
// not JSON (multipart uploads) are not supported and return an error.
//
// Decode args with json.Decoder.UseNumber so 64-bit IDs reach the API
// unrounded: a json.Number is sent as written.
func (o *Operation) Request(args map[string]any) (path string, body json.RawMessage, err error) {
	if len(o.RequestTypes) > 0 && !slices.Contains(o.RequestTypes, "application/json") {
		return "", nil, fmt.Errorf("%s takes a %s body, which Request does not build", o.Name, strings.Join(o.RequestTypes, " or "))
	}
	rest := make(map[string]any, len(args))
	for k, v := range args {
		rest[k] = v
	}
	path = o.Path
	query := url.Values{}
	for _, p := range o.Params {
		v, ok := rest[p.Name]
		if !ok || v == nil {
			if p.Required {
				return "", nil, fmt.Errorf("missing required parameter %q", p.Name)
			}
			continue
		}
		s, err := scalar(v)
		if err != nil {
			return "", nil, fmt.Errorf("parameter %q: %w", p.Name, err)
		}
		switch p.In {
		case "path":
			path = strings.ReplaceAll(path, "{"+p.Name+"}", url.PathEscape(s))
		case "query":
			query.Set(p.Name, s)
		default:
			return "", nil, fmt.Errorf("parameter %q is sent in the %s, which Request does not support", p.Name, p.In)
		}
		delete(rest, p.Name)
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	if o.Method == "GET" {
		if len(rest) > 0 {
			names := make([]string, 0, len(rest))
			for k := range rest {
				names = append(names, k)
			}
			sort.Strings(names)
			return "", nil, fmt.Errorf("unknown parameters: %s", strings.Join(names, ", "))
		}
		return path, nil, nil
	}
	body, err = json.Marshal(rest)
	if err != nil {
		return "", nil, err
	}
	return path, body, nil
}

// scalar renders a parameter value for a URL.
func scalar(v any) (string, error) {
	switch t := v.(type) {
	case string:
		return t, nil
	case json.Number:
		return t.String(), nil
	case bool:
		return strconv.FormatBool(t), nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	case int:
		return strconv.Itoa(t), nil
	case int64:
		return strconv.FormatInt(t, 10), nil
	}
	return "", fmt.Errorf("want a string, number or boolean, got %T", v)
}
