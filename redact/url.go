package redact

import (
	"net/url"
	"strings"
)

// URL redacts userinfo and recognized credential parameters in the path,
// query, and fragment of a URL reference. Unparseable references, ambiguous
// authorities, and schemeless assignments become Marker. For schemes other
// than http, https, ws, wss, and ftp (case-insensitive), a literal '#' anywhere
// or a literal '@' outside the authority also yields Marker. Opaque URLs that
// pass these checks retain the scheme followed by Marker.
func URL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return Marker
	}
	switch parsed.Scheme {
	case "", "http", "https", "ws", "wss", "ftp":
		return redactURL(raw, parsed, false)
	default:
		return redactURL(raw, parsed, true)
	}
}

func redactURL(raw string, parsed *url.URL, strict bool) string {
	schemeEnd := 0
	if parsed.Scheme != "" {
		schemeEnd = len(parsed.Scheme) + 1
	} else if startsWithAssignment(raw) ||
		parsed.Host == "" && strings.Contains(raw, "@") && len(raw)-len(strings.TrimLeft(raw, `/\`)) >= 2 {
		return Marker
	}
	prefix, remainder := raw[:schemeEnd], raw[schemeEnd:]
	authority := ""
	// Match net/url's authority boundary while keeping the original bytes.
	if strings.HasPrefix(remainder, "//") && (schemeEnd != 0 || !strings.HasPrefix(remainder, "///")) {
		authority, remainder = splitURLAuthority(remainder[2:])
		prefix = raw[:schemeEnd+2]
	}
	// Other parsers can find userinfo past the authority boundary net/url uses.
	if strict && strings.ContainsAny(remainder, "#@") {
		return Marker
	}
	if parsed.Opaque != "" {
		return prefix + Marker
	}
	head, fragment, hasFragment := strings.Cut(remainder, "#")
	path, query, hasQuery := strings.Cut(head, "?")
	if schemeEnd != 0 && parsed.Host == "" && (strings.Contains(raw[schemeEnd:], "@") || strings.HasPrefix(path, "//")) {
		return Marker
	}

	safeAuthority := authority
	if parsed.User != nil {
		safeAuthority = redactUserinfo(authority)
	}
	safePath := redactPath(path)
	safeQuery := redactPairs(query, true)
	safeFragment := fragment
	if strings.Contains(fragment, "=") {
		safeFragment = redactPairs(fragment, false)
	}
	if safeAuthority == authority && safePath == path && safeQuery == query && safeFragment == fragment {
		return raw
	}

	var out strings.Builder
	out.WriteString(prefix)
	out.WriteString(safeAuthority)
	out.WriteString(safePath)
	if hasQuery {
		out.WriteByte('?')
		out.WriteString(safeQuery)
	}
	if hasFragment {
		out.WriteByte('#')
		out.WriteString(safeFragment)
	}
	return out.String()
}

// splitURLAuthority takes the raw bytes after the two authority slashes.
func splitURLAuthority(raw string) (authority, remainder string) {
	if end := strings.IndexAny(raw, "/?#"); end >= 0 {
		return raw[:end], raw[end:]
	}
	return raw, ""
}

// The parser has already validated the authority. Keep the original encoding
// of the username when replacing its password.
func redactUserinfo(authority string) string {
	at := strings.LastIndexByte(authority, '@')
	if colon := strings.IndexByte(authority[:at], ':'); colon >= 0 {
		return authority[:colon+1] + Marker + authority[at:]
	}
	return Marker + authority[at:]
}

func redactPath(raw string) string {
	if !strings.Contains(raw, ";") {
		return raw
	}
	var out strings.Builder
	copied, start := 0, 0
	for segment := range strings.SplitSeq(raw, "/") {
		name, params, hasParams := strings.Cut(segment, ";")
		if hasParams {
			if safe := redactPairs(params, false); safe != params {
				out.WriteString(raw[copied : start+len(name)+1])
				out.WriteString(safe)
				copied = start + len(segment)
			}
		}
		start += len(segment) + 1
	}
	if copied == 0 {
		return raw
	}
	out.WriteString(raw[copied:])
	return out.String()
}

func redactPairs(raw string, query bool) string {
	var out strings.Builder
	copied := 0
	for start := 0; start < len(raw); {
		end := len(raw)
		if i := strings.IndexAny(raw[start:], "&;"); i >= 0 {
			end = start + i
		}
		name, value, hasValue := strings.Cut(raw[start:end], "=")
		decoded, err := url.QueryUnescape(name)
		secret := err != nil || query && decoded == "key" || IsSecretKey(decoded)
		if secret {
			valueStart := end - len(value)
			// A semicolon can begin a name, but it can also be part of a value.
			if end < len(raw) && raw[end] == ';' {
				tail, _, _ := strings.Cut(raw[end:], "&")
				end += len(tail)
			}
			if raw[valueStart:end] != Marker {
				out.WriteString(raw[copied:valueStart])
				if !hasValue {
					out.WriteByte('=')
				}
				out.WriteString(Marker)
				copied = end
			}
		}
		start = end + 1
	}
	if out.Len() == 0 {
		return raw
	}
	out.WriteString(raw[copied:])
	return out.String()
}
