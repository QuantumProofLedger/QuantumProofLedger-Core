# 02 – Production setup: a network on several servers

> **Status: not yet tested on real servers.** Every script used here was tested
> on the local network (guide 01), and the systemd/nginx files are standard. A
> multi-server deployment itself has not been run yet. Do a full trial with
> throw-away servers first, and read [SECURITY.md](../SECURITY.md), which lists
> what must still happen before a public launch (audit, economics approval,
> second client).

## The picture

```
                      private network / VPN  10.0.0.0/24
   ┌───────────────┐  ┌───────────────┐  ┌───────────────┐  ┌───────────────┐
   │ server 1      │  │ server 2      │  │ server 3      │  │ server 4      │
   │ 10.0.0.11     │  │ 10.0.0.12     │  │ 10.0.0.13     │  │ 10.0.0.14     │
   │ node1: EL+CL  │  │ node2: EL+CL  │  │ node3: EL+CL  │  │ node4: EL+CL  │
   │ + 16 validators│ │ + 16 validators│ │ + 16 validators│ │ + 16 validators│
   └───────────────┘  └───────────────┘  └───────────────┘  └───────────────┘
            P2P only between servers: 30303/tcp (EL), 13100/udp (CL, QUIC)

   coordinator (your secure laptop/workstation): creates keys and genesis once,
   keeps the treasury key and all mnemonics OFFLINE. It runs no node.

   optional: a 5th server without validators + nginx = public RPC (https)
```

* One node per server. Every server uses the **standard ports** (`PORT_OFFSET=0`).
* Nodes only talk to each other over the private network. RPC, beacon API and
  Engine API stay on `127.0.0.1` of each server.
* Nodes find each other through a fixed peer list (`p2p.json`). No public discovery.
* Liveness: at least 2/3 of the stake must be online for blocks to be finalized.
  With 4 equal nodes, 3 must be up.

## What you need

| | Per node server |
|---|---|
| OS | Ubuntu 24.04 LTS (or another systemd Linux), x86-64 or ARM64 |
| CPU / memory | 4 cores, 16 GB RAM |
| Disk | SSD, start with 100 GB and watch growth |
| Network | fixed private IP; servers can reach each other on the P2P ports |
| Time | clock synchronised (NTP). Proof of stake depends on correct time. |

Plus a **coordinator** computer that you trust (no other users, disk encryption).

## Part 1 – On the coordinator (once)

### 1.1 Get and build the project

```bash
mkdir ksarovar && tar -xzf ksarovar-source-*.tar.gz -C ksarovar && cd ksarovar
scripts/install-deps.sh
scripts/build.sh
```

### 1.2 Decide the network settings

Edit `configs/network/values.env`:

| Setting | Production value | Why |
|---|---|---|
| `NODE_COUNT` | number of node servers (e.g. 4) | genesis validators are split across them |
| `VALIDATORS_PER_NODE` | e.g. 16 | 32 KSR each, taken from the genesis supply |
| `PORT_OFFSET` | **0** | each server runs one node on the standard ports |
| `GENESIS_DELAY_SECONDS` | e.g. 3600 | time between creating the genesis and the chain's start, so every server can be set up |
| `CHAIN_ID` | keep 8897 | it is compiled into the binary; changing it needs a code change and rebuild |

Edit `configs/network/allocations.json`: the real starting balances (who
gets how much KSR). The values in the file are placeholders (TOKENOMICS.md).
One entry must be `REMAINDER`, so the total is exactly 100,000,000 KSR.

### 1.3 Create the keys

```bash
scripts/gen-keys.sh
```

Then, for production:

* **Delete `secrets/devnet-private-keys.env`.** It holds plain-text keys that are only meant for local testing.
* Remove the `dev` account from `allocations.json`, or give it 0 KSR.
* Move `secrets/validator-mnemonic.txt` and the treasury keystore (`secrets/el-keystore/treasury.json` and its password) to offline storage. Servers never need them.

### 1.4 Create the peer list with the real IPs

```bash
mkdir -p configs/generated
for n in 1 2 3 4; do
  bin/ksr-p2pkeys -env configs/network/values.env -secrets secrets \
    -out configs/generated/p2p.json -node node$n -host 10.0.0.1$n
done
cat configs/generated/p2p.json      # check every IP, that ports are 30303 and 13100, and that every node has a pqid
```

### 1.5 Create the genesis

Do this when you are ready to set up the servers. The chain starts
`GENESIS_DELAY_SECONDS` later:

```bash
scripts/gen-genesis.sh             # must end with "24 passed, 0 failed"
cat configs/generated/genesis-info.env
```

Starting the servers late is not harmful: the chain begins with empty slots
until the validators come online.

### 1.6 Package files for the servers

```bash
scripts/package.sh source          # code (same for every server)
scripts/package.sh network         # public network files (same for every server)
scripts/package.sh node 1          # SECRET, only for server 1
scripts/package.sh node 2          # SECRET, only for server 2  … and so on
```

Each command lists what is inside the tarball. Check it. The node packages
contain that node's P2P keys and validator wallet, never a mnemonic.

## Part 2 – On every server

Example for **server 3 (node3)**. Repeat with the right number on each server.

### 2.1 Prepare the system

```bash
sudo apt update && sudo apt install -y curl tar openssl python3 ca-certificates chrony
sudo useradd --system --home-dir /opt/ksarovar --create-home --shell /usr/sbin/nologin ksarovar
timedatectl            # "System clock synchronized: yes"
```

