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
	unique := make(map[string]struct{})
	var ordered []string
	for _, secret := range secrets {
		if _, seen := unique[secret]; secret == "" || seen {
			continue
		}
		unique[secret] = struct{}{}
		ordered = append(ordered, secret)
	}
	slices.SortFunc(ordered, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	var steps []exactStep
	var starts []int
	for _, secret := range ordered {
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

// A JSON surrogate pair can advance the scan up to 12 input positions.
const exactWindowSize = 13

func redactExact(s string, steps []exactStep, starts []int) string {
	// Each encoding consumes at least one input byte per secret byte.
	// Build both filters and scan only the length-ordered prefix that can fit.
	var candidates, lastBytes [256]bool
	candidates['%'], candidates['\\'] = true, true
	longest := 0
	for i, end := range starts[1:] {
		size := end - starts[i] - 1
		if size > len(s) {
			steps, starts = steps[:starts[i]], starts[:i+1]
			break
		}
		longest = size
		firstByte := steps[starts[i]].raw
		candidates[firstByte] = true
		if firstByte == ' ' {
			candidates['+'] = true
		}
		lastBytes[steps[end-2].raw] = true
	}
	if len(steps) == 0 {
		return s
	}
	starts = starts[:len(starts)-1]
	first := nextExactStart(s, 0, &candidates)
	if first == len(s) || !hasExactEnd(s[first:], &lastBytes) {
		return s
	}

	// Each byte can occupy up to six input bytes as a JSON escape.
	maxWidth := len(s)
	if longest <= maxWidth/6 {
		maxWidth = 6 * longest
	}
	windows := make([][exactWindowSize][]int, len(starts))

	var coverage exactCoverage
	scanCoverage := func(emit func(exactSpan)) {
		scanExact(s, first, steps, starts, &candidates, windows, func(span exactSpan) {
			coverage.add(span, maxWidth, emit)
		})
		for _, span := range coverage.spans[coverage.head:] {
			emit(span)
		}
		coverage.head, coverage.spans = 0, coverage.spans[:0]
	}
	size, matched := len(s), false
	scanCoverage(func(span exactSpan) {
		size += len(Marker) - (span.end - span.start)
		matched = true
	})
	if !matched {
		return s
	}

	// Replay the merged coverage so only the unresolved spans need storage.
	var out strings.Builder
	out.Grow(size)
	copied := 0
	scanCoverage(func(span exactSpan) {
		out.WriteString(s[copied:span.start])
		out.WriteString(Marker)
		copied = span.end
	})
	out.WriteString(s[copied:])
	return out.String()
}

func nextExactStart(s string, pos int, candidates *[256]bool) int {
	for pos < len(s) && !candidates[s[pos]] {
		pos++
	}
	return pos
}

// Checking for a possible final byte avoids tracking partial matches through
// dense candidate input when no secret can finish there.
func hasExactEnd(s string, lastBytes *[256]bool) bool {
	for i := len(s) - 1; i >= 0; i-- {
		c := s[i]
		if lastBytes[c] || c == '+' && lastBytes[' '] {
			return true
		}
		switch c {
		case '%':
			if code, ok := exactHex(s[i+1:], 2); ok && lastBytes[code] {
				return true
			}
		case '\\':
			if code, width := exactJSON(s[i:]); width != 0 {
				last := code
				if code >= utf8.RuneSelf {
					// The final UTF-8 byte is a continuation byte.
					last = 0x80 | code&0x3f
				}
				if lastBytes[last] {
					return true
				}
			}
		}
	}
	return false
}

func scanExact(s string, first int, steps []exactStep, starts []int, candidates *[256]bool, windows [][exactWindowSize][]int, visit func(exactSpan)) {
	// A state records the earliest origin (plus one) of a partial match at
	// this position and secret step. That origin covers every later origin
	// if the remainder of the match succeeds.
	pending := 0
	for pos := first; pos <= len(s); pos++ {
		if pending == 0 {
			pos = nextExactStart(s, pos, candidates)
			if pos == len(s) {
				break
			}
		}
		atIndex := pos % exactWindowSize
		nextIndex := (pos + 1) % exactWindowSize
		var c byte
		var startHere bool
		var percentWidth, jsonWidth int
		var escaped, code rune
		if pos < len(s) {
			c = s[pos]
			startHere = candidates[c]
			switch c {
			case '%':
				if value, ok := exactHex(s[pos+1:], 2); ok {
					percentWidth, escaped = 3, value
				}
			case '\\':
				code, jsonWidth = exactJSON(s[pos:])
			}
		}
		earliest := pos + 1
		var initial [1]int
		for secret, start := range starts {
			window := &windows[secret]
			at := window[atIndex]
			if startHere {
				// Step zero has no incoming transition. Use a stack slot
				// when there are no scheduled states to process.
				if len(at) == 0 {
					at = initial[:]
				}
				at[0] = pos + 1
				pending++
			}
			next := &window[nextIndex]
			for i, origin := range at {
				if origin == 0 {
					continue
				}
				at[i] = 0
				pending--
				step := steps[start+i]
				if step.terminal {
					earliest = min(earliest, origin)
				} else if pos < len(s) {
					if step.raw == c || step.raw == ' ' && c == '+' {
						pending += trackExact(next, i+1, origin)
					}
					if percentWidth != 0 && rune(step.raw) == escaped {
						pending += trackExact(&window[(pos+percentWidth)%exactWindowSize], i+1, origin)
					}
					if jsonWidth != 0 && step.width != 0 && step.code == code {
						pending += trackExact(&window[(pos+jsonWidth)%exactWindowSize], i+step.width, origin)
					}
				}
			}
		}
		if earliest <= pos {
			visit(exactSpan{earliest - 1, pos})
		}
	}
}

func trackExact(row *[]int, step, origin int) int {
	states := *row
	// Each row grows only as a transition reaches a new step in this secret.
	// The scan clears origins as it visits them, so the two passes can reuse it.
	if step >= len(states) {
		states = append(states, make([]int, step+1-len(states))...)
		*row = states
	}
	if states[step] == 0 {
		states[step] = origin
		return 1
	}
	states[step] = min(states[step], origin)
	return 0
}

type exactCoverage struct {
	spans []exactSpan
	head  int
}

// Matches arrive in end order. Only spans that a later match could still
// touch stay queued. Merge from the tail and emit from the head.
func (c *exactCoverage) add(span exactSpan, maxWidth int, emit func(exactSpan)) {
	for c.head < len(c.spans) && c.spans[c.head].end < span.end-maxWidth {
		emit(c.spans[c.head])
		c.head++
	}
	if c.head > 0 && c.head >= len(c.spans)-c.head {
		c.spans = c.spans[:copy(c.spans, c.spans[c.head:])]
		c.head = 0
	}
	for len(c.spans) > c.head && c.spans[len(c.spans)-1].end >= span.start {
		span.start = min(span.start, c.spans[len(c.spans)-1].start)
		c.spans = c.spans[:len(c.spans)-1]
	}
	c.spans = append(c.spans, span)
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
