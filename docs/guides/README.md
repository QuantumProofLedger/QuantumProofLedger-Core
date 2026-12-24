# Ksarovar guides

Step-by-step guides for running Ksarovar. Each guide says what you need, what
to type, and what you should see.

| I want to… | Read |
|---|---|
| Run the whole network on my own computer (for development and testing) | [01 – Local setup](01-local-setup.md) |
| Run a real network on several servers | [02 – Production setup](02-production-setup.md) |
| Stake KSR and add a new validator to a running network | [03 – Add a validator](03-add-validator.md) |
| Add a new node (server) to a running network | [04 – Add a node](04-add-node.md) |
| Check, stop, restart, back up, fix problems | [05 – Daily operations and troubleshooting](05-operations-and-troubleshooting.md) |
| Use the browser wallet, send KSR, connect dapps | [06 – Wallet](06-wallet.md) |

What has been tested (local network, see [TEST-REPORT.md](../TEST-REPORT.md)):
guide 01 steps 2 and 6–7 (step 2 in an empty copy, §9); guide 04 (node5 joined and synced, §8); guide 03 on the
post-quantum network from keys to an **active** validator (§11.3); guide 06
(the wallet, §12). Guide 02 uses
the same scripts, but **it has not yet been tested on real separate servers**.
Do a trial run before relying on it.

## Words used in these guides

| Word | Meaning |
|---|---|
| **Node** | One participant in the network. A node runs two programs, plus a third if it has validators (below). |
| **Execution client (EL)** | `ksarovar`, our customised Geth. It holds balances and smart contracts, runs transactions and answers wallet/RPC requests. |
| **Post-quantum account** | A Ksarovar account. Its key is an ML-DSA-44 key, which stays secure against quantum computers. Ethereum keys (MetaMask) do not work. |
| **Seed** | The 32-byte secret (64 hex characters) from which an account's key is made. Whoever has it controls the account. |
| **Beacon node (CL)** | `ksarovar-beacon`: Prysm with post-quantum node identities. It runs proof of stake: it decides which block is next and which blocks are final. |
| **Validator client (VC)** | `ksarovar-validator`, Prysm's validator client with the Ksarovar patches. It holds the ML-DSA-44 validator keys and signs blocks and votes. Only nodes with validators run it. |
| **Validator** | A 32 KSR stake plus a key that votes. More validators online means the network is safer. |
| **Slot / epoch** | A slot is 12 seconds (one block). An epoch is 32 slots, about 6.4 minutes. |
| **Finalized** | A block that can no longer be changed. Needs at least 2/3 of all staked KSR online. |
| **Genesis** | The very first block. It fixes the chain ID, the starting balances and the first validators. All nodes must use the same genesis files. |
| **Deposit** | Sending 32 KSR to the deposit contract `0x00000000219ab540356cBB839Cbe05303d7705Fa` to create a validator. |
| **Withdrawal address** | The account that receives a validator's rewards and, after it exits, its stake. |
| **Mnemonic** | 24 words that can recreate validator keys. Keep it offline. Anyone who has it controls the validators. |

## Folders you will meet

```
ksarovar/
├── scripts/              every command in these guides
├── configs/network/      values.env (network settings), allocations.json (starting balances)
├── configs/generated/    genesis files + p2p.json (peer list). Public. Same on every node.
├── configs/validators/   accounts.json, deposit data. Public.
├── secrets/              private keys, passwords, mnemonics. NEVER share or copy carelessly.
├── network/nodeN/        node N's blockchain data and logs
└── deploy/               systemd units, nginx and server settings for production
```

Run every command from inside the `ksarovar/` folder. Scripts are run as
`scripts/<name>.sh`. They use bash, whichever shell you type in.
