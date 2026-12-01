package structdata_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/alessiosavi/GoGPUtils/structdata"
)

const scriptStart = `<script type="application/ld+json">`

func script(payload string) string { return scriptStart + payload + "</script>" }

func TestExtractAcme(t *testing.T) {
	nodes := checkExtract(t, acmePage(t), 2, nil,
		`{"@context":"https://schema.org","@type":"Product","name":"Acme Kettle","sku":"AK-1","gtin13":"0012345678905","brand":{"@type":"Brand","name":"Acme"},"offers":{"@type":"Offer","price":"49.90","priceCurrency":"EUR","availability":"https://schema.org/InStock"}}`,
		`{"@context":"https://schema.org","@type":"FAQPage","mainEntity":[{"@type":"Question","name":"Is it dishwasher safe?","acceptedAnswer":{"@type":"Answer","text":"No."}}]}`,
	)
	if got := nodes[0].Types(); !slices.Equal(got, []string{"Product"}) {
		t.Errorf("product types = %q", got)
	}
	for name, value := range nodes[0].Properties() {
		if name == "gtin13" {
			if string(value) != `"0012345678905"` {
				t.Errorf("gtin13 = %s", value)
			}
			return
		}
	}
	t.Error("missing gtin13 property")
}

func acmePage(t testing.TB) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/acme-product.html")
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestExtractFormatting(t *testing.T) {
	body := script(`{
		"Citt\u00e0\u2028\u2029": "Citt\u00e0\u2028\u2029\u0000\uD83D\uDE00",
		"slash": "a\/b", "replacement": "�",
		"price": 49.90, "price": 1.2e+3, "huge": 1e9999, "gtin": "00123",
		"html": "<b>Acme</b> &amp; kettle", "sku": "AK<XL>",
		"name": "Model <XL> 2026", "url": "?a=1&not=2",
		"closing": "\u003c/script>", "nested": [[true, {"\"x": null, "q": " a  b\r\n\t " }]]
	}`)
	// The line and paragraph separators are literal UTF-8 bytes. NUL is escaped.
	const want = "{\"Città\u2028\u2029\":\"Città\u2028\u2029\\u0000😀\"," +
		`"slash":"a/b","replacement":"�","price":49.90,"price":1.2e+3,"huge":1e9999,"gtin":"00123",` +
		`"html":"<b>Acme</b> &amp; kettle","sku":"AK<XL>","name":"Model <XL> 2026","url":"?a=1&not=2",` +
		`"closing":"</script>","nested":[[true,{"\"x":null,"q":" a  b\r\n\t "}]]}`
	page := []byte(body)
	checkExtract(t, page, 1, nil, want)
	if string(page) != body {
		t.Error("Extract modified the input")
	}
}

