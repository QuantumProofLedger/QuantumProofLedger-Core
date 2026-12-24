# 01 – Local setup: the whole network on one computer

This starts a private Ksarovar network on your computer: **4 nodes, 64
validators**, everything listening on `127.0.0.1` only. Nothing connects to the
internet except the one-time downloads in step 2. Use it to develop and test.

Time: about 30 minutes, plus about 25 minutes until the first finalized block.

## What you need

| | |
|---|---|
| Computer | macOS (Intel or Apple Silicon) or Linux (x86-64 or ARM64) |
| Memory | 16 GB recommended. 8 GB works but the computer will be slow (12 programs run). |
| Disk | about 10 GB free (the Go build caches take most of it) |
| Tools | `bash`, `curl`, `tar`, `openssl`, `python3` (preinstalled on macOS and most Linux systems) |
| Optional | Google Chrome, Brave or Edge for the Ksarovar Wallet; Node.js 20+ for the wallet tests |

No administrator rights are needed. Everything is installed inside the project folder.

## Step 1 – Get the project folder

Copy the `ksarovar/` folder to your computer, or unpack a source package made
with `scripts/package.sh source`:

```bash
mkdir ksarovar
tar -xzf ksarovar-source-*.tar.gz -C ksarovar
cd ksarovar
```

All later commands run inside `ksarovar/`.

## Step 2 – Download the tools

```bash
scripts/install-deps.sh
```

This downloads exactly these versions and checks every file's SHA-256 before using it:

* Go 1.27.5 → `.toolchain/go`
* Prysm v7.3.2 (`beacon-chain`, `validator`, `prysmctl`) → `bin/` (stock BLS binaries, for networks created before Phase 3b)
* eth2-val-tools v0.2.3 (BLS validator key tool, not used since Phase 3b) → `bin/`
* Foundry v1.10.1 (`forge`, `cast`) → `bin/`

If a checksum does not match, the script deletes the file and stops.

## Step 3 – Build

```bash
scripts/build.sh
```

This builds `bin/ksarovar` (the execution client) and the helper tools
`ksr-keygen`, `ksr-genesis`, `ksr-check` and `ksr-p2pkeys`, then Prysm with the Ksarovar patches: `bin/ksarovar-beacon`
(post-quantum peer identities and ML-DSA-44 validator signatures),
`bin/ksarovar-validator`, `bin/ksarovar-prysmctl` and `bin/ksarovar-valkeys` (the
ML-DSA-44 validator key tool). The first build downloads Prysm's source and takes
several minutes. It prints the version:

```
Ksarovar
Version: 1.17.11-stable-ksr0.2.0
Upstream go-ethereum: 1.17.11-stable
Chain ID: 8897
```

## Step 4 – (Optional) review the network settings

Two files decide what the network looks like. The defaults work as they are.

* `configs/network/values.env`: chain ID 8897, 4 nodes, 16 validators per node, 32 KSR per validator, ports.
* `configs/network/allocations.json`: who gets KSR at genesis (placeholder values: a treasury, 1,000 KSR per node operator, 10,000 KSR for a `dev` account).

Total supply is always exactly 100,000,000 KSR. The treasury gets whatever is left.

## Step 5 – Create the keys (once)

```bash
scripts/gen-keys.sh
```

This creates, inside `secrets/` (readable only by you):

* accounts `treasury`, `node1` to `node4` and `dev`, each with an encrypted keystore and password
* `secrets/devnet-private-keys.env`: plain key seeds of node1–4 and dev, for local tools only
* a validator mnemonic and 64 validator keys: 16 per node, one wallet per node
* `configs/validators/deposit_data.json`: the 64 genesis validators (public)

Running it again refuses to overwrite. `scripts/gen-keys.sh --force` deletes all
keys and makes new ones.

## Step 6 – Create the genesis and start

Run these three commands right after each other. The genesis time is set
90 seconds in the future:

```bash
scripts/gen-genesis.sh
scripts/net.sh init
scripts/net.sh start
```

* `gen-genesis.sh` writes the genesis files into `configs/generated/` and runs 24
  checks. It must end with `24 passed, 0 failed`.
* `net.sh init` prepares `network/node1` to `node4` (it **erases** any old chain data there).
* `net.sh start` starts, per node, the execution client, then the beacon node, then the validator client.

