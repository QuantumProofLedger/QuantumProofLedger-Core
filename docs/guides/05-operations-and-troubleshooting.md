# 05 – Daily operations and troubleshooting

Commands are shown for the local network. On a production server, run them as
the `ksarovar` user in `/opt/ksarovar`, and use `systemctl` / `journalctl`
instead of `net.sh start/stop/logs` (guide 02).

## 1. Is the network healthy?

```bash
scripts/net.sh status
```

```
node   el   cl   vc   elPeer elBlock    clPeer   headSlot justified  finalized
node1  up   up   up   4      1203       4        1210     36         35
...
wall-clock slot: 1210
```

| Column | Healthy when |
|---|---|
| `el` `cl` `vc` | `up` (`vc` = `n/a` on nodes without validators) |
| `elPeer` `clPeer` | number of other nodes (never 0) |
| `elBlock` | rising; a bit lower than `headSlot` is normal (empty slots have no block) |
| `headSlot` | equal to `wall-clock slot`, or 1 below |
| `justified` / `finalized` | rising by 1 every 6.4 minutes; `finalized` = `justified` − 1 |

Validators: `scripts/validator-status.sh <set-name or deposit file>`.

## 2. Logs

```bash
scripts/net.sh logs 3 el      # execution client of node 3   (el | cl | vc)
```

Files: `network/nodeN/logs/el.log`, `cl.log`, `vc.log`. Production: `journalctl -u ksarovar-cl@N -f`.

## 3. Stopping and restarting: the rules

1. **Restart one node at a time.** Wait until it shows `headSlot` ≈ `wall-clock slot` again before the next.
   ```bash
   scripts/net.sh restart 3
   ```
2. **Avoid stopping all nodes at once.** Nothing is proposed or finalized while
   they are down. Since version `ksr0.2.0` the network recovers by itself after
   a full stop: each beacon node waits up to 30 seconds for a peer that is
   ahead, then carries on from its own head, and blocks resume within about a
   minute (tested with outages of up to two epochs, TEST-REPORT.md §21). Older
   versions stayed stuck, and the only way out was a new genesis (§7, §15).
   Not yet tried: a full stop right after the justified checkpoint changed.
   While it fetches the missing blocks (up to a few minutes) the node does not
   propose or attest. Nodes that run a `scripts/net.sh` from before 2026-12-16 skip
   that step and can split off the network after a restart (TEST-REPORT.md §16).
3. **Keep 2/3 of the stake online.** With 4 equal nodes, at most 1 may be down.
   With 2 down, blocks continue but nothing is finalized, and deposits and exits wait.
4. Stop order is always validator → beacon → execution (`net.sh stop` does this). Start order is the reverse.

## 4. Move validators to another node

A key must never sign in two places. Do it in this order:

```bash
# on the OLD node
scripts/net.sh stop-vc 2
HOME=.toolchain/home bin/ksarovar-validator slashing-protection-history export --accept-terms-of-use \
  --datadir network/node2/vc --slashing-protection-export-dir .tmp/sp-export
```

1. **Wait at least 2 epochs (13 minutes).** `scripts/validator-status.sh` shows the balance going down slightly. That is expected and proves the key is not signing anymore.
2. Remove the keys from the old wallet (`bin/ksarovar-validator accounts delete --delete-public-keys 0x…`), or simply never start that validator client again.
3. On the NEW node: import the slashing-protection file, then the keys, then start:

```bash
HOME=.toolchain/home bin/ksarovar-validator slashing-protection-history import --accept-terms-of-use \
  --datadir network/node5/vc --slashing-protection-json-file .tmp/sp-export/slashing_protection.json
scripts/import-validators.sh <set> 5        # or copy the wallet for a nodeN set
```

> Moving validators has not yet been exercised on the devnet.

## 5. Backups

| What | Why | Where |
|---|---|---|
| validator mnemonics (`secrets/validator-mnemonic.txt`, `secrets/validators/*/mnemonic.txt`) | recreate validator keys | offline, never on servers |
| treasury and operator keystores (`secrets/el-keystore/`, `el-passwords/`) | control the KSR | offline / encrypted |
| `secrets/` on each server | node identity, wallet | encrypted backup |
| `network/nodeN/vc/validator.db` | slashing protection | after every change of keys |
| `configs/` | genesis, peer list | anywhere (public) |

Chain data (`network/nodeN/el`, `cl`) does not need a backup. A wiped node
re-syncs from its peers: `net.sh stop N`, `net.sh init N`, `net.sh start N`.
Do **not** run `init` on a validator node without keeping `network/nodeN/vc`.
`init` erases it, and with it the slashing protection.

## 6. Upgrading the software

1. Build the new version (`scripts/build.sh`) and compare `sha256sum bin/ksarovar bin/ksarovar-beacon` across servers.
   From a release without post-quantum node identities (before Phase 2b), follow POST-QUANTUM.md §13.5 instead of step 2.
2. Restart node by node (rule 3.1), the execution client first:
   `scripts/net.sh stop-el N && scripts/net.sh start-el N`, then the beacon node the same way.
3. A change of chain rules (a new fork) needs all nodes upgraded **before** the
   fork's activation time. That is a planned network upgrade and needs its own plan.