func TestExtractScripts(t *testing.T) {
	const want = `{"ok":true}`
	for _, tc := range []struct {
		name, body string
		blocks     int
		skipped    map[structdata.Reason]int
		want       []string
	}{
		{name: "ASCII MIME parameters and comment", body: "\uFEFF" +
			`<SCRIPT src="example.js" TYPE="  APPLICATION/Ld+JsOn ; charset=utf-8"> ` +
			"\uFEFF <!--\r\n " + want + " -->\r\n</sCrIpT>", blocks: 1, want: []string{want}},
		{name: "CDATA and inner BOM", body: script("<![CDATA[\n\uFEFF" + want + "\n]]>"),
			blocks: 1, want: []string{want}},
		{name: "foreign self closing", body: `<svg><math><script type="application/ld+json" /></math>` +
			`<script /></svg>` + script(want), blocks: 1, want: []string{want}},
		{name: "HTML self closing syntax", body: `<script type="application/ld+json" />` +
			want + "</script>" + script("{}"), blocks: 2, want: []string{want, "{}"}},
		{name: "foreign CDATA ignored", body: "<svg><![CDATA[" + script("{}") + "]]></svg>" +
			script(want), blocks: 1, want: []string{want}},
		{name: "SVG script CDATA", body: "<svg>" + script(`<![CDATA[{"value":"</script> &amp;"}]]>`) + "</svg>" +
			script(want), blocks: 2, want: []string{`{"value":"</script> &amp;"}`, want}},
		{name: "SVG script retains raw payload", body: "<svg>" + script(`{"value":"<script type='application/ld+json'>"}`) + "</svg>",
			blocks: 1, want: []string{`{"value":"<script type='application/ld+json'>"}`}},
		{name: "SVG style CDATA", body: "<svg><style><![CDATA[</style>" +
			script(`{"phantom":true}`) + "]]></style></svg>" + script(want), blocks: 1, want: []string{want}},
		{name: "HTML breakout from unclosed SVG", body: `<svg><g><p>HTML</p><script type="application/ld+json" />` +
			want + "</script>", blocks: 1, want: []string{want}},
		{name: "HTML breakout from nested foreign content", body: `<svg><math><br /><style>` + script("{}") +
			`</style><script type="application/ld+json" />` + want + "</script>", blocks: 1, want: []string{want}},
		{name: "font color breaks out", body: `<math><font data-x="x" COLOR=""><script type="application/ld+json" />` +
			want + "</script>", blocks: 1, want: []string{want}},
		{name: "font with unrelated attribute stays foreign", body: `<svg><font id="x"><script type="application/ld+json" />` +
			"</font></svg>" + script(want), blocks: 1, want: []string{want}},
		{name: "non-candidates", body: `<script type="application/javascript">ld+json</script>` +
			`<script type="application/ld+jsonx">{}</script><script data-type="application/ld+json">{}</script>` +
			`<script type="application/ld+jſon">{}</script>` +
			`<!--` + script("{}") + `--><textarea>` + script("{}") + `</textarea>` +
			`<script type="text/plain" type="application/ld+json">{}</script>`},
		{name: "unterminated script", body: script(want) + scriptStart + `{"x":0}</scrip`, blocks: 2,
			skipped: skips(structdata.Unterminated, 1), want: []string{want}},
		{name: "without marker", body: `<script>{"x":0}</script><p>Visible.</p>`},
		{name: "entity-encoded marker only", body: `<script type="application/ld&#43;json">{}</script>`},
		{name: "empty block", body: script(" \r\n "), blocks: 1, skipped: skips(structdata.Malformed, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkExtract(t, []byte(tc.body), tc.blocks, tc.skipped, tc.want...)
		})
	}
}

func TestExtractSelection(t *testing.T) {
	page := script(`{"@graph":[{"@id":"#a","@graph":[{"@id":"#nested"}]},null,[{"@id":"#array"}],{"@id":"#b"}]}`) +
		script(`[false,{"@id":"#c"},{"@context":"ctx","@graph":[{"@id":"#d"}]},7,{"@graph":{"@id":"#e"}},{}]`) +
		script(`{"@graph":[{"@id":"#f"}],"@graph":[{"@id":"#g"}]}`) +
		script(`{"@graph":true}`) + script(`"scalar"`)
	checkExtract(t, []byte(page), 5, skips(structdata.Unsupported, 6),
		`{"@id":"#a","@graph":[{"@id":"#nested"}]}`, `{"@id":"#b"}`, `{"@id":"#c"}`,
		`{"@context":"ctx","@graph":[{"@id":"#d"}]}`, `{"@id":"#d"}`, `{"@id":"#e"}`, "{}",
		`{"@id":"#f"}`, `{"@id":"#g"}`)
}

func TestNodeAccessors(t *testing.T) {
	const value = `{"@context":"ctx","@\u0074ype":["Pr\u006fduct",4,"Thing",""],"@id":"#\u00e9","@type":"ignored","@id":"ignored","image":["<logo>"],"price":49.90,"price":1e9999}`
	const want = `{"@context":"ctx","@type":["Product",4,"Thing",""],"@id":"#é","@type":"ignored","@id":"ignored","image":["<logo>"],"price":49.90,"price":1e9999}`
	page := []byte(script(value))
	node := checkExtract(t, page, 1, nil, want)[0]
	clear(page)
	if got := node.ID(); got != "#é" {
		t.Errorf("ID() = %q", got)
	}
	types := node.Types()
	if !slices.Equal(types, []string{"Product", "Thing", ""}) {
		t.Fatalf("Types() = %q", types)
	}
	types[0] = "changed"
	if node.Types()[0] != "Product" {
		t.Error("Types aliases node state")
	}

	var members []string
	properties := node.Properties()
	for key, value := range properties {
		members = append(members, key+"="+string(value))
		clear(value)
	}
	wantMembers := []string{`@context="ctx"`, `@type=["Product",4,"Thing",""]`, `@id="#é"`, `@type="ignored"`,
		`@id="ignored"`, `image=["<logo>"]`, "price=49.90", "price=1e9999"}
	if !slices.Equal(members, wantMembers) {
		t.Errorf("members = %q, want %q", members, wantMembers)
	}
	for key := range properties {
		if key != "@context" {
			t.Errorf("second iteration starts at %q", key)
		}
		break
	}

	copyJSON := node.JSON()
	clear(copyJSON)
	if got := string(node.JSON()); got != want {
		t.Errorf("mutation of returned values changed node JSON to %q", got)
	}
}

