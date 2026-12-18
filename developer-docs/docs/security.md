---
id: security
title: Security
description: Ksarovar's security model, its current status, what is post-quantum and what is not, and how to report vulnerabilities.
---

# Security

## Status

:::caution Not audited
Ksarovar is a development network. The node changes, the wallet and the
contracts have extensive automated tests but **no external audit yet**. Do not
hold significant value on Ksarovar until the audit items below are complete.
:::

## What is post-quantum today

| Part | Algorithm | Post-quantum |
|---|---|---|
| Account keys and transaction signatures | ML-DSA-44 (FIPS 204) | ✔ |
| Contract-level signature verification | ML-DSA-44/65/87 precompiles | ✔ |
| Wallet message signatures | ML-DSA-44, separate context | ✔ |
| Keystores and the browser wallet's vault | scrypt + AES-256-GCM | ✔ (256-bit symmetric) |
| Wallet recovery phrase | 24 words, 256-bit entropy | ✔ (128-bit margin against Grover's algorithm) |
| Addresses, state trie, block hashes | Keccak-256 | ✔ (hash-based) |
| Engine API authentication | HMAC-SHA256 JWT, 256-bit secret | ✔ (symmetric) |
| Validator signatures | ML-DSA-44 (FIPS 204), context `ksarovar/cl/v1` | ✔ on a Phase 3b network ([roadmap](roadmap.md) phase 3b); networks created before it keep BLS12-381 |
| Key exchange between nodes | secp256k1 + ML-KEM-768 (execution), X25519 + ML-KEM-768 over QUIC (consensus) | ✔ hybrid ([roadmap](roadmap.md) phase 2a) |
| Node identities (peer-to-peer) | ML-DSA-44 on both layers; configured peers are pinned | ✔ ([roadmap](roadmap.md) phase 2b) |
| Node discovery (execution layer, switched off) | secp256k1 | ✘ classical |

**What the classical parts mean.** A future quantum attacker could forge
validator votes. Forged votes threaten consensus, but they cannot move funds
out of accounts: every transaction still needs a valid ML-DSA-44 signature.

## Design properties

* **No ECDSA path.** Transaction types 0–4 are rejected by the transaction
  pool, the RPC and block validation, so no transaction can be authorised by a
  secp256k1 key.
* **Key binding.** The transaction signature covers the public key, and the
  sender is the hash of that key.
* **Domain separation.** Transactions are signed with the FIPS 204 context
  `ksarovar/tx/v1`; messages with the empty context and a prefix. Neither can
  be replayed as the other.
* **Chain binding.** The chain ID is signed (EIP-155 style), and the network
  uses Ksarovar-specific consensus fork versions.
* **Standard cryptography.** In the node and the Go tools, ML-DSA comes from
  Go's standard library; no custom cryptographic code. The browser wallet, the
  explorer and the faucet use the open-source
  [`@noble/post-quantum`](https://github.com/paulmillr/noble-post-quantum)
  library, which is self-audited but not yet independently audited.
* **DoS-aware gas.** The per-transaction surcharge and the precompile prices
  are derived from benchmarks and from the bytes each transaction adds to
  history.
* **Reproducible builds.** Pinned toolchain, SHA-256-verified dependencies,
  and one reviewable patch against upstream go-ethereum.

## Before a public launch

* Independent review of the go-ethereum changes and the post-quantum code
  (signatures, transaction type, signer and pool rules, precompiles, keystore).
* Security review of the browser wallet.
* Re-benchmark ML-DSA verification on production hardware and confirm the gas
  prices.
* Multi-machine, long-running and failure testing.
* Final token economics.
* Client diversity (a second consensus client).

## For developers

* Never ask users for their seed. Dapps only ever need the
  [provider API](dapps/provider-api.md).
* When verifying signatures, always check the address against the public key
  (`keccak256(publicKey)[12:]`), and include a domain, a nonce and an expiry
  in signed messages. See [Sign-in with Ksarovar](dapps/sign-in.md).
* Do not reuse keys from local networks anywhere else. The local network's
  pre-funded keys are effectively public.

## Reporting a vulnerability

Please report security issues privately to the Ksarovar maintainers through
the project's security contact, not in public issues. Include steps to
reproduce and the affected component (node, wallet, contracts, tooling).
