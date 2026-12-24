# Post-quantum transactions on Ksarovar

Ksarovar accounts sign transactions with **ML-DSA-44** (NIST FIPS 204), a
lattice-based signature scheme designed to resist attacks by quantum computers.
Ethereum-style secp256k1 (ECDSA) transactions are **not valid** on Ksarovar.
They are rejected by the transaction pool, by block validation and by the RPC.

This document explains why, what was built, how it works byte for byte, how gas
was priced, and what is still classical. For the browser wallet, see
[WALLET.md](WALLET.md). For test results, see [TEST-REPORT.md](TEST-REPORT.md) §11–§12
(transactions) and §15–§21 (later phases).

| | Before (Ethereum rules) | Ksarovar now |
|---|---|---|
| Account key | secp256k1 (ECDSA) | ML-DSA-44 (FIPS 204) |
| Address | `keccak256(secp256k1 pubkey)[12:]` | `keccak256(ML-DSA-44 pubkey)[12:]` (still 20 bytes) |
| Valid transaction types | legacy, 0x01, 0x02, 0x03, 0x04 | **only 0x10**, plus the blob type 0x11 on networks that enable it (§15) |
| Signature in a transaction | 65 bytes (v, r, s) | 2,420-byte signature + 1,312-byte public key |
| Plain transfer | 21,000 gas, ~110 bytes | 92,712 gas, ~3.8 KB |
| Transfers per 60M-gas block | ~2,850 | ~647 |
| Signature-verify precompiles | ecrecover (0x01) | ecrecover (0x01) + ML-DSA-44/65/87 (0x12, 0x13, 0x14) |
| Account keystore | Ethereum V3 (scrypt + AES-128-CTR) | `ksarovar-pq-keystore` v1 (scrypt + AES-256-GCM) |
| Wallets | MetaMask, cast, forge, Hardhat | [Ksarovar Wallet](WALLET.md) (browser), `ksr-wallet` (CLI) |

## 1. Why

**Threat.** A large enough quantum computer running Shor's algorithm computes
a secp256k1 private key from its public key. Every Ethereum-style account that
has ever sent a transaction has published its public key, which can be
recovered from the signature. Such an account could then be emptied by anyone
with that machine. Signatures cannot be made safe after the fact: once an
attacker can forge them, every exposed account is at risk at once. The fix has
to be in place before such machines exist.

**What quantum computers do not break (much).** Hash functions (Keccak-256,
SHA-256) and symmetric ciphers (AES) lose at most about half their security
bits to Grover's algorithm. Keccak-256 and AES-256 keep a comfortable margin;
AES-128 does not, which is why the keystore moved to AES-256 (§7).

**Why act now on a new chain.** Ethereum has no scheduled fork for
post-quantum transactions (§10), and migrating a live chain with existing ECDSA
accounts is hard. Ksarovar is a new chain, so it can be post-quantum from
genesis, with no ECDSA accounts to migrate.

## 2. Research summary (December 2026)

| Topic | Finding |
|---|---|
| Standards | NIST published FIPS 204 (ML-DSA, lattice) and FIPS 205 (SLH-DSA, hash-based) in 2024. FN-DSA (Falcon) is still a draft. |
| Ethereum transactions | Several drafts, none scheduled for a fork: EIP-7932 (algorithmic transaction wrapper / secondary signature algorithms), EIP-8197 (cryptographically agile transactions), EIP-8051 and EIP-8052 (ML-DSA / Falcon verification), EIP-8355 (ML-DSA precompiles). A frequently discussed path is account abstraction, where a contract wallet verifies a post-quantum signature through a precompile. |
| Ethereum consensus | The direction is "Lean consensus": hash-based signatures (XMSS-style leanSig) aggregated with SNARKs, replacing BLS. It is not in Prysm or any production client yet. |
| Go support | Go 1.27's standard library ships `crypto/mldsa` (ML-DSA-44/65/87, pure Go, hedged signing, FIPS 204 context strings). Ksarovar pins Go 1.27.5 (scripts/install-deps.sh), so no third-party cryptography is needed. |

**Choice of algorithm.**

| Option | Public key + signature | Verdict |
|---|---|---|
| **ML-DSA-44** (FIPS 204, NIST level 2) | 1,312 + 2,420 = 3,732 bytes | **Chosen.** Final NIST standard, in the Go standard library, fast verification (~74–117 µs here), no fragile floating-point sampling, matches EIP-8355 and EIP-8051. |
| ML-DSA-65 / -87 (levels 3 / 5) | 1,952 + 3,309 / 2,592 + 4,627 | Larger and slower. Offered as precompiles (0x13, 0x14) for contracts that want more margin. |
| Falcon-512 (FN-DSA) | 897 + ~666 | Much smaller, but not yet a final standard, no Go standard-library implementation, and constant-time signing is notoriously hard (floating-point Gaussian sampling). |
| SLH-DSA (FIPS 205) | 32 + 7,856 (smallest variant) | Very conservative (hash-only), but signatures are 2–4× larger and signing is slow. |
| XMSS / leanSig | small key, ~2–3 KB | Stateful (a reused one-time key breaks security), which is dangerous for wallets that may restore from backup. Better suited to validators. |

**Sources** (read for this work):

* FIPS 204: <https://csrc.nist.gov/pubs/fips/204/final>
* EIP-8355 (ML-DSA precompiles): <https://eips.ethereum.org/EIPS/eip-8355>, discussion <https://ethereum-magicians.org/t/eip-8355-precompiles-for-ml-dsa-verification/29211>
* EIP-7932: <https://eips.ethereum.org/EIPS/eip-7932>, discussion <https://ethereum-magicians.org/t/eip-7932-secondary-signature-algorithms/23514> and <https://ethereum-magicians.org/t/open-question-to-the-core-devs-about-eip-7932/26636>
* EIP-8197: <https://eips.ethereum.org/EIPS/eip-8197>, discussion <https://ethereum-magicians.org/t/eip-8197-cryptographically-agile-transactions-catx/28003>
* Account-abstraction path: <https://ethresear.ch/t/the-road-to-post-quantum-ethereum-transaction-is-paved-with-account-abstraction-aa/21783>
* Ethereum's post-quantum overview: <https://pq.ethereum.org/>
* Lattice vs hash-based trade-offs: <https://hackmd.io/@toolabi/post-quantum-lattice-or-hash>
* Signature schemes explained (ECDSA, BLS, XMSS, leanSig): <https://blog.lambdaclass.com/ethereum-signature-schemes-explained-ecdsa-bls-xmss-and-post-quantum-leansig-with-rust-code-examples/>
* Lean consensus client: <https://blog.lambdaclass.com/introducing-ethlambda-a-lean-consensus-client-for-ethereums-next-era/>
* Applied PQC discussion of ML-DSA in blockchains: <https://github.com/AppliedPQC/pqc-research/issues/35>

## 3. Transaction format (type `0x10`)

A post-quantum transaction is an EIP-2718 typed transaction with type byte
`0x10`. Its fields are those of an EIP-1559 transaction plus the signer's
public key and signature, instead of `v, r, s`:

```
0x10 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas, gas, to, value, data,
             accessList, publicKey, signature])
```

| Field | Notes |
|---|---|
| `to` | empty for contract creation |
| `publicKey` | exactly 1,312 bytes (FIPS 204 ML-DSA-44 encoding) |
| `signature` | exactly 2,420 bytes |

**Signing hash.** Every field except the signature, **including the public key**:

```
sighash = keccak256(0x10 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
                                 gas, to, value, data, accessList, publicKey]))
signature = ML-DSA-44.Sign(secretKey, message = sighash, context = "ksarovar/tx/v1")
```

* Including the public key binds the signature to one key. A third party
  cannot swap in another key that happens to verify.
* The FIPS 204 **context string** `ksarovar/tx/v1` separates transaction
  signatures from every other use of the key. A message signed for a dapp
  (empty context, §6) can never be a valid transaction signature, and the
  reverse. The version suffix allows a future format without ambiguity.
* Signing is hedged (randomised), as FIPS 204 recommends. Signing the same
  transaction twice gives different, equally valid signatures. The transaction
  hash, `keccak256(0x10 || rlp(...))`, therefore depends on the signature.

**Sender.** The node verifies the signature against `publicKey` and derives
`sender = keccak256(publicKey)[12:]`. No sender recovery is possible or needed:
the key is in the transaction. Lengths are checked before verification.

