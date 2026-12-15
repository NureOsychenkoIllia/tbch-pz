#!/usr/bin/env bash
# Starts three nodes on ports 7081-7083.
set -euo pipefail
cd "$(dirname "$0")/.."

BASE="${BASE:-http://127.0.0.1}"
P1="${P1:-7081}"
P2="${P2:-7082}"
P3="${P3:-7083}"
DIFF="${DIFF:-2}"
DATA="${DATA:-data}"

./scripts/stop_network.sh "$DATA" >/dev/null 2>&1 || true
if [ ! -x bin/node ]; then go build -o bin/ ./cmd/...; fi

rm -rf "$DATA" logs
mkdir -p "$DATA" logs

start() {
  local n="$1" port="$2" peers="$3"
  ./bin/node \
    --addr "127.0.0.1:${port}" \
    --id "node${n}" \
    --data "${DATA}/node${n}" \
    --seed "node${n}" \
    --difficulty "${DIFF}" \
    --peers "$peers" \
    >"logs/node${n}.log" 2>&1 &
  echo $! >"${DATA}/node${n}.pid"
}

start 1 "$P1" "${BASE}:${P2},${BASE}:${P3}"
start 2 "$P2" "${BASE}:${P1},${BASE}:${P3}"
start 3 "$P3" "${BASE}:${P1},${BASE}:${P2}"

for port in "$P1" "$P2" "$P3"; do
  for _ in $(seq 1 50); do
    if curl -fsS "http://127.0.0.1:${port}/health" >/dev/null 2>&1; then
      break
    fi
    sleep 0.1
  done
done

echo "three nodes started:"
for port in "$P1" "$P2" "$P3"; do
  curl -fsS "http://127.0.0.1:${port}/status" | tr -d '\n' | sed 's/  */ /g'
  echo
done
