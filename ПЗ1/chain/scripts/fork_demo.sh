#!/usr/bin/env bash
# Fork demo: an isolated node mines a heavier chain;
# after reconnecting, the network adopts it and orphaned
# transactions return to the mempool.
set -euo pipefail
cd "$(dirname "$0")/.."

CTL="./bin/chainctl"
N1="http://127.0.0.1:7081"
N2="http://127.0.0.1:7082"
N3="http://127.0.0.1:7083"

./scripts/start_network.sh >/dev/null
BOB="$(./bin/chainctl wallet new --seed bob | awk '/^address/{print $2}')"

$CTL mine --node "$N1" >/dev/null
sleep 0.3
echo "== common prefix: height $($CTL status --node "$N1" | awk '/^height/{print $2}') =="
echo

echo "== network partition: node3 is isolated =="
$CTL peer rm --node "$N3" "$N1" >/dev/null
$CTL peer rm --node "$N3" "$N2" >/dev/null
$CTL peer rm --node "$N1" "$N3" >/dev/null
$CTL peer rm --node "$N2" "$N3" >/dev/null
echo "node1 peers: $($CTL peer list --node "$N1" | sed 's/peers //')"
echo "node3 peers: $($CTL peer list --node "$N3" | sed 's/peers //')"
echo

echo "== branch A (node1): transfer + 2 blocks =="
$CTL send --node "$N1" --seed demo --to "$BOB" --amount 100 --fee 2 | sed 's/^/  /'
sleep 0.2
$CTL mine --node "$N1" >/dev/null
$CTL mine --node "$N1" >/dev/null
echo "node1 height $($CTL status --node "$N1" | awk '/^height/{print $2}'), work $($CTL status --node "$N1" | awk '/^total work/{print $3}')"
echo

echo "== branch B (node3): 4 blocks without the transfer =="
for _ in 1 2 3 4; do $CTL mine --node "$N3" >/dev/null; done
echo "node3 height $($CTL status --node "$N3" | awk '/^height/{print $2}'), work $($CTL status --node "$N3" | awk '/^total work/{print $3}')"
echo

echo "== reconnect and synchronize =="
$CTL peer add --node "$N1" "$N3" >/dev/null
$CTL peer add --node "$N3" "$N1" >/dev/null
$CTL sync --node "$N1"
echo
echo "node1 after sync: height $($CTL status --node "$N1" | awk '/^height/{print $2}'), tip $($CTL status --node "$N1" | awk '/^tip/{print $2}')"
echo "node3 after sync: height $($CTL status --node "$N3" | awk '/^height/{print $2}'), tip $($CTL status --node "$N3" | awk '/^tip/{print $2}')"
echo
echo "== transactions from the losing branch are back in the mempool =="
$CTL txpool --node "$N1"
echo
echo "== the pending transfer is confirmed by the next block =="
$CTL mine --node "$N1" >/dev/null
sleep 0.3
$CTL txpool --node "$N1"
echo "bob balance: $($CTL balance --node "$N1" --address "$BOB" | awk '/^balance/{print $2}')"
echo "node2 tip:   $($CTL status --node "$N2" | awk '/^tip/{print $2}')"
echo "node1 tip:   $($CTL status --node "$N1" | awk '/^tip/{print $2}')"
