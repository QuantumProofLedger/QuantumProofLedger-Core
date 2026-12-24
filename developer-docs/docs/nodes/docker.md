---
id: docker
title: Run with Docker
description: Run Ksarovar nodes in containers, either 4 validator nodes on one machine or one node per server, with the same command lines, genesis and keys as the native setup.
---

# Run with Docker

The Ksarovar source includes a Docker setup (`deploy/docker/`). It runs the
same execution client, beacon node and validator client **with the same command
lines, genesis, keys and settings** as the native scripts and the systemd units.
It changes nothing in the chain. It only packages it.

| Setup | File | Use it for |
|---|---|---|
| **4 validator nodes on one machine** | `compose.yml` | a local network, CI, demos |
| **One node per server** | `compose.node.yml` | servers: host networking, the network's real peer table |

To join a network **someone else runs**, as an outside operator, use the
validator kit instead: [Join as an outside validator](join-as-validator.md).

## Requirements

* Docker Engine 24+ with Compose v2 (Docker Desktop on macOS or Windows works).
* About **5 GB of memory for 4 nodes** (Docker Desktop: Settings → Resources)
  and 4 GB of free disk for the image build.
* A generated network: genesis and keys from the
  [local network](../getting-started/local-network.md) steps (`scripts/gen-keys.sh`,
  `scripts/gen-genesis.sh`), or an existing network's files.

## 4 nodes on one machine

```bash
deploy/docker/ksarovar-docker.sh build     # the image, built from source (first time 15–30 min)
deploy/docker/ksarovar-docker.sh peers     # peer table with the container addresses
deploy/docker/ksarovar-docker.sh up        # checks the files, then starts 16 containers
deploy/docker/ksarovar-docker.sh status    # peers, head slot, justified and finalized epoch per node
```

Each node gets its own network namespace and fixed address on a private Docker
network, and its three processes talk over `127.0.0.1` as on a server. The
endpoints are the same as the native network's, so the wallet, explorer,
faucet and `ksr-wallet` work unchanged:

| | Address (host loopback only) |
|---|---|
| JSON-RPC, node 1 | `http://127.0.0.1:8545` |
| WebSocket, node 1 | `ws://127.0.0.1:8546` |
| JSON-RPC, nodes 2–4 | `http://127.0.0.1:8555`, `:8565`, `:8575` |

| Task | Command |
|---|---|
| Containers and health | `deploy/docker/ksarovar-docker.sh ps` |
| Follow logs (all, node 2, one service) | `… logs`, `… logs 2`, `… logs node2-cl` |
| Stop or start one node | `… stop 3`, `… start 3` |
| Restart nodes | `… restart 1 2` |
| Sync a node's execution data again (beacon and validator data kept) | `… resync-el 3` |
| Remove containers (data kept) | `… down` |
| Delete all chain data (asks first) | `… wipe` |

`stop` stops the validator client first, then the beacon node, then the
execution client, and gives each time to shut down cleanly.

## One node per server

On each server, `deploy/docker/.env` names the node and its address, and
`compose.node.yml` starts that node's processes on the host network:

```bash
# deploy/docker/.env on server 3
KSR_NODE=3
BIND_ADDRESS=10.0.0.13
NETRESTRICT=10.0.0.0/24
KSR_SECRETS_DIR=../../secrets      # only node 3's files (scripts/package.sh node 3)
```

```bash
docker compose -f deploy/docker/compose.node.yml up -d          # validator node: el, cl, vc
docker compose -f deploy/docker/compose.node.yml up -d el cl    # full node, no validator
```

Open only the P2P ports to the other nodes (30303/tcp+udp, 13100/udp). Keep
JSON-RPC on `127.0.0.1` and publish it only through a reverse proxy on a
non-validator node ([Public RPC](run-a-node.md#public-rpc)).

## Keys and hardening

* **No secrets in the image.** The build context excludes keys, chain data
  and genesis files.
* **Each container sees only its own node's files, read-only.** The execution
  client and beacon node get the node identity and the Engine API secret. The
  validator client gets its wallet. The validator mnemonic is never mounted.
* Secrets are copied to memory (tmpfs) at start. The processes run as an
  unprivileged user with no capabilities, on a read-only root filesystem with
  `no-new-privileges`.
* **Health checks:** the execution client answers `eth_chainId`, the beacon
  node's health endpoint answers, and the validator client's monitoring
  endpoint answers. Each process starts only once the one it depends on is
  healthy.
* **Restarts:** `restart: unless-stopped`, so the processes come back after a
  crash or a host restart. Logs are rotated.
* **Persistent data:** one volume per node, kept across `stop`, `down` and
  image rebuilds. It holds the validator's slashing-protection database too.

:::danger Never run the same validator keys in two places
Not in two stacks, and not in Docker and systemd at the same time. Two clients
signing with one key get that validator slashed.
:::

## Troubleshooting

| Symptom | Fix |
|---|---|
| A node has 0 peers | The peer table and the keys disagree: run `peers` again, then `restart` |
| Execution client stuck, "missing trie node" after a hard kill | `resync-el N`. Never delete a node's whole volume, which also deletes its slashing protection |
| A new node stays at head slot 0, "syncing" | The chain's first slots were empty (it started long after its genesis time), and syncing from genesis stalls there. Start the node from a checkpoint: a synced beacon node's API as `--checkpoint-sync-url` |
| Containers exit with 137 | Out of memory: give Docker more memory or lower the memory limits in `.env` |

:::caution Tested on one machine
The Docker setup was tested with 4 nodes on one machine, plus outside nodes
joining it. A deployment across real servers has not been run yet.
:::

Next: [Validators](validators.md).