## 7. Common problems

| Symptom | Likely cause | What to do |
|---|---|---|
| `gen-genesis.sh` ends with `FAIL` lines | settings in `values.env` / `allocations.json` don't add up, or keys missing | read the failing check; e.g. allocations must have exactly one `REMAINDER`; run `gen-keys.sh` first |
| `node3 is running; stop it first` on init | init would erase a running node | `scripts/net.sh stop 3` first |
| `elPeer`/`clPeer` = 0 | wrong IP in `p2p.json`, firewall, or `NETRESTRICT` excludes the peers | check `configs/generated/p2p.json` is the same everywhere; `nc -vz <ip> 30303` from the other server (the beacon P2P is UDP 13100, which `nc` cannot test reliably) |
| `headSlot` far behind `wall-clock slot`, but rising | the node is syncing | wait; a node catches up in minutes on a small chain |
| `headSlot` frozen on **every** node | more than 1/3 of validators are offline, or all nodes were stopped and run a version before `ksr0.2.0` (rule 3.2) | check that validator clients run (`vc` column); on `ksr0.2.0` a full restart resumes within about a minute. Older versions: devnet reset (guide 01, step 9) |
| after a full restart: el log `Ignoring beacon update to old head while syncing`, cl log `Could not build block … nil payload` | the whole-network stall of versions before `ksr0.2.0`: the beacon nodes rolled back behind the ELs' head | upgrade to `ksr0.2.0` (`bin/ksarovar-beacon --version`); on an old version: devnet reset (guide 01, step 9) (ARCHITECTURE.md §7, item 7) |
| `finalized` stops rising | more than 1/3 of the stake offline | start the missing nodes / validator clients |
| validator stays `pending deposit` | its deposit block is not finalized yet, or finality is stalled | wait about 13 minutes; check `finalized` rises |
| validator `active` but balance falls | its validator client is not running, or runs on a node that is not synced | `net.sh status` (`vc` column), `net.sh logs N vc` |
| vc log: `No responsive beacon node found` | the beacon node is syncing, or its execution client is missing or behind | check the node's `cl` and `el` logs |
| el log: `Refusing too deep reorg` | Geth's default reorg limit (32) | `net.sh` already runs `--engine.maxreorgdepth 0`; restart the EL with the current script |
| transaction stays pending | max priority fee 0, or a nonce gap | use a tip ≥ 1 wei; check `eth_getTransactionCount` pending vs latest |
| one node only: `elPeer` 0 and `elBlock` stuck; EL log `Reenabled snap-sync`, `Syncing: state healing in progress` | the node was more than about 128 blocks behind and runs a `ksarovar` build from before 2026-12-16 (ARCHITECTURE.md §7, item 12) | restart its execution client: `net.sh stop-el N && net.sh start-el N`. Then install the current build |
| beacon log `Waiting for enough suitable peers before syncing` | no connected peer is ahead of this node. Normal for up to a minute after a start. If no peer has newer blocks, the node carries on after 30 seconds (`No peer is ahead of this node`) | if it goes on for minutes: the node has no beacon peers (see `clPeer` = 0), or it runs a version before `ksr0.2.0` after all nodes were stopped at once (rule 3.2) |
| `address already in use` | another program (or an old node) uses the port | `lsof -i :8545` (change ports in `values.env` if needed) |
| EL log: `peer did not complete the hybrid post-quantum (ML-KEM-768) handshake`; `elPeer` 0 | the other node runs a `ksarovar` build without Phase 2a | upgrade it; while upgrading, start the new nodes with `EXTRA_EL_FLAGS=--rlpx.allowclassical` and remove the flag afterwards (POST-QUANTUM.md §12.4) |
| `clPeer` 0 between servers, EL peers fine | UDP 13100 blocked: beacon nodes connect over QUIC only | open 13100/udp between the servers |
| `missing secrets/p2p/nodeN/…-pq` | the node was set up before Phase 2b | upgrade as in POST-QUANTUM.md §13.5 |
| EL log: `Refused peer with wrong post-quantum identity`; `elPeer` too low | the peer proved another ML-DSA-44 key than the one in `p2p.json`, or none. Its key file was replaced, `p2p.json` is out of date, or someone is impersonating it | compare the `pqid` in `p2p.json` with the one that the node itself reports (`admin.nodeInfo.enode`). If it did not change on purpose, treat it as an incident |
| CL log: `peer id mismatch` | the same for the beacon node (`cl_pq_peer_id`); expected during `P2P_IDENTITY=transition` | as above |
| prysmctl: `file already exists without proper 0600 permissions` | the project was copied or unpacked, which reset file modes (current `gen-genesis.sh` removes its old outputs first) | restore the modes: `find secrets -type d -exec chmod 700 {} +; find secrets -type f -exec chmod 600 {} +`, then run `gen-genesis.sh` again |
| `cannot find GOROOT` / odd errors after `source scripts/env.sh` | the script was sourced from zsh | run scripts directly (`scripts/x.sh`) or inside `bash` |
| computer very slow | 12+ programs on an 8 GB machine | use 16 GB, or run fewer nodes (`NODE_COUNT` before genesis) |
| strange timing errors | the system clock is wrong | enable NTP (`timedatectl` on Linux) |
