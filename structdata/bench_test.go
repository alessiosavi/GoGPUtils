package structdata_test

import (
	"bytes"
	"testing"

	"github.com/alessiosavi/GoGPUtils/internal/benchkit"
	"github.com/alessiosavi/GoGPUtils/structdata"
)

func BenchmarkExtract(b *testing.B) {
	b.Run("case=acme", func(b *testing.B) {
		benchmarkExtract(b, acmePage(b))
	})
	b.Run("case=no-jsonld-10MiB", func(b *testing.B) {
		const paragraphBytes = 256
		const start, end = "<p>", "</p>"
		text := benchkit.Text(paragraphBytes-len(start)-len(end), benchkit.ASCII)
		page := bytes.Repeat([]byte(start+text+end), (10<<20)/paragraphBytes)
		benchmarkExtract(b, page)
	})
}

func benchmarkExtract(b *testing.B, page []byte) {
	b.Helper()
	b.SetBytes(int64(len(page)))
	b.ReportAllocs()
	for b.Loop() {
		structdata.Extract(page)
	}
}

func BenchmarkWithLimits(b *testing.B) {
	limits := structdata.Limits{Blocks: 8, BlockBytes: 64 << 10}
	b.ReportAllocs()
	for b.Loop() {
		structdata.WithLimits(limits)
	}
}

func BenchmarkNode_JSON(b *testing.B) {
	node := acmeNode(b)
	b.ReportAllocs()
	for b.Loop() {
		node.JSON()
	}
}

func BenchmarkNode_Types(b *testing.B) {
	node := acmeNode(b)
	b.ReportAllocs()
	for b.Loop() {
		node.Types()
	}
}

func BenchmarkNode_ID(b *testing.B) {
	nodes, _ := structdata.Extract([]byte(script(`{"@type":"Product","@id":"#acme","sku":"AK-1"}`)))
	node := nodes[0]
	b.ReportAllocs()
	for b.Loop() {
		node.ID()
	}
}

func BenchmarkNode_Properties(b *testing.B) {
	node := acmeNode(b)
	b.ReportAllocs()
	for b.Loop() {
		for range node.Properties() {
		}
	}
}

func acmeNode(b *testing.B) structdata.Node {
	b.Helper()
	nodes, _ := structdata.Extract(acmePage(b))
	return nodes[0]
}
