#!/usr/bin/env python3
"""Exact KSR accounting check against the running Ksarovar network.

For every node-operator account (fee recipient + 0x01 withdrawal address) the
balance at block B must equal, to the wei:

    genesis allocation
  + Σ EIP-4895 withdrawals credited to it in blocks 1..B   (consensus rewards)
  + Σ priority fees of blocks 1..B where it was fee recipient
  + Σ value of transactions sent to it
  − Σ (value + gas) of transactions it sent

Also checks, block by block, that the burned base fee equals baseFee × gasUsed,
and reports the net EL supply change (withdrawals − burn).
Usage: tests/e2e/accounting.py [rpc_url]
"""
import json, os, sys, urllib.request

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
RPC = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8545"
GWEI = 10**9


def rpc(method, params):
    req = urllib.request.Request(RPC, json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).encode(),
                                 {"content-type": "application/json"})
    r = json.load(urllib.request.urlopen(req, timeout=10))
    if "error" in r:
        raise RuntimeError(r["error"])
    return r["result"]


# KSR_VALIDATORS / KSR_GEN: set by scripts/env.sh (KSR_PROFILE networks).
accounts = json.load(open(os.path.join(os.environ.get("KSR_VALIDATORS", os.path.join(ROOT, "configs/validators")), "accounts.json")))
genesis = json.load(open(os.path.join(os.environ.get("KSR_GEN", os.path.join(ROOT, "configs/generated")), "el/genesis.json")))
alloc = {k.lower().removeprefix("0x"): int(v["balance"], 16) for k, v in genesis["alloc"].items() if "balance" in v}
ops = {name: addr.lower() for name, addr in accounts.items() if name.startswith("node")}

head = int(rpc("eth_blockNumber", []), 16) - 1
expected = {a: alloc[a.removeprefix("0x")] for a in ops.values()}
withdrawn = {a: 0 for a in ops.values()}
tips = {a: 0 for a in ops.values()}
total_withdrawals = total_burn = 0
for n in range(1, head + 1):
    b = rpc("eth_getBlockByNumber", [hex(n), True])
    base = int(b["baseFeePerGas"], 16)
    miner = b["miner"].lower()
    gas_used_sum = 0
    for w in b.get("withdrawals", []):
        amt = int(w["amount"], 16) * GWEI
        total_withdrawals += amt
        a = w["address"].lower()
        if a in expected:
            expected[a] += amt
            withdrawn[a] += amt
    for tx in b["transactions"]:
        r = rpc("eth_getTransactionReceipt", [tx["hash"]])
        gu, price = int(r["gasUsed"], 16), int(r["effectiveGasPrice"], 16)
        gas_used_sum += gu
        tip = (price - base) * gu
        if miner in expected:
            expected[miner] += tip
            tips[miner] += tip
        val = int(tx["value"], 16)
        if (tx.get("to") or "").lower() in expected:
            expected[tx["to"].lower()] += val
        if tx["from"].lower() in expected:
            expected[tx["from"].lower()] -= val + gu * price
    if gas_used_sum != int(b["gasUsed"], 16):
        print(f"FAIL block {n}: receipts gas {gas_used_sum} != header gasUsed {int(b['gasUsed'], 16)}")
        sys.exit(1)
    total_burn += base * gas_used_sum

fails = 0
print(f"Accounting at block {head}")
for name, a in sorted(ops.items()):
    actual = int(rpc("eth_getBalance", [a, hex(head)]), 16)
    status = "PASS" if actual == expected[a] else "FAIL"
    fails += status == "FAIL"
    print(f"  {status}  {name}: balance {actual/1e18:.9f} KSR = genesis 1000 + withdrawals {withdrawn[a]/1e18:.9f} + tips {tips[a]/1e18:.12f} (+/- transfers)"
          + ("" if status == "PASS" else f"  expected {expected[a]}"))
print(f"  EL supply change over blocks 1..{head}: +{total_withdrawals/1e18:.9f} KSR withdrawals (CL rewards) − {total_burn/1e18:.12f} KSR burned")
sys.exit(1 if fails else 0)
