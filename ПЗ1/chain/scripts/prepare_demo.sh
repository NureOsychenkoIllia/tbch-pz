#!/usr/bin/env bash
# Demo: three nodes, a transfer, mining and synchronization.
set -euo pipefail
cd "$(dirname "$0")/.."

./scripts/start_network.sh >/dev/null
BOB="$(./bin/chainctl wallet new --seed bob | awk '/^address/{print $2}')"
CTL="./bin/chainctl"
N1="${BASE:-http://127.0.0.1:7081}"
N2="${BASE:-http://127.0.0.1:7082}"
N3="${BASE:-http://127.0.0.1:7083}"

$CTL mine --node "$N1" >/dev/null
TXID="$($CTL send --node "$N1" --seed demo --to "$BOB" --amount 100 --fee 2 | awk '/^tx id/{print $3}')"
echo "transfer submitted: 100 coins, fee 2, tx ${TXID:0:16}…"
sleep 0.4
$CTL mine --node "$N2" >/dev/null
sleep 0.3
$CTL mine --node "$N3" >/dev/null
sleep 0.2
$CTL mine --node "$N1" >/dev/null
sleep 0.4

./scripts/show_network.sh
