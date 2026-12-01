package redact

import (
	"net/url"
	"strings"
)

// URL redacts userinfo and recognized credential parameters in a URL
// reference. It returns Marker for URLs that net/url cannot parse and replaces
// the data after the scheme in opaque URLs.
func URL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return Marker
	}
	if parsed.Opaque != "" {
		return raw[:len(parsed.Scheme)+1] + Marker
	}

	head, fragment, hasFragment := strings.Cut(raw, "#")
	address, query, hasQuery := strings.Cut(head, "?")
	safeAddress := address
	if parsed.User != nil {
		safeAddress = redactUserinfo(address, len(parsed.Scheme))
	}
	safeQuery := redactPairs(query, true)
	safeFragment := fragment
	if strings.Contains(fragment, "=") {
		safeFragment = redactPairs(fragment, false)
	}
	if safeAddress == address && safeQuery == query && safeFragment == fragment {
		return raw
	}

	var out strings.Builder
	out.WriteString(safeAddress)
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

// The parser has already located and validated the authority. Slice the
// original bytes so redaction does not re-encode the username or path.
func redactUserinfo(address string, schemeLen int) string {
	start := len("//")
	if schemeLen != 0 {
		start += schemeLen + 1
	}
	authority, _, _ := strings.Cut(address[start:], "/")
	at := strings.LastIndexByte(authority, '@')
	if colon := strings.IndexByte(authority[:at], ':'); colon >= 0 {
		return address[:start+colon+1] + Marker + address[start+at:]
	}
	return address[:start] + Marker + address[start+at:]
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
		if secret && value != Marker {
			out.WriteString(raw[copied : end-len(value)])
			if !hasValue {
				out.WriteByte('=')
			}
			out.WriteString(Marker)
			copied = end
		}
		start = end + 1
	}
	if out.Len() == 0 {
		return raw
	}
	out.WriteString(raw[copied:])
	return out.String()
}
