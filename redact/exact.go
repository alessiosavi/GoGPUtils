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
	stepCount := 0
	for _, secret := range secrets {
		if _, seen := unique[secret]; secret == "" || seen {
			continue
		}
		unique[secret] = struct{}{}
		ordered = append(ordered, secret)
		stepCount += len(secret) + 1
	}
	if len(ordered) == 0 {
		return func(s string) string { return s }
	}
	slices.SortFunc(ordered, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	steps := make([]exactStep, 0, stepCount)
	starts := make([]int, 0, len(ordered)+1)
	for _, secret := range ordered {
		starts = append(starts, len(steps))
		for i := range len(secret) {
			step := exactStep{raw: secret[i]}
			if utf8.RuneStart(step.raw) {
				code, width := utf8.DecodeRuneInString(secret[i:])
				if code != utf8.RuneError || width != 1 {
					step.code, step.jsonEscape = code, true
				}
			}
			steps = append(steps, step)
		}
		steps = append(steps, exactStep{terminal: true})
	}
	starts = append(starts, len(steps))
	return func(s string) string { return redactExact(s, steps, starts) }
}

type exactStep struct {
	code       rune
	raw        byte
	jsonEscape bool
	terminal   bool
}

type exactSpan struct{ start, end int }

// A JSON surrogate pair can advance the scan up to 12 input positions.
const exactWindowSize = 13

// Zero marks an impossible first byte. Values 1 through 256 encode the only
// possible next raw byte, and exactAnySecond allows any next byte or no byte.
type exactStarts [256]uint16

const exactAnySecond = 257

func (c *exactStarts) add(first byte, second uint16) {
	if c[first] != 0 && c[first] != second {
		second = exactAnySecond
	}
	c[first] = second
}