**JSON-RPC.** Transactions of type `0x10` appear in `eth_getTransactionByHash`,
blocks and receipts with two extra fields, `pqPublicKey` and `pqSignature`
(hex). `v`, `r`, `s` are zero. (The `pq` prefix keeps libraries such as ethers
from parsing the field as an ECDSA signature.)

**Not available.** Access lists in wallet-built transactions (the format
supports them; the wallet does not build them yet), Ethereum's blob
transactions (type 3) and EIP-7702 delegations (type 4). Both of the latter
are ECDSA-signed formats, so they are invalid after the fork. Blobs come back
in a post-quantum form, type `0x11` with hash-based commitments (§15), on
networks that schedule `pqBlobTime`.

Code: [`core/types/tx_pq.go`](../execution/geth/core/types/tx_pq.go),
[`core/types/transaction_signing.go`](../execution/geth/core/types/transaction_signing.go),
[`crypto/pqsig/pqsig.go`](../execution/geth/crypto/pqsig/pqsig.go).

## 4. Fork rules

The change is a time-based fork, `postQuantumTime`, in the chain config. It
requires the merge (`Rules.IsPostQuantum` = merged and time ≥ `postQuantumTime`).
Ksarovar sets it to `0`, so it is active from genesis
([`params/chainspecs/ksarovar.json`](../execution/geth/params/chainspecs/ksarovar.json)).

| Before the fork | After the fork |
|---|---|
| Ethereum rules; a type `0x10` transaction is invalid | Only type `0x10` is valid; legacy and types 1–4 are rejected (`transaction type not supported`) |
| intrinsic gas as Ethereum | intrinsic gas + 71,712 (§5) |
| Osaka precompiles | Osaka precompiles + ML-DSA precompiles at 0x12–0x14 |

A second fork time, `pqBlobTime`, turns on post-quantum blob transactions
(type `0x11`, §15). It must not be earlier than `postQuantumTime` or Osaka.
Unlike the other fork times it is not fixed by the binary: a network sets it in
its genesis file (`PQ_BLOB_TIME` in `values.env`), and a network that leaves it
unset has no blobs. The default network leaves it unset.

Signer selection: with `postQuantumTime = 0` the node uses a strict signer that
knows only type `0x10`. A chain that schedules the fork later uses a
transition signer that accepts both until the fork time. The fork is part of
the chain config compatibility check, so a node cannot silently switch rules
on an existing database.

## 5. Gas

Every post-quantum transaction pays a fixed surcharge on top of the normal
intrinsic gas, and on top of the EIP-7623 calldata floor:

```
PQTxAuthGas = verification + bytes stored forever
            = 12,000       + 16 × (1,312 + 2,420)
            = 71,712 gas
```

* **Verification (12,000).** A node verifies one ML-DSA-44 signature per
  transaction. It is priced like the 0x12 precompile, below.
* **Bytes (16 per byte).** The key and signature stay in block history
  forever, so they cost the same as non-zero calldata (EIP-2028).

| | Gas |
|---|---|
| Plain transfer | 21,000 + 71,712 = **92,712** |
| Contract call | normal cost + 71,712 |
| Max transfers per block (60M gas) | ~647 (~2.5 MB of keys and signatures) |

The surcharge also caps the block size that signatures can produce.
`eth_estimateGas` includes it. Geth's plain-transfer shortcut was adjusted so
that estimates are exact (92,712), not merely sufficient.

**Precompile pricing.** EIP-8355 proposes 6,500 / 9,000 / 13,500 gas. Those
numbers assume optimised implementations. Ksarovar uses Go's pure-Go ML-DSA
and priced it at the same throughput as `ecrecover` (3,000 gas), measured on
the development machine with the network stopped, taking the slower of native
arm64 and amd64 and rounding up:

| | arm64 native | amd64 (Rosetta) | gas |
|---|---|---|---|
| ecrecover | 23.5 µs | 32.4 µs | 3,000 (reference) |
| ML-DSA-44 verify | 74 µs | 117 µs | **12,000** |
| ML-DSA-65 verify | 117 µs | 181 µs | **18,000** |
| ML-DSA-87 verify | 179 µs | 283 µs | **27,000** |

Each precompile also charges 6 gas per 32-byte message word. Pricing below
cost would let an attacker fill blocks with work that takes longer than its
gas suggests. **Re-measure on the production server hardware before
launch** (`go test -bench MLDSA ./core/vm/`), and adjust
[`params/protocol_params_ksarovar.go`](../execution/geth/params/protocol_params_ksarovar.go).

## 6. Verifying signatures in contracts and dapps

**Precompiles (EIP-8355 interface).**

| Address | Scheme | Input | Output |
|---|---|---|---|
| `0x…12` | ML-DSA-44 | `publicKey (1,312) ‖ signature (2,420) ‖ message` | 32 bytes: `…01` valid, `…00` invalid |
| `0x…13` | ML-DSA-65 | `publicKey (1,952) ‖ signature (3,309) ‖ message` | same |
| `0x…14` | ML-DSA-87 | `publicKey (2,592) ‖ signature (4,627) ‖ message` | same |

* The message is all bytes after the signature, of any length. The FIPS 204
  context is empty.
* The call never reverts: malformed input simply returns zero.

**Messages from the wallet.** A dapp asks the wallet to sign with
`ksr_signPersonalMessage` ([WALLET.md](WALLET.md) §5). The wallet signs

```
"\x19Ksarovar Signed Message:\n" ‖ decimal length of msg ‖ msg
```

with the empty context, and returns `precompileInput`, ready for the 0x12
precompile. A contract checks two things: that 0x12 returns 1, and that
`keccak256(publicKey)[12:]` is the expected address.

The ready-made library
[`contracts/src/KsarovarSignatures.sol`](../contracts/src/KsarovarSignatures.sol)
does both. It has Foundry tests, and `tests/e2e/pq-verifier.sh` checks it on
the devnet with real wallet signatures.

```solidity
import {KsarovarSignatures} from "./KsarovarSignatures.sol";

function login(address user, bytes calldata publicKey, bytes calldata signature, bytes calldata message) external view {
    require(KsarovarSignatures.isValidPersonalSignature(user, publicKey, signature, message), "bad signature");
    // ... message should contain a nonce / expiry so it cannot be replayed
}
```

Also available: `KsarovarSignatures.verify(pk, sig, msg)` (raw FIPS 204,
empty context), `addressOf(pk)` and `personalMessage(msg)`. The deployable
`KsarovarSignatureVerifier` contract wraps them for checks with `eth_call`.

`ecrecover` still exists, so existing contracts that check ECDSA signatures
keep working. Ksarovar accounts simply cannot produce such signatures.

## 7. Keys and keystores

* **Key.** A key is the 32-byte FIPS 204 seed. The full key pair is derived
  from it, so the seed is the whole private key: back it up like one.
* **Keystore file (`ksarovar-pq-keystore`, version 1).** It holds only the
  seed, encrypted with AES-256-GCM. The key comes from the password through
  scrypt (N = 2¹⁸, r = 8, p = 1, a 32-byte salt).
* **Tamper detection.** The GCM additional data binds the format, version,
  algorithm and address. Editing the header (for example the address) makes
  decryption fail.
* **Why AES-256.** A 256-bit key keeps a 128-bit margin against Grover's
  algorithm; the AES-128 of Ethereum's V3 format does not.
* **Created by:** `ksr-keygen` (network accounts), `ksr-wallet new` and the
  browser wallet. All three read each other's files.

Code: [`tools/internal/pqkeystore`](../tools/internal/pqkeystore/pqkeystore.go).

## 8. What is still classical

