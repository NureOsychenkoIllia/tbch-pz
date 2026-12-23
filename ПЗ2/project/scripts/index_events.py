#!/usr/bin/env python3
"""Index Crowdfunding event logs through JSON-RPC into web/events_index.json.

Usage: RPC_URL=http://127.0.0.1:8545 python3 scripts/index_events.py
The address defaults to deployments/<chainId>.json (31337 or RPC chain id).
"""
from __future__ import annotations

import json
import os
import sys
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def rpc(url: str, method: str, params: list) -> dict:
    payload = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).encode()
    request = urllib.request.Request(
        url, data=payload, headers={"Content-Type": "application/json"}, method="POST"
    )
    with urllib.request.urlopen(request, timeout=15) as response:
        data = json.loads(response.read().decode())
    if "error" in data:
        raise RuntimeError(data["error"])
    return data["result"]


def main() -> None:
    url = os.environ.get("RPC_URL", "http://127.0.0.1:8545")
    chain_id = int(rpc(url, "eth_chainId", []), 16)
    deployment_path = ROOT / "deployments" / f"{chain_id}.json"
    if not deployment_path.exists():
        sys.exit(f"deployment file not found: {deployment_path}")
    deployment = json.loads(deployment_path.read_text())
    address = os.environ.get("CONTRACT", deployment["crowdfunding"])

    logs = rpc(
        url,
        "eth_getLogs",
        [{"address": address, "fromBlock": "0x0", "toBlock": "latest"}],
    )
    target = ROOT / "web" / "events_index.json"
    target.write_text(
        json.dumps(
            {
                "chainId": chain_id,
                "contract": address,
                "count": len(logs),
                "logs": logs,
            },
            indent=2,
            ensure_ascii=False,
        )
    )
    print(f"indexed {len(logs)} events from {address} -> {target}")


if __name__ == "__main__":
    main()
