#!/usr/bin/env bash
# Phase 4b step 2: post-quantum blob fraud proofs on a live network.
#
#   tests/e2e/pq-fraud.sh [finality-wait-seconds]      (default 900)
#
# One sampling node ("bad", default the last node not in SUPERNODES) gets an
# execution client with the devnet test hook KSAROVAR_DEV_CORRUPT_PQBLOB_CELL
# (crypto/pqblob/dev.go): its pool admits a blob transaction committed to the
# blob's extension with one cell changed, and it hands its (honest) beacon
# node the cell proofs of that changed extension. When one of its validators
# proposes, the column at that index does not match its proof and nobody
# stores it; every other column checks out. The cell is chosen outside the
# custody of the other sampling node ("witness"), so the witness's own columns
# all check out: only a fraud proof tells it that the block is invalid.
#
# It checks:
#   setup         an honest blob transaction is mined; the witness's custody
#                 columns are read from its store; the bad node's execution
#                 client restarts with the hook and follows the chain
#   pool          the honest pools never hold the corrupted transaction
#   proposal      the bad node's execution client hands out the corrupted
#                 proofs (its validator proposed)
#   detection     a supernode publishes a fraud proof for that block (a blob
#                 fraud proof built from its stored columns, or the column)
#   witness       the witness receives the proof over gossip and drops the
#                 block (it had imported it) or refuses it
#   agreement     no node holds the block; all nodes agree on the head
#   cleanup       a plain transaction with the same nonce is mined, the bad
#                 node's execution client restarts without the hook, and its
#                 validators propose valid blocks again
#   finality      the chain finalizes past the invalid block's slot, without it
# Needs a running network with PQ_BLOB_TIME set, at least one supernode and
# two sampling nodes (devnets/phase4b: SUPERNODES="1 2" of 4 nodes), built
# with Phase 4b step 2 (scripts/build.sh).
set -euo pipefail

FINALITY_WAIT="${1:-900}"
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
[[ -f "$KSR_SERVER_ENV" ]] && source "$KSR_SERVER_ENV"
KEYS="$KSR_SECRETS/devnet-private-keys.env"
[[ -f "$KEYS" ]] || { echo "missing $KEYS (scripts/gen-keys.sh)" >&2; exit 1; }
command -v ksr-wallet >/dev/null || { echo "missing bin/ksr-wallet (scripts/build.sh)" >&2; exit 1; }
[[ -n "${SUPERNODES:-}" ]] || { echo "SUPERNODES is not set: every node is a supernode, nobody samples" >&2; exit 1; }

echo "==> Post-quantum blob fraud proofs: execution :$EL_HTTP_PORT_BASE, beacon :$CL_GRPC_GATEWAY_PORT_BASE (+$PORT_OFFSET per node, $NODE_COUNT nodes)"
python3 - "$EL_HTTP_PORT_BASE" "$CL_GRPC_GATEWAY_PORT_BASE" "$PORT_OFFSET" "$NODE_COUNT" "$KEYS" "$FINALITY_WAIT" \
  "$SUPERNODES" "$VALIDATORS_PER_NODE" "$KSR_NETDIR" "$KSR_ROOT/scripts/net.sh" "$(( ${SLOT_DURATION_MS:-12000} / 1000 ))" <<'PY'
import json, os, re, subprocess, sys, time, urllib.error, urllib.request

EL_BASE, CL_BASE, OFF, NODES = (int(a) for a in sys.argv[1:5])
KEYS, FINALITY_WAIT = sys.argv[5], int(sys.argv[6])
SUPER = {int(x) for x in sys.argv[7].split()}
VPN = int(sys.argv[8])
NETDIR, NETSH, SLOT = sys.argv[9], sys.argv[10], int(sys.argv[11])
ELS = [f"http://127.0.0.1:{EL_BASE + i * OFF}" for i in range(NODES)]
BEACONS = [f"http://127.0.0.1:{CL_BASE + i * OFF}" for i in range(NODES)]
SAMPLERS = [n for n in range(1, NODES + 1) if n not in SUPER]
if len(SAMPLERS) < 2 or not SUPER:
    sys.exit(f"needs a supernode and two sampling nodes, have supernodes {sorted(SUPER)}, sampling {SAMPLERS}")