| Part | Algorithm | Risk | Plan |
|---|---|---|---|
| Validator signatures (blocks, attestations, RANDAO, sync committee, deposits, exits) | **ML-DSA-44** since Phase 3b (BLS12-381 on a Phase 2 network) | A quantum attacker cannot forge validator votes on a 3b network. Signatures do not aggregate, so the design is sized for thousands of validators, not hundreds of thousands. | **done (Phase 3b, §14)**, a new network; aggregation for large sets is Phase 3c (prototype) |
| Execution P2P key exchange (devp2p RLPx) | secp256k1 ECDH **+ ML-KEM-768** | Recorded traffic stays secret unless both are broken. | **done (Phase 2a, §12)** |
| Consensus P2P key exchange (libp2p) | QUIC / TLS 1.3 **X25519 + ML-KEM-768** | Recorded traffic stays secret unless both are broken. The beacon node has no TCP transport and refuses a classical key exchange (Phase 2b). | **done (Phase 2a, §12; enforced since 2b, §13)** |
| P2P node identities | **ML-DSA-44** on both layers, next to the secp256k1 enode key on the execution layer | A configured peer cannot be impersonated. | **done (Phase 2b, §13)** |
| Execution discovery packets and node records (ENR) | secp256k1 | A quantum attacker could forge the address of a node, which can isolate or disturb nodes that use discovery, but not impersonate a configured peer. Ksarovar nodes run with discovery off. | Needs a new discovery protocol: an ML-DSA-44 signature (2,420 bytes) fits neither a record (300 bytes) nor a packet (1,280 bytes). |
| Engine API between EL and CL | HMAC-SHA256 JWT | Symmetric; quantum-safe with a 256-bit secret. | none needed |
| Blob commitments | **SHA-256 Merkle tree + fold check** (pqblob v2) instead of KZG; the extension of a blob into cells is plain field arithmetic (Reed-Solomon), no pairing and no trusted setup | KZG is not used for type `0x11` blobs; Ethereum's type 3 stays invalid. Nodes that sample only some columns rely on fraud proofs from full nodes for data that is close to valid (§15.4). | **done (Phase 4, §15)**, on networks that set `pqBlobTime`; not audited |
| Withdrawal credentials | 0x01 = execution address | The address is now an ML-DSA address, so withdrawals go to a post-quantum account. | done |
| Addresses | 20 bytes | Finding two keys with the same address costs ~2⁸⁰ classically, ~2⁵³ with a quantum collision algorithm that needs impractical memory. Same margin as Ethereum. | Consider 32-byte addresses only if Ethereum does. |

## 9. Impact on tools

| Tool | Status |
|---|---|
| MetaMask, Rabby, Ledger and other Ethereum wallets | **Cannot send transactions.** They only sign ECDSA. Use the [Ksarovar Wallet](WALLET.md) browser extension. |
| ethers.js / web3.js / viem in a dapp | Work through the Ksarovar Wallet provider (`eth_sendTransaction`). Local ECDSA signers (`new Wallet(privateKey)`) do not. |
| `cast send`, `forge create`, `forge script --broadcast`, Hardhat deploy | Cannot sign. Use `ksr-wallet send / deploy` (`--artifact` takes a Foundry artifact). Compiling, testing and all read-only calls (`cast call`, `forge test`) work unchanged. |
| Block explorers, indexers | Read type `0x10` and `0x11` transactions through standard RPC; they may need to know the new types and fields (`pqPublicKey`, `pqSignature`; for `0x11` also `maxFeePerBlobGas`, `blobVersionedHashes`). The Ksarovar explorer verifies both types in the browser. |
| `scripts/deposit.sh` | Signs with `ksr-wallet`. |

## 10. Relation to Ethereum

Ksarovar's design follows the Ethereum drafts where they exist: the
precompile interface is EIP-8355, and the transaction format is the "new type
per algorithm" approach also discussed for EIP-7932. If Ethereum standardises a
different transaction format, Ksarovar can add it as another type behind a new
fork time. The context string `ksarovar/tx/v1` makes the formats unambiguous.
None of the Ethereum drafts was scheduled for a fork at the time of writing.

## 11. Roadmap

| Phase | Content | Status |
|---|---|---|
| 1 | ML-DSA-44 transactions and addresses, ECDSA rejected, ML-DSA-44/65/87 precompiles, keystores, CLI and browser wallets (Ksarovar Wallet 1.0), browser-only explorer, contract-based faucet, developer docs, whitepaper | **done** (2026-12-05) |
| 1b | Hardening and public testnet: external audit of the fork, wallet and contracts, then a bug bounty; re-benchmark gas on production hardware; multi-server, long-running and failure testing; public testnet with RPC, explorer and faucet; version bump (go-ethereum, Prysm, `ksr0.2.0`); final token economics | **in progress.** Done (2026-12-20): recovery after a whole-network stop, the consensus client's test suite brought back to ML-DSA sizes (bugs found and fixed: TEST-REPORT §21), refusal of weak validator keys (§14.2), version `ksr0.2.0` on both clients. Open: audit and bug bounty, gas benchmark on production hardware, multi-server and long-running tests, public testnet, final token economics |
| 2 | Post-quantum networking. **2a** hybrid key exchange: secp256k1 + ML-KEM-768 RLPx handshake (EL devp2p), libp2p over QUIC with TLS 1.3 X25519 + ML-KEM-768 (CL), §12. **2b** ML-DSA-44 node identities: proven in the RLPx handshake and pinned in the peer list (EL), ML-DSA-44 peer IDs and no classical connections (CL, patched Prysm), §13 | **done** (2a 2026-12-12, 2b 2026-12-16); not audited |
| 3 | Post-quantum validator signatures, §14. **3a** ML-DSA-44 validator keys and signature formats, code in the tools and the consensus client (Prysm patch), shared test vector, bandwidth model `ksr-attsim`. **3b** every validator signature is ML-DSA-44 (entries with validator IDs, ML-DSA deposit contract, validator keys and keystores, devnet `devnets/phase3b`). **3c** aggregation for large validator sets (hash-based signatures and proofs, hash-onion RANDAO) | **3a, 3b done** (2026-12-18, re-genesis, not audited); **3c prototype** (research code and cost model) |
| 4 | Data availability without KZG, §15. **4a** post-quantum blob transactions (type `0x11`, ML-DSA-44 signed) with hash-based commitments; every node keeps all the data. **4b** commitments that a node holding a single cell can check (pqblob v2), nodes that only sample columns, and fraud proofs gossiped by full nodes | **4a, 4b done** (2026-12-20, devnets `phase4a` and `phase4b`); not audited; Gloas not adapted |

The same phases appear in the developer docs (`docs/roadmap.md`), the website
roadmap, the whitepaper (§09) and the future-scope backlog (`06-protocol-roadmap.md`).
Change them together.

## 12. Post-quantum key exchange between nodes (Phase 2a)

