---
id: faucet
title: Ksarovar Faucet
sidebar_label: Faucet
description: A test-network faucet whose payout amount and cooldown are enforced by a smart contract, with no database. Contract interface, settings and API.
---

# Ksarovar Faucet

**Ksarovar Faucet** gives test KSR to anyone who enters an address: 0.5 KSR by
default, at most once per address every 24 hours. The amount and the cooldown
are enforced by a smart contract, so the faucet needs **no database**.

```mermaid
flowchart LR
    U["Browser"] -->|"POST /api/claim {address}"| S["Faucet server"]
    S -->|"drip(address)<br/>type 0x10, ML-DSA-44"| C["KsarovarFaucet contract"]
    C -->|"0.5 KSR"| A["User's address"]
```

## Why there is a server

Ksarovar accepts only post-quantum transactions (type `0x10`, signed with
ML-DSA-44). A new user has 0 KSR and cannot pay gas, so a small server sends
the transaction for them with the faucet's own key and pays the gas. The rules
live in the contract:

| Rule | Where |
|---|---|
| Amount per request (`dripAmount`) | Contract |
| One payout per address per `cooldown` | Contract (`lastClaim` mapping) |
| Faucet balance | Contract; anyone can top it up by sending KSR to it |
| Per-IP limit | Server memory only (resets on restart) |

Users who already have KSR for gas can skip the server and call `claim()` on the
contract from [Ksarovar Wallet](../wallet/install-and-use.md). The faucet page
has a **Use wallet** button for this.

## Contract interface

```solidity
// Payouts
function drip(address payable to) external;        // owner only (the faucet server)
function claim() external;                         // pays the caller; the caller pays gas

// Views
function owner() external view returns (address);
function dripAmount() external view returns (uint256);           // wei per payout
function cooldown() external view returns (uint256);             // seconds
function lastClaim(address account) external view returns (uint256);
function nextClaimAt(address account) external view returns (uint256); // 0 = now
function canClaim(address account) external view returns (bool);

// Owner
function setDripAmount(uint256 amount) external;
function setCooldown(uint256 seconds_) external;
function transferOwnership(address newOwner) external;
function withdraw(address payable to, uint256 amount) external;

// Anyone can refill by sending KSR to the contract (receive()).

event Dripped(address indexed to, uint256 amount, address indexed by);
event Funded(address indexed from, uint256 amount);
event DripAmountChanged(uint256 amount);
event CooldownChanged(uint256 cooldown);
event OwnershipTransferred(address indexed previousOwner, address indexed newOwner);
event Withdrawn(address indexed to, uint256 amount);

error NotOwner();
error ZeroAddress();
error TooSoon(uint256 nextClaimAt);
error FaucetEmpty(uint256 balance, uint256 needed);
error TransferFailed();
error Reentrancy();
```

Payouts update `lastClaim` before sending KSR and are protected against
reentrancy.

## Run it

Requirements: Node.js 20.19 or newer, a Ksarovar node's JSON-RPC, and a funded
Ksarovar account for the faucet. Get the `ksarovar-faucet` folder (in the
`QuantumProofLedger-website` repository), then:

```bash
npm install
cp .env.example .env     # then edit it
npm run keygen           # optional: a new faucet key for FAUCET_PRIVATE_KEY
# send KSR to the faucet address: FUND_AMOUNT plus some for gas
npm run deploy           # compiles, deploys and funds the contract, saves FAUCET_CONTRACT in .env
npm start                # http://127.0.0.1:3000
```

`npm test` runs an end-to-end test against the running server.

## Settings (`.env`)

| Variable | Meaning | Default |
|---|---|---|
| `RPC_URL` | Ksarovar JSON-RPC endpoint | `http://127.0.0.1:8545` |
| `FAUCET_PRIVATE_KEY` | Faucet account: 32-byte ML-DSA-44 seed (64 hex). Deploys and owns the contract and pays gas. **Secret.** | |
| `DRIP_AMOUNT` | KSR per payout | `0.5` |
| `COOLDOWN_HOURS` | Hours between payouts to one address (`0` = no limit) | `24` |
| `FAUCET_CONTRACT` | Contract address, written by `npm run deploy` | |
| `FUND_AMOUNT` | KSR sent to the contract at deployment | `1000` |
| `HOST`, `PORT` | Web server address | `127.0.0.1`, `3000` |
| `IP_COOLDOWN_SECONDS` | Seconds between successful requests from one IP | `60` |
| `EXPLORER_URL` | Block explorer for "verify in explorer" links; empty for none | |

After a change, restart the server. A new `DRIP_AMOUNT` or `COOLDOWN_HOURS` is
written to the contract on start. A new `FAUCET_PRIVATE_KEY` must be the
contract's owner, or deploy a new contract with it.

## HTTP API

| Request | Response |
|---|---|
| `GET /api/info` | `chainId`, `contract`, `server` (the paying address), `dripAmount`, `cooldownSeconds`, `faucetBalance`, `gasBalance`, `block`, `claimData` (call data for `claim()`), `explorerUrl`, and the signature algorithm. |
| `GET /api/status?address=0x…` | `{ address, canClaim, nextClaimAt }` (Unix seconds; `0` = now). |
| `POST /api/claim` with `{"address":"0x…"}` | `200 { message, amount, txHash, blockNumber }` once the payout is in a block. |

Errors return `{ message }` with status `400` (invalid address, the faucet's
own address, or an address that rejects KSR), `429` (cooldown, with
`nextClaimAt`, or the per-IP limit), `503` (faucet empty) or `500` (node error,
or the server key is not the contract owner). The server simulates `drip` with `eth_call` first, so a request that
would revert costs no gas.

```bash
curl -s -X POST http://127.0.0.1:3000/api/claim \
  -H 'content-type: application/json' \
  -d '{"address":"0xYourAddress"}'
```

Concurrent requests are signed one at a time from a nonce queue, so payouts
never collide.

## Refill and withdraw

* **Refill:** send KSR to the contract address from any account.
* **Withdraw or change owner:** call `withdraw(to, amount)` or
  `transferOwnership(newOwner)` from the owner account.

## Before running a public faucet

The faucet is built for local and test networks. For a public faucet:

* add a captcha or other bot protection: anyone can generate endless fresh addresses;
* serve it over HTTPS behind a reverse proxy, and pass the real client IP to the per-IP limit;
* keep only a small balance in the contract and refill it as needed;
* keep `.env` readable only by the server's user, and use a dedicated faucet key.
