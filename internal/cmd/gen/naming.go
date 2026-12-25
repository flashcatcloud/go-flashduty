package main

import (
	"strings"
)

// initialisms are tokens forced to a canonical capitalization in Go identifiers.
var initialisms = map[string]string{
	"id": "ID", "ids": "IDs", "api": "API", "url": "URL", "urls": "URLs", "uri": "URI",
	"http": "HTTP", "https": "HTTPS", "json": "JSON", "html": "HTML",
	"sls": "SLS", "csv": "CSV", "sms": "SMS", "md5": "MD5", "sha": "SHA",
	"ip": "IP", "ai": "AI", "db": "DB", "os": "OS", "rum": "RUM", "mfa": "MFA",
	"sso": "SSO", "saml": "SAML", "oidc": "OIDC", "ldap": "LDAP", "ts": "TS",
	"ack": "Ack", "ok": "OK", "ttl": "TTL", "cpu": "CPU", "qps": "QPS",
	"sla": "SLA", "mttr": "MTTR", "utc": "UTC", "tz": "TZ", "ui": "UI",
	"o11y": "O11y", "slo": "SLO", "slos": "SLOs", "sql": "SQL", "k8s": "K8s", "promql": "PromQL", "red": "RED",
}

// tokens splits an identifier (kebab, snake, or camelCase) into lowercase words.
// Digits stay attached to the preceding letters so initialisms like "md5" and
// scalar formats like "int64" survive as single tokens.
func tokens(s string) []string {
	var out []string
	for _, part := range splitNonAlnum(s) {
		out = append(out, splitCamel(part)...)
	}
	return out
}

func splitNonAlnum(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	})
}

func splitCamel(s string) []string {
	runes := []rune(s)
	n := len(runes)
	if n == 0 {
		return nil
	}
	isUpper := func(r rune) bool { return r >= 'A' && r <= 'Z' }
	isLower := func(r rune) bool { return r >= 'a' && r <= 'z' }

	var words []string
	start := 0
	for i := 1; i < n; i++ {
		prev, cur := runes[i-1], runes[i]
		boundary := false
		switch {
		case isLower(prev) && isUpper(cur):
			// fooBar -> foo|Bar
			boundary = true
		case isUpper(prev) && isUpper(cur) && i+1 < n && isLower(runes[i+1]) && !isPluralS(runes, i+1):
			// HTTPServer -> HTTP|Server; a plural initialism stays whole:
			// URLsRequest -> URLs|Request.
			boundary = true
		}
		if boundary {
			words = append(words, strings.ToLower(string(runes[start:i])))
			start = i
		}
	}
	words = append(words, strings.ToLower(string(runes[start:])))
	return words
}

// isPluralS reports whether runes[j] is a lone plural "s" closing an uppercase
// run: it ends the word or is followed by an uppercase letter.
func isPluralS(runes []rune, j int) bool {
	return runes[j] == 's' && (j+1 == len(runes) || (runes[j+1] >= 'A' && runes[j+1] <= 'Z'))
}

// pascalToken capitalizes a single word, honoring initialisms.
func pascalToken(w string) string {
	if v, ok := initialisms[strings.ToLower(w)]; ok {
		return v
	}
	return strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
}

// pascal joins tokens into a PascalCase Go identifier.
func pascal(toks []string) string {
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(pascalToken(t))
	}
	return b.String()
}

// goName converts an arbitrary spec name (schema name, json key) to an exported
// Go identifier with idiomatic initialisms.
func goName(s string) string {
	return pascal(tokens(s))
}

// serviceName derives a service type prefix from a two-level tag's last segment.
// "On-call/Incidents" -> "Incidents", "Monitors/Alert rules" -> "AlertRules".
func serviceName(tag string) string {
	// Monitors and RUM both tag "Dashboards"; Monitors keeps the published name.
	if tag == "RUM/Dashboards" {
		return "RumDashboards"
	}
	if strings.HasPrefix(tag, "Observability/") {
		return "O11y" + pascal(tokens(strings.TrimPrefix(tag, "Observability/")))
	}
	seg := tag
	if i := strings.LastIndex(tag, "/"); i >= 0 {
		seg = tag[i+1:]
	}
	return pascal(tokens(seg))
}

// commonPrefixLen returns how many leading tokens every operation in the group
// shares (leaving at least one token each), so the shared resource prefix can be
// stripped from method names without causing collisions.
func commonPrefixLen(opTokens [][]string) int {
	if len(opTokens) == 0 {
		return 0
	}
	n := 0
	for {
		for _, t := range opTokens {
			if len(t) <= n+1 {
				return n
			}
		}
		first := strings.ToLower(opTokens[0][n])
		for _, t := range opTokens[1:] {
			if strings.ToLower(t[n]) != first {
				return n
			}
		}
		n++
	}
}

// methodPrefixByTag lists, per service, leading operationId tokens stripped
// before the common-prefix rule; an operation drops the first prefix it has.
// It only shapes the names of operations not yet in the method lock.
var methodPrefixByTag = map[string][][]string{
	"Monitors/Diagnostics":    {{"monit", "read"}},
	"On-call/Incidents":       {{"incident"}},
	"On-call/Integrations":    {{"webhook", "history"}},
	"On-call/Changes":         {{"change", "read"}, {"change", "write"}},
	"On-call/IM integrations": {{"datasource", "im"}},
}

// methodNames computes a unique Go method name for each operationId within a
// service. An operationId in locked keeps its published name. Any other
// operation strips stable service-specific leading tokens, then dedupes
// against every name already taken. The computed names depend on the sibling
// operations, so without the lock adding an operation could rename an
// existing method.
func methodNames(tag string, opIDs []string, locked map[string]string) map[string]string {
	opTokens := make([][]string, len(opIDs))
	for i, id := range opIDs {
		opTokens[i] = tokens(id)
	}
	n := commonPrefixLen(opTokens)

	result := make(map[string]string, len(opIDs))
	used := make(map[string]int)
	for _, id := range opIDs {
		// A locked name already taken in this service (an operation that
		// moved here from another one) is computed like a new operation's.
		if name, ok := locked[id]; ok && used[name] == 0 {
			used[name] = 1
			result[id] = name
		}
	}
	for i, id := range opIDs {
		if _, ok := result[id]; ok {
			continue
		}
		toks := opTokens[i][n:]
		for _, prefix := range methodPrefixByTag[tag] {
			if hasTokenPrefix(opTokens[i], prefix) {
				toks = opTokens[i][len(prefix):]
				break
			}
		}
		if len(toks) == 0 {
			toks = opTokens[i]
		}
		name := pascal(toks)
		if name == "" {
			name = pascal(opTokens[i])
		}
		if used[name] > 0 {
			// Defensive dedupe: fall back to the full operationId name, then
			// to the first free numeric suffix.
			full := pascal(opTokens[i])
			if used[full] == 0 {
				name = full
			} else {
				base := name
				for c := 1; used[name] > 0; c++ {
					name = base + itoa(c)
				}
			}
		}
		used[name]++
		result[id] = name
	}
	return result
}

func hasTokenPrefix(toks, prefix []string) bool {
	if len(toks) <= len(prefix) {
		return false
	}
	for i, p := range prefix {
		if strings.ToLower(toks[i]) != p {
			return false
		}
	}
	return true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
