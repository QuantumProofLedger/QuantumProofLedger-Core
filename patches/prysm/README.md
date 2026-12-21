# Prysm patches: post-quantum beacon node identities, validator signatures and blobs

`scripts/build-prysm.sh` downloads the sources below, checks their hashes, applies
these patches and builds `bin/ksarovar-beacon`, `bin/ksarovar-validator`,
`bin/ksarovar-prysmctl` and `bin/ksarovar-valkeys`. The design is described in
[docs/POST-QUANTUM.md](../../docs/POST-QUANTUM.md) §13.2 (node identities, Phase 2b),
§14 (validator signatures, Phase 3) and §15 (blobs, Phase 4). The binaries
report `Prysm/v7.3.2-ksr<version>/ksarovar-<patch id>`; the version comes from
`execution/geth/version/ksarovar.go`.

| Patch | Upstream | What it changes |
|---|---|---|
| `prysm.patch` | Prysm v7.3.2 | Flags `--p2p-pq-priv-key` and `--p2p-pq-allow-classical`; QUIC-only host with an ML-DSA-44 identity; refuses peers with any other identity; node IDs (data column custody) for hashed peer IDs. Without the flags the node behaves like stock Prysm, with one exception: with `--min-sync-peers` above 0 it stops waiting for sync peers after 30 seconds if no peer is ahead of it. |
| `prysm.patch` (Phase 3a) | Prysm v7.3.2 | New package `crypto/pqvalidator`: ML-DSA-44 validator keys and signatures (context `ksarovar/cl/v1`, keys derived from the validator mnemonic) behind Prysm's BLS interfaces, aggregates as ordered signature lists verified in parallel. Tests include `testdata/vector.json`, shared with `tools/internal/pqvalidator`. Since Phase 3b `crypto/bls` delegates to it. |
| `prysm.patch` (Phase 3b) | Prysm v7.3.2 | Every validator signature is ML-DSA-44: `fieldparams.BLSPubkeyLength` 1,312 and `BLSSignatureLength` 2,452 (validator ID ‖ signature), also the `BLSPubkeyLength` config value; aggregate signature fields and the sync committee's aggregate key as SSZ lists (`.proto` files retagged, `.pb.go` and SSZ code regenerated, `DepositMessage` by hand); entries sorted by validator ID, one per signer, empty list for no signers; REST decoding of aggregates as whole entries; RANDAO mix from `sha256("ksarovar/randao/v1" ‖ ID ‖ epoch)`; sync committee hash tree roots for 1,312-byte keys; aggregator selection (attestations and sync committee) from `sha256(label ‖ ID ‖ slot ‖ index)`, not from the randomised selection proof; `AggregateBatch` disabled. New command `cmd/ksarovar-valkeys` (validator mnemonic, keys, wallet, EIP-2335 keystores, deposit data). KZG commitments and proofs use `KzgCommitmentSize`, no longer `BLSPubkeyLength` (32 places). |
| `prysm.patch` (Phase 3b, upstream fix) | Prysm v7.3.2 | `blockchain.IsCanonical`: a block above the finalized checkpoint that fork choice does not hold is not canonical, even when the finalized index lists it. Upstream, finalization records every block of the following epochs, orphans included, as "finalized but not canonical"; after a restart the node served such an orphan in `BeaconBlocksByRange`, which broke the parent chain of its responses and stopped its peers from syncing (seen on the 3b devnet; regression test `TestKsarovarIsCanonical_OrphanInFinalizedIndex`). |
| `prysm.patch` (Phase 3b, upstream fix) | Prysm v7.3.2 | `p2p.RefreshPersistentSubnets`: with `--no-discovery` (static peers, as `net.sh` runs every network) the persistent subnets were never set, so `--subscribe-all-subnets` had no effect on attestation subnets: a node joined only the subnets of its own validators' duties (about 12 of 64), and an attestation on another subnet found no peer ("unable to find requisite number of peers", up to one epoch of waiting). With the flag the subnets do not depend on the node ID, so they are now set without discv5 too (test `TestKsarovarRefreshPersistentSubnets_NoDiscovery`). The classical network has the same gap; it does not log it because it runs `--min-sync-peers 0`, which publishes to an empty topic without waiting. |
| `prysm.patch` (Phase 4a, 4b) | Prysm v7.3.2 | Post-quantum blob commitments instead of KZG (`beacon-chain/blockchain/kzg/pqblob.go`, `pqfold.go`; versioned hashes `0x11`): 2,272-byte cell proofs (`fieldparams.CellProofSize`) in data columns, the Engine API and REST; per-cell checks for nodes that keep only some columns and whole-blob checks for nodes with at least 64 (`core/peerdas/pqcodeword.go`); fraud proofs (`core/peerdas/pqfraud.go`) gossiped on `ksarovar_pq_fraud` (`sync/ksarovar_pqfraud.go`), and removal of a block they prove invalid, with its descendants, from fork choice and the database (`blockchain/ksarovar_pqfraud.go`, `forkchoice/doubly-linked-tree/ksarovar_pqfraud.go`); the invalid roots are kept in `ksarovar-pq-invalid-roots` next to the beacon database. Shared test vectors with the execution client: `testdata/pqblob_vector.json`, `testdata/fraud_vector.json`. Gloas is not adapted (48-byte proofs). |
| `prysm.patch` (Phase 1b) | Prysm v7.3.2 | Initial sync stops once no peer has been ahead for 30 seconds while syncing past finalized blocks, so a network whose nodes were all stopped resumes by itself (`sync/initial-sync/peers_ksarovar.go`, `blocks_queue.go`). ML-DSA-44 public keys with `t1` = 0 are refused (`crypto/pqvalidator`, test `ksarovar_weakkey_test.go`). Fixes: SSZ fork detection read the slot at a BLS offset (`encoding/ssz/detect`); `BlobSidecarSize` was too small, truncating SSZ responses; key recovery from a mnemonic (derived keymanager); the minimal slashing-protection database named files by the whole key; proposer-settings files with validator keys; upstream fork choice's common ancestor; the plain-BLS package `crypto/bls/blst` keeps BLS sizes (only the `fake_crypto` test build uses it). The API client parses versions such as `v7.3.2-ksr0.2.0`. About 100 test files moved to ML-DSA sizes. |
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

