#!/usr/bin/env bash
# Phase 3b: validators sign with ML-DSA-44 (no BLS anywhere).
#
#   tests/e2e/pq-validators.sh [slots]       (default: the last 32 slots)
#
# Against node 1's beacon API and execution RPC it checks:
#   keys          every validator public key is an ML-DSA-44 key (1312 bytes)
#   blocks        each block's signature and RANDAO reveal are ONE signature
#                 entry (2452 bytes) whose validator ID is the proposer's:
#                 keccak256("ksarovar/validator/v1" || pubkey)
#   attestations  each aggregate holds one entry per attester, IDs ascending
#   sync          each sync aggregate holds one entry per distinct participant
#                 (a validator in several seats signs once), IDs ascending
#   RANDAO        mix(slot) == mix(slot-1) XOR sha256("ksarovar/randao/v1" ||
#                 proposer ID || epoch as uint64 LE) for consecutive blocks of
#                 one epoch: the mix does not depend on signature bytes, so a
#                 proposer cannot grind it
#   verification  the beacon node refuses a proposer slashing whose second
#                 header carries a signature that does not verify, and a
#                 signature that is not a whole number of entries
#   finality      the chain has finalized an epoch > 0
# Needs a running Phase 3b network (scripts/net.sh start).
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
[[ -f "$KSR_SERVER_ENV" ]] && source "$KSR_SERVER_ENV"
SLOTS="${1:-32}"
BEACON="http://127.0.0.1:$CL_GRPC_GATEWAY_PORT_BASE"
EL="http://127.0.0.1:$EL_HTTP_PORT_BASE"
echo "==> Phase 3b validator signatures: beacon $BEACON, execution $EL, last $SLOTS slots"

python3 - "$BEACON" "$EL" "$SLOTS" <<'PY'
import hashlib, json, sys, urllib.request, urllib.error

BEACON, EL, SLOTS = sys.argv[1], sys.argv[2], int(sys.argv[3])
ENTRY, ID, PUB = 2452, 32, 1312
passed = failed = 0

def check(name, ok, detail=""):
    global passed, failed
    if ok:
        passed += 1; print(f"  PASS  {name}" + (f" ({detail})" if detail else ""))
    else:
        failed += 1; print(f"  FAIL  {name}" + (f" ({detail})" if detail else ""))

def get(path):
    with urllib.request.urlopen(BEACON + path, timeout=30) as r:
        return json.load(r)

