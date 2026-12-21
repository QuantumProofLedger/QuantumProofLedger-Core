---
id: transactions
title: Transactions (type 0x10)
sidebar_label: Transactions (type 0x10)
description: The byte-exact specification of Ksarovar's post-quantum transaction type, its signing hash and validation rules.
---

# Transactions (type `0x10`)

Ksarovar has exactly one valid transaction type: **`0x10`**, an
[EIP-2718](https://eips.ethereum.org/EIPS/eip-2718) typed transaction signed
with ML-DSA-44. Its fields are those of an EIP-1559 transaction, with the
signer's **public key and signature** in place of `v, r, s`.

## Encoding

```text
0x10 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas, gas, to, value, data,
             accessList, publicKey, signature])
```

| Field | Type | Notes |
|---|---|---|
| `chainId` | uint256 | `8897` |
| `nonce` | uint64 | |
| `maxPriorityFeePerGas` | uint256 | tip, wei per gas |
| `maxFeePerGas` | uint256 | fee cap, wei per gas |
| `gas` | uint64 | gas limit |
| `to` | address or empty | empty for contract creation |
| `value` | uint256 | wei |
| `data` | bytes | call data or init code |
| `accessList` | list | EIP-2930 access list (may be empty) |
| `publicKey` | bytes | **exactly 1,312 bytes**, FIPS 204 ML-DSA-44 encoding |
| `signature` | bytes | **exactly 2,420 bytes** |

## Signing

The signature covers every field except itself, **including the public key**:

```text
sighash   = keccak256(0x10 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
                                   gas, to, value, data, accessList, publicKey]))
signature = ML-DSA-44.Sign(seed, message = sighash, context = "ksarovar/tx/v1")
```

* **The public key is signed.** This binds the signature to one key, so no
  one can swap in another key that happens to verify.
* **The context string `ksarovar/tx/v1`** (FIPS 204 §5.2) separates
  transaction signatures from all other uses of the key (see
  [signing domains](accounts-and-keys.md#signing-domains)). The version suffix
  allows a future format without ambiguity.
* **The chain ID is signed**, so a transaction is never valid on another chain.
* **Signing is hedged** (randomised), as FIPS 204 recommends. Signing the same
  transaction twice gives different valid signatures, so the transaction hash
  depends on the signature.

## Transaction hash

```text
txHash = keccak256(0x10 || rlp([... all 11 fields including signature ...]))
```

This is the standard EIP-2718 rule: the hash of the full encoded transaction.

## Validation

A node accepts a type `0x10` transaction only if all of these hold:

1. `publicKey` is exactly 1,312 bytes and `signature` exactly 2,420 bytes
   (checked before any cryptography).
2. `chainId` equals the node's chain ID.
3. `ML-DSA-44.Verify(publicKey, sighash, signature, context = "ksarovar/tx/v1")` succeeds.
4. Then `sender = keccak256(publicKey)[12:]`, and all the normal Ethereum
   rules apply to that sender: nonce, balance, fee cap ≥ base fee, intrinsic
   gas (which includes the [post-quantum surcharge](gas-and-fees.md)).

Transactions of every other type (legacy `0x00`, `0x01`, `0x02`, blob `0x03`,
EIP-7702 `0x04`) are rejected by the transaction pool, the RPC
(`eth_sendRawTransaction`) and block validation, except the post-quantum blob
type `0x11` on networks that turn it on (below):

```text
transaction type not supported: type 2 rejected, only post-quantum (type 16, ML-DSA-44)
transactions are valid after the post-quantum fork
```

## Lifecycle

```mermaid
sequenceDiagram
    autonumber
    participant D as Dapp (ethers / web3)
    participant W as Ksarovar Wallet
    participant N as Ksarovar node
    participant C as Validators (PoS)
    D->>W: eth_sendTransaction {to, value, data}
    W->>N: chain ID, nonce, fees, gas estimate
    W->>W: user approves in the wallet window
    W->>W: ML-DSA-44 sign (context "ksarovar/tx/v1")<br/>over all fields incl. the public key
    W->>N: eth_sendRawTransaction (type 0x10)
    N->>N: verify ML-DSA signature<br/>sender = keccak256(publicKey)[12:]
    N->>C: transaction included in a block
    C-->>N: block finalized (Casper FFG)
    N-->>D: receipt (status 1)
```

## The fork rule

The rules are switched on by a time-based fork, `postQuantumTime`, in the
chain configuration. Ksarovar sets it to `0`, so they apply from genesis.

| Before the fork | After the fork |
|---|---|
| Ethereum rules; type `0x10` is invalid | only type `0x10` is valid |
| intrinsic gas as Ethereum | intrinsic gas + 71,712 |
| Osaka precompiles | Osaka precompiles + ML-DSA precompiles `0x12`–`0x14` |

## Size

| | Ethereum (type 2) | Ksarovar (type 0x10) |
|---|---|---|
| Authorisation data | 65 bytes (`v, r, s`) | 3,732 bytes (`publicKey` + `signature`) |
| Plain transfer, encoded | ~110 bytes | ~3.8 KB |

## Blob transactions (type 0x11)

A network can turn on post-quantum blob transactions in its genesis
(`pqBlobTime`); the default network does not. Type `0x11` has the fields and
fee rules of an EIP-4844 blob transaction and is signed like type `0x10`:

```text
sighash = keccak256(0x11 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
                                 gas, to, value, data, accessList,
                                 maxFeePerBlobGas, blobVersionedHashes, publicKey]))
```

The blob data is committed with SHA-256 Merkle trees instead of KZG, so
versioned hashes start with `0x11`. `to` must be set. The browser wallet does
not build blob transactions; use [`ksr-wallet send-blob`](../reference/ksr-wallet-cli.md).
The design, including how nodes check the data and handle bad data, is in
`docs/POST-QUANTUM.md` §15 of the node repository.

## Not available

* **Ethereum's blob transactions (type 3)** and **EIP-7702 set-code
  transactions (type 4)**: both are ECDSA-signed formats.
* **Access lists from the wallets:** the format supports them, but the
  Ksarovar Wallet and `ksr-wallet` do not build them yet.

## Producing type 0x10 transactions

You rarely build them by hand:

* in a dapp, call `eth_sendTransaction` through the
  [Ksarovar Wallet provider](../dapps/provider-api.md);
* from scripts, use [`ksr-wallet send`, `deploy` or `sign-tx`](../reference/ksr-wallet-cli.md)
  (`sign-tx` prints the raw signed transaction for `eth_sendRawTransaction`).
