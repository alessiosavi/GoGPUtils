package structdata

import (
	"bytes"
	"encoding/json/jsontext"
	"testing"
)

func FuzzExtract(f *testing.F) {
	f.Fuzz(func(t *testing.T, input []byte) {
		// Exercise the HTML tokenizer and also give arbitrary bytes a path to the
		// JSON parser without waiting for mutations to discover a MIME marker.
		script := append([]byte(`<script type="application/ld+json">`), input...)
		script = append(script, "</script>"...)
		for _, page := range [][]byte{input, script} {
			nodes, stats := Extract(page)
			if stats.Nodes != len(nodes) {
				t.Fatalf("reported %d nodes, got %d", stats.Nodes, len(nodes))
			}
			for _, node := range nodes {
				raw := node.JSON()
				value := jsontext.Value(raw)
				if value.Kind() != '{' || !value.IsValid(jsontext.AllowDuplicateNames(true)) {
					t.Fatalf("invalid node JSON: %q", raw)
				}
				// Re-parse the pure JSON through the extraction parser. Compact
				// JSON can contain a literal script end tag, and graph children
				// can themselves contain @graph.
				roundTrip, reason := formatBlock(raw, defaultDepth)
				if reason != "" || !bytes.Equal(roundTrip, raw) {
					t.Fatalf("pure JSON round trip: %q -> %q (%s)", raw, roundTrip, reason)
				}
				for key, property := range node.Properties() {
					if !jsontext.Value(property).IsValid(jsontext.AllowDuplicateNames(true)) {
						t.Fatalf("invalid property %q: %q", key, property)
					}
				}
			}
		}
	})
}