## Step 7 – Check that it works

```bash
scripts/net.sh status
```

After a minute you should see all nodes `up`, 3 peers each, and the block number going up:

```
node   el   cl   vc   elPeer elBlock    clPeer   headSlot justified  finalized
node1  up   up   up   3      12         3        12       0          0
node2  up   up   up   3      12         3        12       0          0
node3  up   up   up   3      12         3        12       0          0
node4  up   up   up   3      12         3        12       0          0
wall-clock slot: 12
```

* `headSlot` should equal or nearly equal `wall-clock slot`.
* `justified` becomes 2 after about 19 minutes, and `finalized` becomes 2 after about 26 minutes. From then on both rise by one every 6.4 minutes.
* In the first 2 epochs node1 proposes every block (a known genesis-tool issue, see ARCHITECTURE.md §7). After that all nodes take turns.

Ask the chain directly:

```bash
curl -s -H 'content-type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}' http://127.0.0.1:8545
# {"jsonrpc":"2.0","id":1,"result":"0x22c1"}      (0x22c1 = 8897)
```

Run the automatic tests (43 checks: RPC, post-quantum transactions, ECDSA rejection, contracts;
then 35 checks that every connection between the nodes uses the hybrid post-quantum key exchange
and that every node proved its ML-DSA-44 identity):

```bash
tests/e2e/rpc-contracts.sh
tests/e2e/pq-p2p.sh
```

## Step 8 – Use it

**Endpoints (node1):**

| | |
|---|---|
| HTTP RPC | `http://127.0.0.1:8545` |
| WebSocket | `ws://127.0.0.1:8546` |
| Chain ID | `8897` |
| Currency | `KSR` |

Ksarovar accounts are **post-quantum** (ML-DSA-44). MetaMask and other
Ethereum wallets can't send transactions here; use the Ksarovar Wallet or
`ksr-wallet` instead.

**Browser wallet:** Ksarovar Wallet is its own repository,
`QuantumProofLedger-Wallet`, with nothing to build. Open `chrome://extensions`,
turn on *Developer mode*, click *Load unpacked* and choose that folder. To get a
funded account, choose *I already have a wallet* → *Keystore*, pick `secrets/el-keystore/dev.json`, and enter the password
from `secrets/el-passwords/dev.txt`. It holds 10,000 KSR. Never use that
account anywhere else. Step by step: [06 – Wallet](06-wallet.md).

**Send KSR from the command line:**

```bash
bin/ksr-wallet send --dev dev --to 0xRecipientAddress --value 1.5ksr
```

**Deploy a contract** (compile with Foundry, sign with `ksr-wallet`):

```bash
(cd contracts && HOME=../.toolchain/home ../bin/forge build)
bin/ksr-wallet deploy --dev dev --artifact contracts/out/KsarovarGuestbook.sol/KsarovarGuestbook.json
```

`forge create`, `cast send` and Hardhat deployments sign with ECDSA and are
rejected by Ksarovar. Reading works with all of them (`cast call`, `cast balance`).

## Step 9 – Stop, start again, reset

```bash
scripts/net.sh stop            # stop everything (data is kept)
scripts/net.sh start           # start again
scripts/net.sh logs 2 cl       # follow node2's beacon log (el | cl | vc), Ctrl-C to quit
```

> **Important:** when **all** nodes are stopped, even for a few seconds, the
> network may be unable to continue when you start it again. Every beacon node
> restarts from an older checkpoint, and none of them can supply the newer blocks
> to the others. This happened during testing, once after a long stop
> (TEST-REPORT.md §7) and once after a 10-second restart (§15). On a devnet the
> fix is a reset (below). To stop for
> longer without problems, keep at least one node running (`scripts/net.sh stop 2 3 4`).

**Reset (start a brand-new chain, same keys):**

```bash
scripts/net.sh stop
scripts/gen-genesis.sh && scripts/net.sh init && scripts/net.sh start
```

This erases all blocks, balances and deployed contracts and starts again from a new genesis.

## Next

* Add a validator: [03 – Add a validator](03-add-validator.md)
* Add a fifth node: [04 – Add a node](04-add-node.md)
* Problems: [05 – Troubleshooting](05-operations-and-troubleshooting.md)
