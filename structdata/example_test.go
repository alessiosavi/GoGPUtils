package structdata_test

import (
	"fmt"

	"github.com/alessiosavi/GoGPUtils/structdata"
)

func ExampleExtract() {
	body := []byte(`<script type="application/ld+json">
		{"@type": "Product", "@id": "#kettle", "price": 49.90, "gtin13": "0012345678905"}
	</script>`)
	nodes, stats := structdata.Extract(body)
	fmt.Println(stats.Blocks, stats.Nodes)
	for _, node := range nodes {
		fmt.Println(node.Types(), node.ID())
		fmt.Println(string(node.JSON()))
	}
	// Output:
	// 1 1
	// [Product] #kettle
	// {"@type":"Product","@id":"#kettle","price":49.90,"gtin13":"0012345678905"}
}

func ExampleNode_Properties() {
	body := []byte(`<script type="application/ld+json">{"price":49.90,"sku":"00123","price":50.00}</script>`)
	nodes, _ := structdata.Extract(body)
	for key, value := range nodes[0].Properties() {
		fmt.Printf("%s = %s\n", key, value)
	}
	// Output:
	// price = 49.90
	// sku = "00123"
	// price = 50.00
}

func ExampleWithLimits() {
	body := []byte(`<script type="application/ld+json">{"name":"Kettle"}</script>
		<script type="application/ld+json">{"name":"Cup"}</script>`)
	nodes, stats := structdata.Extract(body, structdata.WithLimits(structdata.Limits{Blocks: 1}))
	fmt.Println(len(nodes), stats.Skipped[structdata.TooMany])
	// Output: 1 1
}
