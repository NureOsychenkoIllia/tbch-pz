#!/usr/bin/env bash
# Compact status table for three nodes and balances.
set -euo pipefail
cd "$(dirname "$0")/.."

DEMO="$(./bin/chainctl wallet new --seed demo | awk '/^address/{print $2}')"
BOB="$(./bin/chainctl wallet new --seed bob | awk '/^address/{print $2}')"

python3 - "$DEMO" "$BOB" <<'PY'
import json, sys, urllib.request

demo, bob = sys.argv[1], sys.argv[2]
def get(url):
    with urllib.request.urlopen(url, timeout=5) as r:
        return json.load(r)

print(f"{'node':<7}{'height':<8}{'work':<8}{'mempool':<9}{'difficulty':<11}tip")
tips = []
for n, port in ((1, 7081), (2, 7082), (3, 7083)):
    s = get(f"http://127.0.0.1:{port}/status")
    tips.append(s["tip"])
    print(f"node{n:<3}{s['height']:<8}{s['total_work']:<8}{s['mempool']:<9}{s['difficulty']:<11}{s['tip'][:24]}…")

print()
print("all nodes have the same tip:", len(set(tips)) == 1)
print("demo balance:", get(f"http://127.0.0.1:7081/account/{demo}")["balance"],
      " nonce:", get(f"http://127.0.0.1:7081/account/{demo}")["nonce"])
print("bob  balance:", get(f"http://127.0.0.1:7081/account/{bob}")["balance"])
PY
