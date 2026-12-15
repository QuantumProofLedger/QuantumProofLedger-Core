# Post-quantum transactions on Ksarovar

Ksarovar accounts sign transactions with **ML-DSA-44** (NIST FIPS 204), a
lattice-based signature scheme designed to resist attacks by quantum computers.
Ethereum-style secp256k1 (ECDSA) transactions are **not valid** on Ksarovar.
They are rejected by the transaction pool, by block validation and by the RPC.

This document explains why, what was built, how it works byte for byte, how gas
was priced, and what is still classical. For the browser wallet, see
[WALLET.md](WALLET.md). For test results, see [TEST-REPORT.md](TEST-REPORT.md) §11–§12.

| | Before (Ethereum rules) | Ksarovar now |
|---|---|---|
| Account key | secp256k1 (ECDSA) | ML-DSA-44 (FIPS 204) |
| Address | `keccak256(secp256k1 pubkey)[12:]` | `keccak256(ML-DSA-44 pubkey)[12:]` (still 20 bytes) |
| Valid transaction types | legacy, 0x01, 0x02, 0x03, 0x04 | **only 0x10** |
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
| Go support | Go 1.27's standard library ships `crypto/mldsa` (ML-DSA-44/65/87, pure Go, hedged signing, FIPS 204 context strings). Ksarovar already pins Go 1.27.4, so no third-party cryptography is needed. |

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
supports them; the wallet does not build them yet), blob transactions (type 3)
and EIP-7702 delegations (type 4). Both of the latter are ECDSA-signed
formats, so they are invalid after the fork.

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
| Validator signatures (attestations, blocks) | BLS12-381 | A quantum attacker could forge validator votes. Needs a fork of the consensus client, not the execution client. | Phase 3: follow Ethereum's Lean consensus (hash-based leanSig + aggregation), or fork Prysm. Large project. |
| Execution P2P key exchange (devp2p RLPx) | secp256k1 ECDH **+ ML-KEM-768** | Recorded traffic stays secret unless both are broken. | **done (Phase 2a, §12)** |
| Consensus P2P key exchange (libp2p) | QUIC / TLS 1.3 **X25519 + ML-KEM-768** between Ksarovar nodes | Prysm still accepts classical connections (TCP/Noise, X25519) from other software; see §12.2. | **done (Phase 2a, §12)**; enforcement needs a Prysm fork |
| P2P node identities (enode / ENR keys, libp2p peer IDs) | secp256k1 | A quantum attacker could impersonate a node while connecting (an active attack). No funds at risk. | Phase 2b: ML-DSA node identities. |
| Engine API between EL and CL | HMAC-SHA256 JWT | Symmetric; quantum-safe with a 256-bit secret. | none needed |
| KZG commitments (blobs) | BLS12-381 pairing | Blob transactions are disabled anyway (type 3 is ECDSA-signed). | Revisit with a hash-based data-availability design. |
| Withdrawal credentials | 0x01 = execution address | The address is now an ML-DSA address, so withdrawals go to a post-quantum account. | done |
| Addresses | 20 bytes | Finding two keys with the same address costs ~2⁸⁰ classically, ~2⁵³ with a quantum collision algorithm that needs impractical memory. Same margin as Ethereum. | Consider 32-byte addresses only if Ethereum does. |

## 9. Impact on tools

| Tool | Status |
|---|---|
| MetaMask, Rabby, Ledger and other Ethereum wallets | **Cannot send transactions.** They only sign ECDSA. Use the [Ksarovar Wallet](WALLET.md) browser extension. |
| ethers.js / web3.js / viem in a dapp | Work through the Ksarovar Wallet provider (`eth_sendTransaction`). Local ECDSA signers (`new Wallet(privateKey)`) do not. |
| `cast send`, `forge create`, `forge script --broadcast`, Hardhat deploy | Cannot sign. Use `ksr-wallet send / deploy` (`--artifact` takes a Foundry artifact). Compiling, testing and all read-only calls (`cast call`, `forge test`) work unchanged. |
| Block explorers, indexers | Read type `0x10` transactions through standard RPC; they may need to know the new type and fields. |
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
| 1b | Hardening and public testnet: external audit of the fork, wallet and contracts, then a bug bounty; re-benchmark gas on production hardware; multi-server, long-running and failure testing; public testnet with RPC, explorer and faucet; version bump (go-ethereum, Prysm, `ksr0.2.0`); final token economics | next |
| 2 | Post-quantum networking. **2a** hybrid key exchange: secp256k1 + ML-KEM-768 RLPx handshake (EL devp2p), libp2p over QUIC with TLS 1.3 X25519 + ML-KEM-768 (CL), §12. **2b** ML-DSA node identities, ENR and discovery (EL), ML-DSA peer IDs (CL) | **2a done** (2026-12-12), 2b research |
| 3 | Post-quantum validator signatures (Lean consensus or a Prysm fork) | research, large |
| 4 | Data availability without KZG, then re-enable blobs | research |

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
* `CL_PEER_TRANSPORT=tcp` (in `configs/network/server.env`) falls back to TCP
  where UDP is blocked. That connection is classical.
* **Not enforced in Prysm.** Stock Prysm cannot turn its TCP listener off or
  require the hybrid group, so it still accepts classical connections from other
  software. Traffic between Ksarovar nodes is protected because both ends dial
  QUIC; beacon gossip is public data that anyone may receive anyway. Between
  servers open only 13100/udp for the beacon P2P (13000/tcp only with the TCP
  fallback). Refusing classical connections in code needs a Prysm fork, listed
  as a follow-up.

### 12.3 What Phase 2a does not change

Node identities are still secp256k1: the enode/ENR key on the execution layer
and the libp2p peer ID on the consensus layer. They authenticate the peer during
the handshake. A quantum attacker could impersonate a node **while** a
connection is being made (an active attack), but cannot decrypt sessions it
recorded. ML-DSA node identities are Phase 2b.

### 12.4 Upgrading a running network

A node with Phase 2a refuses execution-layer peers without it. Upgrade without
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

