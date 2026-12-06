---
id: validators
title: Validators
description: Stake 32 KSR, create validator keys, deposit with a post-quantum transaction, and follow activation.
---

# Validators

A validator is **32 KSR of stake** plus a key that signs blocks and votes.
It earns rewards while online and loses a little while offline. Ksarovar uses
Ethereum's proof-of-stake rules (mainnet preset) unchanged: the same rewards,
penalties, slashing and activation queue.

:::info What is different from Ethereum
Validator signatures are still **BLS12-381**, as on Ethereum, and so are
validator keys (EIP-2335 keystores). What changes is the **deposit
transaction**, which is a normal Ksarovar transaction signed with ML-DSA-44,
and the **withdrawal address**, which is a post-quantum Ksarovar account.
Post-quantum validator signatures are on the [roadmap](../roadmap.md).
:::

## Overview

```mermaid
flowchart LR
    K["1. Make keys<br/>validator-keys.sh"] --> D["2. Deposit 32 KSR<br/>deposit.sh (type 0x10 tx)"]
    D --> R["3. Run keys on<br/>ONE validator client"]
    R --> W["4. Wait for activation<br/>(about 1–1.5 hours)"]
    W --> C["5. Check status<br/>validator-status.sh"]
```

## What you need

* RPC access to a Ksarovar node.
* **32 KSR per validator**, plus a little for fees, in a Ksarovar account you
  control (a [keystore](../reference/keystore-format.md) from `ksr-wallet new`,
  `ksr-keygen` or the browser wallet's *Download keystore file*). Ethereum
  keystores do not work.
* A **withdrawal address**: a Ksarovar account you control. Rewards are paid
  to it automatically, and the stake returns there on exit. It cannot be
  changed later.

## 1. Make the keys

```bash
scripts/validator-keys.sh <set-name> <count> [withdrawal-address]
```

| You get | Share? |
|---|---|
| `secrets/validators/<set>/mnemonic.txt`: 24 words that recreate the keys | **Never.** Store offline. |
| `secrets/validators/<set>/assigned/…` + `wallet-password.txt`: the validator client's wallet | Only with the one server that runs it |
| `configs/validators/deposits/<set>.json`: deposit data | Public |

## 2. Send the deposit

```bash
scripts/deposit.sh configs/validators/deposits/<set>.json \
  --keystore my-key.json --password-file my-key.pw \
  --rpc https://rpc.example
```

Before sending, the script checks that the RPC is chain 8897, that the
deposit contract has the standard code, that the deposit data was made for
Ksarovar (fork version `0x100022c1`), that none of the keys is already a
validator, and that the payer has enough KSR. It then sends one post-quantum
transaction per validator to the deposit contract.

:::note
Sending the same deposit data twice adds 32 KSR to the same validator (a
top-up); it does not create a second validator. The script refuses keys that
are already validators.
:::

## 3. Run the keys on exactly one node

:::danger Never run a validator key in two places
Two validator clients with the same key sign conflicting messages, and the
validator is **slashed**: it loses stake and is forced out.
:::

Either start a new node whose name matches the set (`nodeN`), or import the
set into a running node's validator client:

```bash
scripts/import-validators.sh <set-name> <node-number>
```

## 4. Activation

The beacon chain accepts a deposit once the block containing it is finalized
(about 13 minutes). The validator then becomes eligible, joins the activation
queue, and becomes active about 5 epochs (32 minutes) later. With a small
total stake, at most 4 validators (128 KSR) are activated per epoch.

```bash
scripts/validator-status.sh <set-name>
```

| Status | Meaning |
|---|---|
| `not seen` | the deposit block is not imported yet, or no deposit was sent |
| `pending deposit` | waiting for the deposit block to be finalized |
| `pending_initialized` | the validator exists and waits to become eligible |
| `pending_queued` | it has an activation epoch |
| `active_ongoing` | active: proposing and attesting |

Once active, its balance grows every epoch.

## Economics

| | |
|---|---|
| Stake per validator | 32 KSR |
| Fees | EIP-1559: the base fee is burned, the tip goes to the block proposer |
| Rewards, penalties, slashing | Ethereum mainnet preset |
| Withdrawals | automatic, to the withdrawal address (`0x01` credentials) |

The final token economics are still open decisions for a public launch.

## Exiting

A voluntary exit stops the validator permanently. After the exit and
withdrawal delays, the stake returns to the withdrawal address. Use Prysm's
`prysmctl validator exit` with the validator's wallet. (Exits have not been
tested on a Ksarovar network yet.)
