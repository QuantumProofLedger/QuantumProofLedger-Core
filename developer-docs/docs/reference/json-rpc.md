---
id: json-rpc
title: JSON-RPC differences
sidebar_label: JSON-RPC
description: How Ksarovar's JSON-RPC API differs from Ethereum's - type 0x10 transaction objects, raw transaction submission, gas estimates and exposed namespaces.
---

# JSON-RPC differences

Ksarovar nodes serve the standard [Ethereum JSON-RPC API](https://ethereum.org/developers/docs/apis/json-rpc/).
Every method keeps its name, parameters and semantics. The differences are
all about the transaction type.

## Transaction objects

Transactions of type `0x10` appear in `eth_getTransactionByHash`,
`eth_getBlockByNumber` / `eth_getBlockByHash` (with full transactions) and
the `eth_getTransactionBy…AndIndex` methods with **two extra fields**:

| Field | Type | Content |
|---|---|---|
| `pqPublicKey` | data, 1,312 bytes | the sender's ML-DSA-44 public key |
| `pqSignature` | data, 2,420 bytes | the ML-DSA-44 signature |

`v`, `r` and `s` are present for compatibility and are always `0x0`. `from` is
computed by the node as `keccak256(pqPublicKey)[12:]`.

```json
{
  "type": "0x10",
  "chainId": "0x22c1",
  "hash": "0x001a096575075bb9b20249fe96eb696d7d0302e09db3c8cc01f9d5005711cfc6",
  "from": "0xb69ab0183b8b8f78d4766bdf2dfab33b88e1664d",
  "to": "0x052f6510b2af167e6e5db552d7ccdd71fe9fd7fe",
  "nonce": "0x1a",
  "value": "0x2386f26fc10000",
  "input": "0x79d6348d…",
  "gas": "0x2f478",
  "maxFeePerGas": "0xf",
  "maxPriorityFeePerGas": "0x1",
  "gasPrice": "0x8",
  "accessList": [],
  "v": "0x0",
  "r": "0x0",
  "s": "0x0",
  "pqPublicKey": "0x5a37f661…",
  "pqSignature": "0x17c07d5a…",
  "blockHash": "0x15edf4ac…",
  "blockNumber": "0x1c8",
  "transactionIndex": "0x0"
}
```

:::info Why the pq prefix?
Some client libraries interpret a field called `signature` as an ECDSA
signature and fail to parse a 2,420-byte value. Naming the fields
`pqPublicKey` and `pqSignature` keeps ethers, viem and other libraries working.
:::

Receipts (`eth_getTransactionReceipt`, `eth_getBlockReceipts`) are standard,
with `"type": "0x10"`.

## Sending transactions

| Method | Behaviour |
|---|---|
| `eth_sendRawTransaction` | Accepts only type `0x10` transactions (see [encoding](../concepts/transactions.md)), plus the blob type `0x11` in its network form on networks that turn blobs on. Any other type returns error `-32000` `transaction type not supported: type N rejected, only post-quantum (type 16, ML-DSA-44) transactions are valid after the post-quantum fork`. |
| `eth_sendTransaction`, `eth_signTransaction`, `eth_sign` | Not useful on public nodes: nodes hold no unlocked accounts. Dapps call `eth_sendTransaction` on the **wallet**, which signs and submits a raw transaction. |

Common errors from `eth_sendRawTransaction`:

| Message | Cause |
|---|---|
| `transaction type not supported: type N rejected…` | An ECDSA transaction (types 0–4). |
| `intrinsic gas too low: have 21000, want 92712` | Gas limit below the intrinsic gas, which includes the 71,712 surcharge. |
| `invalid sender: invalid chain id for signer: have N want 8897` | The transaction was signed for another chain. |
| `invalid sender: invalid transaction v, r, s values: pqsig: invalid ML-DSA-44 signature` | The signature does not verify against `publicKey` and the signing hash with the context `ksarovar/tx/v1` (wrong key, modified field, or wrong context). |
| `nonce too low`, `insufficient funds for gas * price + value`, `max fee per gas less than block base fee` | As on Ethereum. |

## Gas estimation

`eth_estimateGas` includes the post-quantum surcharge. A plain transfer
returns exactly `0x16a28` (92,712). See [Gas and fees](../concepts/gas-and-fees.md).

## Namespaces

| Namespace | Over HTTP / WebSocket | Over IPC |
|---|---|---|
| `eth`, `net`, `web3` | ✔ | ✔ |
| `txpool` | ✔ on development nodes | ✔ |
| `debug` (tracing) | operator's choice; not exposed on the reference nodes | ✔ |
| `admin`, `miner`, `personal` | never expose publicly | ✔ |

Tracing works as on go-ethereum: `debug_traceTransaction` and
`debug_traceBlockByNumber` with `callTracer` and `prestateTracer` were
checked on type `0x10` transactions.

## Block tags and finality

`latest`, `safe`, `finalized`, `pending` and `earliest` behave as on Ethereum
proof of stake. With 12-second slots, a block is usually finalized after
about 13 minutes.

## For indexer and explorer authors

* Accept transaction type `0x10`, and `0x11` (blob transactions: also
  `maxFeePerBlobGas` and `blobVersionedHashes`, versioned hashes starting with
  `0x11`; receipts carry `blobGasUsed` and `blobGasPrice`) on networks with blobs.
* Use the node's `from`. Do not recompute the sender from `v, r, s`.
* Expect ~3.8 KB per transaction in full-block responses, mostly
  `pqPublicKey` and `pqSignature`. Store them compressed or omit them from
  list views.
* `pqPublicKey` is the same for every transaction from an account, so it can
  be stored once per address.
