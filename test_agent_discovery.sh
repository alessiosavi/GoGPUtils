#!/bin/bash
set -e

echo "=== GoGPUtils Agent Discovery Integration Test ==="
echo

# Test 1: Skill file exists and has content
echo "[TEST 1] Verify skill file"
if [ ! -f "docs/superpowers/skills/gputils/SKILL.md" ]; then
	echo "FAIL: Skill file not found"
	exit 1
fi
if ! grep -q "sliceutil.Filter" "docs/superpowers/skills/gputils/SKILL.md"; then
	echo "FAIL: Skill missing key function reference"
	exit 1
fi
echo "PASS: Skill file exists and references key functions"
echo

# Tests 2 and 3 need a locally generated graph.
graph_file="graphify-out/graph.json"
graph_checks_skipped=false
if [ -f "$graph_file" ]; then
	echo "[TEST 2] Verify graph JSON"
	python3 - "$graph_file" <<'PY'
import json
import sys

with open(sys.argv[1]) as f:
    data = json.load(f)
if 'nodes' not in data:
    sys.exit('FAIL: Missing nodes')
if 'links' not in data:
    sys.exit('FAIL: Missing links')
if len(data['nodes']) == 0:
    sys.exit('FAIL: Empty nodes')
print(f'PASS: Graph has {len(data["nodes"])} nodes, {len(data["links"])} edges')
print()
print('[TEST 3] Verify key graph nodes', flush=True)

nodes = {n['id'] for n in data['nodes']}
required = [
    'sliceutil', 'stringutil', 'mathutil', 'fileutil', 'cryptoutil', 'randutil',
    'collection', 'textnorm', 'cache', 'minhash',
]
for pkg in required:
    if not any(pkg in node for node in nodes):
        sys.exit(f'FAIL: Missing package: {pkg}')
print(f'PASS: All {len(required)} core packages found in graph')
PY
elif [ -e "$graph_file" ] || [ -L "$graph_file" ]; then
	echo "[TEST 2] FAIL: $graph_file is not a regular file"
	exit 1
else
	graph_checks_skipped=true
	echo "[TEST 2] SKIP: Graph JSON unavailable. Run 'graphify .' to build it."
	echo "[TEST 3] SKIP: Key graph nodes unavailable. Run 'graphify .' to build the graph."
fi
echo

# Test 4: MCP config exists (optional, may not be committed yet)
echo "[TEST 4] Verify MCP configuration"
if [ -f ".opencode/mcp.json" ]; then
	if grep -q "gputils-graphify" ".opencode/mcp.json"; then
		echo "PASS: MCP configuration found"
	else
		echo "WARN: MCP config exists but missing gputils-graphify"
	fi
else
	echo "WARN: MCP config not found (manual configuration may be needed)"
fi
echo

# Test 5: Verify skill can be parsed (YAML frontmatter)
echo "[TEST 5] Verify skill YAML frontmatter"
python3 -c "
import re
with open('docs/superpowers/skills/gputils/SKILL.md') as f:
    content = f.read()
assert content.startswith('---'), 'Missing YAML frontmatter start'
assert 'name: gputils-reference' in content, 'Missing name field'
assert 'description:' in content, 'Missing description field'
print('PASS: YAML frontmatter valid')
"
echo

if [ "$graph_checks_skipped" = true ]; then
	echo "=== Integration tests completed with graph checks skipped ==="
else
	echo "=== All integration tests passed ==="
fi
