#!/usr/bin/env bash
# Phases 4a/4b: post-quantum blobs (type 0x11 transactions, pqblob v2
# commitments with a fold check, no KZG anywhere) on supernodes and on nodes
# that only sample columns.
#
#   tests/e2e/pq-blobs.sh [finality-wait-seconds]      (default 900)
#
# With the dev account (ksr-wallet --dev dev) against node 1, and the beacon API
# of every node, it checks:
#   pool          a 0x11 transaction whose blob was changed after signing, or
#                 whose commitment has non-zero padding, is refused
#   propagation   each transaction reaches every node's pool while pending
#                 (announced with its real type, 0x11)
#   inclusion     a one-blob (text) and a three-blob (random) transaction are
#                 mined: status 1, type 0x11, blobGasUsed = 131072 per blob,
#                 versioned hashes start with 0x11, the block header counts
#                 the blob gas, the RPC shows the ML-DSA key and signature
#   commitments   the beacon block's blob_kzg_commitments are 32-byte hashes
#                 padded with 16 zero bytes, and 0x11||sha256(c)[1:] gives
#                 exactly the transactions' versioned hashes
#   columns       a supernode stores all 128 columns (within 60 s: some are
#                 rebuilt after the block is imported); a sampling node stores
#                 its custody columns and fewer than 64, all 128 if it proposed
#                 the block (it built them); every stored cell is
#                 checked here by an independent implementation of pqblob v2:
#                 the 2272-byte proof's Merkle path gives the cells root, which
#                 with the fold G gives the commitment, the cell folds onto G
#                 at the challenge, and G is the same in every column of a blob
#   blobs         /eth/v1/beacon/blobs returns the text blob byte for byte
#   agreement     all nodes, supernodes and sampling nodes, have the same
#                 block at that slot
#   finality      the chain finalizes the blob blocks (a fresh chain first
#                 finalizes at the end of epoch 3, ~26 minutes after genesis)
# Needs a running network with PQ_BLOB_TIME set (devnets/phase4b).
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
[[ -f "$KSR_SERVER_ENV" ]] && source "$KSR_SERVER_ENV"
[[ -n "${PQ_BLOB_TIME:-}" ]] || { echo "PQ_BLOB_TIME is not set in $KSR_NET_ENV: this network has no blobs" >&2; exit 1; }
KEYS="$KSR_SECRETS/devnet-private-keys.env"
[[ -f "$KEYS" ]] || { echo "missing $KEYS (scripts/gen-keys.sh)" >&2; exit 1; }
command -v ksr-wallet >/dev/null || { echo "missing bin/ksr-wallet (scripts/build.sh)" >&2; exit 1; }
FINALITY_WAIT="${1:-900}"
echo "==> Post-quantum blobs (pqblob v2): execution :$EL_HTTP_PORT_BASE, beacon :$CL_GRPC_GATEWAY_PORT_BASE (+$PORT_OFFSET per node, $NODE_COUNT nodes)"

python3 - "$EL_HTTP_PORT_BASE" "$CL_GRPC_GATEWAY_PORT_BASE" "$PORT_OFFSET" "$NODE_COUNT" "$KEYS" "$FINALITY_WAIT" "${SUPERNODES:-}" "${VALIDATORS_PER_NODE:-0}" <<'PY'
import hashlib, json, os, subprocess, sys, time, urllib.error, urllib.request

EL_BASE, CL_BASE, OFF, NODES = (int(a) for a in sys.argv[1:5])
KEYS, FINALITY_WAIT = sys.argv[5], int(sys.argv[6])
SUPER = {int(x) for x in sys.argv[7].split()} or set(range(1, NODES + 1))  # values.env SUPERNODES; default all
VALIDATORS_PER_NODE = int(sys.argv[8])  # node n runs validators (n-1)*V .. n*V-1
SAMPLES_PER_SLOT = 8
EL = f"http://127.0.0.1:{EL_BASE}"
BEACONS = [f"http://127.0.0.1:{CL_BASE + i * OFF}" for i in range(NODES)]
BLOB, CELLS, DATA_CELLS, CELL, DEPTH, GAS_PER_BLOB = 131072, 128, 64, 2048, 7, 131072
PROOF = DEPTH * 32 + 64 * 32  # Merkle path + fold G
passed = failed = 0