func TestNodeMissingOrUnsupportedProjections(t *testing.T) {
	const badFirst = `{"@type":null,"@type":"Other","@id":3,"@id":"#other"}`
	const scalarType = `{"@type":"Product"}`
	nodes := checkExtract(t, []byte(script("["+badFirst+","+scalarType+",{}]")), 1, nil, badFirst, scalarType, "{}")
	for _, node := range []structdata.Node{nodes[0], nodes[2], {}} {
		if node.ID() != "" || len(node.Types()) != 0 {
			t.Errorf("unexpected projections for %s", node.JSON())
		}
	}
	if got := nodes[1].Types(); !slices.Equal(got, []string{"Product"}) {
		t.Errorf("string Types() = %q", got)
	}
	var zero structdata.Node
	if zero.JSON() != nil {
		t.Error("zero node has JSON")
	}
	for range zero.Properties() {
		t.Error("zero node has a property")
	}
}

func TestConcurrentExtractAndAccessors(t *testing.T) {
	const want = `{"@type":"Product","@id":"#a"}`
	page := []byte(script(want))
	opt := structdata.WithLimits(structdata.Limits{Blocks: 1})
	node := assertExtract(t, page, 1, nil, []string{want}, opt)[0]
	properties := node.Properties()
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			assertExtract(t, page, 1, nil, []string{want}, opt)
			for _, value := range properties {
				clear(value)
			}
			clear(node.JSON())
			clear(node.Types())
			if node.ID() != "#a" || string(node.JSON()) != want {
				t.Error("copies altered the shared node")
			}
		})
	}
}

func TestExtractLimits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		page    string
		limits  structdata.Limits
		blocks  int
		reason  structdata.Reason
		skipped int
		want    []string
	}{
		{"blocks at limit", script("{}") + script(`{"x":0}`), structdata.Limits{Blocks: 2}, 2, "", 0, []string{"{}", `{"x":0}`}},
		{"blocks over limit", script("{}") + script(`{"x":0}`), structdata.Limits{Blocks: 1}, 2, structdata.TooMany, 1, []string{"{}"}},
		{"block bytes at limit", script(" {}"), structdata.Limits{BlockBytes: 3}, 1, "", 0, []string{"{}"}},
		{"block bytes over limit", script(" {}") + script("{}"), structdata.Limits{BlockBytes: 2}, 2, structdata.TooLarge, 1, []string{"{}"}},
		{"total bytes at limit", script("{}") + script("{}"), structdata.Limits{TotalBytes: 4}, 2, "", 0, []string{"{}", "{}"}},
		{"total bytes over limit", script("{}") + script("{}"), structdata.Limits{TotalBytes: 3}, 2, structdata.TooLarge, 1, []string{"{}"}},
		{"total budget available later", script("{}") + script(" {  }") + script("{}"), structdata.Limits{TotalBytes: 4}, 3, structdata.TooLarge, 1, []string{"{}", "{}"}},
		{"wrappers counted before stripping", script("<!--{}-->"), structdata.Limits{BlockBytes: 8}, 1, structdata.TooLarge, 1, nil},
		{"depth at limit", script(`[{"x":[]}]`), structdata.Limits{Depth: 3}, 1, "", 0, []string{`{"x":[]}`}},
		{"depth over limit", script(`[{"x":[]}]`) + script("{}"), structdata.Limits{Depth: 2}, 2, structdata.TooDeep, 1, []string{"{}"}},
		{"depth over limit in object value", script(`{"x":[]}`), structdata.Limits{Depth: 1}, 1, structdata.TooDeep, 1, nil},
		{"object in first name position", script(`{{}}`), structdata.Limits{Depth: 1}, 1, structdata.Malformed, 1, nil},
		{"array in later name position", script(`{"x":0,[]}`), structdata.Limits{Depth: 1}, 1, structdata.Malformed, 1, nil},
		{"zero limits", script("{}"), structdata.Limits{}, 1, "", 0, []string{"{}"}},
		{"negative limits", script("{}"), structdata.Limits{Blocks: -1, BlockBytes: -1, TotalBytes: -1, Depth: -1}, 1, "", 0, []string{"{}"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var skipped map[structdata.Reason]int
			if tc.skipped != 0 {
				skipped = skips(tc.reason, tc.skipped)
			}
			assertExtract(t, []byte(tc.page), tc.blocks, skipped, tc.want, structdata.WithLimits(tc.limits))
		})
	}
}

