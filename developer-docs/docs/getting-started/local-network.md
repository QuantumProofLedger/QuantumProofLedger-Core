---
id: local-network
title: Run a local network
sidebar_label: Run a local network
description: Start a private four-node Ksarovar network with 64 validators on your own computer.
---

# Run a local network

This starts a private Ksarovar network on your computer: **4 nodes and 64
validators**, everything listening on `127.0.0.1` only. Nothing connects to the
internet except the one-time downloads. Use it to develop and test.

**Time:** about 30 minutes, plus about 25 minutes until the first finalized block.

## Requirements

| | |
|---|---|
| Operating system | macOS (Intel or Apple Silicon) or Linux (x86-64 or ARM64) |
| Memory | 16 GB recommended (12 processes run). 8 GB works but is slow. |
| Disk | about 10 GB free, mostly Go build caches |
| Tools | `bash`, `curl`, `tar`, `openssl`, `python3` |
| Optional | Google Chrome, Brave or Edge for the Ksarovar Wallet; Node.js 20+ for the wallet tests |

No administrator rights are needed. Every tool is installed inside the project
folder; nothing is installed system-wide. This guide runs the native binaries;
to run the same network in containers instead, see [Run with Docker](../nodes/docker.md).

## 1. Get the source

Get the Ksarovar source (the `ksarovar/` folder) from the project's
repository or a source package, and open a terminal in it. All later commands
run inside `ksarovar/`.

```bash
cd ksarovar
```

## 2. Download the pinned tools

```bash
scripts/install-deps.sh
```

This downloads exact versions and checks every file's SHA-256 before using it:

| Tool | Version | Installed to |
|---|---|---|
| Go | 1.27.5 | `.toolchain/go` |
| Prysm (`beacon-chain`, `validator`, `prysmctl`) | v7.3.2 | `bin/` |
| eth2-val-tools | v0.2.3 | `bin/` (BLS keys; not used since Phase 3b) |
| Foundry (`forge`, `cast`) | v1.10.1 | `bin/` |

If a checksum does not match, the script deletes the file and stops.

## 3. Build

```bash
scripts/build.sh
```

This builds `bin/ksarovar` (the execution client), the `ksr-wallet` CLI and
helper tools, then the patched Prysm: `bin/ksarovar-beacon` (post-quantum node
identities and ML-DSA-44 validator signatures), `bin/ksarovar-validator`,
`bin/ksarovar-prysmctl` and `bin/ksarovar-valkeys` (validator keys). It prints the version:

```text
Ksarovar
Version: 1.17.11-stable-ksr0.2.0
Upstream go-ethereum: 1.17.11-stable
Chain ID: 8897
```

## 4. Create the keys (once)

```bash
scripts/gen-keys.sh
```

This creates, inside `secrets/` (readable only by your user):

* ML-DSA-44 accounts `treasury`, `node1`–`node4` and `dev`, each with an
  encrypted keystore and a password file;
* `secrets/devnet-private-keys.env`: plain seeds of node1–4 and `dev`, for
  local tools only;
* a validator mnemonic and 64 validator keys (16 per node);
* `configs/validators/deposit_data.json`: the public data of the 64 genesis validators.

Running it again refuses to overwrite existing keys.

:::danger Local keys only
Everything in `secrets/` is for this local network. Never reuse these keys on
a public network, and never share the `secrets/` folder.
:::

## 5. Create the genesis and start

Run the three commands right after each other: the genesis time is set 90
seconds in the future.

```bash
scripts/gen-genesis.sh
scripts/net.sh init
scripts/net.sh start
```

* `gen-genesis.sh` writes the genesis files and runs 24 consistency checks.
  It must end with `24 passed, 0 failed`.
* `net.sh init` prepares the data folders `network/node1` to `node4`. It
  **erases** any old chain data there.
* `net.sh start` starts, per node, the execution client, the beacon node and
  the validator client.

## 6. Check that it works

```bash
scripts/net.sh status
```

After about a minute all nodes are `up`, with 3 peers each, and the block
number rises:

```text
node   el   cl   vc   elPeer elBlock    clPeer   headSlot justified  finalized
node1  up   up   up   3      12         3        12       0          0
node2  up   up   up   3      12         3        12       0          0
node3  up   up   up   3      12         3        12       0          0
node4  up   up   up   3      12         3        12       0          0
wall-clock slot: 12
```

`justified` reaches 2 after about 19 minutes and `finalized` after about 26
minutes. From then on both rise by one every 6.4 minutes.

Ask the chain directly:

```bash
curl -s -H 'content-type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}' \
  http://127.0.0.1:8545
# {"jsonrpc":"2.0","id":1,"result":"0x22c1"}      (0x22c1 = 8897)
```

Run the end-to-end tests (RPC, post-quantum transactions, ECDSA rejection,
contract deployment and calls), then check that every connection between the
nodes uses the hybrid post-quantum key exchange:

```bash
tests/e2e/rpc-contracts.sh
tests/e2e/pq-p2p.sh
```

## Endpoints

| | |
|---|---|
| HTTP JSON-RPC | `http://127.0.0.1:8545` |
| WebSocket | `ws://127.0.0.1:8546` |
| Chain ID | `8897` |
| Currency | `KSR` |
| Funded account | `dev`, 10,000 KSR at genesis |

**Optional apps.** For a full local setup, run
[Ksarovar Explorer](../apps/explorer.md) (`node serve.js`, port 4321) to browse
the chain, and [Ksarovar Faucet](../apps/faucet.md) (port 3000) so that new
accounts can get test KSR. [Ksarovar Wallet](../wallet/install-and-use.md) is
preconfigured for these addresses.

Next: [send your first transaction](first-transaction.md).

## Stop, restart, reset

```bash
scripts/net.sh stop            # stop everything (data is kept)
scripts/net.sh start           # start again
scripts/net.sh logs 2 cl       # follow node 2's beacon log (el | cl | vc); Ctrl-C to quit
```

:::warning Keep one node running
If **all** nodes are stopped, even for a few seconds, the network may be
unable to continue: every beacon node restarts from an older checkpoint, and
none of them can supply the newer blocks to the others (it happened in testing
after a 10-second restart). To pause, keep one node running
(`scripts/net.sh stop 2 3 4`). If it happens, reset the chain (below).
:::

**Reset** (a brand-new chain with the same keys; erases all blocks, balances
and contracts):

```bash
scripts/net.sh stop
scripts/gen-genesis.sh && scripts/net.sh init && scripts/net.sh start
```