`scripts/build-prysm.sh test` runs a curated list: the go-libp2p packages,
`beacon-chain/p2p`, initial sync, `crypto/...`, `config/fieldparams`,
`beacon-chain/core` (helpers, transition, epoch, Fulu, requests, blocks),
`runtime/interop`, the KZG/pqblob, DAS and PeerDAS packages, fork choice,
`testing/util`, `encoding/ssz/detect`, the blob REST package, the partial
column broadcaster, `beacon-chain/sync`, the validator client, the
`v1alpha1` RPC packages (with `-tags minimal`) and the Ksarovar tests in
`encoding/bytesutil`, `state/stateutil`, `core/altair` and `blockchain`.

Since Phase 1b almost every upstream package passes too
(`go test -tags develop ./...` in `b/prysm`: 252 packages, plus the two that need
`-tags minimal`; docs/TEST-REPORT.md §21). Tests that cannot hold for
ML-DSA-44 are skipped with a reason in the test itself:

* tests built on BLS test vectors or BLS-encoded SSZ fixtures (the beacon fuzz
  regressions in `core/blocks`); the Ethereum consensus spec tests that embed
  BLS keys and signatures (run them anyway with `KSAROVAR_UPSTREAM_SPECTESTS=1`);
* Ethereum's embedded mainnet genesis (`genesis`, `node`, two `blockchain` and
  `sync` tests, `testing/benchmark`);
* Ethereum's BLS deposit contract, whose Go bindings Prysm deploys in tests
  (`contracts/deposit`, four `execution` tests);
* Web3Signer, which has no ML-DSA-44 support (`validator/keymanager/remote-web3signer`);
* Gloas data columns, which still use 48-byte proofs, and Fulu blob paths that
  need KZG proofs (`/eth/v1/beacon/blob_sidecars` in `rpc/lookup`; the curated
  run also leaves out `TestReconstructBlobSidecars` and
  `Test_VerifyKZGInclusionProofColumn` in `core/peerdas`);
* `tools/interop/split-keys` (BLS keys from a mnemonic list).

Not passing and not Ksarovar-specific: `cmd` and `io/file` when `HOME` is
redirected, `testing/endtoend` (needs Bazel-built programs), and two timing
tests that fail only under heavy load (`sync/backfill` `TestWaitUntilReady`,
`sync` `TestHandshakeHandlers_Roundtrip`, which the curated run skips).

The patch step refuses to write a patch larger than 50 MB: test runs leave
files in the source tree (spec-test downloads in `third_party/testdata`, e2e
logs under `testing/endtoend`), and those must not end up in a patch.
