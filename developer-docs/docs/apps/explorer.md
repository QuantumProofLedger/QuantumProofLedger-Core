---
id: explorer
title: Ksarovar Explorer
sidebar_label: Explorer
description: A block explorer that runs entirely in the browser, reads any Ksarovar node over JSON-RPC and re-verifies ML-DSA-44 transaction signatures itself.
---

# Ksarovar Explorer

**Ksarovar Explorer** is a block explorer that runs entirely in the browser.
There is no backend, no database and no indexer: the page reads blocks,
transactions and accounts straight from a Ksarovar node's JSON-RPC. You can host
the files anywhere and point them at any node you trust.

```mermaid
flowchart LR
    B["Browser<br/>(Ksarovar Explorer)"] -->|"JSON-RPC over HTTP<br/>(batched)"| N["Any Ksarovar node"]
    N -->|"WebSocket newHeads<br/>(live blocks)"| B
```

Because the explorer has no server of its own, nobody can show you different
data from what your chosen node returns. It also checks the post-quantum
signature of each transaction itself, in your browser, rather than trusting the
node's word.

## Pages

| Page | Shows |
|---|---|
| Dashboard | Latest and finalized block, block time, base fee, transactions and throughput, gas use, pending pool, chain ID. Latest blocks and transactions update live. A quantum-shield banner shows the share of post-quantum transactions seen and how many signatures your browser verified. |
| Block | Status (Finalized / Safe / Unfinalized), gas bar, burned fees, fee recipient, withdrawals (validator rewards), transactions, and a **Quantum verification** panel that re-checks every transaction signature in the block. |
| Transaction | Status, value, fee and burn, gas, method name, logs with known event names, and the **post-quantum signature panel** (below). Blob transactions (type `0x11`) also show their blob count, versioned hashes and blob fee. |
| Address | Balance, nonce, contract code, the account's post-quantum public key once it has sent a transaction, and recent activity found by scanning blocks. |
| Quantum security (`#/quantum`) | How Ksarovar compares with ECDSA chains, what is and is not post-quantum today, and a live check of recent signatures. |
| Search | Block number, transaction or block hash, address. |

Links use the URL fragment, so they work on any static host:
`#/block/123`, `#/tx/0x…`, `#/address/0x…`, `#/quantum`.
[Ksarovar Wallet](../wallet/install-and-use.md) opens these pages from its
**Explorer** button and activity list.

The layout adapts to phones, tablets and desktops. Animations stop when the
system's "reduce motion" setting is on.

## Signature verification in the browser

For each post-quantum transaction (type `0x10`, and the blob type `0x11` on
networks with blobs) the explorer repeats the node's checks:

```text
0x10:   sighash = keccak256(0x10 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
                                         gas, to, value, data, accessList, publicKey]))
0x11:   sighash = keccak256(0x11 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
                                         gas, to, value, data, accessList,
                                         maxFeePerBlobGas, blobVersionedHashes, publicKey]))
valid   = ML-DSA-44.Verify(publicKey, sighash, signature, context = "ksarovar/tx/v1")
sender  = keccak256(publicKey)[12:]   must equal the transaction's "from"
```

The panel shows the result (valid or invalid), the time the check took, the
1,312-byte public key and the 2,420-byte signature. It takes the transaction
fields from `eth_getTransactionByHash`, so the check also confirms that the node
reported the fields correctly. The same check runs in JavaScript in
[Sign transactions in JavaScript](../dapps/sign-transactions-js.md#verify-a-transaction-signature).

ML-DSA-44 comes from the open-source
[`@noble/post-quantum`](https://github.com/paulmillr/noble-post-quantum)
library, which is self-audited and has not been independently audited yet.

## Run it

The explorer is plain static files (`index.html`, `css/`, `js/`, `assets/`).
Get the `QuantumProofLedger-Explorer` folder (the explorer's repository), then either:

```bash
node serve.js            # http://127.0.0.1:4321, no npm install needed
```

or copy the folder to any static web host, CDN or IPFS.

## Settings

Defaults live in `js/config.js`:

| Setting | Meaning | Default |
|---|---|---|
| `RPC_URL` | Node JSON-RPC (HTTP) | `http://127.0.0.1:8545` |
| `WS_URL` | Node WebSocket for live blocks; `''` polls the HTTP RPC instead | `ws://127.0.0.1:8546` |
| `NETWORK_NAME`, `SYMBOL` | Display names | `Ksarovar`, `KSR` |
| `ADDRESS_SCAN_BLOCKS` | Blocks scanned per click on an address page | `1000` |
| `LABELS` | Your names for addresses (for example a faucet contract) | |

Visitors can switch to another node from the settings button (⚙) in the page.
The choice is saved in their browser only.

## Node requirements

The browser talks to the node directly, so the node must allow it:

| Node flag | Why |
|---|---|
| `--http.corsdomain <explorer origin>` | Lets the page call the JSON-RPC. |
| `--ws.origins <explorer origin>` | Lets the page open the WebSocket for live blocks. Without it the explorer falls back to polling. |

A local devnet can use `*`. On a public node, set both to the explorer's own
address, expose only read methods (`eth`, `net`, `web3`, optionally `txpool`)
and put the RPC behind a proxy with rate limits. See
[Run a node](../nodes/run-a-node.md).

## What a client-only explorer cannot do

Without an indexer, the full history of an address is not available at once:
the address page scans blocks backwards on request. Token balances, contract
source verification and charts over long periods need an indexing service,
which is exactly what this explorer avoids. Run one next to it if you need
those features.

## Safety

All chain data is inserted as text, never as HTML, and a strict
Content-Security-Policy allows only the page's own scripts. Treat the node as
the source of truth for balances and history: use a node you trust, ideally
your own.