Nodes agree on a session key every time they connect. Anyone who records that
traffic today and can later break the classical key exchange (a quantum
computer running Shor's algorithm) could decrypt it. Phase 2a makes that key
exchange hybrid on both layers: the session keys stay secret unless **both** the
classical algorithm and ML-KEM-768 (FIPS 203) are broken. No funds were ever at
risk here: transactions are signed with ML-DSA-44 regardless.

### 12.1 Execution layer: hybrid RLPx handshake

The RLPx handshake keeps its two messages; the ML-KEM values ride in them, so a
connection needs no extra round trip:

```
auth      initiator -> recipient   ...RLPx v4 fields..., version 5, ML-KEM-768 encapsulation key (1,184 bytes)
auth-ack  recipient -> initiator   ...RLPx v4 fields..., version 5, ML-KEM-768 ciphertext (1,088 bytes)

secret = keccak256("ksarovar/rlpx/hybrid/v1" || ecdhe || mlkem || keccak256(ek) || keccak256(ct))
```

* `secret` replaces the ephemeral secp256k1 ECDH secret in the RLPx key
  schedule; everything after it (AES-CTR keys, MACs, framing) is unchanged.
  The classical half stays secp256k1 because RLPx node keys are secp256k1.
* The ML-KEM value is the first EIP-8 extra list element, which RLPx
  implementations without this change ignore. Worst-case sizes are 1,669 bytes
  (auth) and 1,506 bytes (auth-ack), inside the 2,048-byte limit every
  implementation applies.
* **Policy:** a Ksarovar node refuses a peer that does not complete the hybrid
  exchange (`peer did not complete the hybrid post-quantum (ML-KEM-768)
  handshake`). `--rlpx.allowclassical` accepts such peers; use it only during an
  upgrade (§12.4).
* `admin_peers` shows `"postQuantum": true` for every hybrid connection.
* Code: [`p2p/rlpx/rlpx_ksarovar.go`](../execution/geth/p2p/rlpx/rlpx_ksarovar.go)
  and a few hooks in `p2p/rlpx/rlpx.go`; tests in `rlpx_ksarovar_test.go`
  (hybrid session, classical peer on either side with and without the flag,
  malformed fields, message size, key mixing). The upstream EIP-8 test vectors
  still pass: a classical handshake derives exactly the RLPx v4 keys.

### 12.2 Consensus layer: libp2p over QUIC

Prysm's QUIC transport runs TLS 1.3. Go's TLS (Prysm v7.3.2 is built with Go
1.26) offers and selects the hybrid group **X25519MLKEM768** by default.
Measured on the devnet on 2026-12-12: every beacon node accepting a QUIC
connection negotiated X25519MLKEM768, and a beacon node dialling out offered
`X25519MLKEM768, SecP256r1MLKEM768, SecP384r1MLKEM1024` before the classical
groups and negotiated X25519MLKEM768. libp2p over **TCP** uses Noise with
classical X25519 only.

* Ksarovar nodes therefore dial each other over QUIC: `ksr-p2pkeys` writes a
  `cl_multiaddr_quic` (`/ip4/…/udp/13100/quic-v1/p2p/…`) for every node in
  `configs/generated/p2p.json`, and `scripts/net.sh` passes those as `--peer`.
* TCP is classical, so a node with Phase 2b does not use it. UDP port 13100 must
  be open between the servers. (`CL_PEER_TRANSPORT=tcp` still works while a
  network is being upgraded, §13.5.)
* Stock Prysm cannot turn its TCP listener off or require the hybrid group. The
  patched beacon node of Phase 2b does both (§13.2). Between servers open only
  13100/udp for the beacon P2P.

### 12.3 What Phase 2a does not change

With Phase 2a alone, node identities are secp256k1: the enode/ENR key on the
execution layer and the libp2p peer ID on the consensus layer. A quantum
attacker could impersonate a node **while** a connection is being made (an
active attack), but not decrypt sessions it recorded. Phase 2b closes that (§13).

### 12.4 Upgrading a running network to Phase 2a

To go to the current release, which has Phase 2a and 2b, do these steps with
Phase 2a software first, then §13.5. A node with Phase 2a refuses execution-layer peers without it. Upgrade without
a network split:

1. Restart every node with the new `ksarovar` binary and
   `EXTRA_EL_FLAGS=--rlpx.allowclassical`, one node at a time.
2. Regenerate the peer table (`ksr-p2pkeys`, keeps every identity) so it has the
   QUIC addresses, then restart the beacon nodes one at a time. While old TCP
   links are replaced, a beacon node may list a peer that does not list it back
   (seen on the devnet); restarting either node once gives a full two-way mesh.
3. When every node runs the new binary, restart them once more without
   `--rlpx.allowclassical`.
4. Check with `tests/e2e/pq-p2p.sh`: every execution peer `postQuantum`, every
   beacon peer on QUIC.


## 13. Post-quantum node identities (Phase 2b)

A key exchange protects a session only if the node at the other end is the right
one. Phase 2a kept the classical node keys, so an attacker who can compute a
secp256k1 private key from its public key could pose as a node. Since Phase 2b
every node also has an **ML-DSA-44** key on each layer, proves it on every
connection, and checks the peer's key against the peer table. No funds were ever
at risk: accounts use their own ML-DSA-44 keys.

| | Execution layer (`ksarovar`) | Consensus layer (`ksarovar-beacon`) |
|---|---|---|
| Key file (`secrets/p2p/nodeN/`) | `el-nodekey-pq` | `cl-p2p-key-pq` |
| Public identity | `pqid` = `keccak256("ksarovar/node/v1" \|\| public key)`, 32 bytes | libp2p peer ID, `Qm…` = SHA-256 multihash of the public key |
| In `p2p.json` | `enode://…?pqid=<64 hex digits>` | `cl_pq_peer_id`, `cl_multiaddr_pq` |
| Proof | signature in the first encrypted frame after the RLPx handshake | TLS 1.3 certificate, checked by libp2p |
| The secp256k1 key | stays: the enode ID, node records and discovery use it | used only while upgrading (§13.5) |

Each file holds the 32-byte seed in hex, mode 0600. `ksr-p2pkeys` creates them
and never replaces one; a damaged file is an error, because a new key would be a
new identity that the other nodes refuse.

### 13.1 Execution layer

```
auth      initiator -> recipient   Phase 2a fields + pqid of the initiator (32 bytes)
auth-ack  recipient -> initiator   Phase 2a fields + pqid of the recipient (32 bytes)
first encrypted frame, both ways   ML-DSA-44 public key (1,312 bytes) + signature (2,420 bytes)

signature over: role || both secp256k1 node keys || both ephemeral keys || hashes of both
                handshake packets || hashes of the ML-KEM key and ciphertext || both pqids
                || a value derived from the session secret
FIPS 204 context: "ksarovar/rlpx/identity/v1"
```

* The signature covers the whole handshake and the session secret, so a proof
  cannot be replayed on another connection or relayed by a node in the middle.
  The role keeps one side's proof from being reflected back to it.
* The proof needs no extra round trip. The messages stay under RLPx's 2,048-byte
  limit (worst case 1,702 bytes for auth, 1,539 for auth-ack). Both sides
  together spend about 1.0 ms on a handshake, up from 0.5 ms (Apple M2).
* **Pinning.** An enode URL with `?pqid=` pins the identity: the node is refused
  if it proves another one. `scripts/net.sh` writes such URLs for every static and
  trusted peer. Pins come from the configuration and `admin_addPeer` only; nothing
  learned from the network can change or remove one.
* A peer without a pin must still prove an identity, but any identity will do.
  The node's record (ENR) publishes it under the key `pqid`.
* **Policy:** a peer without an identity is refused. `--rlpx.allowclassicalid`
  accepts Phase 2a peers, for an upgrade only; a pinned peer must prove its
  identity even then.
* `admin_peers` shows the proven identity as `network.pqIdentity`.
* Flags: `--nodekeypq FILE`; without it the node keeps its key in
  `<datadir>/ksarovar/nodekey-mldsa44`.
* Code: [`p2p/pqnode/`](../execution/geth/p2p/pqnode/pqnode.go),
  [`p2p/rlpx/identity_ksarovar.go`](../execution/geth/p2p/rlpx/identity_ksarovar.go),
  [`p2p/identity_ksarovar.go`](../execution/geth/p2p/identity_ksarovar.go),
  [`p2p/enode/pqid_ksarovar.go`](../execution/geth/p2p/enode/pqid_ksarovar.go).

### 13.2 Consensus layer

Neither Prysm nor libp2p supports ML-DSA identities, so the beacon node is Prysm
v7.3.2 with three patches ([`patches/prysm`](../patches/prysm/README.md)), built
from source as `bin/ksarovar-beacon` by `scripts/build-prysm.sh`. The validator
client is the stock release: it has no P2P connections.

* **Peer ID.** libp2p gets the key type ML-DSA-44. As for other large keys, the
  peer ID is a hash of the public key.
* **Certificate.** libp2p signs a separate TLS certificate key with the host key.
  With a classical certificate key, a quantum attacker could take over an
  ML-DSA identity by copying the certificate and computing its private key. An
  ML-DSA host therefore has an ML-DSA-44 certificate key too, and an ML-DSA
  peer with any other certificate key is refused.
* **Enforcement.** A node started with `--p2p-pq-priv-key` offers and accepts only
  the hybrid group X25519MLKEM768, has no TCP transport, and drops every peer
  whose identity is not ML-DSA-44.
* **Static peers only.** The flag needs `--no-discovery` (Ksarovar nodes always use
  it): discovery derives peer IDs from secp256k1 node records.
* **Custody.** PeerDAS derives the data columns a node keeps from its secp256k1
  key. For an ML-DSA peer they follow from `keccak256("ksarovar/cl-node-id/v1" ||
  peer ID)`. Ksarovar beacon nodes run with `--supernode` and keep every column
  in any case.

### 13.3 What it does not cover

* **Who may connect.** A node that dials checks exactly which peer answers. A node
  that is dialled accepts any peer that proves *some* ML-DSA identity, as before
  with secp256k1; who can reach the port is up to `--netrestrict` and the firewall.
* **Discovery and node records** are still signed with secp256k1 (§8). Ksarovar
  nodes do not use them. With discovery on, a quantum attacker could forge node
  addresses, but could not pass as a pinned peer.
* **The peer table is the root of trust.** Copy `p2p.json` between servers over a
  channel you trust, and compare the `pqid` values.
* Validator (BLS) signatures were still classical in Phase 2b; Phase 3b replaces them (§14).
* **Not audited.** The handshake extension and the libp2p identity are Ksarovar's
  own designs. No other client speaks them.

### 13.4 Checking a network

`tests/e2e/pq-p2p.sh` checks every node on the machine: each execution peer proved
the identity in `p2p.json` and is pinned, each beacon peer has the ML-DSA peer ID
from `p2p.json` and is connected over QUIC, and no node runs with a flag that
accepts classical peers.

### 13.5 Upgrading a running network from Phase 2a

The steps below never split the network. `P2P_IDENTITY` in
`configs/network/server.env` selects the mode of both layers; the default is
`strict`.

| `P2P_IDENTITY` | Execution layer | Consensus layer |
|---|---|---|
| `prepare` | proves its identity; accepts Phase 2a peers; pins nobody | `ksarovar-beacon` with the old secp256k1 peer ID |
| `transition` | same | ML-DSA peer ID; dials each peer at its old and its new ID; accepts both |
| `strict` | every peer pinned; no identity, no connection | ML-DSA peers over QUIC only |

`prepare` is needed because stock Prysm cannot read an ML-DSA identity: every
beacon node must run the new binary before the first one changes its peer ID.

**Restart one node at a time, and only once the chain has finalized an epoch.**
Before restarting the next node, wait until `scripts/net.sh status` shows
`headSlot` ≈ wall-clock slot on the one before. Restarting faster than that can
stall the chain (guide 05, rule 3).

1. On every server: install the new release (`scripts/build.sh`) and create the
   new keys. This keeps the existing ones:
   `bin/ksr-p2pkeys -node nodeN -host <the node's P2P address>`.
   Always pass `-node` with a node whose `secrets/p2p/nodeN` is on that server.
   Without it the tool rewrites the whole table and creates keys for nodes that
   live elsewhere.
2. Collect each node's entry into one `configs/generated/p2p.json` and copy it to
   every server.
3. Set `P2P_IDENTITY=prepare` on every server and restart the nodes one at a time.
4. When all nodes run in `prepare`: set `P2P_IDENTITY=transition` and restart them
   one at a time. Until all are done, the beacon logs show `failed to reconnect to
   peer … peer id mismatch` for the peer ID that a node does not use. That is
   expected.
5. When all nodes run in `transition`: remove `P2P_IDENTITY` (= `strict`), run
   `scripts/net.sh peers N` to pin the peers, and restart them one at a time.
6. Run `tests/e2e/pq-p2p.sh`.

A new network needs none of this: it starts in `strict`.

## 14. Post-quantum validator signatures (Phase 3)

Validators sign blocks, attestations, RANDAO reveals, sync committee messages,
aggregator selection proofs, deposits and exits. On Ethereum they use
**BLS12-381**, which Shor's algorithm breaks: a quantum attacker who knows a
validator's public key (all are in the beacon state) could sign in its name.
With enough stake behind the stolen keys it could finalize conflicting blocks or
stall finality, and get honest validators slashed. Account funds stay protected
by ML-DSA-44 (§3), but the chain's ordering of them would not be. Phase 3
replaces BLS.

| Step | Content | Status |
|---|---|---|
| **3a** | Signature scheme, key derivation and formats; reference code in the tools and in the consensus client (behind Prysm's BLS interfaces); shared test vector; bandwidth and CPU model (`ksr-attsim`) | **done** (2026-12-18) |
| **3b** | Every validator signature is ML-DSA-44: SSZ sizes, aggregates as entry lists, RANDAO, deposit contract and the execution layer's deposit parser, validator keys and keystores, genesis tools, devnet `devnets/phase3b` | **done** (2026-12-18); a new network (re-genesis); not audited |
| **3c** | Large validator sets: hash-based signatures aggregated by a succinct proof, and unpredictable RANDAO without BLS | **prototype**: research code and a cost model (§14.8); nothing in the node |

### 14.1 Choice of scheme

| Option | Signature / public key | Verdict |
|---|---|---|
| **ML-DSA-44** (FIPS 204) | 2,420 / 1,312 bytes | **Chosen for 3a/3b.** Stateless, final standard, in Go's standard library, already used by Ksarovar for accounts and node identities. Verifies in ~70 µs (measured: 69–72 µs on an Apple M2, one core). **Does not aggregate.** |
| XMSS-style hash-based (leanSig) | ~2–3 KB / small (§2) | Ethereum's direction (Lean consensus), aggregated with SNARKs. **Stateful:** a validator restored from a backup that signs with a used one-time key loses its security, and the SNARK aggregation is not production-ready. Prototyped in 3c (§14.8). |
| SLH-DSA (FIPS 205) | 7,856 / 32 bytes (smallest) | Stateless and conservative, but three times larger and slow to sign. |
| Keep BLS | 96 / 48 bytes | Not post-quantum. |

Without aggregation, every validator's signature travels and is checked on its
own. §14.4 measures what that costs; for Ksarovar's validator counts (64 on the
devnet) it is affordable, for hundreds of thousands it is not.

### 14.2 Keys, signatures and aggregates

```
key            = ML-DSA-44.KeyGen(seed)                  seed: 32 bytes
bip39Seed      = BIP-39 seed of the validator mnemonic   (PBKDF2-SHA512, empty passphrase)
seed[i]        = HMAC-SHA256(key = bip39Seed, msg = "ksarovar/ml-dsa-44/validator/" || decimal(i))
validator ID   = keccak256("ksarovar/validator/v1" || public key)          32 bytes
signature      = ML-DSA-44.Sign(sk, signing_root, context = "ksarovar/cl/v1")   2,420 bytes
entry          = validator ID || signature                                 2,452 bytes
aggregate      = zero or more entries, sorted by validator ID, one per signer
```

* **Signing root.** Unchanged from Ethereum: `hash_tree_root(SigningData(object_root,
  domain))`. The domain already separates blocks, attestations, RANDAO and the
  other message types. The FIPS 204 context `ksarovar/cl/v1` separates consensus
  signatures from transactions (`ksarovar/tx/v1`), dapp messages (empty context)
  and node identities (`ksarovar/rlpx/identity/v1`). No signature is valid in two
  places; the tests check it.
* **Derivation.** Same construction as the browser wallet's accounts
  (`ksarovar/ml-dsa-44/account/` || i) with its own label, so a mnemonic never
  gives the same key as an account and a validator. Signing is hedged: two
  signatures of one root differ, both verify.
* **Every signature field holds entries.** A single signature (block, RANDAO,
  selection proof, deposit, exit) is one entry. An aggregate (attestation, sync
  aggregate, sync contribution) is a list of entries. The ID in each entry says
  which key it belongs to, so verification matches entries to keys by ID and
  does not depend on order. An aggregate is valid when it has exactly one entry
  per distinct signer and every entry verifies. An empty list stands for "no
  signers", where BLS uses the point at infinity (`0xc0…`).
* **Sorted and deduplicated.** Entries are sorted by ID and a signer appears
  once, even when it holds several seats (sync committee) or is counted twice.
  The encoding of a set of signatures is therefore unique, and two aggregates
  of the same signers are byte-identical.
* **Weak keys are refused** (Phase 1b, 2026-12-20). An ML-DSA-44 public key is
  `rho || t1`. If every byte of `t1` (bytes 32–1,311) is zero, verification
  computes `w' = A·z` without the challenge, so anyone can sign any message for
  that key without its secret key (`z = 0`, no hints,
  `c~ = H(mu || w1Encode(0))`). Such keys are refused when parsed, alone or in an
  aggregate, the way Ethereum refuses the BLS key at infinity (the consensus
  client returns `ErrInfinitePubKey`). Key generation never gives one in
  practice, so the rule removes nothing honest; but it is a consensus rule, so
  all nodes of a network must run it (version `ksr0.2.0`). Test:
  `crypto/pqvalidator/ksarovar_weakkey_test.go` forges a signature for such a
  key and checks that it is refused.
* **Public key aggregates** (Prysm's `AggregatePublicKeys`) are lists of keys.
  Two lists are equal when they hold the same keys, in any order, as with a
  BLS aggregate point.
* **Code.** Reference: [`tools/internal/pqvalidator`](../tools/internal/pqvalidator/pqvalidator.go).
  Consensus client: `crypto/pqvalidator` in [`patches/prysm/prysm.patch`](../patches/prysm/README.md);
  since 3b Prysm's `crypto/bls` delegates every call to it. Both check
  `testdata/vector.json`: the Prysm code verifies a signature made by the tools
  code, for the same derived key. The seeds in the tests were computed a third
  time with Python's `hashlib`.

### 14.3 What changed in the consensus layer (3b)

| Area | Change |
|---|---|
| Sizes | `BLSPubkeyLength` 48 → **1,312**, `BLSSignatureLength` 96 → **2,452** (one entry); every single-signature SSZ field follows. Aggregate signature fields and the sync committee's aggregate public key become SSZ lists (`ssz-max`) sized for the most entries the field can hold: e.g. an Electra attestation up to 131,072 entries, a sync aggregate up to 512. The `.proto` files, the generated `.pb.go` and SSZ code, and the hand-written `DepositMessage` type were changed together. |
| KZG | Prysm used `BLSPubkeyLength` for KZG commitments and proofs (both 48 bytes) in 32 places (engine API blobs bundle, builder API, REST conversions, the commitments' hash tree root). These now use `KzgCommitmentSize`; without it a block carrying blobs would have been rejected. |
| RANDAO | The reveal is a signature of the epoch, as before. The mix takes `sha256("ksarovar/randao/v1" || validator ID || epoch)` instead of the hash of the signature (see below). |
| Aggregator selection | `sha256("ksarovar/aggregator/v1" ‖ ID ‖ slot ‖ 0)` for attestations and `sha256("ksarovar/sync-aggregator/v1" ‖ ID ‖ slot ‖ subcommittee)` for the sync committee (first 8 bytes, little-endian, modulo as in Ethereum), instead of the hash of the selection proof (see below). The selection proof must still be a valid signature. |
| Duties | Unchanged from Ethereum: aggregators, the `beacon_aggregate_and_proof` topic, 512 sync committee seats. Aggregates hold one entry per distinct signer, so a sync aggregate is at most as large as the number of distinct members (64 entries, 153 KiB, on the 64-validator devnet). |
| Deposits | New deposit contract (`contracts/src/KsarovarDepositContract.sol`, Solidity 0.8.30) with the same storage layout and Merkle tree as Ethereum's: `pubkey` 1,312 bytes, `signature` 2,452 bytes, a `DepositEvent` of 4,192 bytes. Code hash `0xbd025f60e19bc790971e752f7d488846abb36bcbb695cb5a29f86daa7ea3aba4`. A deposit costs about 385,000–428,000 gas. The execution layer reads both log sizes (`core/types/deposit.go`): 4,192 bytes give a 3,812-byte EIP-6110 deposit request. `ksr-genesis` picks the contract from the validators' key size, and `ksr-check` checks it. |
| Validator keys | `bin/ksarovar-valkeys` (new, in the Prysm patch): `mnemonic` makes a 24-word validator mnemonic; `generate` derives keys i..j, writes a Prysm wallet, EIP-2335 keystores (`keys/<validator ID>/voting-keystore.json`, the folder named by the 32-byte ID because a 1,312-byte key is too long for a file name) and deposit data in the `staking-deposit-cli` schema, plus `ksarovar_validator_id`. It checks its own deposits before writing them. |
| Scripts | `gen-keys.sh`, `gen-genesis.sh`, `validator-keys.sh`, `import-validators.sh`, `deposit.sh` and `net.sh` use the new binaries. `deposit.sh` reads the contract's code hash and sends 1,312-byte keys to the ML-DSA contract, 48-byte keys to Ethereum's. |
| Fork | A new network (re-genesis). Ksarovar has no mainnet, so there is no in-place migration from BLS keys; a live network would need a key-rotation message signed with the old BLS key, like Ethereum's BLS-to-execution change. A BLS network keeps running with the Phase 2 binaries; the execution client accepts both deposit contracts. |

Fork choice and finality rules (Gasper: LMD-GHOST + Casper FFG) do not change.

**Why the duties were not changed.** The 3a plan (`-pq-aggregators=false
-sync-size 32` in §14.4) dropped aggregators and shrank the sync committee to
32 seats, which halves the bytes per block at 64 validators and is needed beyond
~10,000. 3b keeps Ethereum's duties instead: removing aggregation changes the
validator client, the p2p topics and the fork-choice inputs, and the sync
committee size is part of the SSZ types (`Bitvector[512]`) and of the light
client protocol. Deduplicating by validator ID removes most of the sync
committee's cost at Ksarovar's sizes. The smaller duties remain the next step if
the validator count grows (§14.4).

**RANDAO.** Ethereum mixes `hash(BLS signature of the epoch)` into the RANDAO.
BLS signatures are unique, so a proposer has exactly one value. ML-DSA
signatures are randomised: a proposer could sign the epoch many times and
publish the reveal whose hash suits it. 3b therefore mixes in a value fixed by
the proposer's identity and the epoch. The reveal must still be a valid
signature of the epoch by the proposer, and its first 32 bytes are the
proposer's ID. The contribution cannot be ground, but everyone can compute it in
advance, so the RANDAO is as unpredictable as the proposer schedule and no
more. Ethereum's RANDAO is already biasable by one bit per proposer (withholding
a block); a predictable contribution makes the next mix known an epoch earlier.
For a small validator set run by known operators this is acceptable; the 3c
hash onion (§14.8) gives back unpredictability.

**Aggregator selection.** For the same reason, Ethereum picks aggregators with
`hash(selection proof) mod m`, the proof being a BLS signature of the slot.
With a randomised ML-DSA proof a validator could re-sign until it is selected,
in every committee and every slot, and flood the aggregate topics. 3b hashes the
validator ID from the proof with the slot (and, for the sync committee, the
subcommittee index). The selection cannot be ground, and on average the same
number of validators aggregate as on Ethereum, but it is known in advance: an
attacker could target a slot's aggregators with a denial of service. With
`--subscribe-all-subnets` (as `net.sh` runs the nodes) proposers see the single
attestations anyway, so a missing aggregate costs bandwidth, not votes.

**Keystores.** Validator keystores use EIP-2335 (PBKDF2 or scrypt, AES-128-CTR)
because Prysm's wallet reads that format. Each keystore's password is a random
256-bit value kept in `secrets/`, so the KDF does not matter; AES-128 offers
64-bit security against Grover's algorithm, against 128 bits for the account
keystore (§7). An attacker with the keystore file would sooner use the
password file next to it. The remote signer (Web3Signer) is not supported.

### 14.4 What it costs (`ksr-attsim`)

`bin/ksr-attsim` models one slot with the mainnet preset and the Electra/Fulu
message formats, full participation, and the ML-DSA verification time measured
on the machine. Measured on 2026-12-18 on an Apple M2 (8 cores, 70.9 µs per
verification). "Gossip" is the bytes published per slot on the attestation,
aggregate and sync committee topics; "block" is the signature bytes in one block.

Phase 3b (Ethereum's duties; 512 sync committee seats, one entry per distinct
member; 2,452-byte entries):

| Validators | BLS gossip / block | ML-DSA-44 gossip / block | ML-DSA verification per slot (8 cores) |
|---|---|---|---|
| 64 | 73 KiB / 589 B | 181 KiB / 163 KiB | 0.6 ms |
| 1,000 | 87 KiB / 593 B | 2.3 MiB / 1.0 MiB | 4.1 ms |
| 10,000 | 160 KiB / 628 B | 13.9 MiB / 1.9 MiB | 7.8 ms |
| 100,000 | 977 KiB / 979 B | 128 MiB / 8.5 MiB | 39 ms |
| 1,000,000 | 7.7 MiB / 4.4 KiB | 1.23 GiB / 74 MiB | 300 ms |

The 3a alternative (`-pq-aggregators=false -sync-size 32`):

| Validators | ML-DSA-44 gossip / block | Verification per slot | Validator keys in the state |
|---|---|---|---|
| 64 | 66 KiB / 70 KiB | 0.3 ms | 82 KiB |
| 1,000 | 159 KiB / 158 KiB | 0.6 ms | 1.25 MiB |
| 10,000 | 872 KiB / 831 KiB | 3.1 ms | 12.5 MiB |
| 100,000 | 7.8 MiB / 7.4 MiB | 28 ms | 125 MiB |
| 1,000,000 | 77 MiB / 73 MiB | 277 ms | 1.22 GiB |

What follows from it:

1. **At Ksarovar's size both work.** 64 validators cost 163 KiB of signatures
   per block (measured on the devnet: one 2,452-byte block signature, one RANDAO
   entry, single-entry attestations, a 64-entry sync aggregate).
2. **The aggregation duty only costs.** An ML-DSA aggregate repeats every
   signature it holds, so aggregators multiply the gossip by up to 16 per
   committee. Dropping the duty is the first change if the validator set grows
   past a few thousand.
3. **CPU is not the limit; block size is.** Even at a million validators the
   checks take ~0.3 s of a 12 s slot on 8 cores. A block, however, should stay
   well under a few MiB to propagate in time: without aggregation the design is
   sound up to roughly **10,000 validators**. Beyond that needs real aggregation
   (3c).

Reproduce: `bin/ksr-attsim`, `bin/ksr-attsim -pq-aggregators=false -sync-size 32`,
`-hbs-proof` for the 3c model, `-json` for machine-readable output, `-help` for
the options. It is a model: it does not simulate gossipsub's duplication
(`-amplification`), late or missing attestations, or block compression.

### 14.5 Running a Phase 3b network

```bash
KSR_PROFILE=devnets/phase3b scripts/gen-keys.sh      # ML-DSA validator keys (once)
KSR_PROFILE=devnets/phase3b scripts/gen-genesis.sh   # genesis with the ML-DSA deposit contract
KSR_PROFILE=devnets/phase3b scripts/net.sh init
KSR_PROFILE=devnets/phase3b scripts/net.sh start
KSR_PROFILE=devnets/phase3b tests/e2e/pq-validators.sh
```

* **`KSR_PROFILE=DIR`** keeps a whole network in one folder: `DIR/values.env`,
  `DIR/server.env`, `DIR/generated`, `DIR/validators`, `DIR/secrets` and
  `DIR/network`. Without it the scripts use `configs/` and `secrets/` as
  before. `devnets/phase3b` runs 4 nodes and 64 validators on ports that do not
  collide with the default network (EL RPC 18545, beacon REST 23500, …; see its
  `values.env` and README).
* **New validators** after genesis: `scripts/validator-keys.sh`, then
  `scripts/import-validators.sh` and `scripts/deposit.sh`, as with BLS; the IDs
  printed by `validator-keys.sh` name the keystore folders.
* **Restart.** `net.sh` starts the beacon node with `--sync-from=head`: a
  restarted node resumes from the head in its own database, not from the last
  justified checkpoint. In a small network the only copy of the recent blocks
  may be in that database.
* **Long data directories.** macOS limits a Unix socket path to 103 bytes; when
  the execution client's IPC path would be longer, `net.sh` runs it from its
  data directory with a relative `--ipcpath`.

### 14.6 Tests

| Test | Checks | Result (2026-12-18) |
|---|---|---|
| `tests/e2e/pq-validators.sh` | 1,312-byte keys in the state; every block signature and RANDAO reveal is one entry with the proposer's ID (checked against `keccak256` through the execution client's `web3_sha3`); attestations hold one entry per attester and sync aggregates one per distinct participant, sorted by ID; the RANDAO mix follows the formula above on consecutive blocks; the beacon node refuses a header whose signature does not verify and a signature that is not whole entries; finality | see [TEST-REPORT.md](TEST-REPORT.md) §18 |
| `tests/e2e/pq-p2p.sh`, `tests/e2e/new-validators.sh` | Phase 2 node identities still hold on the 3b network; a validator deposited after genesis becomes active and attests | see TEST-REPORT §18 |
| Prysm unit tests (`scripts/build-prysm.sh test`) | `crypto/pqvalidator`, p2p, initial sync, committee helpers, block and epoch processing, state transition, Fulu, execution requests, interop genesis, RANDAO, aggregator selection, aggregate signature decoding, sync committee roots, `IsCanonical` with orphans in the finalized index, attestation subnets without discovery | 23 packages pass; upstream tests that carry BLS test vectors or 48/96-byte fixtures are left out (listed in `patches/prysm/README.md`) |
| Execution layer (`core`, `core/types`) | The ML-DSA deposit contract, run in the EVM, emits a log that parses into the expected deposit request; the genesis check accepts both contracts | pass |
| Contracts (`forge test`) | Deposit roots equal to Go's for the shared vectors; altered signature, BLS-sized key or signature, and a wrong amount are refused | 4/4 pass |
| Deposit root | Python, Go (execution layer) and Solidity agree for the same deposit | equal |

### 14.7 What Phase 3b does not change

* **Not audited**, like Phase 2. The derivation, the entry format, the RANDAO
  rule and the deposit contract are Ksarovar's own; no other client implements
  them.
* **Not for large validator sets.** Without aggregation the signatures grow
  with the validators (§14.4); the design is sized for thousands, not
  hundreds of thousands.
* **Not compatible with Ethereum's future scheme.** If Lean consensus becomes a
  standard, 3c follows it.
* **Builder API and MEV relays** still expect BLS (48-byte builder keys); they
  are not used on Ksarovar.

### 14.8 Phase 3c prototypes

Research code in the tools, not used by any node; it measures what a real
aggregation design would cost.

| Prototype | What it is | Measured (Apple M2, one core) |
|---|---|---|
| [`tools/internal/hbsig`](../tools/internal/hbsig/hbsig.go) | XMSS-style hash-based signature: a Merkle tree of 2^H WOTS+ one-time keys (w = 16, n = 32, 67 chains), tweakable SHA-256. **Synchronized**: leaf *i* signs only in slot *i*, so a restored backup cannot reuse a one-time key unless it signs twice in one slot, which is slashable anyway. | H = 10: key generation 101 ms, sign 53 µs, verify 45–47 µs. Signature 2,500 bytes (H = 10), 2,820 bytes (H = 20, one key per ~145 days of 12-s slots); public key 64 bytes. |
| [`tools/internal/hashonion`](../tools/internal/hashonion/hashonion.go) | RANDAO reveals that are unpredictable and cannot be ground: the validator registers `v[0]` of a hash chain `v[k-1] = H(k, v[k])` and reveals `v[1]`, `v[2]`, … one per proposal; verifiers hash back to the last revealed value. Missed proposals may be skipped (bounded per block). | A reveal costs ~17 µs with a 2^16-step onion and a checkpoint every 256 steps. |
| `ksr-attsim -hbs-proof` | Model of hash-based signatures aggregated by a succinct proof per aggregate. The signature numbers are measured; the proof size (256 KiB) and verification time (10 ms) are **assumptions** (`-proof-bytes`, `-proof-verify-ms`). | Block signature bytes stay ~518 KiB from 64 to 1,000,000 validators (one proof per committee aggregate), against 74 MiB for ML-DSA at a million. Gossip is dominated by single signatures before aggregation. |

What they show: a hash-based signature is about as large as an ML-DSA one and
as fast to verify, and synchronized signing removes the worst failure of a
stateful scheme. What makes large sets possible is the proof that aggregates
thousands of them into a block-sized object, and that does not exist yet in a
production-ready form: SHA-256 is expensive to prove, which is why Ethereum's
leanSig uses Poseidon2. 3c therefore waits for Lean consensus to settle the
hash function and the proof system; the prototypes give the numbers to compare
against.

## 15. Post-quantum blobs: data availability without KZG (Phase 4)

Ethereum's blobs are committed with KZG, which rests on BLS12-381 pairings and
falls to a quantum computer. Ksarovar keeps the data layout of PeerDAS
(EIP-7594): a blob of 4,096 field elements is extended by a Reed-Solomon code
into 128 cells of 2,048 bytes, and cell *j* of every blob of a block forms
column *j*. That extension is plain field arithmetic over the BLS12-381 scalar
field: no pairing and no trusted-setup secret, so it stays sound against a
quantum attacker. Only the commitment and the cell proofs change, and the
transaction that carries blobs is signed with ML-DSA-44.

Phase 4 came in two steps, both on 2026-12-20:

* **4a**: blob transactions of type `0x11` and hash-based commitments. Every
  beacon node kept all 128 columns and rebuilt the commitments from the data.
* **4b**: commitments that a node holding a single cell can check (pqblob v2),
  nodes that keep only some columns, and fraud proofs from the nodes that keep
  them all. pqblob v2 replaced the 4a format; the `devnets/phase4a` network
  cannot be read by the current binaries.

### 15.1 Blob transactions (type `0x11`)

A type `0x11` transaction has the fields and fee rules of an EIP-4844 blob
transaction and the authentication of a type `0x10` transaction:

```
signed message = keccak256(0x11 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
                                        gas, to, value, data, accessList,
                                        maxFeePerBlobGas, blobVersionedHashes, publicKey]))
signature      = ML-DSA-44.Sign(sk, signed message, context = "ksarovar/tx/v1")
network form   = 0x11 || rlp([[fields..., publicKey, signature], 0x10, blobs, commitments, proofs])
```

* `to` must be set: blob transactions cannot create contracts.
* In the network form (pool and peer-to-peer), the sidecar version is `0x10`
  and `proofs` must be empty: every node that receives the blobs recomputes the
  commitments and the cell proofs itself.
* Blob gas and the blob base fee work as on Ethereum (131,072 blob gas per
  blob; Prague limits, at most 9 blobs per block), and the blob fee is burned.
* The pool refuses a blob that does not match its commitment and a commitment
  with non-zero padding bytes.
* JSON-RPC shows `maxFeePerBlobGas`, `blobVersionedHashes`, `pqPublicKey` and
  `pqSignature`; receipts have `blobGasUsed` and `blobGasPrice`.
* Sending: `ksr-wallet send-blob` (`--text`, `--file` or `--random N`, and
  `--to`). The browser wallet does not build blob transactions.

Code: [`core/types/tx_pqblob.go`](../execution/geth/core/types/tx_pqblob.go),
[`crypto/pqblob`](../execution/geth/crypto/pqblob/pqblob.go).

### 15.2 Commitments and cell proofs (pqblob v2)

```
leaf_j     = SHA-256(0x00 || cell_j)                  j = 0..127
node       = SHA-256(0x01 || left || right)
cellsRoot  = Merkle root of leaf_0..leaf_127           (7 levels)
beta       = FoldChallenge(cellsRoot)                  (Fiat-Shamir)
G          = the folds of cells 0..63 at beta          (64 field elements, 2,048 bytes)
commitment = SHA-256(0x03 || cellsRoot || SHA-256(0x02 || G)) || 16 zero bytes   (48 bytes)
proof_j    = 7 sibling hashes of leaf_j, bottom-up || G                          (2,272 bytes)
versioned  = 0x11 || SHA-256(commitment)[1:]
```

* The commitment keeps KZG's 48 bytes, so block bodies, the Engine API and the
  transaction's network form keep their shape. Versioned hashes start with
  `0x11` (KZG: `0x01`; pqblob v1 of Phase 4a: `0x10`).
* **Checking one cell:** its Merkle path gives `cellsRoot`, which with `G` must
  give the commitment, and the cell's fold must lie on `G`'s polynomial. A node
  that holds only that cell can check all of this.
* **Checking a whole blob:** a node that holds at least 64 of the 128 cells
  rebuilds the extension and checks that the committed cells are a code word.
* **Why the two agree:** if the committed cells are not a code word, some cell
  fails its fold check, except with probability below 2⁻²⁴⁸ over `beta`. That
  cell with its proof is a fraud proof anyone can check.
* **Speed** (Apple M2, one core): about 65 ms to commit a blob, about 25 µs to
  check one cell.
* **Size:** a cell proof is 2,272 bytes against KZG's 48, so data columns are
  about twice as large as in 4a, and the Engine API carries about 290 KB of
  proofs per blob.
* The execution client (`crypto/pqblob`) and the consensus client
  (`beacon-chain/blockchain/kzg/pqblob.go` in the Prysm patch) check the same
  test vectors (`testdata/pqblob_vector.json`, `testdata/fraud_vector.json`).

### 15.3 Full nodes and sampling nodes

* `SUPERNODES` in `values.env` lists the beacon nodes that keep all 128 columns
  (`--supernode`). They check every blob as a whole. Unset, every node is a
  supernode.
* The other nodes keep their custody columns (16) and check each of their
  cells against its commitment. A node that samples *k* cells of a blob whose
  cells are a fraction *d* away from any valid code word catches it with
  probability at least 1 − (1 − d)^k by itself.
* Data that is only slightly wrong is caught by the full nodes, which send a
  fraud proof (§15.4). A sampling node is therefore safe only if at least one
  honest full node can reach it.
* A sampling node that proposes a blob block stores all 128 columns of that
  block, because it built them.

### 15.4 Fraud proofs

A full node that finds a block whose blob data does not match its commitments
gossips a fraud proof on the topic `ksarovar_pq_fraud`. A fraud proof is a
`DataColumnSidecar` of that block, so the block header, its proposer signature
and the inclusion proof of the commitments are checked as for any column.
There are two kinds:

* **Cell proof** (column index below 128): a column as the proposer published
  it, with a committed cell that fails its fold check. It is sent as soon as
  the column arrives.
* **Blob proof** (column index 128 + blob index, about 134 KB): the blob's 64
  committed data cells plus the committed root of the other half. The receiver
  rebuilds the extension and compares roots. This covers a proposer who
  withholds the bad cells.

A node that receives a valid proof marks the block invalid, removes it and
everything built on it (also if it had already imported it), refuses it later,
and forwards the proof. The invalid roots are saved next to the beacon
database (`ksarovar-pq-invalid-roots`), so a restarted node does not import the
block again. Two limits:

* A block that a justified or finalized checkpoint descends from is not
  removed; the node logs an error, because the network finalized invalid data.
* Full nodes do not rebuild and re-gossip the columns of a blob that failed its
  check, so honest nodes are not penalized for spreading bad data.

### 15.5 Running a network with blobs

* **Turn blobs on** in the network's `values.env`: `PQ_BLOB_TIME=genesis` or
  `genesis+<seconds>`. `scripts/gen-genesis.sh` writes it into the genesis as
  `pqBlobTime`, and `ksr-check` verifies it. Unset (the default network), there
  are no blobs.
* **Choose the full nodes:** `SUPERNODES="1 2"` (node numbers). Keep at least
  two, on different operators.
* **Example:** `devnets/phase4b` (4 nodes, `SUPERNODES="1 2"`):

  ```bash
  export KSR_PROFILE=devnets/phase4b
  scripts/gen-keys.sh              # once: validator keys, P2P keys, JWT secrets
  scripts/gen-genesis.sh           # a new network each time
  scripts/net.sh init && scripts/net.sh start
  tests/e2e/pq-blobs.sh            # blob transactions to finality
  tests/e2e/pq-fraud.sh            # a dishonest proposer and a fraud proof
  bin/ksr-wallet send-blob --dev dev --keys-file devnets/phase4b/secrets/devnet-private-keys.env \
    --rpc http://127.0.0.1:20545 --to 0x000000000000000000000000000000000000dEaD --text "hello"
  ```

* **Read blobs** from a beacon node with `/eth/v1/beacon/blobs/{block_id}`.
  The older `/eth/v1/beacon/blob_sidecars` endpoint needs KZG proofs and does
  not work for these blobs.
* **Test switch, never on a real network:** `DEV_PQBLOB_CORRUPT="N:CELL"` makes
  `net.sh` start node N's execution client with
  `KSAROVAR_DEV_CORRUPT_PQBLOB_CELL=CELL`. That node then accepts and proposes
  blobs whose commitment covers one changed cell (with
  `ksr-wallet send-blob --dev-corrupt-cell`), to test fraud proofs. It is
  compiled into the normal binaries.

### 15.6 Tests

* Execution client: `crypto/pqblob`, `core/types`, the blob pool, miner,
  Engine API and RPC packages.
* Consensus client: `beacon-chain/blockchain/kzg`, `core/peerdas`, fork choice
  and `blockchain` (in `scripts/build-prysm.sh test`).
* End to end: [`tests/e2e/pq-blobs.sh`](../tests/e2e/pq-blobs.sh) (blob
  transactions from pool to finality, every stored cell re-checked by a
  separate Python implementation) and
  [`tests/e2e/pq-fraud.sh`](../tests/e2e/pq-fraud.sh) (a dishonest proposer, a
  fraud proof, and the block removed by the sampling node).
* Results: [TEST-REPORT.md](TEST-REPORT.md) §19–§20.

### 15.7 What Phase 4 does not cover

* **Gloas.** The Gloas fork still uses 48-byte KZG proofs. Do not schedule it on
  a network with blobs.
* **KZG-only features:** `/eth/v1/beacon/blob_sidecars` and Prysm's
  reconstruction of EIP-4844 blob sidecars.
* **Generated code:** Prysm's protobuf descriptors were not regenerated for
  the new proof size. The generated SSZ code was changed by hand, and the
  encoding tests pass.
* **Review:** the fold check and its soundness bound have not been reviewed by
  anyone outside the project.
