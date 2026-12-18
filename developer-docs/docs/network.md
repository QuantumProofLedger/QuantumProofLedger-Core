---
id: network
title: Network parameters
description: Chain ID, currency, consensus, forks and endpoints of the Ksarovar network.
---

# Network parameters

| Parameter | Value |
|---|---|
| Chain ID / network ID | **8897** (`0x22c1`) |
| Native currency | Ksarovar, symbol **KSR**, 18 decimals (1 KSR = 10¹⁸ wei) |
| Genesis supply | 100,000,000 KSR (proposal, set at genesis) |
| Account signatures | **ML-DSA-44** (FIPS 204) |
| Valid transaction types | **`0x10` only** |
| Address | `keccak256(publicKey)[12:]`, 20 bytes |
| Plain transfer | 92,712 gas (21,000 + 71,712 for the post-quantum signature) |
| Block gas limit | 60,000,000 |
| Fee market | EIP-1559, unchanged |
| Consensus | Proof of stake, Ethereum Gasper (LMD-GHOST + Casper FFG), mainnet preset |
| Slot time / epoch | 12 seconds / 32 slots (6.4 minutes) |
| Finality | normally 2 epochs (~13 minutes) |
| Stake per validator | 32 KSR |
| Execution forks at genesis | everything up to **Osaka**, plus the Ksarovar post-quantum fork (`postQuantumTime = 0`) |
| Consensus forks at genesis | everything up to **Fulu** |
| Execution client | `ksarovar`, a fork of go-ethereum v1.17.11 |
| Consensus client | Prysm v7.3.2, with post-quantum node identities (`ksarovar-beacon`) |

## Endpoints

:::info Public endpoints are not live yet
Ksarovar currently runs as a development network. Public RPC endpoints, a
block explorer and a faucet will be listed here when a public network
launches. Until then, [run a local network](getting-started/local-network.md);
it takes about 30 minutes.
:::

| | Public network | Local network (node 1) |
|---|---|---|
| HTTP JSON-RPC | coming soon | `http://127.0.0.1:8545` |
| WebSocket | coming soon | `ws://127.0.0.1:8546` |
| Block explorer | coming soon | [Ksarovar Explorer](apps/explorer.md), `http://127.0.0.1:4321` |
| Faucet | coming soon | the pre-funded `dev` account ([see here](getting-started/first-transaction.md)), or [Ksarovar Faucet](apps/faucet.md) at `http://127.0.0.1:3000` |

## Adding the network to a wallet

Only wallets that can produce ML-DSA-44 signatures can send transactions on
Ksarovar. Today that is the [Ksarovar Wallet](wallet/install-and-use.md),
which is preconfigured for a local network on chain 8897 (RPC
`http://127.0.0.1:8545`, explorer `http://127.0.0.1:4321`, faucet
`http://127.0.0.1:3000`). Add other networks in its Settings, or let a dapp
propose one with `wallet_addEthereumChain`.

You *can* add Ksarovar to MetaMask as a custom network (chain ID 8897,
currency KSR) to view balances, but MetaMask **cannot send** transactions
here: it signs with ECDSA, and the network rejects those.

## Gas price

The base fee starts at 1 gwei at genesis and follows EIP-1559: on a quiet chain
it falls to its floor of 7 wei. Nodes require a priority
fee (tip) of at least 1 wei. Both wallets set the maximum fee to
`2 × baseFee + tip` by default.