### 2.2 Copy and unpack

From the coordinator:

```bash
scp dist/ksarovar-source-*.tar.gz dist/ksarovar-network-*.tar.gz dist/ksarovar-node3-SECRET-*.tar.gz admin@10.0.0.13:/tmp/
```

On the server, move them into the project folder (owned by the `ksarovar` user),
then open a shell **as that user**. Steps 2.2 to 2.5 run in that shell:

```bash
sudo install -o ksarovar -g ksarovar -m 600 /tmp/ksarovar-*.tar.gz /opt/ksarovar/
rm /tmp/ksarovar-*.tar.gz
sudo -u ksarovar -H bash            # shell as user ksarovar
cd /opt/ksarovar
tar -xzf ksarovar-source-*.tar.gz
tar -xzf ksarovar-network-*.tar.gz
tar -xzf ksarovar-node3-SECRET-*.tar.gz
chmod 700 secrets
rm ksarovar-*.tar.gz                # also delete the SECRET tarball on the coordinator
```

### 2.3 Install tools and build

```bash
scripts/install-deps.sh --no-foundry
scripts/build.sh
sha256sum bin/ksarovar              # must be identical on every server
```

### 2.4 Server settings

```bash
cp deploy/server.env.example configs/network/server.env
nano configs/network/server.env
```

For server 3:

```bash
BIND_ADDRESS=10.0.0.13      # this server's private IP
P2P_HOST=10.0.0.13          # the IP the other servers use for it
NETRESTRICT=10.0.0.0/24     # only accept EL peers from the private network
RPC_ADDRESS=127.0.0.1       # keep RPC local
DEV_RPC_NODE=               # no WebSocket/CORS developer endpoint
```

### 2.5 Initialise the node

```bash
scripts/net.sh init 3
exit                                # back to your admin user
```

You should see `node3 initialised: hash=…`, with the same hash on every server.
It must match `EL_GENESIS_HASH` in `configs/generated/genesis-info.env`.

### 2.6 Firewall

Allow SSH, plus the P2P ports **only from the other node servers**:

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow OpenSSH
for ip in 10.0.0.11 10.0.0.12 10.0.0.14; do        # the OTHER servers
  sudo ufw allow from $ip to any port 30303 proto tcp   # execution P2P (hybrid post-quantum RLPx)
  sudo ufw allow from $ip to any port 13100 proto udp   # beacon P2P (QUIC, post-quantum TLS 1.3)
done
sudo ufw enable
```

**Never open** 8545 (RPC), 8551 (Engine API), 4000 (validator gRPC), 3500
(beacon API), 8080/8180 (metrics) to the internet.

### 2.7 Start with systemd

```bash
sudo cp deploy/systemd/ksarovar-el@.service deploy/systemd/ksarovar-cl@.service \
        deploy/systemd/ksarovar-vc@.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now ksarovar-el@3 ksarovar-cl@3 ksarovar-vc@3
```

(The units expect the project in `/opt/ksarovar` and the user `ksarovar`. A
node without validators does not need `ksarovar-vc@N`.)

Logs:

```bash
journalctl -u ksarovar-el@3 -f
journalctl -u ksarovar-cl@3 -f        # also in network/node3/logs/cl.log
journalctl -u ksarovar-vc@3 -f
```

### 2.8 Check

```bash
sudo -u ksarovar bash -c 'cd /opt/ksarovar && scripts/net.sh status'
```

Once all servers are running: `elPeer` and `clPeer` = number of servers − 1,
`headSlot` ≈ `wall-clock slot`, and `finalized` starts rising about 25 minutes after genesis.

## Part 3 – Public RPC (optional)

Use a separate server that runs a node **without validators** (guide 04,
"Part B"). Install nginx and a TLS certificate, then use `deploy/nginx/ksarovar-rpc.conf`
(HTTPS, POST only, rate-limited, proxies to `127.0.0.1:8545`). Open only 443 to
the internet on that server. The node only offers the `eth`, `net`, `web3` and `txpool` APIs.

## Part 4 – Running it safely

* **Restart one server at a time.** Wait until it has caught up (`net.sh status`) before the next.
  Avoid stopping all nodes at once: finality pauses until they are back. Since
  version `ksr0.2.0` the network does recover by itself after a full stop
  (tested on one machine with outages of up to two epochs, guide 05); older
  versions could stay stuck.
* **One validator key = one running validator client.** When moving validators to another
  server, follow guide 05 "Move validators", including the slashing-protection export.
* **Upgrades:** build the new version on each server (same SHA-256 everywhere),
  then restart server by server. An upgrade that changes a consensus rule must
  reach every server before it matters; for `ksr0.2.0` (refusal of weak
  validator keys) upgrade all servers in one maintenance window.
* **Backups:** the coordinator's `secrets/` (offline). Per server:
  `secrets/` and `network/nodeN/vc/` (the slashing-protection database). Chain data can always be re-synced.
* **Monitoring:** each server serves metrics on `127.0.0.1:8080` (beacon) and
  `127.0.0.1:8180` (validator). Add `--metrics --metrics.addr 127.0.0.1` to
  `EXTRA_EL_FLAGS` for the execution client. Alert on: process down, peers = 0,
  `headSlot` behind `wall-clock slot`, finalized epoch not rising, disk space.

Adding validators and nodes later: guides [03](03-add-validator.md) and [04](04-add-node.md).
