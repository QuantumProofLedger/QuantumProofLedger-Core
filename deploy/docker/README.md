# Ksarovar in Docker

Run Ksarovar validator nodes in containers: the post-quantum execution client
(`ksarovar`), the ML-DSA-44 beacon node (`ksarovar-beacon`) and validator client
(`ksarovar-validator`).

The containers run **the same command lines as the native devnet and the systemd units**
(`scripts/net.sh run el|cl|vc N`), from the same genesis, keys and settings. The Docker
setup changes nothing in the chain, the genesis or the scripts: it only packages them.

| File | What |
|---|---|
| `Dockerfile` | Multi-stage image, built from source with `scripts/build.sh` (pinned Go, pinned Prysm source, SHA-256 checked); runs as an unprivileged user |
| `Dockerfile.dockerignore` | Keeps keys, chain data and genesis files out of the build context |
| `compose.yml` | **4 validator nodes on one machine** on a private Docker network (local network, CI, demos) |
| `compose.node.yml` | **One node per server** (production): host network, the network's real peer table |

To join a network that someone else runs, as an outside validator, use the separate validator kit
(`validator-deployment`). It is built on this image and checks the network files before it uses them.
| `ksarovar-docker.sh` | Build, configure, start, stop, restart, status, logs |
| `entrypoint.sh`, `node.sh`, `healthcheck.sh` | Inside the image: secrets to tmpfs and drop root, first-start init, health checks |
| `.env.example` | Settings (copy to `.env`) |

## How it is put together

```
            private Docker network ksarovar-p2p (172.31.88.0/24)
   ┌────────────────────┬────────────────────┬──────────────────┬──────────────────┐
   │ node1  .11         │ node2  .12         │ node3  .13       │ node4  .14       │
   │ ┌────────────────┐ │                    │                  │                  │
   │ │ node1-net      │ │  same as node 1    │  same            │  same            │
   │ │  (namespace)   │ │  (no ports on the  │                  │                  │
   │ │  el ─ cl ─ vc  │ │   host)            │                  │                  │
   │ └────────────────┘ │                    │                  │                  │
   │ host loopback only: node 1 RPC 8545 + WS 8546; RPC of nodes 2-4 8555/8565/8575 │
   └────────────────────────────────────────────────────────────────────────────────┘
     P2P between nodes: devp2p 30303 (hybrid ML-KEM-768 + ML-DSA-44 identity) and
     libp2p QUIC 13100 (TLS 1.3 X25519MLKEM768, ML-DSA-44 peer IDs); static peers only
```

* **One namespace per node.** `nodeN-net` holds node N's network namespace and fixed IP;
  its EL, CL and VC join it. They talk on `127.0.0.1` exactly as on a server, so the
  Engine API (JWT) and the beacon/validator RPC never appear on the Docker network, and
  restarting one process does not cut the others off.
* **Peer table.** Nodes find each other through a peer table, as everywhere in Ksarovar.
  `ksarovar-docker.sh peers` writes `generated/p2p.json`: the same node identities as
  `configs/generated/p2p.json`, with the container addresses. `configs/` is not touched.
* **Ports.** Every node uses the base ports (`PORT_OFFSET=0`): EL P2P 30303, JSON-RPC 8545,
  WS 8546, Engine API 8551 (loopback); CL P2P 13000/tcp, 12000/udp, QUIC 13100/udp, beacon
  REST 3500 and RPC 4000 (loopback); VC monitoring 8180 (loopback). Only node 1's RPC and
  WebSocket are published, on the host's `127.0.0.1`.
* **Peers are restricted.** EL peers only from the Docker subnet (`NETRESTRICT`), no
  discovery, and `P2P_IDENTITY=strict`: every peer must prove its ML-DSA-44 identity.

## Requirements

* Docker Engine 24+ with Compose v2 (Docker Desktop on macOS or Windows works).
* About **5 GB of memory for 4 nodes** (Docker Desktop: Settings → Resources), and 4 GB
  free disk for the image build cache.
* A generated network: genesis in `configs/generated`, keys in `secrets/`. For a new
  network use the existing scripts, unchanged:

  ```bash
  scripts/install-deps.sh && scripts/build.sh   # native tools, once
  scripts/gen-keys.sh                           # keys: validators, node identities, JWT
  scripts/gen-genesis.sh                        # genesis (a NEW network each time)
  ```

  To run an existing network, copy its public files (`scripts/package.sh network`) and each
  node's secret files (`scripts/package.sh node N`) instead.

## Quick start (4 nodes on one machine)

```bash
cd QuantumProofLedger-Core
deploy/docker/ksarovar-docker.sh build     # the image, from source (first time 15-30 min)
deploy/docker/ksarovar-docker.sh peers     # peer table with the container addresses
deploy/docker/ksarovar-docker.sh up        # checks files, then starts all 16 containers
deploy/docker/ksarovar-docker.sh status    # peers, head slot, justified/finalized epoch per node
```

On the first start each execution client creates its chain from the genesis
(`scripts/net.sh init N`); later starts reuse the data in the volume. The beacon node
starts once its execution client is healthy, the validator client once its beacon node
is healthy. With a fresh genesis the chain finalizes its first epoch after about 25 minutes.

