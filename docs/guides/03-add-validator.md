# 03 – Add a validator (stake 32 KSR)

A validator is 32 KSR locked as stake, plus a key that signs blocks and votes.
It earns rewards while online and loses a little while offline. This guide adds
validators to a network that is **already running**.

> Joining someone else's network from your own server? The separate validator
> kit (`validator-deployment`) runs these same scripts from the official node
> image, one command per step, and checks the network files first.

## How it works

```
1. make keys          scripts/validator-keys.sh    (on your computer, offline is fine)
2. send 32 KSR        scripts/deposit.sh           (a normal transaction to the deposit contract)
3. run the keys       on exactly ONE node's validator client
4. wait               the beacon chain activates the validator (about 1–1.5 hours)
5. check              scripts/validator-status.sh
```

What happens during the wait: the beacon chain reads the deposit from the
block it was in. It accepts it once that block is **finalized** (about
13 minutes later). The validator then becomes "eligible". Once that is finalized
too, it joins the activation queue and becomes active 5 epochs (32 minutes)
later. The beacon chain accepts at most 128 KSR of new deposits per epoch
(4 validators) with the current total stake, so large batches take longer. If
finality is stalled (more than 1/3 of the stake offline), new validators wait.

## What you need

* A running Ksarovar network, and RPC access to one of its nodes (default `http://127.0.0.1:8545`).
* **32 KSR per validator**, plus a little for fees, in an account you control (the "payer").
* A **withdrawal address**: an account you control. Rewards are paid to it
  automatically, and the 32 KSR returns there when the validator exits. This
  cannot be changed later.
* A node that will run the keys: either a new node (guide 04) or an existing node that already runs validators.

## Step 1 – Make the keys

```bash
scripts/validator-keys.sh <set-name> <count> [withdrawal-address]
```

* `set-name` is a label for this group of keys. **Naming rule:**
  * `node5` (that is, `nodeN`) means "these are the validators of node 5". When node 5 starts, its validator client uses them automatically.
  * Any other name (for example `batch2`) means "I will import these into a node that already has validators".
* `count`: how many validators (each needs 32 KSR).
* `withdrawal-address`: if you leave it out, the address named `<set-name>` in `configs/validators/accounts.json` is used (for example `node5`, created by `scripts/add-node.sh 5`).

Examples:

```bash
scripts/validator-keys.sh node5 2                                              # 2 validators for node 5
scripts/validator-keys.sh batch2 1 0x8FbeEE6e8c58F0a41f444beA09385B860Be36d42  # 1 extra validator for node 2
```

What you get:

| File | What it is | Share? |
|---|---|---|
| `secrets/validators/<set>/mnemonic.txt` | 24 words that recreate the keys | **Never.** Write it on paper / store offline. |
| `secrets/validators/<set>/assigned/prysm/` + `wallet-password.txt` | wallet that the validator client uses | Only to the one server that runs it |
| `configs/validators/deposits/<set>.json` | deposit data (public keys, signatures) | Public, safe to share |

The script never overwrites an existing set.

## Step 2 – Back up the mnemonic

Copy `secrets/validators/<set>/mnemonic.txt` to an offline place (paper, an
encrypted USB stick). If the server and the wallet are lost, the mnemonic is
the only way to get the keys back.

## Step 3 – Send the deposit

```bash
scripts/deposit.sh configs/validators/deposits/<set>.json
```

Who pays:

* On the local devnet, by default the `dev` account pays (from `secrets/devnet-private-keys.env`).
* With your own account (recommended on a real network):

  ```bash
  scripts/deposit.sh configs/validators/deposits/<set>.json \
    --keystore path/to/your-keystore.json --password-file path/to/password.txt \
    --rpc https://rpc.your-network.example
  ```

Before sending anything, the script checks:

* that the RPC really is chain 8897
* that the deposit contract has the standard code
* that the deposit data was made for Ksarovar (fork version `0x100022c1`)
* that none of the keys is already a validator
* that the payer has enough KSR

It then asks for confirmation (`--yes` skips that) and sends one transaction per validator:

```
==> Sending
    0x9054dc50a75fcf30..  32 KSR  tx 0x912d0ab8…  block 9
    0xb2a549d3d67d76e3..  32 KSR  tx 0x3b2e7f21…  block 10
```

> Sending the same deposit data twice adds another 32 KSR to the same validator
> (a "top-up"). It does not create a second validator. The script refuses keys
> that are already validators, to prevent this by accident.

## Step 4 – Run the keys on ONE node

> **Never run the same validator key in two places.** Two validator clients
> with the same key sign conflicting messages, and the validator is
> **slashed**: it loses stake and is forced out.

**If the set is called `nodeN` (a new node):** start that node. Its validator
client loads the wallet automatically:

```bash
scripts/net.sh start 5
```

**If the set has another name, import it into an existing node:**

```bash
scripts/import-validators.sh batch2 2
```

This stops node 2's validator client, imports the keys into its wallet, starts
it again and records the import. Importing the same set a second time (into any
node) is refused.

You can start the keys before the validator is active. The validator client
simply waits.

## Step 5 – Watch it become active

```bash
scripts/validator-status.sh node5 batch2
```

```
head slot 120 (epoch 3), justified epoch 2, finalized epoch 1
pubkey                index status                    balance KSR  details
0x9054dc50a75fcf30..      - pending deposit          32.000000000  queue position 0, deposit slot 9 (needs slot <= finalized slot 32)
```

The status moves through these stages:

| Status | Meaning |
|---|---|
| `not seen` | the deposit block is not imported yet, or the deposit was not sent |
| `pending deposit` | the beacon chain has the deposit and waits for its block to be finalized |
| `pending_initialized` | the validator exists (it has an index) and waits to become eligible |
| `pending_queued` | it has an activation epoch; the details column shows about how many minutes remain |
| `active_ongoing` | active: it proposes blocks and votes |

## Step 6 – Check that it earns

Once active, its balance should grow every epoch:

```bash
scripts/validator-status.sh node5      # run twice, ~15 minutes apart, and compare "balance KSR"
```

Or follow the whole process automatically (also used for the test):

```bash
tests/e2e/new-validators.sh node5 batch2
```

## Doing this on a real network (several operators)

The same steps work. Only the place where each step runs changes:

1. The operator runs `scripts/validator-keys.sh` on their **own** computer, using
   the public network files (`scripts/package.sh network` from any node). Keys
   and mnemonic never leave the operator.
2. The operator runs `scripts/deposit.sh` with their own `--keystore` and the
   public `--rpc` of the network. They need 32 KSR per validator in that account.
   The keystore is a Ksarovar post-quantum keystore (from `bin/ksr-wallet new`,
   `ksr-keygen`, or *Download keystore* in the browser wallet); Ethereum keystores
   do not work.
3. The operator copies only `secrets/validators/<set>/assigned/` and
   `wallet-password.txt` to the server that runs their node, never the
   mnemonic. They then start or import it there (step 4).

## Stopping a validator (exit)

> Not yet tested on the Ksarovar devnet.

A voluntary exit stops the validator for good. After the exit and withdrawal
delay, its 32 KSR returns to the withdrawal address:

```bash
HOME=.toolchain/home bin/ksarovar-prysmctl validator exit \
  --wallet-dir secrets/validators/nodeN/assigned/prysm \
  --wallet-password-file secrets/validators/nodeN/wallet-password.txt \
  --beacon-rpc-provider 127.0.0.1:4000 --accept-terms-of-use
```

(For node N, the beacon gRPC port is `4000 + (N-1)×10` on the local network,
and 4000 on a production server.)
