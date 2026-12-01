// Package structdata extracts JSON-LD objects from HTML script elements.
//
// Extract preserves JSON member order, duplicate names, number literals, and
// string contents using compact encoding/json/jsontext formatting. A Node
// exposes the full JSON object, its ordered properties, and its type and ID
// projections. Limits and Stats describe bounded JSON parsing and omissions.
//
// The tokenizer uses a literal MIME marker prefilter and tracks svg and math
// nesting. Entity-encoded markers and foreign-content HTML integration points
// such as foreignObject and mtext are outside its scope. The package does no
// JSON-LD expansion, reference resolution, or network access.
package structdata
