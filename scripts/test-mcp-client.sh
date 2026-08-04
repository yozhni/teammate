#!/bin/bash
set -e

ADDR="${1:-127.0.0.1:8787}"
URL="http://${ADDR}/mcp"

echo "Testing MCP server at ${URL}"
echo ""

# Test 1: Check if server is running
echo "1. Checking server connectivity..."
HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" "${URL}" 2>/dev/null || echo "000")
if [ "$HTTP_CODE" = "000" ]; then
    echo "   FAIL: Cannot connect to ${URL}"
    echo "   Start server: teammate serve --transport http --addr ${ADDR}"
    exit 1
fi
echo "   OK: Server responding (HTTP ${HTTP_CODE})"

# Test 2: Send initialize request
echo ""
echo "2. Sending initialize request..."
INIT_RESPONSE=$(curl -s -X POST "${URL}" \
    -H "Content-Type: application/json" \
    -d '{
        "jsonrpc": "2.0",
        "id": 1,
        "method": "initialize",
        "params": {
            "protocolVersion": "2025-03-26",
            "capabilities": {},
            "clientInfo": {
                "name": "smoke-test",
                "version": "1.0.0"
            }
        }
    }')

if echo "$INIT_RESPONSE" | grep -q '"teammate"'; then
    echo "   OK: Server initialized as teammate"
else
    echo "   FAIL: Unexpected response"
    echo "   Response: $INIT_RESPONSE"
    exit 1
fi

# Test 3: List tools
echo ""
echo "3. Listing tools..."
TOOLS_RESPONSE=$(curl -s -X POST "${URL}" \
    -H "Content-Type: application/json" \
    -d '{
        "jsonrpc": "2.0",
        "id": 2,
        "method": "tools/list",
        "params": {}
    }')

TOOL_COUNT=$(echo "$TOOLS_RESPONSE" | grep -o '"name"' | wc -l | tr -d ' ')
if [ "$TOOL_COUNT" -ge 10 ]; then
    echo "   OK: ${TOOL_COUNT} tools available"
else
    echo "   FAIL: Expected at least 10 tools, got ${TOOL_COUNT}"
    echo "   Response: $TOOLS_RESPONSE"
    exit 1
fi

echo ""
echo "All smoke tests passed!"
