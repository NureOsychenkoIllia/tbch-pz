#!/usr/bin/env bash
# Local demo: author registration, three campaigns, contributions,
# success, failure, refunds, rewards and fees.
set -euo pipefail
cd "$(dirname "$0")/.."

RPC="${RPC_URL:-http://127.0.0.1:8545}"
DEP="deployments/31337.json"

A0=0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266
A1=0x70997970C51812dc3A010C7d01b50e0d17dc79C8
A2=0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC
A3=0x90F79bf6EB2c4f870365E785982E1f101E93b906

json() { python3 -c "import json;print(json.load(open('$DEP'))['$1'])"; }
REG=$(json registry)
FUND=$(json crowdfunding)
TOKEN=$(json token)

send() { cast send "$@" --rpc-url "$RPC" --unlocked --json >/dev/null; }
call() { cast call "$@" --rpc-url "$RPC"; }

echo "== deployed contracts =="
echo "registry     $REG"
echo "crowdfunding $FUND"
echo "token        $TOKEN"
echo

echo "== register authors (verifier $A0) =="
is_author() { [ "$(call "$REG" 'isAuthor(address)(bool)' "$1" | tr -d ' \n')" = "true" ]; }
if ! is_author "$A1"; then
  send "$REG" "registerAuthor(address,string,string)" "$A1" "Олена Автор" "ipfs://demo-author" --from "$A0"
fi
if ! is_author "$A0"; then
  send "$REG" "registerAuthor(address,string,string)" "$A0" "Платформа" "ipfs://platform" --from "$A0"
fi
echo "authors: $(call "$REG" 'authorsCount()(uint256)')"
echo

echo "== campaign 0: goal 10 ether, 7 days =="
send "$FUND" "createCampaign(uint128,uint64,string)" 10000000000000000000 604800 "ipfs://campaign-active" --from "$A1"
send "$FUND" "contribute(uint256)" 0 --value 4ether --from "$A2"
send "$FUND" "contribute(uint256)" 0 --value 2ether --from "$A3"

echo "== campaign 1: goal 5 ether, 3 days (will succeed) =="
send "$FUND" "createCampaign(uint128,uint64,string)" 5000000000000000000 259200 "ipfs://campaign-success" --from "$A1"
send "$FUND" "contribute(uint256)" 1 --value 5ether --from "$A2"

echo "== campaign 2: goal 100 ether, 1 hour (will fail) =="
send "$FUND" "createCampaign(uint128,uint64,string)" 100000000000000000000 3600 "ipfs://campaign-failed" --from "$A1"
send "$FUND" "contribute(uint256)" 2 --value 1ether --from "$A2"
echo

echo "== time passes: one hour later =="
cast rpc --rpc-url "$RPC" evm_increaseTime 3700 >/dev/null
cast rpc --rpc-url "$RPC" evm_mine >/dev/null
echo "states: campaign0=$(call "$FUND" 'stateOf(uint256)(uint8)' 0) campaign1=$(call "$FUND" 'stateOf(uint256)(uint8)' 1) campaign2=$(call "$FUND" 'stateOf(uint256)(uint8)' 2)"
echo

echo "== author withdraws successful campaign 1 =="
send "$FUND" "withdraw(uint256)" 1 --from "$A1"
echo "author balance: $(cast balance "$A1" --rpc-url "$RPC") wei"
echo "pending platform fees: $(call "$FUND" 'pendingFees()(uint256)') wei"
echo

echo "== contributor claims reward tokens for campaign 1 =="
send "$FUND" "claimReward(uint256)" 1 --from "$A2"
echo "contributor token balance: $(call "$TOKEN" 'balanceOf(address)(uint256)' "$A2")"
echo

echo "== contributor claims refund for failed campaign 2 =="
send "$FUND" "claimRefund(uint256)" 2 --from "$A2"
echo "contributor balance: $(cast balance "$A2" --rpc-url "$RPC") wei"
echo

echo "== treasury withdraws fees =="
send "$FUND" "withdrawFees()" --from "$A0"
echo "treasury balance: $(cast balance "$A0" --rpc-url "$RPC") wei"
echo

echo "== final state =="
for id in 0 1 2; do
  c=$(call "$FUND" 'getCampaign(uint256)((uint128,uint128,address,uint64,bool,uint64))' "$id")
  echo "campaign $id: $c"
done
echo
echo "token supply: $(call "$TOKEN" 'totalSupply()(uint256)')"
