# Prysm patches: post-quantum beacon node identities and validator signatures

`scripts/build-prysm.sh` downloads the sources below, checks their hashes, applies
these patches and builds `bin/ksarovar-beacon`, `bin/ksarovar-validator`,
`bin/ksarovar-prysmctl` and `bin/ksarovar-valkeys`. The design is described in
[docs/POST-QUANTUM.md](../../docs/POST-QUANTUM.md) §13.2 (node identities, Phase 2b)
and §14 (validator signatures, Phase 3).

| Patch | Upstream | What it changes |
|---|---|---|
| `prysm.patch` | Prysm v7.3.2 | Flags `--p2p-pq-priv-key` and `--p2p-pq-allow-classical`; QUIC-only host with an ML-DSA-44 identity; refuses peers with any other identity; node IDs (data column custody) for hashed peer IDs. Without the flags the node behaves like stock Prysm, with one exception: with `--min-sync-peers` above 0 it stops waiting for sync peers after 30 seconds if no peer is ahead of it. |
| `prysm.patch` (Phase 3a) | Prysm v7.3.2 | New package `crypto/pqvalidator`: ML-DSA-44 validator keys and signatures (context `ksarovar/cl/v1`, keys derived from the validator mnemonic) behind Prysm's BLS interfaces, aggregates as ordered signature lists verified in parallel. Tests include `testdata/vector.json`, shared with `tools/internal/pqvalidator`. Since Phase 3b `crypto/bls` delegates to it. |
| `prysm.patch` (Phase 3b) | Prysm v7.3.2 | Every validator signature is ML-DSA-44: `fieldparams.BLSPubkeyLength` 1,312 and `BLSSignatureLength` 2,452 (validator ID ‖ signature), also the `BLSPubkeyLength` config value; aggregate signature fields and the sync committee's aggregate key as SSZ lists (`.proto` files retagged, `.pb.go` and SSZ code regenerated, `DepositMessage` by hand); entries sorted by validator ID, one per signer, empty list for no signers; REST decoding of aggregates as whole entries; RANDAO mix from `sha256("ksarovar/randao/v1" ‖ ID ‖ epoch)`; sync committee hash tree roots for 1,312-byte keys; aggregator selection (attestations and sync committee) from `sha256(label ‖ ID ‖ slot ‖ index)`, not from the randomised selection proof; `AggregateBatch` disabled. New command `cmd/ksarovar-valkeys` (validator mnemonic, keys, wallet, EIP-2335 keystores, deposit data). KZG commitments and proofs use `KzgCommitmentSize`, no longer `BLSPubkeyLength` (32 places). |
| `prysm.patch` (Phase 3b, upstream fix) | Prysm v7.3.2 | `blockchain.IsCanonical`: a block above the finalized checkpoint that fork choice does not hold is not canonical, even when the finalized index lists it. Upstream, finalization records every block of the following epochs, orphans included, as "finalized but not canonical"; after a restart the node served such an orphan in `BeaconBlocksByRange`, which broke the parent chain of its responses and stopped its peers from syncing (seen on the 3b devnet; regression test `TestKsarovarIsCanonical_OrphanInFinalizedIndex`). |
| `prysm.patch` (Phase 3b, upstream fix) | Prysm v7.3.2 | `p2p.RefreshPersistentSubnets`: with `--no-discovery` (static peers, as `net.sh` runs every network) the persistent subnets were never set, so `--subscribe-all-subnets` had no effect on attestation subnets: a node joined only the subnets of its own validators' duties (about 12 of 64), and an attestation on another subnet found no peer ("unable to find requisite number of peers", up to one epoch of waiting). With the flag the subnets do not depend on the node ID, so they are now set without discv5 too (test `TestKsarovarRefreshPersistentSubnets_NoDiscovery`). The classical network has the same gap; it does not log it because it runs `--min-sync-peers 0`, which publishes to an empty topic without waiting. |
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

## Tests

`scripts/build-prysm.sh test` runs the go-libp2p packages, `beacon-chain/p2p`,
initial sync, `crypto/pqvalidator`, `config/fieldparams`, `beacon-chain/core`
(helpers, transition, epoch, Fulu, requests, blocks), `runtime/interop`, and the
Ksarovar tests in `encoding/bytesutil`, `beacon-chain/state/stateutil` and
`beacon-chain/blockchain` (the latter with `-tags develop`).

Upstream tests left out, because they carry BLS test vectors or fixtures with
48-byte keys and 96-byte signatures that ML-DSA-44 cannot reproduce:
`crypto/bls` and `crypto/bls/blst` (BLS vectors), the beacon fuzz regressions in
`core/blocks` (BLS-encoded SSZ blobs), deposit and execution-request fixtures in
`core/altair`, `core/electra`, `core/helpers`, `api/server/structs` and
`proto/engine/v1`, sync committee reward counts in `core/altair` (they depend on
which validators the deterministic keys put in the committee), Gloas tests
(the fork is not scheduled on Ksarovar), and a few tests whose assertions panic
in `go-cmp` on the larger arrays. Some of these fail, the others no longer
compile. They are left out, not rewritten for ML-DSA-44: a gap to close before
an audit. The devnet checks (`tests/e2e/pq-validators.sh`) cover the same code
paths end to end, but not their edge cases.
