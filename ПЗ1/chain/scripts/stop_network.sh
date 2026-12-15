#!/usr/bin/env bash
# Stops nodes started by start_network.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
DATA="${1:-data}"

for f in "$DATA"/node*.pid; do
  [ -e "$f" ] || continue
  pid="$(cat "$f")"
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    for _ in $(seq 1 30); do
      kill -0 "$pid" 2>/dev/null || break
      sleep 0.1
    done
    kill -9 "$pid" 2>/dev/null || true
  fi
  rm -f "$f"
done

echo "nodes stopped"
