# Prysm patches: post-quantum beacon node identities

`scripts/build-prysm.sh` downloads the sources below, checks their hashes, applies
these patches and builds `bin/ksarovar-beacon`. The design is described in
[docs/POST-QUANTUM.md](../../docs/POST-QUANTUM.md) §13.2.

| Patch | Upstream | What it changes |
|---|---|---|
| `prysm.patch` | Prysm v7.3.2 | Flags `--p2p-pq-priv-key` and `--p2p-pq-allow-classical`; QUIC-only host with an ML-DSA-44 identity; refuses peers with any other identity; node IDs (data column custody) for hashed peer IDs. Without the flags the node behaves like stock Prysm, with one exception: with `--min-sync-peers` above 0 it stops waiting for sync peers after 30 seconds if no peer is ahead of it. |
| `go-libp2p.patch` | go-libp2p v0.51.0 | Key type ML-DSA-44 (2308 = 0x0904, its TLS code point; not registered with libp2p); for ML-DSA hosts an ML-DSA-44 TLS certificate key and only the X25519MLKEM768 key exchange. |
| `hashtree.patch` | hashtree v0.2.6 | Uses the module's Go code instead of its prebuilt assembly, which Go 1.27 refuses to link. Prysm uses this library only with `--enable-hashtree`. |

Go 1.27 is needed for `crypto/mldsa`; the official Prysm v7.3.2 release is built
with Go 1.26.

## Changing a patch

1. `scripts/build-prysm.sh` (puts the sources in `.toolchain/src/prysm-v7.3.2`:
   `a/` is the original, `b/` the patched copy)
2. Edit the files under `b/`.
3. `scripts/build-prysm.sh patch` writes the patches again, then
   `scripts/build-prysm.sh test` and `scripts/build-prysm.sh`.

For a new Prysm release, update the versions and hashes at the top of
`scripts/build-prysm.sh` (go-libp2p and hashtree: the lines in Prysm's `go.sum`).
A patch that no longer applies stops the script.
