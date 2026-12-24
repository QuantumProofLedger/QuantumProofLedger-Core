---
id: intro
title: Introduction
sidebar_label: Introduction
slug: /intro
description: What Ksarovar is, what is different from a standard EVM chain, and where to start.
---

# Ksarovar developer documentation

**Ksarovar** is an EVM-compatible proof-of-stake blockchain where **every
account and every transaction uses post-quantum cryptography from block 0**.
Transactions are signed with **ML-DSA-44**, the lattice-based signature
standardised by NIST in [FIPS 204](https://csrc.nist.gov/pubs/fips/204/final).
Ethereum-style ECDSA (secp256k1) transactions are not accepted at all.

Everything else a developer relies on stays the same: Solidity, the EVM
(through the Osaka fork), the Ethereum JSON-RPC API, EIP-1559 fees, and
Ethereum's proof-of-stake consensus with finality.

:::caution Development status
Ksarovar runs today as a **development network**. The node changes and the
wallet have been tested end to end, but they have **not been externally
audited**, and validator signatures are post-quantum only on networks created
with Phase 3b (older networks still use BLS). Do
not hold significant value on Ksarovar yet. See [Security](security.md) and
the [Roadmap](roadmap.md).
:::

## What is different, in one minute

| | Standard EVM chain | Ksarovar |
|---|---|---|
| Account key and signature | ECDSA over secp256k1 | **ML-DSA-44** (NIST FIPS 204) |
| Valid transaction types | legacy, `0x01`–`0x04` | **only `0x10`** |
| Address | `keccak256(pubkey)[12:]`, 20 bytes | `keccak256(pubkey)[12:]`, 20 bytes: same format |
| Sender | recovered from the signature | public key carried in the transaction, verified directly |
| Plain transfer | 21,000 gas | 92,712 gas |
| Signature precompiles | `ecrecover` | `ecrecover` + ML-DSA-44/65/87 at `0x12`–`0x14` |
| Wallets that can sign | MetaMask, hardware wallets, `cast` | [Ksarovar Wallet](wallet/install-and-use.md), [`ksr-wallet`](reference/ksr-wallet-cli.md) |
| Solidity, EVM opcodes, JSON-RPC, EIP-1559 | ✔ | ✔ identical |

The practical consequence for developers is small:

* **Contracts** compile and behave exactly as on Ethereum. Only the
  deployment step changes, because `forge create` and Hardhat sign with ECDSA.
  See [Deploy contracts](contracts/deploy.md).
* **Dapps** keep using `eth_sendTransaction` through an injected provider. The
  [Ksarovar Wallet](wallet/install-and-use.md) signs the post-quantum
  transaction. See [ethers, viem and web3](dapps/ethers.md).
* **Reading the chain** works with any Ethereum tool: `cast call`, ethers
  `JsonRpcProvider`, indexers, explorers. [Ksarovar Explorer](apps/explorer.md)
  is a ready-made browser-only explorer.
* **Servers and scripts** sign with an ML-DSA-44 library instead of an ethers
  `Wallet`. See [Sign transactions in JavaScript](dapps/sign-transactions-js.md).
* **Signatures inside contracts** use the ML-DSA precompiles instead of
  `ecrecover`. See [Verify signatures in contracts](contracts/verify-signatures.md).

## Where to start

| I want to… | Read |
|---|---|
| Understand why this chain exists | [Why post-quantum](why-post-quantum.md) |
| Run a network on my computer | [Run a local network](getting-started/local-network.md) |
| Send KSR | [Your first transaction](getting-started/first-transaction.md) |
| Use the wallet, explorer or faucet | [Ksarovar Wallet](wallet/install-and-use.md), [Explorer](apps/explorer.md), [Faucet](apps/faucet.md) |
| Connect my dapp | [Provider API](dapps/provider-api.md), [ethers, viem and web3](dapps/ethers.md) |
| Sign from a server or script | [Sign transactions in JavaScript](dapps/sign-transactions-js.md) |
| Deploy contracts | [Deploy contracts](contracts/deploy.md) |
| Port a contract that uses `ecrecover`, `permit` or EIP-712 | [ECDSA patterns and how to replace them](contracts/ecdsa-patterns.md) |
| Know the exact transaction format | [Transactions](concepts/transactions.md), [JSON-RPC](reference/json-rpc.md) |
| Run a node or a validator | [Run a node](nodes/run-a-node.md), [Run with Docker](nodes/docker.md), [Validators](nodes/validators.md), [Join as an outside validator](nodes/join-as-validator.md) |

## Network at a glance

| | |
|---|---|
| Chain ID | **8897** (`0x22c1`) |
| Currency | Ksarovar (**KSR**), 18 decimals |
| Account signatures | ML-DSA-44, transaction type `0x10` |
| Consensus | Proof of stake (Ethereum Gasper), 12-second slots |
| Clients | `ksarovar` (go-ethereum v1.17.11 fork) + Prysm v7.3.2 |

Full parameters: [Network parameters](network.md).
