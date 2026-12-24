---
id: join-as-validator
title: Join as an outside validator
description: Run a validator node on your own server and join an existing Ksarovar network with the validator kit, which verifies the network, keeps keys local and uses the official node release.
---

# Join as an outside validator

The **validator kit** (`validator-deployment`) lets an operator outside the
team that runs a network join it with their own server and their own keys. It
contains no blockchain code:

* the node software is the **official node release**, the Docker image
  `ksarovar-node:<version>`, with the core's own command lines;
* keys are made and deposits are sent with the **official scripts** in that
  image (`validator-keys.sh`, `deposit.sh`, `validator-status.sh`);
* the network's genesis is used **unchanged** and checked before it is used.

What the kit adds is a hardened Docker Compose setup, checks on everything you
download, local key storage, and one command per step of a validator's life.

```mermaid
flowchart LR
    C["Coordinator<br/>network bundle,<br/>genesis hash"] --> V["1. Verify<br/>./ksv configure"]
    V --> K["2. Keys, made locally<br/>./ksv keys"]
    K --> J["3. Join and sync<br/>./ksv start"]
    J --> R["4. Stake 32 KSR each<br/>./ksv register"]
    R --> A["5. Active<br/>./ksv status"]
```

## What you need

| | |
|---|---|
| Server | Linux x86-64 or ARM64, 4 cores, 8 GB (16 GB recommended), 100 GB SSD or more |
| Network | a fixed IPv4 address; 30303/tcp and 13100/udp open to the network's nodes |
| Clock | NTP-synchronised |
| Software | Docker Engine 24+, Compose v2.24+, python3, openssl, curl |
| Stake | 32 KSR per validator, plus a little for fees |

From the **network coordinator** (whoever runs the network):

1. a **node number**, unique in the network;
2. the **network bundle** and its SHA-256;
3. the **genesis hash**, announced through a channel you trust;
4. the **node release** to run and where its image comes from;
5. that they **allow your server's IP** to their nodes.

You send them only public information: your server's IP and your node's
public peer entry.

## Step by step

```bash
./ksv install                # host checks, official node image (verified)
./ksv keys operator          # your ML-DSA-44 account: deposits, rewards
# edit .env: node number, network values, withdrawal address
./ksv configure              # verify the bundle and genesis, then install
./ksv keys init              # node identity: send state/my-peer.json
./ksv start                  # execution + beacon; wait for "synced"
./ksv keys validator 2       # 2 validators = 64 KSR, keys made here
./ksv keys remove-mnemonic   # once the 24 words are stored offline
./ksv start                  # now with the validator client
./ksv register               # official deposit script, one per validator
./ksv status                 # pending → active
./ksv backup --secrets       # slashing protection, settings, keys
```

### What `configure` refuses

Nothing is installed unless every check passes:

* the bundle's SHA-256 and every file in its checksum list;
* the network ID in all three network files;
* the genesis, checked by the official `ksr-check` tool;
* the genesis hash, computed by the execution client from the genesis file
  and compared with the one the coordinator announced.

A changed genesis file, a changed genesis time or a wrong network ID is
refused before anything is installed.

### Keys stay on your server

The node identity, the operator account and the validator keys are made on
your server and stored with mode 0600 in a 0700 folder. Only public data
leaves it: the peer entry and the deposit data. The validator client's wallet
is mounted read-only into its container. The 24-word mnemonic is never
mounted, and `keys remove-mnemonic` deletes it from the server once you
have stored it offline.

## Activation and rewards

The validator becomes active about an hour after its deposit: the deposit
block must be finalized, then the validator waits in the activation queue
([details](validators.md#4-activation)). In the kit's test, validators
deposited at about 18:04 UTC were active at 19:04, and they attested and
proposed blocks after that. Rewards above 32 KSR are paid to the withdrawal
address automatically.

The validator client checks for activation once per epoch, so the first
active epoch's duties can be missed. That costs about 0.0005 KSR, which the
next epoch earns back.

## Day two

| Task | Command |
|---|---|
| Health, peers, sync, finality, validators | `./ksv status` |
| Health and safety review | `./ksv check` |
| Logs | `./ksv logs`, `./ksv logs cl --tail 500` |
| Stop, start, restart | `./ksv stop`, `./ksv start`, `./ksv restart` |
| More validators on this node | `./ksv keys add batch2 4`, `./ksv register --set batch2`, `./ksv keys import batch2` |
| Upgrade, roll back | `./ksv upgrade 0.2.1`, `./ksv upgrade --rollback` |
| Sync the chain data again (keys and slashing protection kept) | `./ksv resync` |
| Voluntary exit (final) | `./ksv exit` |

The node keeps its identity through every resync, and every backup exports its
slashing-protection data (EIP-3076).

:::tip A new node stuck at head slot 0
On a network whose first slots after genesis were empty, a fresh beacon node
can stall syncing from genesis. Ask the coordinator for a checkpoint endpoint,
set `KSR_CHECKPOINT_SYNC_URL`, then run `./ksv configure`, `./ksv resync` and
`./ksv start`. In the kit's test, a node synced that way in about a minute.
:::

:::note Exits
An exit is accepted only once a validator has been active for 256 epochs
(about 27 hours). Before that the beacon node refuses it, and `./ksv exit`
reports that reason and fails. The refusal was tested; an accepted exit has
not been tested yet.
:::

## For coordinators

The coordinator adds each new node to the network's peer table, because
Ksarovar nodes use static peers with pinned post-quantum identities, not
discovery. The kit includes the coordinator's tools: `coordinator/make-bundle.sh`
builds the network bundle with its checksums, and `coordinator/add-peer.sh`
adds a node's peer entry. It refuses a name that is already taken, a duplicate
identity, or an entry without a post-quantum identity. Offering a checkpoint
endpoint (a synced beacon node's API behind a proxy) makes joining much faster.

## Status

The kit was tested on one machine against a local 4-node network:

* static tests 52/52 and end-to-end 25/25;
* an outside node whose validators became active, attested and proposed
  blocks;
* tampered bundles refused, and a build from the source release that gives the
  same image as the official one.

It has not yet joined a network across real servers. Ksarovar is a development
network and has not been externally audited.
