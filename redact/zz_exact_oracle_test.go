// Frozen Exact implementation from e38a436 for byte-for-byte comparisons.
package redact

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestExactMatchesFrozenImplementation(t *testing.T) {
	rng := rand.New(rand.NewPCG(337, 418))
	atoms := []string{
		"a", "b", "0", "4", "5", "u", " ", "%", "+", "\\", "/", "\x00", "\n", "\"",
		"é", "雪", "🧪", "\uFFFD", "\xff", "\xc3", "\xa9", "\x80", "REDACTED", "%4G", `\uD83E`,
	}
	for trial := range 12_000 {
		secrets := make([]string, 1+rng.IntN(8))
		for i := range secrets {
			if i > 0 && rng.IntN(4) == 0 {
				secrets[i] = secrets[rng.IntN(i)]
				continue
			}
			for range rng.IntN(9) {
				secrets[i] += atoms[rng.IntN(len(atoms))]
			}
		}
		var input strings.Builder
		input.WriteString(strings.Repeat("ordinary log | ", rng.IntN(12)))
		for range rng.IntN(24) {
			input.WriteString(atoms[rng.IntN(len(atoms))])
			encodeOracleSecret(&input, rng, secrets[rng.IntN(len(secrets))])
		}
		line := input.String()
		if got, want := Exact(secrets...)(line), frozenExact(secrets...)(line); got != want {
			t.Fatalf("trial %d, input %q, secrets %q\n got %q\nwant %q", trial, line, secrets, got, want)
		}
	}

	token := "2" + strings.Repeat("eyJ6_Z-", 219) + "ab"
	bearer := "Bearer " + token
	header := "Authorization: " + bearer
	tail := strings.Repeat("every error leaves some context. ", 128)
	var mixed strings.Builder
	mixed.WriteString("%32") // The escape and its last byte both start the token.
	encodeOracleSecret(&mixed, rng, token[1:])
	overlap := strings.Repeat("ab", 768)
	for _, test := range []struct {
		name, input string
		secrets     []string
	}{
		{"long raw match", "HTTP 401: " + header + " " + tail, []string{token, bearer, header}},
		{"long mixed match", "HTTP 401: " + mixed.String() + " " + tail, []string{token, bearer, header}},
		{"long overlapping matches", "left " + overlap + "ab" + tail, []string{overlap, "b" + overlap}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got, want := Exact(test.secrets...)(test.input), frozenExact(test.secrets...)(test.input); got != want {
				t.Fatal("Exact differs from the frozen implementation")
			}
		})
	}
}

func encodeOracleSecret(out *strings.Builder, rng *rand.Rand, secret string) {
	for len(secret) > 0 {
		c := secret[0]
		encoded := rng.IntN(6)
		switch encoded {
		case 1:
			fmt.Fprintf(out, "%%%02X", c)
		case 2:
			fmt.Fprintf(out, "%%%02x", c)
		case 3:
			if c == ' ' {
				c = '+'
			}
			out.WriteByte(c)
		case 4:
			code, width := utf8.DecodeRuneInString(secret)
			switch {
			case code == utf8.RuneError && width == 1:
				out.WriteByte(c)
			case code <= 0xffff:
				fmt.Fprintf(out, `\u%04x`, code)
			default:
				high, low := utf16.EncodeRune(code)
				fmt.Fprintf(out, `\u%04X\u%04x`, high, low)
			}
			secret = secret[width:]
			continue
		default:
			out.WriteByte(c)
		}
		secret = secret[1:]
	}
}

// frozenExact returns a concurrent-safe function that replaces the union of all
// occurrences of the nonempty secrets with Marker. An occurrence may mix
// raw bytes, percent escapes, '+' for space, and JSON escapes. Only one
// encoding layer is considered. Replacement can itself form a secret in the
// output when Marker or nearby text contains bytes of that secret.
func frozenExact(secrets ...string) func(string) string {
	secrets = slices.Clone(secrets)
	slices.SortFunc(secrets, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	var steps []frozenExactStep
	var starts []int
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		starts = append(starts, len(steps))
		for i := range len(secret) {
			step := frozenExactStep{raw: secret[i]}
			if utf8.RuneStart(step.raw) {
				step.code, step.width = utf8.DecodeRuneInString(secret[i:])
				if step.code == utf8.RuneError && step.width == 1 {
					step.width = 0
				}
			}
			steps = append(steps, step)
		}
		steps = append(steps, frozenExactStep{terminal: true})
	}
	if len(steps) == 0 {
		return func(s string) string { return s }
	}
	starts = append(starts, len(steps))
	return func(s string) string { return frozenRedactExact(s, steps, starts) }
}

type frozenExactStep struct {
	raw      byte
	code     rune
	width    int
	terminal bool
}

type frozenExactSpan struct{ start, end int }

func frozenRedactExact(s string, steps []frozenExactStep, starts []int) string {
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

	var matches []frozenExactSpan
	for pos := len(s) - 1; pos >= 0; pos-- {
		at := window[pos%windowSize]
		next := window[(pos+1)%windowSize]
		var percent, json []int
		var escaped, code rune
		switch s[pos] {
		case '%':
			if value, ok := frozenExactHex(s[pos+1:], 2); ok {
				percent, escaped = window[(pos+3)%windowSize], value
			}
		case '\\':
			if value, width := frozenExactJSON(s[pos:]); width != 0 {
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
			matches = frozenAddExactSpan(matches, frozenExactSpan{pos, end - 1})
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
func frozenAddExactSpan(spans []frozenExactSpan, span frozenExactSpan) []frozenExactSpan {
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

func frozenExactJSON(s string) (rune, int) {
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
		code, ok := frozenExactHex(s[2:], 4)
		if !ok {
			return 0, 0
		}
		if !utf16.IsSurrogate(code) {
			return code, 6
		}
		if len(s) >= 12 && s[6:8] == `\u` {
			low, ok := frozenExactHex(s[8:], 4)
			if combined := utf16.DecodeRune(code, low); ok && combined != utf8.RuneError {
				return combined, 12
			}
		}
	}
	return 0, 0
}

func frozenExactHex(s string, digits int) (rune, bool) {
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
