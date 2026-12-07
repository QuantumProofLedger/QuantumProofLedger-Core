#!/usr/bin/env bash
# Show where validators are in their life cycle.
#
#   scripts/validator-status.sh <deposit-data.json | set-name | 0xpubkey...> [--beacon URL]
#
# Examples:
#   scripts/validator-status.sh node5
#   scripts/validator-status.sh configs/validators/deposits/node5.json
#   scripts/validator-status.sh 0xa1b2...
#
# Stages: deposit sent -> "pending deposit" (seen by the beacon chain, waiting for
# finality and churn) -> pending_initialized -> pending_queued (activation epoch
# set) -> active_ongoing. Exits: active_exiting -> exited_* -> withdrawal_*.
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"

BEACON="http://127.0.0.1:$CL_GRPC_GATEWAY_PORT_BASE"
ARGS=()
while [[ $# -gt 0 ]]; do
  case "$1" in --beacon) BEACON="$2"; shift 2 ;; *) ARGS+=("$1"); shift ;; esac
done
[[ ${#ARGS[@]} -gt 0 ]] || { sed -n '2,13p' "$0"; exit 1; }

python3 - "$BEACON" "$KSR_ROOT" "$SLOT_DURATION_MS" "${ARGS[@]}" <<'EOF'
import json, os, sys, time, urllib.request, urllib.error
beacon, root, slot_ms, args = sys.argv[1], sys.argv[2], int(sys.argv[3]), sys.argv[4:]

def get(path):
    try:
        return json.load(urllib.request.urlopen(beacon + path, timeout=10))
    except urllib.error.HTTPError as e:
        if e.code == 404:
            return None
        raise

pubkeys = []
for a in args:
    if a.startswith("0x") and len(a) == 98:
        pubkeys.append(a.lower())
        continue
    path = a if os.path.isfile(a) else os.path.join(root, "configs/validators/deposits", a + ".json")
    if not os.path.isfile(path):
        sys.exit(f"{a}: not a pubkey, a deposit-data file, or a set in configs/validators/deposits/")
    pubkeys += ["0x" + d["pubkey"].removeprefix("0x").lower() for d in json.load(open(path))]

head = get("/eth/v1/beacon/headers/head")["data"]["header"]["message"]
fin = get("/eth/v1/beacon/states/head/finality_checkpoints")["data"]
epoch = int(head["slot"]) // 32
pending = {}
for i, d in enumerate(get("/eth/v1/beacon/states/head/pending_deposits")["data"]):
    pending.setdefault(d["pubkey"].lower(), []).append((i, d))
far = str(2**64 - 1)
print(f"head slot {head['slot']} (epoch {epoch}), justified epoch {fin['current_justified']['epoch']}, finalized epoch {fin['finalized']['epoch']}")
print(f"{'pubkey':<20} {'index':>6} {'status':<22} {'balance KSR':>14}  details")
for pk in pubkeys:
    v = get(f"/eth/v1/beacon/states/head/validators/{pk}")
    if v:
        d, val = v["data"], v["data"]["validator"]
        info = []
        if val["activation_eligibility_epoch"] != far:
            info.append(f"eligible epoch {val['activation_eligibility_epoch']}")
        if val["activation_epoch"] != far:
            ae = int(val["activation_epoch"])
            info.append(f"activation epoch {ae}" + (f" (~{(ae - epoch) * 32 * slot_ms // 60000} min)" if ae > epoch else ""))
        if val["exit_epoch"] != far:
            info.append(f"exit epoch {val['exit_epoch']}")
        print(f"{pk[:18]}.. {d['index']:>6} {d['status']:<22} {int(d['balance'])/1e9:>14.9f}  {', '.join(info)}")
    elif pk in pending:
        i, d = pending[pk][0]
        print(f"{pk[:18]}.. {'-':>6} {'pending deposit':<22} {int(d['amount'])/1e9:>14.9f}  queue position {i}, deposit slot {d['slot']} (needs slot <= finalized slot {int(fin['finalized']['epoch'])*32})")
    else:
        print(f"{pk[:18]}.. {'-':>6} {'not seen':<22} {'-':>14}  no deposit processed yet (deposit not sent, or its block not imported yet)")
EOF
