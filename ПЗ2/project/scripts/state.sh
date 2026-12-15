#!/usr/bin/env bash
# Prints campaign states and token supply.
set -euo pipefail
cd "$(dirname "$0")/.."
RPC="${RPC_URL:-http://127.0.0.1:8545}"
DEP="deployments/31337.json"
FUND=$(python3 -c "import json;print(json.load(open('$DEP'))['crowdfunding'])")
TOKEN=$(python3 -c "import json;print(json.load(open('$DEP'))['token'])")
NAMES=(None Active Successful Failed Paid)
COUNT=$(cast call "$FUND" 'campaignCount()(uint256)' --rpc-url "$RPC")
for ((i = 0; i < COUNT; i++)); do
  code=$(cast call "$FUND" 'stateOf(uint256)(uint8)' "$i" --rpc-url "$RPC")
  echo "campaign $i: state=${NAMES[$code]}"
done
echo "token supply: $(cast call "$TOKEN" 'totalSupply()(uint256)' --rpc-url "$RPC")"
