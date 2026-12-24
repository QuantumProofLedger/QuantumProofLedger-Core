---
id: run-a-node
title: Run a node
description: The components of a Ksarovar node, hardware, ports, adding a node to a network, and securing RPC.
---

# Run a node

A Ksarovar node is the same two-client design as an Ethereum node:

```mermaid
flowchart LR
    U["Wallets, dapps,<br/>ksr-wallet"] -->|"JSON-RPC 8545 / WS 8546"| EL
    subgraph NODE["Ksarovar node"]
        direction TB
        EL["Execution client: ksarovar<br/>(go-ethereum v1.17.11 fork)<br/>type 0x10 transactions · EVM · state"]
        CL["Consensus client: ksarovar-beacon<br/>(Prysm v7.3.2), proof of stake"]
        VC["Validator client (optional)"]
        EL <-->|"Engine API 8551 (JWT)"| CL
        CL --- VC
    end
    EL <-->|"P2P 30303/tcp"| P1["other nodes"]
    CL <-->|"P2P 13100/udp (QUIC)"| P2["other nodes"]
```

| Component | Role |
|---|---|
| `ksarovar` (execution client) | Verifies ML-DSA-44 transactions, runs the EVM, stores state, serves JSON-RPC. All Ksarovar changes live here. |
| `ksarovar-beacon` (Prysm) | Proof-of-stake consensus: fork choice, finality. Prysm with post-quantum node identities; the consensus rules are unchanged. |
| `validator` (Prysm, optional) | Signs blocks and attestations for staked validators. |

A node without a validator client is a **full node**: it verifies every block
and serves RPC.

## Hardware

| | Per node |
|---|---|
| OS | Linux with systemd (for example Ubuntu 24.04 LTS), x86-64 or ARM64. macOS for development. |
| CPU / memory | 4 cores, 16 GB RAM |
| Disk | SSD; start with 100 GB and watch growth (post-quantum transactions are about 3.8 KB each) |
| Time | NTP-synchronised clock. Proof of stake depends on correct time. |

## Ports

| Port | Service | Expose? |
|---|---|---|
| 30303/tcp | execution P2P (post-quantum key exchange and identities) | to other nodes |
| 13100/udp | consensus P2P over QUIC (post-quantum TLS 1.3) | to other nodes |
| 8545 / 8546 | JSON-RPC HTTP / WebSocket | localhost only; publish through a reverse proxy (below) |
| 8551 | Engine API (execution ↔ consensus) | **never** |
| 4000 | Prysm gRPC (beacon ↔ validator) | **never** |
| 3500 | Beacon REST API | **never** publicly |

## Adding a node to a running network

The genesis is never regenerated to add a node: a new genesis would be a
different chain. A new node uses the network's existing genesis files and
peer list.

On a local network:

```bash
scripts/add-node.sh 5          # identity, operator account, data folder, peer lists
scripts/net.sh start 5
scripts/net.sh status          # node 5 catches up, then shows 4 peers on both layers
```

On a separate server, the same scripts build the node's files on a
coordinator machine, and `scripts/package.sh node N` bundles exactly what that
server needs (never a validator mnemonic). The Ksarovar source includes
systemd units (`deploy/systemd/`), Docker Compose files
([Run with Docker](docker.md)) and an nginx configuration for a public RPC
(`deploy/nginx/`).

An operator who joins someone else's network from their own server uses the
validator kit: [Join as an outside validator](join-as-validator.md).

:::caution Multi-server deployments are not yet battle-tested
All scripts are tested on local networks. A multi-server deployment has not
been run end to end yet. Do a trial with throw-away servers first.
:::

## Public RPC

Serve public RPC from **non-validator** nodes, behind a reverse proxy:

* TLS, rate limiting, request size and time limits;
* allow only the `eth_*`, `net_version` and `web3_clientVersion` methods;
* never proxy `admin`, `debug`, `personal`, `miner` or `txpool`;
* keep the node's own RPC bound to `127.0.0.1`.

Tracing (`debug_*`) is available over the node's IPC socket for your own
indexers and explorers.

## Network isolation

* Chain ID 8897 (EIP-155) and Ksarovar-specific fork versions keep the
  network separate from Ethereum.
* The client refuses to start on an empty database instead of falling back to
  Ethereum's mainnet genesis.
* No Ethereum bootnodes are contacted.

## Operating rules

* **Restart one node at a time.** That keeps blocks and finality going. If
  all nodes stop at once, nodes of version `ksr0.2.0` or later resume by
  themselves within about a minute of being started again; older versions
  could stay stuck.
* **Upgrade all nodes together when a release changes a consensus rule.**
  `ksr0.2.0` does (it refuses weak validator keys), so nodes before and after
  it should not be mixed on one network.
* Keep at least **two thirds of the stake online**. Below that, blocks are
  still produced but nothing is finalized.
* Back up `secrets/` offline (especially validator mnemonics), never to the
  server itself.

Next: [Run with Docker](docker.md), [Validators](validators.md).
