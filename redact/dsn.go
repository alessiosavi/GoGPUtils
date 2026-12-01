package redact

import "strings"

// DSN redacts recognized credentials in a PostgreSQL URL or libpq
// keyword/value connection string. It returns Marker for invalid syntax.
// Keyword/value strings also redact any value containing a decoded '=' or '@'.
func DSN(raw string) string {
	if scheme, _, found := strings.Cut(raw, "://"); found && isURLScheme(scheme) {
		return URL(raw)
	}

	var out strings.Builder
	copied := 0
	for i := skipConninfoSpace(raw, 0); i < len(raw); i = skipConninfoSpace(raw, i) {
		keyStart := i
		for i < len(raw) && isConninfoKeyByte(raw[i]) {
			i++
		}
		if i == keyStart {
			return Marker
		}
		key := raw[keyStart:i]
		i = skipConninfoSpace(raw, i)
		if i == len(raw) || raw[i] != '=' {
			return Marker
		}

		valueStart := skipConninfoSpace(raw, i+1)
		end, embedded, valid := conninfoValue(raw[valueStart:])
		if !valid {
			return Marker
		}
		i = valueStart + end
		if embedded || IsSecretKey(key) {
			out.WriteString(raw[copied:valueStart])
			out.WriteString(Marker)
			// A closing quote can delimit a value with no following space.
			// Replacing the whole span requires a separator in that case.
			if i < len(raw) && !isConninfoSpace(raw[i]) {
				out.WriteByte(' ')
			}
			copied = i
		}
	}
	if out.Len() == 0 {
		return raw
	}
	out.WriteString(raw[copied:])
	return out.String()
}

// conninfoValue finds the original value span and checks the decoded bytes
// for embedded assignments or userinfo without allocating a decoded string.
func conninfoValue(raw string) (end int, embedded bool, valid bool) {
	quoted := len(raw) > 0 && raw[0] == '\''
	i := 0
	if quoted {
		i++
	}
	for i < len(raw) {
		c := raw[i]
		switch {
		case quoted && c == '\'':
			return i + 1, embedded, true
		case !quoted && isConninfoSpace(c):
			return i, embedded, true
		case c == '\\':
			i++
			if i == len(raw) {
				return i, embedded, false
			}
			c = raw[i]
		}
		embedded = embedded || c == '=' || c == '@'
		i++
	}
	return i, embedded, !quoted
}

func skipConninfoSpace(raw string, i int) int {
	for i < len(raw) && isConninfoSpace(raw[i]) {
		i++
	}
	return i
}

func isConninfoSpace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	}
	return false
}

func isConninfoKeyByte(c byte) bool {
	return isASCIILetter(c) || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
}

func isURLScheme(scheme string) bool {
	if scheme == "" || !isASCIILetter(scheme[0]) {
		return false
	}
	for i := 1; i < len(scheme); i++ {
		c := scheme[i]
		if !isASCIILetter(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

func isASCIILetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
