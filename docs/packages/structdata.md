---
title: structdata
parent: Packages
nav_order: 11
---

# Package `structdata`

Extract JSON-LD objects from HTML.

```go
import "github.com/alessiosavi/GoGPUtils/structdata"
```

## Overview

`Extract(body []byte, opts ...Option) ([]Node, Stats)` reads
`<script type="application/ld+json">` elements in document order. MIME type
matching is case-insensitive and accepts parameters. A leading BOM and a
surrounding HTML comment or CDATA wrapper are allowed.

Each top-level object or object in a top-level array is a candidate. For each
candidate, an object or array of objects in `@graph` also contributes nodes.
Each wrapper with a member other than `@graph` and `@context` precedes its children and
retains its complete JSON, including `@graph`. Children are emitted in order,
and graphs nested inside a child are expanded the same way.

```go
page := []byte(`<script type="application/ld+json">
  {"@type": "Product", "@id": "#kettle", "price": 49.90, "gtin13": "0012345678905"}
</script>`)

nodes, stats := structdata.Extract(page)
for _, node := range nodes {
    fmt.Println(node.Types(), node.ID())
    for name, value := range node.Properties() {
        fmt.Printf("%s = %s\n", name, value)
    }
}
fmt.Println(stats.Blocks, stats.Nodes)
```

## Node accessors

| Accessor | Result |
| --- | --- |
| `JSON() json.RawMessage` | A copy of the complete compact JSON object |
| `Properties() iter.Seq2[string, json.RawMessage]` | Decoded names and copies of their JSON values in source order, including duplicates |
| `Types() []string` | String entries from the first `@type` member, with a single string returned as one entry |
| `ID() string` | The first `@id` member if it is a string, or the empty string |

Formatting follows `encoding/json/jsontext.Value.Format` with duplicate names
allowed. It preserves member order and number literals such as `49.90` and
`1e9999`. It decodes escapes such as `\u00e0` and `\/` without HTML escaping
or rewriting string contents. The returned bytes are suitable as JSON data.
Use HTML-safe serialization if embedding the data in a new script element.

The zero `Node` has nil JSON, nil types, an empty ID, and no properties. Nodes
own their data independently of the input page. Accessors can be called
concurrently and callers can modify the returned slices.

## Limits and stats

Use `WithLimits(Limits{...})` to configure the JSON parsing budgets. Each zero
or negative field selects its default.

| Field | Default | What it bounds |
| --- | ---: | --- |
| `Blocks` | 64 | Matching blocks eligible for parsing |
| `BlockBytes` | 256 KiB | Raw payload bytes per block, before removing wrappers or whitespace |
| `TotalBytes` | 512 KiB | Raw payload bytes admitted for parsing across blocks |
| `Depth` | 16 | Nested JSON objects and arrays, including a container at the root |

An oversized block leaves the remaining page byte budget available for smaller
blocks. An admitted block uses the budget even when its JSON is invalid. The
token scan checks depth before formatting. The underlying JSON decoder
supports up to 10,000 levels.

`Stats.Blocks` includes skipped matching blocks. `Stats.Nodes` is the number
of returned nodes. `Stats.Skipped` has an entry for each observed skip reason.

| Reason | Counts |
| --- | --- |
| `Malformed` | Blocks without exactly one syntactically valid JSON value |
| `TooLarge` | Blocks that exceed the per-block or remaining page byte budget |
| `TooDeep` | Blocks exceeding the nesting limit |
| `TooMany` | Complete blocks past the matching block budget |
| `InvalidUnicode` | Blocks with invalid UTF-8 bytes or unpaired UTF-16 surrogate escapes |
| `Unterminated` | Matching scripts without a complete closing tag |
| `Unsupported` | Candidate nodes that are not objects, including individual non-object array elements |

## Scope

Pages without a literal `ld+json` marker bypass HTML tokenization. A page
whose only markers encode characters as HTML entities can be missed. The
tokenizer tracks `svg` and `math` nesting for CDATA in foreign scripts and
styles and for self-closing foreign scripts. HTML breakout start tags inside
foreign content restore HTML tokenization. Use CDATA for literal markup such
as `</script>` inside a foreign script's JSON strings. HTML integration points
such as `foreignObject` and MathML `mtext` are beyond this model. The JSON
parsing limits apply after HTML tokenization. On a matching page, the
tokenizer can buffer a large token, including an unrelated script.

Extraction is local. It covers JSON-LD embedded in script elements. Context
expansion, reference or URL resolution, microdata, RDFa, and OpenGraph are
outside the package's scope.