Use it like the native devnet: JSON-RPC `http://127.0.0.1:8545`, WebSocket
`ws://127.0.0.1:8546`, chain ID 8897 (Ksarovar Wallet, Explorer, faucet, `ksr-wallet`).
Nodes 2-4 answer JSON-RPC on `127.0.0.1:8555`, `:8565` and `:8575`, the ports of the native
devnet, so `tests/e2e/rpc-contracts.sh` runs unchanged against Docker (its IPC check reads
`devnets/` on the host and fails; IPC inside a container:
`docker exec -u 10001 -e HOME=/tmp ksarovar-node1-el-1 ksarovar attach --exec 'eth.chainId()' /ksr/network/node1/el/ksarovar.ipc`).

## Everyday commands

| Task | Command |
|---|---|
| Start everything | `deploy/docker/ksarovar-docker.sh up` |
| Status of the chain | `deploy/docker/ksarovar-docker.sh status` |
| Containers and health | `deploy/docker/ksarovar-docker.sh ps` |
| Follow logs (all / node 2 / one service) | `… logs`, `… logs 2`, `… logs node2-cl` |
| Stop all nodes (data kept) | `deploy/docker/ksarovar-docker.sh stop` |
| Stop / start node 3 only | `… stop 3`, `… start 3` |
| Restart nodes 1 and 2 | `… restart 1 2` |
| Sync node 3's execution data again (beacon and validator data kept) | `… resync-el 3` |
| Remove containers and network (data kept) | `deploy/docker/ksarovar-docker.sh down` |
| Delete all chain data (asks first) | `deploy/docker/ksarovar-docker.sh wipe` |
| Rebuild the image after a code change | `… build`, then `… restart` |

`stop` stops the validator client first, then the beacon node, then the execution client,
with time to shut down cleanly (execution client: up to 5 minutes, as in the systemd unit).

The same with plain Compose: `docker compose -f deploy/docker/compose.yml up -d`,
`… stop node3-vc node3-cl node3-el`, `… logs -f node1-el`, `… down`.

## Configuration

**Files (read-only mounts, never changed):**

| In the container | From | What |
|---|---|---|
| `/config/values.env` | `configs/network/values.env` | network values (chain ID, ports, forks) |
| `/config/generated` | `configs/generated` | genesis (`el/genesis.json`, `cl/genesis.ssz`, `cl/config.yaml`) |
| `/config/p2p.json` | `deploy/docker/generated/p2p.json` | peer table with the container addresses |
| `/config/validators` | `configs/validators` | public: accounts (fee recipients), deposit data |
| `/config/server.env` | optional | per-node overrides, as `configs/network/server.env` on a server |

**Environment variables** (`deploy/docker/.env`, see `.env.example`): which network to run
(`KSR_VALUES_ENV`, `KSR_GENERATED_DIR`, `KSR_VALIDATORS_DIR`, `KSR_SECRETS_DIR`; for
example the Phase 3b devnet in `devnets/phase3b`), the subnet, published RPC ports,
`P2P_IDENTITY`, memory limits, and extra client flags (`KSR_EXTRA_EL_FLAGS`, …). Inside the
containers they become the `server.env` settings `scripts/net.sh` already knows
(`BIND_ADDRESS`, `P2P_HOST`, `NETRESTRICT`, `RPC_ADDRESS`, `PORT_OFFSET`, `DEV_RPC_NODE`,
`P2P_IDENTITY`, `FEE_RECIPIENT`, `EXTRA_*_FLAGS`).

## Keys and secrets

* **Not in the image.** The build context excludes `secrets/`, `network/` and every key
  file (`Dockerfile.dockerignore`); `docker history` shows no secret.
* **Each container sees only its own node's files, read-only:**
  * EL and CL: `secrets/p2p/nodeN/` (node identities) and `secrets/jwt/nodeN.hex`.
  * VC: `secrets/validators/nodeN/assigned/prysm` (the wallet) and `wallet-password.txt`.
* **Never mounted:** the validator mnemonic, the execution-layer keystores, the devnet
  private keys and the deposit files.
* **Copied to memory.** At start the entrypoint copies those files to a tmpfs
  (`/run/ksarovar/secrets`, mode 0700/0600, owner `ksarovar`). They are never written to a
  volume or layer, and they disappear when the container stops.
* **Least privilege.** Root is used only for that copy and to own the data volume, then the
  process runs as user `ksarovar` (uid 10001) with no capabilities (`setpriv`). The rest is
  locked down too:
  * `no-new-privileges`;
  * read-only root filesystem;
  * all capabilities dropped except the five the start-up step needs, plus `KILL` so that
    tini (PID 1) can pass `docker stop`'s SIGTERM to the node process. Without it the node
    is killed instead of shut down, and geth loses its newest state.
* **Slashing protection.** Each node's validator database lives in its own volume
  (`ksarovar-nodeN-data`, `vc/`). **Never run the same validator keys in two places**
  (two stacks, or Docker and systemd at once): that gets them slashed.