def check(name, ok, detail=""):
    global passed, failed
    if ok:
        passed += 1; print(f"  PASS  {name}" + (f" ({detail})" if detail else ""))
    else:
        failed += 1; print(f"  FAIL  {name}" + (f" ({detail})" if detail else ""))

def rpc(method, *params):
    req = urllib.request.Request(EL, data=json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": list(params)}).encode(),
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r)

def get(base, path):
    try:
        with urllib.request.urlopen(base + path, timeout=60) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()[:300]

def wallet(*args):
    p = subprocess.run(["ksr-wallet", "send-blob", "--dev", "dev", "--keys-file", KEYS, "--rpc", EL, *args],
                       capture_output=True, text=True, timeout=300)
    return p.returncode, p.stdout.strip(), p.stderr.strip()

hb = lambda h: bytes.fromhex(h[2:] if h.startswith("0x") else h)
sha = lambda b: hashlib.sha256(b).digest()
vhash = lambda c: b"\x11" + sha(c)[1:]

def pack(data):  # tools/cmd/ksr-wallet packBlobs, one blob
    blob = bytearray(BLOB)
    for i, x in enumerate(data):
        blob[(i // 31) * 32 + 1 + i % 31] = x
    return bytes(blob)

# pqblob v2, independently of the clients (crypto/pqblob, kzg/pqblob.go):
# plain integers modulo the BLS12-381 scalar field order.
R = 0x73eda753299d7d483339d80809a1d80553bda402fffe5bfeffffffff00000001
OMEGA = pow(7, (R - 1) // 8192, R)
brp = lambda x, n: int(format(x, f"0{n}b")[::-1], 2)
MU = pow(OMEGA, 128, R)
MU_BRP = [pow(MU, brp(k, 6), R) for k in range(64)]
H = [pow(OMEGA, brp(i, 7), R) for i in range(CELLS)]
COSET = [[H[i] * m % R for m in MU_BRP] for i in range(CELLS)]
Y = [pow(h, 64, R) for h in H]
INV64 = pow(64, R - 2, R)
TAG = b"ksarovar/pqblob/v2/fold-challenge"

def batch_inv(xs):
    pre, acc = [], 1
    for x in xs:
        pre.append(acc); acc = acc * x % R
    inv, out = pow(acc, R - 2, R), [0] * len(xs)
    for i in range(len(xs) - 1, -1, -1):
        out[i] = pre[i] * inv % R; inv = inv * xs[i] % R
    return out

def bary(xs, vs, hn, z):  # polynomial of degree < 64 through (xs, vs), at z
    dens = [(z - x) % R for x in xs]
    if 0 in dens:
        return vs[dens.index(0)]
    acc = sum(v * x * d for x, v, d in zip(xs, vs, batch_inv(dens))) % R
    return acc * ((pow(z, 64, R) - hn) % R) * pow(hn, R - 2, R) * INV64 % R

def elements(b):
    vs = [int.from_bytes(b[i:i + 32], "big") for i in range(0, len(b), 32)]
    return vs if all(v < R for v in vs) else None

def verify_v2(cell, index, proof, commitment):  # crypto/pqblob VerifyCell
    if len(proof) != PROOF or len(cell) != CELL or commitment[32:] != bytes(16):
        return "size"
    h = sha(b"\x00" + cell)
    for d in range(DEPTH):
        sib = proof[d * 32:(d + 1) * 32]
        h = sha(b"\x01" + (sib + h if index >> d & 1 else h + sib))
    g = proof[DEPTH * 32:]
    if sha(b"\x03" + h + sha(b"\x02" + g)) != commitment[:32]:
        return "path/binding"
    beta = int.from_bytes(sha(TAG + h + b"\x00") + sha(TAG + h + b"\x01"), "big") % R
    vs, gs = elements(cell), elements(g)
    if vs is None or gs is None:
        return "non-canonical"
    want = gs[index] if index < 64 else bary(Y[:64], gs, 1, Y[index])
    return None if bary(COSET[index], vs, Y[index], beta) == want else "fold"

# --- chain is running --------------------------------------------------------
for _ in range(60):
    if int(rpc("eth_blockNumber")["result"], 16) >= 2:
        break
    time.sleep(3)
check("execution chain is producing blocks", int(rpc("eth_blockNumber")["result"], 16) >= 2)
r = rpc("eth_blobBaseFee")
check("eth_blobBaseFee answers", "result" in r, r.get("result") or r.get("error"))
DEV = subprocess.run(["ksr-wallet", "address", "--dev", "dev", "--keys-file", KEYS], capture_output=True, text=True).stdout.strip()

# --- pool: sidecars that do not match what was signed ------------------------
mark = f"ksarovar pq-blob e2e {int(time.time())}"[:31].encode()
code, raw, err = wallet("--to", DEV, "--text", mark.decode(), "--sign-only")
check("ksr-wallet signs a 0x11 blob transaction offline", code == 0 and raw.startswith("0x11"), err or raw[:10])
if code == 0:
    tx = bytearray(hb(raw))
    # The blob changed after signing: the commitment no longer matches it.
    i = tx.find(mark)
    bad = bytearray(tx); bad[i] ^= 0x01
    r = rpc("eth_sendRawTransaction", "0x" + bad.hex())
    check("pool refuses a blob that does not match its commitment", "error" in r, (r.get("error") or {}).get("message", r.get("result")))
    # Non-zero commitment padding (find the commitment by its versioned hash).
    tail = len(tx) - 4096
    j = next((k for k in range(tail, len(tx) - 48) if tx[k] == 0xb0 and tx[k + 33:k + 49] == bytes(16)
              and tx.find(vhash(bytes(tx[k + 1:k + 49]))) >= 0), -1)
    if j < 0:
        check("commitment found in the network-form transaction", False)
    else:
        bad = bytearray(tx); bad[j + 48] = 0x01
        r = rpc("eth_sendRawTransaction", "0x" + bad.hex())
        check("pool refuses a commitment with non-zero padding", "error" in r, (r.get("error") or {}).get("message", r.get("result")))

# --- inclusion ---------------------------------------------------------------
ELS = [f"http://127.0.0.1:{EL_BASE + i * OFF}" for i in range(NODES)]

def rpc_at(url, method, *params):
    req = urllib.request.Request(url, data=json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": list(params)}).encode(),
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r).get("result")

sent = []
for label, args, n, payload in [("one text blob", ["--text", mark.decode()], 1, mark), ("three random blobs", ["--random", "3"], 3, None)]:
    code, out, err = wallet("--to", DEV, *args, "--wait=false", "--json")
    if code != 0:
        check(f"{label}: transaction accepted by node 1", False, err[-300:]); continue
    sub = json.loads(out.splitlines()[-1])
    txh = sub["transactionHash"]
    # Propagation: every other node's pool must hold the transaction while it
    # is still pending (blob transactions are announced, then fetched).
    pending_seen = {0}
    deadline = time.time() + 10
    while time.time() < deadline and len(pending_seen) < NODES:
        for i in range(1, NODES):
            t = rpc_at(ELS[i], "eth_getTransactionByHash", txh)
            if t is not None and t.get("blockNumber") is None:
                pending_seen.add(i)
        time.sleep(0.3)
    check(f"{label}: reaches every node's pool before it is mined", len(pending_seen) == NODES,
          f"seen pending on nodes {sorted(i + 1 for i in pending_seen)}")
    rcpt = None
    for _ in range(90):  # 3 minutes
        rcpt = rpc_at(EL, "eth_getTransactionReceipt", txh)
        if rcpt:
            break
        time.sleep(2)
    if not rcpt:
        check(f"{label}: transaction mined", False, f"no receipt for {txh} after 3 minutes"); continue
    res = {"transactionHash": txh, "status": rcpt["status"], "type": rcpt["type"], "blockNumber": int(rcpt["blockNumber"], 16),
           "blockHash": rcpt["blockHash"], "blobGasUsed": int(rcpt.get("blobGasUsed", "0x0"), 16),
           "blobVersionedHashes": sub["blobVersionedHashes"]}
    vh = res["blobVersionedHashes"]
    check(f"{label}: mined with status 1, type 0x11", res["status"] == "0x1" and res["type"] == "0x11", f"block {res['blockNumber']}")
    check(f"{label}: blobGasUsed = {n} x 131072", res["blobGasUsed"] == n * GAS_PER_BLOB, res["blobGasUsed"])
    check(f"{label}: {n} versioned hashes, all version 0x11", len(vh) == n and all(h.startswith("0x11") for h in vh))
    t = rpc("eth_getTransactionByHash", res["transactionHash"])["result"]
    check(f"{label}: RPC transaction has type 0x11, the same hashes, ML-DSA key and signature",
          t["type"] == "0x11" and t.get("blobVersionedHashes") == vh and len(hb(t.get("pqPublicKey", "0x"))) == 1312
          and len(hb(t.get("pqSignature", "0x"))) == 2420, f"key {len(hb(t.get('pqPublicKey', '0x')))} B, sig {len(hb(t.get('pqSignature', '0x')))} B")
    blk = rpc("eth_getBlockByHash", res["blockHash"], False)["result"]
    check(f"{label}: block header blobGasUsed covers it", int(blk["blobGasUsed"], 16) >= n * GAS_PER_BLOB, blk["blobGasUsed"])
    sent.append((label, res, payload))

# --- consensus layer ---------------------------------------------------------
def beacon_block_for(el_hash):
    for _ in range(40):  # the CL head may be a slot behind the receipt
        root = "head"
        for _ in range(64):
            code, b = get(BEACONS[0], f"/eth/v2/beacon/blocks/{root}")
            if code != 200:
                break
            msg = b["data"]["message"]
            if msg["body"]["execution_payload"]["block_hash"].lower() == el_hash.lower():
                return msg
            if msg["slot"] == "0":
                break
            root = msg["parent_root"]
        time.sleep(3)
    return None

blob_slots = []
for label, res, payload in sent:
    msg = beacon_block_for(res["blockHash"])
    check(f"{label}: beacon block carries the execution block", msg is not None)
    if msg is None:
        continue
    slot = msg["slot"]
    blob_slots.append(int(slot))
    comms = [hb(c) for c in msg["body"]["blob_kzg_commitments"]]
    check(f"{label}: commitments are 32-byte hashes + 16 zero bytes", all(len(c) == 48 and c[32:] == bytes(16) for c in comms), f"{len(comms)} in slot {slot}")
    vh_all = ["0x" + vhash(c).hex() for c in comms]
    pos = [vh_all.index(h) if h in vh_all else -1 for h in res["blobVersionedHashes"]]
    check(f"{label}: 0x11||sha256(commitment)[1:] gives the transaction's versioned hashes", all(p >= 0 for p in pos))
    if any(p < 0 for p in pos):
        continue
    mine = [comms[p] for p in pos]
    proposer = int(msg["proposer_index"]) // VALIDATORS_PER_NODE + 1 if VALIDATORS_PER_NODE else 0
    for n, base in enumerate(BEACONS, 1):
        # The proposer built and stored every column, whatever its custody.
        supernode = n in SUPER or n == proposer
        # A supernode imports the block once it can reconstruct; the columns it
        # rebuilds (or still receives) are stored shortly afterwards.
        t0 = time.time()
        while True:
            code, d = get(base, f"/eth/v1/debug/beacon/data_column_sidecars/{slot}")
            cols = {int(c["index"]): c for c in d["data"]} if code == 200 else {}
            if (len(cols) == CELLS if supernode else len(cols) >= SAMPLES_PER_SLOT) or time.time() - t0 > 60:
                break
            time.sleep(1)
        if code != 200:
            check(f"{label}: node {n} serves the data columns", False, f"HTTP {code}: {d}"); continue
        kind = ("supernode" if n in SUPER else "sampling node") + (", proposer" if n == proposer else "")
        if supernode:
            check(f"{label}: node {n} ({kind}) stores all {CELLS} columns", sorted(cols) == list(range(CELLS)),
                  f"{len(cols)} after {time.time() - t0:.0f}s of polling")
        else:
            check(f"{label}: node {n} ({kind}) stores its sampled columns: at least {SAMPLES_PER_SLOT}, fewer than {DATA_CELLS}",
                  SAMPLES_PER_SLOT <= len(cols) < DATA_CELLS, f"{len(cols)} columns: {sorted(cols)}")
        bad = {}
        folds = {p: set() for p in pos}
        cells = {p: {} for p in pos}
        t1 = time.time()
        for idx, c in cols.items():
            for p in pos:
                cell, proof = hb(c["column"][p]), hb(c["kzg_proofs"][p])
                why = verify_v2(cell, idx, proof, comms[p])
                if why:
                    bad[why] = bad.get(why, 0) + 1
                folds[p].add(proof[DEPTH * 32:])
                cells[p][idx] = cell
        check(f"{label}: node {n}: every cell passes the pqblob v2 check (2272-byte proof, path, fold binding, fold)",
              not bad, f"{len(cols) * len(pos)} cells in {time.time() - t1:.1f}s, failures {bad or 'none'}")
        check(f"{label}: node {n}: one fold G per blob across its columns", all(len(f) == 1 for f in folds.values()))
        if n == 1 and len(cols) == CELLS:
            blobs_from_cells = {p: b"".join(cells[p][i] for i in range(DATA_CELLS)) for p in pos}
            code, bl = get(base, f"/eth/v1/beacon/blobs/{slot}")
            served = [hb(x) for x in bl["data"]] if code == 200 else []
            check(f"{label}: /eth/v1/beacon/blobs equals cells 0..63 of the columns",
                  len(served) == len(comms) and all(served[p] == blobs_from_cells[p] for p in pos), f"HTTP {code}")
            if payload is not None:
                check(f"{label}: the blob holds exactly what was sent", blobs_from_cells[pos[0]] == pack(payload))
    roots = []
    for base in BEACONS:
        code, h = get(base, f"/eth/v1/beacon/headers/{slot}")
        roots.append(h["data"]["root"] if code == 200 else None)
    check(f"{label}: all {NODES} nodes have the same block at slot {slot}", None not in roots and len(set(roots)) == 1)

# --- finality ----------------------------------------------------------------
# A finalized checkpoint at epoch E finalizes every block before slot 32*E.
target = max(blob_slots, default=0) // 32 + 1
deadline = time.time() + FINALITY_WAIT
fin = -1
while True:
    code, f = get(BEACONS[0], "/eth/v1/beacon/states/head/finality_checkpoints")
    fin = int(f["data"]["finalized"]["epoch"]) if code == 200 else -1
    if fin >= target or time.time() > deadline:
        break
    time.sleep(12)
check(f"chain finalizes the blob blocks (slots {blob_slots}, finalized epoch >= {target})", fin >= target, f"finalized epoch {fin}")

print(f"\n{passed} passed, {failed} failed")
sys.exit(1 if failed else 0)
PY