func TestExtractBudgetChargesMalformedPayload(t *testing.T) {
	assertExtract(t, []byte(script("{?}")+script("{}")), 2,
		map[structdata.Reason]int{structdata.Malformed: 1, structdata.TooLarge: 1},
		nil, structdata.WithLimits(structdata.Limits{TotalBytes: 4}))
}

func TestExtractHostile(t *testing.T) {
	const survivor = `{"id":"survivor"}`
	for _, tc := range []struct {
		name, payload string
		reason        structdata.Reason
	}{
		{"depth 10000", strings.Repeat("[", 10000) + strings.Repeat("]", 10000), structdata.TooDeep},
		{"block 1 MiB", `{"x":"` + strings.Repeat("x", 1<<20) + `"}`, structdata.TooLarge},
		{"invalid UTF-8", "{\"x\":\"\xff\"}", structdata.InvalidUnicode},
		{"lone high surrogate", `{"x":"\uD800"}`, structdata.InvalidUnicode},
		{"lone low surrogate in key", `{"\uDC00":1}`, structdata.InvalidUnicode},
		{"malformed escape", `{"x":"\uGGGG"}`, structdata.Malformed},
		{"truncated JSON", `[{},`, structdata.Malformed},
		{"trailing data", `{} {}`, structdata.Malformed},
		{"raw NUL", "{\"x\":\"\x00\"}", structdata.Malformed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkExtract(t, []byte(script(tc.payload)+script(survivor)), 2, skips(tc.reason, 1), survivor)
		})
	}
	t.Run("1000 scripts", func(t *testing.T) {
		want := make([]string, 64)
		for i := range want {
			want[i] = fmt.Sprintf(`{"sequence":%d}`, i)
		}
		var page strings.Builder
		for i := range 1000 {
			page.WriteString(script(fmt.Sprintf(`{"sequence":%d}`, i)))
		}
		checkExtract(t, []byte(page.String()), 1000, skips(structdata.TooMany, 936), want...)
	})
	t.Run("large unrelated script", func(t *testing.T) {
		page := "<script>" + strings.Repeat("x", 10<<20) + "</script>" + script(survivor)
		checkExtract(t, []byte(page), 1, nil, survivor)
	})
}

func skips(reason structdata.Reason, count int) map[structdata.Reason]int {
	return map[structdata.Reason]int{reason: count}
}

func checkExtract(t *testing.T, body []byte, blocks int, skipped map[structdata.Reason]int, want ...string) []structdata.Node {
	t.Helper()
	return assertExtract(t, body, blocks, skipped, want)
}

func assertExtract(t *testing.T, body []byte, blocks int, skipped map[structdata.Reason]int, want []string, opts ...structdata.Option) []structdata.Node {
	t.Helper()
	nodes, stats := structdata.Extract(body, opts...)
	if stats.Blocks != blocks || stats.Nodes != len(want) || !maps.Equal(stats.Skipped, skipped) {
		t.Errorf("stats = %+v, want blocks=%d nodes=%d skipped=%v", stats, blocks, len(want), skipped)
	}
	if len(nodes) != len(want) {
		t.Fatalf("got %d nodes, want %d", len(nodes), len(want))
	}
	for i, node := range nodes {
		if got := node.JSON(); !bytes.Equal(got, []byte(want[i])) {
			t.Errorf("node %d = %q, want %q", i, got, want[i])
		}
	}
	return nodes
}

var _ func(structdata.Node) json.RawMessage = structdata.Node.JSON
