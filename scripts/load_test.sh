#!/usr/bin/env bash
# load_test.sh — Send repeated POST /analyze requests to logserver using hey.
#
# Usage:
#   ./scripts/load_test.sh [server_url] [sample_file] [requests] [concurrency]
#
# Defaults:
#   server_url  = http://localhost:8080
#   sample_file = testdata/sample_100k.log
#   requests    = 200
#   concurrency = 10
set -euo pipefail

SERVER_URL="${1:-http://localhost:8080}"
SAMPLE_FILE="${2:-testdata/sample_100k.log}"
REQUESTS="${3:-200}"
CONCURRENCY="${4:-10}"
LINES_PER_REQUEST=200

# --- prerequisite checks ---
if ! command -v hey &>/dev/null; then
    echo "ERROR: hey not found. Install with: go install github.com/rakyll/hey@latest" >&2
    exit 1
fi

if ! command -v python3 &>/dev/null; then
    echo "ERROR: python3 not found. It is required to build the JSON payload." >&2
    exit 1
fi

if [[ ! -f "$SAMPLE_FILE" ]]; then
    echo "ERROR: sample file not found: $SAMPLE_FILE" >&2
    echo "Generate it with: go run ./scripts/gen_logs.go 100000 testdata/sample_100k.log" >&2
    exit 1
fi

# --- build JSON payload from the first N lines of the sample file ---
TMPFILE=$(mktemp /tmp/logserver_payload_XXXXXX.json)
trap 'rm -f "$TMPFILE"' EXIT

python3 - "$SAMPLE_FILE" "$LINES_PER_REQUEST" "$TMPFILE" <<'PYEOF'
import json, sys

sample_file  = sys.argv[1]
lines_count  = int(sys.argv[2])
output_file  = sys.argv[3]

with open(sample_file) as f:
    lines = [f.readline().rstrip() for _ in range(lines_count)]

with open(output_file, "w") as out:
    json.dump({"lines": lines}, out)
PYEOF

echo "Load test configuration:"
echo "  Target      : $SERVER_URL/analyze"
echo "  Requests    : $REQUESTS"
echo "  Concurrency : $CONCURRENCY"
echo "  Lines/req   : $LINES_PER_REQUEST"
echo ""

hey -n "$REQUESTS" \
    -c "$CONCURRENCY" \
    -m POST \
    -H "Content-Type: application/json" \
    -D "$TMPFILE" \
    "$SERVER_URL/analyze"