def post(path, body, headers=None):
    req = urllib.request.Request(BEACON + path, data=json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json", **(headers or {})})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()

def keccak(data: bytes) -> bytes:
    req = urllib.request.Request(EL, data=json.dumps({"jsonrpc": "2.0", "id": 1, "method": "web3_sha3",
                                 "params": ["0x" + data.hex()]}).encode(), headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return bytes.fromhex(json.load(r)["result"][2:])

hb = lambda h: bytes.fromhex(h[2:] if h.startswith("0x") else h)
bits = lambda bf: [i for i in range(len(bf) * 8) if bf[i // 8] >> (i % 8) & 1]

def bitlist(h):  # SSZ bitlist without its length bit
    b = hb(h); set_ = bits(b); return set_[:-1]

def entries(sig):
    if len(sig) % ENTRY:
        return None
    return [sig[i:i + ENTRY] for i in range(0, len(sig), ENTRY)]

def ascending(es):
    ids = [e[:ID] for e in es]
    return all(a < b for a, b in zip(ids, ids[1:]))

# --- keys -------------------------------------------------------------------
vals = get("/eth/v1/beacon/states/head/validators")["data"]
pubs = {int(v["index"]): hb(v["validator"]["pubkey"]) for v in vals}
check("validator public keys are ML-DSA-44 (1312 bytes)", all(len(p) == PUB for p in pubs.values()), f"{len(pubs)} validators")
idcache = {}
def vid(i):
    if i not in idcache:
        idcache[i] = keccak(b"ksarovar/validator/v1" + pubs[i])
    return idcache[i]

head = int(get("/eth/v1/beacon/headers/head")["data"]["header"]["message"]["slot"])
lo = max(1, head - SLOTS + 1)
blocks = {}
for s in range(lo, head + 1):
    try:
        blocks[s] = get(f"/eth/v2/beacon/blocks/{s}")["data"]
    except urllib.error.HTTPError:
        pass  # empty slot
print(f"==> {len(blocks)} blocks in slots {lo}..{head}")
check("blocks in the window", len(blocks) > 0, f"{len(blocks)}")

committees = {}
def committee(slot, index):
    key = (slot, index)
    if key not in committees:
        for c in get(f"/eth/v1/beacon/states/{slot}/committees?slot={slot}")["data"]:
            committees[(slot, int(c["index"]))] = [int(v) for v in c["validators"]]
    return committees[key]

sync_cache = {}
def sync_committee(slot):
    epoch = slot // 32
    if epoch not in sync_cache:
        sync_cache[epoch] = [int(v) for v in get(f"/eth/v1/beacon/states/{slot}/sync_committees")["data"]["validators"]]
    return sync_cache[epoch]

bad_block = bad_randao = bad_att = bad_sync = 0
n_att = n_sync_entries = n_sync_seats = 0
for s, b in sorted(blocks.items()):
    m = b["message"]; body = m["body"]; prop = int(m["proposer_index"])
    sig, rr = hb(b["signature"]), hb(body["randao_reveal"])
    if not (len(sig) == ENTRY and sig[:ID] == vid(prop)):
        bad_block += 1
    if not (len(rr) == ENTRY and rr[:ID] == vid(prop)):
        bad_randao += 1
    # attestations (Electra format: committee_bits + aggregation bits over those committees)
    for a in body["attestations"]:
        n_att += 1
        att_slot = int(a["data"]["slot"])
        members = []
        for ci in bits(hb(a["committee_bits"])):
            members += committee(att_slot, ci)
        attesters = [members[i] for i in bitlist(a["aggregation_bits"])]
        es = entries(hb(a["signature"]))
        if es is None or len(es) != len(set(attesters)) or not ascending(es) or \
           sorted(e[:ID] for e in es) != sorted(vid(v) for v in set(attesters)):
            bad_att += 1
    # sync aggregate signs the previous slot's block root with the committee of slot s
    sa = body["sync_aggregate"]
    seats = bits(hb(sa["sync_committee_bits"]))
    sc = sync_committee(s)
    who = {sc[i] for i in seats}
    es = entries(hb(sa["sync_committee_signature"]))
    n_sync_seats += len(seats)
    if es is None or len(es) != len(who) or not ascending(es) or \
       sorted(e[:ID] for e in es) != sorted(vid(v) for v in who):
        bad_sync += 1
    else:
        n_sync_entries += len(es)

check("block signatures: one entry with the proposer's validator ID", bad_block == 0, f"{len(blocks) - bad_block}/{len(blocks)}")
check("RANDAO reveals: one entry with the proposer's validator ID", bad_randao == 0, f"{len(blocks) - bad_randao}/{len(blocks)}")
check("attestations: one entry per attester, IDs ascending", n_att > 0 and bad_att == 0, f"{n_att - bad_att}/{n_att}")
check("sync aggregates: one entry per distinct participant, IDs ascending", bad_sync == 0,
      f"{len(blocks) - bad_sync}/{len(blocks)} blocks, {n_sync_seats} seats -> {n_sync_entries} entries")

# --- RANDAO -------------------------------------------------------------------
pairs = ok = 0
for s in sorted(blocks):
    if s - 1 not in blocks or s // 32 != (s - 1) // 32:
        continue
    epoch = s // 32
    try:
        cur = hb(get(f"/eth/v1/beacon/states/{s}/randao")["data"]["randao"])
        prev = hb(get(f"/eth/v1/beacon/states/{s - 1}/randao")["data"]["randao"])
    except urllib.error.HTTPError:
        continue
    prop = int(blocks[s]["message"]["proposer_index"])
    contrib = hashlib.sha256(b"ksarovar/randao/v1" + vid(prop) + epoch.to_bytes(8, "little")).digest()
    pairs += 1
    ok += bytes(x ^ y for x, y in zip(prev, contrib)) == cur
check("RANDAO mix = previous mix XOR sha256(label || proposer ID || epoch)", pairs > 0 and ok == pairs, f"{ok}/{pairs} consecutive blocks")

# --- verification -------------------------------------------------------------
# The attestation pool API only parses signatures (peers verify on gossip), so
# the beacon node's own verification is probed with a proposer slashing: a real
# signed header next to a copy with another state root and the same signature.
# The node checks both ML-DSA signatures before it accepts a slashing; the copy
# cannot verify, so the slashing is refused and nobody is slashed.
s_last = max(blocks)
hdr = get(f"/eth/v1/beacon/headers/{s_last}")["data"]["header"]
h2 = json.loads(json.dumps(hdr))
h2["message"]["state_root"] = "0x" + bytes(32).hex()
code, msg = post("/eth/v1/beacon/pool/proposer_slashings", {"signed_header_1": hdr, "signed_header_2": h2})
check("beacon node refuses a header whose ML-DSA signature does not verify", code >= 400 and "signature" in msg.lower(),
      f"HTTP {code}: {msg[:140]}")
att = None
for b in blocks.values():
    for a in b["message"]["body"]["attestations"]:
        att = a
if att is not None:
    one = entries(hb(att["signature"]))[0]
    bad = [{"committee_index": "0", "attester_index": "0", "data": att["data"], "signature": "0x" + (one + b"\x00").hex()}]
    code, msg = post("/eth/v2/beacon/pool/attestations", bad, {"Eth-Consensus-Version": "fulu"})
    check("beacon node refuses a signature that is not whole 2452-byte entries", code == 400, f"HTTP {code}: {msg[:140]}")

# --- finality -----------------------------------------------------------------
fin = int(get("/eth/v1/beacon/states/head/finality_checkpoints")["data"]["finalized"]["epoch"])
check("finalized epoch > 0", fin > 0, f"finalized epoch {fin}, head slot {head}")

print(f"\n{passed} passed, {failed} failed")
sys.exit(1 if failed else 0)
PY