BAD, WITNESS = SAMPLERS[-1], SAMPLERS[0]
HOOK = "KSAROVAR_DEV_CORRUPT_PQBLOB_CELL"
passed = failed = 0

def check(name, ok, detail=""):
    global passed, failed
    if ok:
        passed += 1; print(f"  PASS  {name}" + (f" ({detail})" if detail else ""), flush=True)
    else:
        failed += 1; print(f"  FAIL  {name}" + (f" ({detail})" if detail else ""), flush=True)

def rpc(url, method, *params):
    req = urllib.request.Request(url, data=json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": list(params)}).encode(),
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return json.load(r).get("result")
    except (urllib.error.URLError, ConnectionError, TimeoutError):
        return None

def get(base, path):
    try:
        with urllib.request.urlopen(base + path, timeout=60) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()[:300]
    except (urllib.error.URLError, ConnectionError, TimeoutError) as e:
        return 0, str(e)

def wallet(cmd, *args):
    p = subprocess.run(["ksr-wallet", cmd, "--dev", "dev", "--keys-file", KEYS, *args], capture_output=True, text=True, timeout=400)
    return p.returncode, p.stdout.strip(), p.stderr.strip()

def head_slot(base):
    code, d = get(base, "/eth/v1/beacon/headers/head")
    return int(d["data"]["header"]["message"]["slot"]) if code == 200 else -1

def block_at(base, slot):
    code, d = get(base, f"/eth/v2/beacon/blocks/{slot}")
    return d["data"]["message"] if code == 200 else None

def log_lines(node, kind, since=0):
    try:
        with open(os.path.join(NETDIR, f"node{node}", "logs", f"{kind}.log"), errors="replace") as f:
            f.seek(since)
            return f.read().splitlines()
    except FileNotFoundError:
        return []

def log_size(node, kind):
    try:
        return os.path.getsize(os.path.join(NETDIR, f"node{node}", "logs", f"{kind}.log"))
    except FileNotFoundError:
        return 0

def field(line, name):
    m = re.search(rf'\b{name}=("?)([^" ]+)\1', line)
    return m.group(2) if m else None

def next_duty(node, after):
    """The first slot after `after` with a proposer of `node`, within 4 epochs."""
    for epoch in range(after // 32, after // 32 + 4):
        code, d = get(BEACONS[0], f"/eth/v1/validator/duties/proposer/{epoch}")
        if code != 200:
            continue
        slots = sorted(int(x["slot"]) for x in d["data"] if int(x["validator_index"]) // VPN + 1 == node and int(x["slot"]) > after)
        if slots:
            return slots[0]
    return None

def restart_el(node, cell=None):
    env = dict(os.environ)
    env.pop("DEV_PQBLOB_CORRUPT", None)
    if cell is not None:
        env["DEV_PQBLOB_CORRUPT"] = f"{node}:{cell}"
    subprocess.run([NETSH, "stop-el", str(node)], check=True, capture_output=True, env=env)
    subprocess.run([NETSH, "start-el", str(node)], check=True, capture_output=True, env=env)
    for _ in range(120):
        if rpc(ELS[node - 1], "eth_blockNumber"):
            return True
        time.sleep(1)
    return False

DEV = subprocess.run(["ksr-wallet", "address", "--dev", "dev", "--keys-file", KEYS], capture_output=True, text=True).stdout.strip()
print(f"  supernodes {sorted(SUPER)}, bad sampling node {BAD} (validators {(BAD - 1) * VPN}..{BAD * VPN - 1}), witness {WITNESS}")

# --- setup: the witness's custody columns, from an honest blob block --------
custody = None
for attempt in range(3):
    code, out, err = wallet("send-blob", "--rpc", ELS[0], "--to", DEV, "--random", "1", "--json")
    if code != 0:
        check("setup: an honest blob transaction is mined", False, err[-300:]); break
    res = json.loads(out)
    slot = None
    for _ in range(30):
        hs = head_slot(BEACONS[0])
        for s in range(hs, max(hs - 12, 0), -1):
            b = block_at(BEACONS[0], s)
            if b and b["body"]["execution_payload"]["block_hash"] == res["blockHash"]:
                slot, proposer = s, int(b["proposer_index"]); break
        if slot is not None:
            break
        time.sleep(2)
    if slot is None:
        continue
    if proposer // VPN + 1 == WITNESS:
        continue  # the witness built every column: try another block
    for _ in range(30):
        code, d = get(BEACONS[WITNESS - 1], f"/eth/v1/debug/beacon/data_column_sidecars/{slot}")
        if code == 200 and d["data"]:
            custody = sorted(int(c["index"]) for c in d["data"]); break
        time.sleep(2)
    break
check("setup: an honest blob block gives the witness's custody columns", custody is not None and 0 < len(custody) < 64,
      f"node {WITNESS}: {custody}")
if not custody:
    print(f"\n{passed} passed, {failed} failed"); sys.exit(1)
CELL = next(c for c in range(64, 128) if c not in custody)
print(f"  corrupt cell {CELL} (outside the witness's custody)")

el_mark = log_size(BAD, "el")
cl_marks = {n: log_size(n, "cl") for n in range(1, NODES + 1)}
check(f"setup: node {BAD}'s execution client restarts with {HOOK}={CELL}", restart_el(BAD, CELL))
ok = False
for _ in range(60):
    a, b = rpc(ELS[0], "eth_blockNumber"), rpc(ELS[BAD - 1], "eth_blockNumber")
    if a and b and abs(int(a, 16) - int(b, 16)) <= 1:
        ok = True; break
    time.sleep(2)
check(f"setup: node {BAD}'s execution client follows the chain", ok)

bad_tx = None
try:
    code, out, err = wallet("send-blob", "--rpc", ELS[BAD - 1], "--to", DEV, "--random", "1",
                            "--dev-corrupt-cell", str(CELL), "--wait=false", "--json")
    check(f"pool: node {BAD} (hook) admits the corrupted blob transaction", code == 0, (out or err)[-200:])
    if code == 0:
        bad_tx = json.loads(out)["transactionHash"]
        nonce = int(rpc(ELS[BAD - 1], "eth_getTransactionByHash", bad_tx)["nonce"], 16)

    # --- proposal and detection ---------------------------------------------
    root = slot_bad = None
    hook_seen = False
    # Wait for the bad node's next proposal duty (the duties of a fresh
    # network can leave a node without proposals for epochs), then up to
    # 4 slots for the fraud proof.
    duty = next_duty(BAD, head_slot(BEACONS[0]))
    print(f"  node {BAD} proposes next at slot {duty} (head {head_slot(BEACONS[0])})", flush=True)
    deadline = time.time() + ((duty or 0) - head_slot(BEACONS[0]) + 5) * SLOT if duty else 0
    while bad_tx and time.time() < deadline and root is None:
        time.sleep(3)
        if not hook_seen:
            hook_seen = any("handing out proofs of a corrupted" in l for l in log_lines(BAD, "el", el_mark))
        for n in range(1, NODES + 1):
            for l in log_lines(n, "cl", cl_marks[n]):
                if "Published post-quantum blob fraud proof" in l:
                    root, slot_bad, publisher, kind, source = field(l, "blockRoot"), int(field(l, "slot")), n, field(l, "kind"), field(l, "source")
                    break
            if root:
                break
    check(f"proposal: node {BAD}'s execution client hands out proofs of the corrupted blob", hook_seen)
    check("detection: a supernode publishes a fraud proof", root is not None and publisher in SUPER,
          f"node {publisher}, {kind} proof ({source}), block {root} slot {slot_bad}" if root else f"none by 4 slots after slot {duty}")
    for n in range(1, NODES + 1):
        if bad_tx and n != BAD:
            check(f"pool: node {n}'s pool never held the corrupted transaction", rpc(ELS[n - 1], "eth_getTransactionByHash", bad_tx) is None)
    if root:
        # --- witness ---------------------------------------------------------
        wline = None
        for _ in range(20):
            wline = next((l for l in log_lines(WITNESS, "cl", cl_marks[WITNESS])
                          if "Post-quantum blob fraud proof: block invalid" in l and field(l, "blockRoot") == root), None)
            if wline:
                break
            time.sleep(2)
        check(f"witness: node {WITNESS} receives the fraud proof over gossip", wline is not None and field(wline, "source") == "gossip",
              f"removed {field(wline, 'removed')} imported block(s)" if wline else "")
        if wline:
            print(f"  witness node {WITNESS}: " + ("had imported the block and removed it" if field(wline, "removed") != "0"
                  else "had not imported it (refused)"))
        for n in range(1, NODES + 1):
            ls = log_lines(n, "cl", cl_marks[n])
            seen = any(root in l and ("fraud proof" in l or "code word" in l) for l in ls)
            check(f"detection: node {n} knows the block is invalid", seen)

        # --- agreement -------------------------------------------------------
        time.sleep(2 * SLOT)
        for n in range(1, NODES + 1):
            code, _ = get(BEACONS[n - 1], f"/eth/v1/beacon/headers/{root}")
            check(f"agreement: node {n} does not hold the invalid block", code == 404, f"HTTP {code}")
        heads = set()
        for _ in range(10):
            heads = set()
            for b in BEACONS:
                code, d = get(b, "/eth/v1/beacon/headers/head")
                heads.add(d["data"]["root"] if code == 200 else None)
            if len(heads) == 1:
                break
            time.sleep(SLOT // 2)
        check("agreement: all nodes have the same head", len(heads) == 1 and None not in heads, str(heads))
finally:
    # --- cleanup ---------------------------------------------------------------
    if bad_tx:
        code, out, err = wallet("send", "--rpc", ELS[0], "--to", DEV, "--value", "0", "--nonce", str(nonce), "--json")
        check("cleanup: a plain transaction with the same nonce is mined", code == 0, (err or "")[-200:])
    check(f"cleanup: node {BAD}'s execution client restarts without the hook", restart_el(BAD))

if bad_tx:
    gone = False
    for _ in range(30):
        if rpc(ELS[BAD - 1], "eth_getTransactionByHash", bad_tx) is None:
            gone = True; break
        time.sleep(2)
    check(f"cleanup: node {BAD}'s pool dropped the corrupted transaction", gone)
    check("cleanup: the corrupted transaction was never mined", rpc(ELS[0], "eth_getTransactionReceipt", bad_tx) is None)

# The bad node's validators propose valid blocks again.
start = head_slot(BEACONS[0])
mine = None
duty = next_duty(BAD, start)
deadline = time.time() + ((duty or 0) - start + 3) * SLOT if duty else 0
while time.time() < deadline and mine is None:
    time.sleep(SLOT)
    hs = head_slot(BEACONS[0])
    for s in range(start + 1, hs + 1):
        b = block_at(BEACONS[0], s)
        if b and int(b["proposer_index"]) // VPN + 1 == BAD:
            mine = s; break
check(f"cleanup: node {BAD} proposes valid blocks again", mine is not None, f"slot {mine}" if mine else f"none by slot {duty}")

# --- finality ----------------------------------------------------------------
if root and FINALITY_WAIT > 0:
    want = slot_bad // 32 + 1
    deadline = time.time() + FINALITY_WAIT
    fin = -1
    while time.time() < deadline:
        code, d = get(BEACONS[0], "/eth/v1/beacon/states/head/finality_checkpoints")
        fin = int(d["data"]["finalized"]["epoch"]) if code == 200 else -1
        if fin >= want:
            break
        time.sleep(SLOT)
    roots = set()
    for b in BEACONS:
        code, d = get(b, "/eth/v1/beacon/headers/finalized")
        roots.add(d["data"]["root"] if code == 200 else None)
    check(f"finality: the chain finalizes past slot {slot_bad} (epoch >= {want})", fin >= want, f"finalized epoch {fin}")
    check("finality: all nodes agree on the finalized block", len(roots) == 1 and None not in roots)
    at = [get(b, f"/eth/v1/beacon/headers/{slot_bad}") for b in BEACONS]
    check(f"finality: the finalized chain does not contain the invalid block (slot {slot_bad})",
          all(code == 404 or d["data"]["root"] != root for code, d in at),
          ", ".join("empty" if code == 404 else d["data"]["root"][:10] for code, d in at))

print(f"\n{passed} passed, {failed} failed")
sys.exit(1 if failed else 0)
PY
