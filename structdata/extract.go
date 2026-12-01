package structdata

import (
	"bytes"
	"encoding/json/jsontext"
	"unicode/utf8"
)

// Reason identifies why a script block or a candidate node was skipped.
type Reason string

const (
	Malformed      Reason = "malformed"       // The block does not contain one JSON value.
	TooLarge       Reason = "too_large"       // The block exceeds a byte budget.
	TooDeep        Reason = "too_deep"        // The block exceeds the JSON nesting limit.
	TooMany        Reason = "too_many"        // The block exceeds the page's block budget.
	InvalidUnicode Reason = "invalid_unicode" // The block contains invalid UTF-8 or an unpaired surrogate.
	Unterminated   Reason = "unterminated"    // The script has no complete closing tag.
	Unsupported    Reason = "unsupported"     // A candidate node is not a JSON object.
)

// Stats counts matching script blocks, extracted nodes, and omissions.
type Stats struct {
	Blocks  int            // Matching blocks, including skipped blocks.
	Nodes   int            // Nodes returned.
	Skipped map[Reason]int // Block counts except Unsupported, which counts candidate nodes.
}

// Limits bounds JSON-LD parsing per call. Each nonpositive field uses its default.
type Limits struct {
	Blocks     int // Matching script blocks eligible for parsing. Default 64.
	BlockBytes int // Raw bytes between a script's opening and closing tags. Default 256 KiB.
	TotalBytes int // Raw bytes admitted for parsing across blocks. Default 512 KiB.
	Depth      int // JSON object and array nesting, counting the root. Default 16.
}

const defaultDepth = 16

type config struct{ limits Limits }

// Option configures Extract.
type Option func(*config)

// WithLimits sets all extraction limits, using defaults for nonpositive fields.
// The last WithLimits option wins when it is supplied more than once.
func WithLimits(limits Limits) Option {
	return func(cfg *config) { cfg.limits = limits }
}

func defaultLimit(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

// Extract returns the JSON-LD nodes of an HTML page in document order.
// Matching scripts that cannot be parsed within the limits are counted in Stats.
// The caller retains ownership of body and must keep it unchanged during the call.
func Extract(body []byte, opts ...Option) ([]Node, Stats) {
	if !hasMIMEMarker(body) {
		return nil, Stats{}
	}

	var cfg config
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	limits := Limits{
		Blocks:     defaultLimit(cfg.limits.Blocks, 64),
		BlockBytes: defaultLimit(cfg.limits.BlockBytes, 256<<10),
		TotalBytes: defaultLimit(cfg.limits.TotalBytes, 512<<10),
		Depth:      defaultLimit(cfg.limits.Depth, defaultDepth),
	}

	var result extraction
	remaining := limits.TotalBytes
	for payload, closed := range scriptBlocks(body) {
		result.stats.Blocks++
		switch {
		case !closed:
			result.skip(Unterminated)
			continue
		case result.stats.Blocks > limits.Blocks:
			result.skip(TooMany)
			continue
		case len(payload) > limits.BlockBytes || len(payload) > remaining:
			result.skip(TooLarge)
			continue
		}

		remaining -= len(payload)
		value, reason := formatBlock(unwrapScript(payload), limits.Depth)
		if reason != "" {
			result.skip(reason)
			continue
		}
		result.addValue(value)
	}
	result.stats.Nodes = len(result.nodes)
	return result.nodes, result.stats
}

type extraction struct {
	nodes []Node
	stats Stats
}

func (e *extraction) skip(reason Reason) {
	if e.stats.Skipped == nil {
		e.stats.Skipped = make(map[Reason]int)
	}
	e.stats.Skipped[reason]++
}

func (e *extraction) addValue(value jsontext.Value) {
	switch value.Kind() {
	case '{':
		e.addObject(value)
	case '[':
		for item := range arrayElements(value) {
			if item.Kind() == '{' {
				e.addObject(item)
			} else {
				e.skip(Unsupported)
			}
		}
	default:
		e.skip(Unsupported)
	}
}

// addObject emits a wrapper before its graph members. Nesting is bounded by
// the depth limit that formatBlock applied to the block.
func (e *extraction) addObject(value jsontext.Value) {
	node := Node{value: value}
	var graphs []jsontext.Value
	hasOther := false
	for name, property := range node.members() {
		switch name {
		case "@graph":
			graphs = append(graphs, property)
		case "@context": // Only the context of the graph's members.
		default:
			hasOther = true
		}
	}
	if len(graphs) == 0 || hasOther {
		e.nodes = append(e.nodes, node)
	}
	for _, graph := range graphs {
		e.addValue(graph)
	}
}

// formatBlock checks the requested depth with an iterative token scan before
// Format visits any nested values. Permissive string decoding in the scan
// lets us distinguish malformed JSON from strings rejected by strict Format.
func formatBlock(payload []byte, maxDepth int) (jsontext.Value, Reason) {
	if !utf8.Valid(payload) {
		return nil, InvalidUnicode
	}
	dec := jsontext.NewDecoder(bytes.NewBuffer(payload), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	// jsontext itself accepts at most 10,000 levels.
	maxDepth = min(maxDepth, 10_000)
	for {
		if dec.StackDepth() == maxDepth {
			parent, length := dec.StackIndex(maxDepth)
			// A container can start an array element or an object value.
			// In an object, an even token count means the next token must be a name or the end.
			if parent == '[' || length%2 != 0 {
				if kind := dec.PeekKind(); kind == '{' || kind == '[' {
					return nil, TooDeep
				}
			}
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, Malformed
		}
		if dec.StackDepth() == 0 {
			break
		}
	}
	if len(trimJSONSpace(payload[dec.InputOffset():])) != 0 {
		return nil, Malformed
	}

	value := jsontext.Value(bytes.Clone(payload))
	if err := value.Format(jsontext.AllowDuplicateNames(true)); err != nil {
		return nil, InvalidUnicode
	}
	return value, ""
}
