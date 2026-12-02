package redact

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Exact returns a concurrent-safe function that replaces the union of all
// occurrences of the nonempty secrets with Marker. An occurrence may mix
// raw bytes, percent escapes, '+' for space, and JSON escapes. Only one
// encoding layer is considered. Replacement can itself form a secret in the
// output when Marker or nearby text contains bytes of that secret.
func Exact(secrets ...string) func(string) string {
	secrets = slices.Clone(secrets)
	slices.SortFunc(secrets, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	var steps []exactStep
	var starts []int
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		starts = append(starts, len(steps))
		for i := range len(secret) {
			step := exactStep{raw: secret[i]}
			if utf8.RuneStart(step.raw) {
				step.code, step.width = utf8.DecodeRuneInString(secret[i:])
				if step.code == utf8.RuneError && step.width == 1 {
					step.width = 0
				}
			}
			steps = append(steps, step)
		}
		steps = append(steps, exactStep{terminal: true})
	}
	if len(steps) == 0 {
		return func(s string) string { return s }
	}
	starts = append(starts, len(steps))
	return func(s string) string { return redactExact(s, steps, starts) }
}

type exactStep struct {
	raw      byte
	code     rune
	width    int
	terminal bool
}

type exactSpan struct{ start, end int }

func redactExact(s string, steps []exactStep, starts []int) string {
	// Each encoding consumes at least one input byte per secret byte.
	// The length-ordered steps let the scan and its buffer use just the prefix
	// that could fit, with the final offset supplying the last secret's length.
	for i, end := range starts[1:] {
		if end-starts[i]-1 > len(s) {
			steps, starts = steps[:starts[i]], starts[:i+1]
			break
		}
	}
	if len(steps) == 0 {
		return s
	}
	starts = starts[:len(starts)-1]
	// Each row holds the furthest matching end for every secret suffix,
	// encoded as end+1. A JSON surrogate pair consumes at most 12 bytes.
	const windowSize = 13
	buffer := make([]int, windowSize*len(steps))
	var window [windowSize][]int
	for i := range window {
		window[i] = buffer[i*len(steps) : (i+1)*len(steps)]
	}
	for i, step := range steps {
		if step.terminal {
			window[len(s)%windowSize][i] = len(s) + 1
		}
	}

	var matches []exactSpan
	for pos := len(s) - 1; pos >= 0; pos-- {
		at := window[pos%windowSize]
		next := window[(pos+1)%windowSize]
		var percent, json []int
		var escaped, code rune
		switch s[pos] {
		case '%':
			if value, ok := exactHex(s[pos+1:], 2); ok {
				percent, escaped = window[(pos+3)%windowSize], value
			}
		case '\\':
			if value, width := exactJSON(s[pos:]); width != 0 {
				json, code = window[(pos+width)%windowSize], value
			}
		}
		for i, step := range steps {
			end := 0
			if step.terminal {
				at[i] = pos + 1
				continue
			}
			if step.raw == s[pos] || step.raw == ' ' && s[pos] == '+' {
				end = next[i+1]
			}
			if percent != nil && rune(step.raw) == escaped {
				end = max(end, percent[i+1])
			}
			if json != nil && step.width != 0 && step.code == code {
				end = max(end, json[i+step.width])
			}
			at[i] = end
		}
		end := 0
		for _, start := range starts {
			end = max(end, at[start])
		}
		if end != 0 {
			matches = addExactSpan(matches, exactSpan{pos, end - 1})
		}
	}
	if len(matches) == 0 {
		return s
	}
	var out strings.Builder
	copied := 0
	for _, span := range slices.Backward(matches) {
		out.WriteString(s[copied:span.start])
		out.WriteString(Marker)
		copied = span.end
	}
	out.WriteString(s[copied:])
	return out.String()
}

// Spans arrive right to left. At a given start only the furthest end matters.
func addExactSpan(spans []exactSpan, span exactSpan) []exactSpan {
	for len(spans) != 0 {
		last := spans[len(spans)-1]
		if span.end < last.start {
			break
		}
		span.end = max(span.end, last.end)
		spans = spans[:len(spans)-1]
	}
	return append(spans, span)
}

func exactJSON(s string) (rune, int) {
	if len(s) < 2 {
		return 0, 0
	}
	switch s[1] {
	case '"', '\\', '/':
		return rune(s[1]), 2
	case 'b':
		return '\b', 2
	case 'f':
		return '\f', 2
	case 'n':
		return '\n', 2
	case 'r':
		return '\r', 2
	case 't':
		return '\t', 2
	case 'u':
		code, ok := exactHex(s[2:], 4)
		if !ok {
			return 0, 0
		}
		if !utf16.IsSurrogate(code) {
			return code, 6
		}
		if len(s) >= 12 && s[6:8] == `\u` {
			low, ok := exactHex(s[8:], 4)
			if combined := utf16.DecodeRune(code, low); ok && combined != utf8.RuneError {
				return combined, 12
			}
		}
	}
	return 0, 0
}

func exactHex(s string, digits int) (rune, bool) {
	if len(s) < digits {
		return 0, false
	}
	var value rune
	for i := range digits {
		c := s[i]
		value <<= 4
		switch {
		case '0' <= c && c <= '9':
			value |= rune(c - '0')
		case 'a' <= c|0x20 && c|0x20 <= 'f':
			value |= rune(c|0x20-'a') + 10
		default:
			return 0, false
		}
	}
	return value, true
}