* On servers keep `secrets/` mode 0700, owned by the deploy user. Validator keys still sit
  in a local wallet: an ML-DSA-44 remote signer is an open item (docs/SECURITY.md).

## Data, health and restarts

* **Volumes:** `ksarovar-node1-data` … `ksarovar-node4-data`, mounted at `/data`. Each
  holds `network/nodeN/{el,cl,vc,logs}`, the same layout as `network/` natively. They
  survive `stop`, `down` and image rebuilds; only `wipe` deletes them. Back up a volume
  with: `docker run --rm -v ksarovar-node1-data:/data -v "$PWD":/b debian:bookworm-slim tar -czf /b/node1-data.tgz -C /data .`
  (stop the node first).
* **Health checks:**
  * EL: JSON-RPC answers `eth_chainId` 8897.
  * CL: `/eth/v1/node/health` returns 200 (synced) or 206 (syncing).
  * VC: its monitoring endpoint answers.

  The beacon node waits for a healthy execution client, and the validator client for a
  healthy beacon node.
* **Restarts:** `restart: unless-stopped` on every container, so processes come back after a
  crash or a Docker or host restart, but not after you stop them.
* **Logs:** stdout through Docker's `json-file` driver (rotated: 5 × 50 MB per container).
  The beacon node and validator client also write `logs/cl.log` and `logs/vc.log` in the volume.

## Production: one node per server

Use `compose.node.yml` on each server (Linux). It is the Docker form of `deploy/systemd`:
host networking, the server's private or VPN IP as `BIND_ADDRESS`, and the network's real
peer table in `configs/generated/p2p.json` with every server's address
(`ksr-p2pkeys -node nodeN -host IP`, docs/guides/02-production-setup.md).

```bash
# deploy/docker/.env on server 3
KSR_NODE=3
BIND_ADDRESS=10.0.0.13
NETRESTRICT=10.0.0.0/24
KSR_SECRETS_DIR=../../secrets          # holds only node 3's files (scripts/package.sh node 3)

deploy/docker/ksarovar-docker.sh build                        # or pull your registry's image
docker compose -f deploy/docker/compose.node.yml up -d        # el, cl, vc of node 3
docker compose -f deploy/docker/compose.node.yml ps
docker compose -f deploy/docker/compose.node.yml stop         # or restart / logs -f el
```

* **Firewall:** open only the P2P ports to the other nodes (30303/tcp+udp, 13100/udp; 13000/tcp
  only during an identity upgrade).
* **JSON-RPC** stays on `127.0.0.1`. Publish it only through `deploy/nginx` (TLS, rate limits,
  method allow-list) on a non-validator node.
* **Non-validator node:** `docker compose -f deploy/docker/compose.node.yml up -d el cl`.
* **Before mainnet:** the open items in docs/SECURITY.md still apply (audit, remote signer,
  monitoring, multi-day multi-server tests).

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `check` reports MISSING files | Generate the network (`scripts/gen-keys.sh`, `scripts/gen-genesis.sh`) or copy its files |
| `check` reports STALE peer table | Keys changed since `peers` ran: run `ksarovar-docker.sh peers` again |
| A node has 0 peers | Peer table and keys disagree, or a different subnet: run `peers`, then `restart` |
| EL exits with "peers without a pinned identity" | The peer table lacks post-quantum identities; regenerate it with `scripts/gen-keys.sh`/`ksr-p2pkeys` |
| VC unhealthy, "no validator wallet" | `secrets/validators/nodeN/assigned/prysm` or `wallet-password.txt` missing |
| No finality | Fewer than 3 of 4 nodes (more than 2/3 of validators) online, or the genesis lies far in the past |
| EL stuck, "Head state missing" or "missing trie node" | Its state was lost (a hard kill or power loss): `resync-el N`. Never delete a whole node directory or volume to fix the EL: that also deletes the validator's slashing-protection database |
| A new or wiped node stays at head slot 0, "syncing" | Seen when the others' chain started long after the genesis, so its first slots are empty: its beacon sync stalled on that empty range. Start that node from a checkpoint: `KSR_EXTRA_CL_FLAGS=--checkpoint-sync-url=http://<synced beacon node>:3500` (its beacon REST API must be reachable from the node; tested with the validator kit, a node synced in about a minute). On a test network you can also start all nodes from the genesis together (`down`, delete the volumes, `up`) |
| Containers killed (exit 137) | Out of memory: raise Docker's memory or the `KSR_*_MEMORY` limits |
| Beacon nodes restart every few minutes with no error, the chain stalls, `docker inspect` shows `OOMKilled=false` | Docker's VM is smaller than the nodes need, so its kernel kills processes VM-wide (seen 2026-12-24 with 4 nodes in a 4 GB Docker Desktop VM; each beacon node grew to 0.7–0.85 GB). `ksarovar-docker.sh check` warns about it. Check with `docker run --rm --privileged --entrypoint dmesg ksarovar-node:0.2.0 \| grep -i 'out of memory'`, then raise Docker's memory (about 1.25 GB per node, 5 GB for 4) |
