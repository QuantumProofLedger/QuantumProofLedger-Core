# 04 – Add a node to a running network

A new node downloads the chain from the existing nodes and then follows it.
Without validators it is a **full node**: it serves RPC and checks every block.
With validators, it also takes part in proof of stake (guide 03).

The genesis is **never regenerated** to add a node. A new genesis would be a
different chain. The new node uses the same files in `configs/generated/` as
everyone else.

> To run the node in Docker, see `deploy/docker/README.md` (one node per server:
> `compose.node.yml`). An outside operator joining with their own server uses
> the separate validator kit (`validator-deployment`).

## Part A – On the local network (one computer)

Tested on 2026-12-04: node5 was added to the running 4-node network and synced
(4 peers on both layers). Its 2 new validators were deposited, but their activation was not yet observed.

### Step 1 – Create the node

```bash
scripts/add-node.sh 5
```

This does four things:

1. Creates node5's network identity (`secrets/p2p/node5/`) and adds node5 to the shared peer list `configs/generated/p2p.json`.
2. Creates an operator account `node5` (encrypted keystore in `secrets/el-keystore/`; address added to `configs/validators/accounts.json`). It receives node5's transaction fees and is the default withdrawal address for node5's validators.
3. Runs `net.sh init 5`: creates `network/node5/` from the existing genesis.
4. Updates the peer lists of node1–4 so they also know node5 (used from their next restart).

Node 5's ports are the node1 ports + 40 (`BASE + (N−1)×10`): RPC 8585,
beacon API 3540, P2P 30343 / 13040.

### Step 2 – (Optional) give it validators

```bash
scripts/validator-keys.sh node5 2
scripts/deposit.sh configs/validators/deposits/node5.json
```

Both commands are explained in [guide 03](03-add-validator.md). The node5
account starts with 0 KSR, so on the devnet the `dev` account pays the deposit.

### Step 3 – Start it

```bash
scripts/net.sh start 5
scripts/net.sh status
```

The new node dials all the others. Within a minute or two its `headSlot`
catches up with the others and `elPeer` / `clPeer` become 4:

```
node   el   cl   vc   elPeer elBlock    clPeer   headSlot justified  finalized
node1  up   up   up   4      ...
node5  up   up   up   4      ...
```

`vc` shows `n/a` if the node has no validators. That is normal for a full node.

### Step 4 – Let the old nodes remember the new one

The old nodes accept node5 right away. To make them also *dial* node5 after
their own restarts, restart them **one at a time**:

```bash
scripts/net.sh restart 1      # wait until status shows node1 caught up, then:
scripts/net.sh restart 2      # and so on
```

Restart one node at a time; that keeps finality going (see guide 05).

## Part B – On a real network (a new server)

> Not yet tested on separate servers. The scripts are the same as in Part A.

Roles: the **coordinator** keeps the network's shared files (the machine where
the genesis was made). The **new server** is the machine that will run node N.

### Step 1 – Prepare the new server

Follow [guide 02](02-production-setup.md) steps 1–3 on it: user, firewall,
project folder, `scripts/install-deps.sh --no-foundry`, `scripts/build.sh`.
Check that `bin/ksarovar` has the same SHA-256 as on the other servers:

```bash
shasum -a 256 bin/ksarovar
```

### Step 2 – Create the node identity (on the coordinator)

```bash
scripts/add-node.sh 6 --host 10.0.0.16 --no-init    # the new server's IP, as the other servers see it
```

`--no-init` creates only node 6's identity and operator account, because node 6
will run on its own server, not on the coordinator. With `PORT_OFFSET=0`
(production, guide 02) node 6 uses the standard ports.

### Step 3 – (Optional) validator keys

The operator of the new node makes their keys and pays the deposit (guide 03,
"Doing this on a real network").

### Step 4 – Copy files to the new server

On the coordinator:

```bash
scripts/package.sh network      # public: genesis, p2p.json (now with node6), accounts
scripts/package.sh node 6       # SECRET: node6 P2P keys (+ validator wallet if created here)
```

Copy both to the new server (`scp dist/… newserver:/opt/ksarovar/`), unpack them
inside `/opt/ksarovar` (`tar -xzf <file>`), then delete the SECRET tarball on both machines.

### Step 5 – Start the new node (on the new server)

As the `ksarovar` user in `/opt/ksarovar` (guide 02, steps 2.4–2.5):

```bash
cp deploy/server.env.example configs/network/server.env     # then edit the IPs
scripts/net.sh init 6
```

Then as your admin user (guide 02, steps 2.6–2.8: firewall, systemd):

```bash
sudo systemctl enable --now ksarovar-el@6 ksarovar-cl@6     # + ksarovar-vc@6 if it has validators
sudo -u ksarovar bash -c 'cd /opt/ksarovar && scripts/net.sh status'
```

### Step 6 – Tell the other servers

On **every existing server**: copy the new `configs/generated/p2p.json`, run
`scripts/net.sh peers`, open the firewall for the new server's IP, then restart
that server's node at a quiet moment, **one server at a time**:

```bash
sudo systemctl restart ksarovar-el@N ksarovar-cl@N
```

## Removing a node

1. If it has validators, exit them first (guide 03, "Stopping a validator"). Simply switching it off makes them lose balance every epoch.
2. Stop it: `scripts/net.sh stop N` (or `systemctl disable --now ksarovar-*@N`).
3. Remove `nodeN` from `configs/generated/p2p.json`, distribute the file, and run `scripts/net.sh peers` on the other nodes.