func redactExact(s string, steps []exactStep, starts []int) string {
	// Each encoding consumes at least one input byte per secret byte.
	// Build both filters and scan only the length-ordered prefix that can fit.
	var candidates exactStarts
	var lastBytes [256]bool
	candidates['%'], candidates['\\'] = exactAnySecond, exactAnySecond
	longest := 0
	for i, end := range starts[1:] {
		size := end - starts[i] - 1
		if size > len(s) {
			steps, starts = steps[:starts[i]], starts[:i+1]
			break
		}
		longest = size
		firstByte := steps[starts[i]].raw
		second := uint16(exactAnySecond)
		if size > 1 {
			second = 1 + uint16(steps[starts[i]+1].raw)
		}
		candidates.add(firstByte, second)
		if firstByte == ' ' {
			candidates.add('+', second)
		}
		lastBytes[steps[end-2].raw] = true
	}
	if len(steps) == 0 {
		return s
	}
	starts = starts[:len(starts)-1]
	first := nextExactStart(s, 0, &candidates)
	last := lastExactEndCandidate(s, first, &lastBytes)
	if last < 0 {
		return s
	}
	// Any match ends at most one escape width past its final candidate byte.
	scan := s[:last+min(len(s)-last, exactWindowSize-1)]

	// Each byte can occupy up to six input bytes as a JSON escape.
	maxWidth := len(s)
	if longest <= maxWidth/6 {
		maxWidth = 6 * longest
	}
	windows := make([][exactWindowSize]exactRow, len(starts))

	var coverage exactCoverage
	scanCoverage := func(emit func(exactSpan)) {
		scanExact(scan, first, steps, starts, &candidates, windows, func(span exactSpan) {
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

func nextExactStart(s string, pos int, candidates *exactStarts) int {
	for ; pos < len(s); pos++ {
		second := candidates[s[pos]]
		if second == exactAnySecond {
			break
		}
		if second != 0 && pos+1 < len(s) {
			next := s[pos+1]
			raw := second - 1
			if uint16(next) == raw || next == '%' || next == '\\' || next == '+' && raw == ' ' {
				break
			}
		}
	}
	return pos
}

// Find the last input position that could begin the final byte or JSON rune.
func lastExactEndCandidate(s string, first int, lastBytes *[256]bool) int {
	for i := len(s) - 1; i >= first; i-- {
		c := s[i]
		if lastBytes[c] || c == '+' && lastBytes[' '] {
			return i
		}
		switch c {
		case '%':
			if code, ok := exactHex(s[i+1:], 2); ok && lastBytes[code] {
				return i
			}
		case '\\':
			if code, width := exactJSON(s[i:]); width != 0 {
				last := code
				if code >= utf8.RuneSelf {
					// The final UTF-8 byte is a continuation byte.
					last = 0x80 | code&0x3f
				}
				if lastBytes[last] {
					return i
				}
			}
		}
	}
	return -1
}

func scanExact(s string, first int, steps []exactStep, starts []int, candidates *exactStarts, windows [][exactWindowSize]exactRow, visit func(exactSpan)) {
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
		var percentWidth, jsonWidth, runeWidth int
		var escaped, code rune
		if pos < len(s) {
			c = s[pos]
			startHere = candidates[c] != 0
			switch c {
			case '%':
				if value, ok := exactHex(s[pos+1:], 2); ok {
					percentWidth, escaped = 3, value
				}
			case '\\':
				code, jsonWidth = exactJSON(s[pos:])
				runeWidth = utf8.RuneLen(code)
			}
		}
		earliest := pos + 1
		initial := [1]exactState{{origin: pos + 1}}
		for secret, start := range starts {
			window := &windows[secret]
			row := &window[atIndex]
			at := row.states
			pending -= len(at)
			if startHere {
				// Step zero has no incoming transition. Use a stack slot
				// when there are no scheduled states to process.
				if len(at) == 0 {
					at = initial[:]
				} else {
					row.states = append(row.states, initial[0])
					at = row.states
				}
			}
			next := &window[nextIndex]
			// Raw transitions all advance by one secret step. If no escape
			// has reached the next row, their destinations are distinct.
			rawStates := next.states
			rawUncontested := len(rawStates) == 0
			for _, state := range at {
				step := steps[start+state.step]
				if step.terminal {
					earliest = min(earliest, state.origin)
				} else if pos < len(s) {
					if step.raw == c || step.raw == ' ' && c == '+' {
						if rawUncontested {
							rawStates = append(rawStates, exactState{state.step + 1, state.origin})
						} else {
							pending += next.track(state.step+1, state.origin)
						}
					}
					if percentWidth != 0 && rune(step.raw) == escaped {
						pending += window[(pos+percentWidth)%exactWindowSize].track(state.step+1, state.origin)
					}
					if jsonWidth != 0 && step.jsonEscape && step.code == code {
						pending += window[(pos+jsonWidth)%exactWindowSize].track(state.step+runeWidth, state.origin)
					}
				}
			}
			if rawUncontested {
				next.states = rawStates
				pending += len(rawStates)
			}
			row.states = row.states[:0]
		}
		if earliest <= pos {
			visit(exactSpan{earliest - 1, pos})
		}
	}
}

type exactState struct {
	step, origin int
}

type exactRow struct {
	states []exactState
	index  []int
}

func (r *exactRow) track(step, origin int) int {
	// Only live states are visited. The first state needs no index, so a
	// single path can advance through a long secret with constant scratch.
	if len(r.states) != 0 {
		if r.states[0].step == step {
			r.states[0].origin = min(r.states[0].origin, origin)
			return 0
		}
		if step >= len(r.index) {
			r.index = append(r.index, make([]int, step+1-len(r.index))...)
		}
		slot := r.index[step]
		// Slots from earlier visits are stale after the state slice is reset.
		if slot < len(r.states) && r.states[slot].step == step {
			r.states[slot].origin = min(r.states[slot].origin, origin)
			return 0
		}
		r.index[step] = len(r.states)
	}
	r.states = append(r.states, exactState{step, origin})
	return 1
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
