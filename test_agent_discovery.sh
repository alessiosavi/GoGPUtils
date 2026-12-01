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
incomplete_checks=""
if [ -f "$graph_file" ]; then
	echo "[TEST 2] Verify graph JSON"
	python3 - "$graph_file" <<'PY'
import json
import os
import sys

try:
    with open(sys.argv[1]) as f:
        data = json.load(f)
except (OSError, ValueError) as err:
    sys.exit(f'FAIL: Cannot read graph JSON: {err}')
if not isinstance(data, dict):
    sys.exit('FAIL: Graph JSON must be an object')
for key in ('nodes', 'links'):
    items = data.get(key)
    if not isinstance(items, list) or not all(isinstance(item, dict) for item in items):
        sys.exit(f'FAIL: Graph {key} must be a list of objects')
nodes = data['nodes']
if not nodes:
    sys.exit('FAIL: Empty nodes')
print(f'PASS: Graph has {len(nodes)} nodes, {len(data["links"])} edges')
print()
print('[TEST 3] Verify key graph nodes', flush=True)

packages = set()
for node in nodes:
    source = node.get('source_file')
    if isinstance(source, str) and source:
        parts = os.path.relpath(source).split(os.sep, 1)
        if len(parts) == 2:
            packages.add(parts[0])

required = [
    'sliceutil', 'stringutil', 'mathutil', 'fileutil', 'cryptoutil', 'randutil',
    'collection', 'textnorm', 'cache', 'minhash',
]
for pkg in required:
    if pkg not in packages:
        sys.exit(f'FAIL: Missing package: {pkg}')
print(f'PASS: All {len(required)} core packages found in graph')
PY
elif [ -e "$graph_file" ] || [ -L "$graph_file" ]; then
	echo "[TEST 2] FAIL: $graph_file is not a regular file"
	exit 1
else
	incomplete_checks="graph checks skipped"
	echo "[TEST 2] SKIP: Graph JSON unavailable. Run 'graphify update .' to build it."
	echo "[TEST 3] SKIP: Key graph nodes unavailable. Run 'graphify update .' to build the graph."
fi
echo

# Test 4: MCP config exists (optional, may not be committed yet)
echo "[TEST 4] Verify MCP configuration"
mcp_warning=""
if [ ! -f ".opencode/mcp.json" ]; then
	mcp_warning="MCP config not found"
elif python3 - .opencode/mcp.json <<'PY'
import json
import sys

try:
    with open(sys.argv[1]) as f:
        config = json.load(f)
except (OSError, ValueError):
    sys.exit(1)
servers = config.get('mcpServers') if isinstance(config, dict) else None
if not isinstance(servers, dict) or 'gputils-graphify' not in servers:
    sys.exit(1)
PY
then
	echo "PASS: MCP configuration found"
else
	mcp_warning="MCP config does not define gputils-graphify"
fi
if [ -n "$mcp_warning" ]; then
	echo "WARN: $mcp_warning"
	incomplete_checks="${incomplete_checks:+$incomplete_checks and }$mcp_warning"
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

if [ -n "$incomplete_checks" ]; then
	echo "=== Integration tests completed with $incomplete_checks ==="
else
	echo "=== All integration tests passed ==="
fi
