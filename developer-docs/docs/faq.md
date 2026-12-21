---
id: faq
title: FAQ
description: Frequently asked questions about building on Ksarovar.
---

# FAQ

### Is Ksarovar "quantum-proof"?

No system is "proof" against future attacks. Ksarovar accounts use
**ML-DSA-44**, a NIST-standardised signature for which no efficient quantum
(or classical) attack is known. That is why we call them **quantum-resistant
accounts**. Node-to-node connections use a hybrid post-quantum key exchange and
ML-DSA-44 node identities. Validator signatures are ML-DSA-44 on networks
created with Phase 3b; networks created before it still use BLS. See
[Security](security.md) and the [Roadmap](roadmap.md).

### Can I use MetaMask?

You can add Ksarovar as a custom network (chain ID 8897) to *view* balances,
but MetaMask **cannot send** transactions: it only signs with ECDSA, and
Ksarovar rejects ECDSA transactions. Use the
[Ksarovar Wallet](wallet/install-and-use.md).

### Can I import my Ethereum private key or seed phrase?

No. Ethereum keys are secp256k1 keys. Ksarovar accounts are ML-DSA-44 keys,
created fresh.

Ksarovar Wallet also uses a 24-word recovery phrase, but derives ML-DSA-44
keys from it. **Do not reuse an Ethereum phrase**: create a new one in Ksarovar
Wallet. See [Recovery phrases](concepts/accounts-and-keys.md#recovery-phrases).

### Do my Solidity contracts need changes?

Usually not. Contracts compile and run identically. You only need changes
where a contract checks off-chain signatures with `ecrecover` (permits,
EIP-712, meta-transactions, multisigs). See
[ECDSA patterns](contracts/ecdsa-patterns.md).

### Why can't I use `forge create` or Hardhat to deploy?

They sign the deployment transaction with ECDSA. Compile with them as usual,
then deploy with [`ksr-wallet deploy`](contracts/deploy.md) or through the
browser wallet.

### Does ethers.js work?

Yes. Reading works with any provider. Sending works through
`new BrowserProvider(window.ksarovar)`; ethers v6 is tested end to end. Local
signers such as `new Wallet(privateKey)` do not work. See
[ethers, viem and web3.js](dapps/ethers.md).

### Why does a transfer cost 92,712 gas?

21,000 as on Ethereum, plus 71,712 for the post-quantum signature: 12,000 to
verify it and 16 gas per byte for the 3,732 bytes of public key and signature
that stay in the chain's history forever. See [Gas and fees](concepts/gas-and-fees.md).

### Why is the public key inside every transaction?

ML-DSA has no "public key recovery" (ECDSA's `ecrecover` trick). The address
is a hash of the public key, so the transaction carries the key and the node
checks that it hashes to the sender.

### Why are `v`, `r` and `s` zero?

They are ECDSA fields. They stay in RPC responses for compatibility with
existing tools. The real signature is in `pqSignature`.

### How do I sign a message for login?

Call `ksr_signPersonalMessage` on the wallet and verify the result with the
`0x12` precompile or any FIPS 204 library. See
[Sign-in with Ksarovar](dapps/sign-in.md).

### Are blob transactions or EIP-7702 supported?

Ethereum's versions are not: blob transactions (type 3) and EIP-7702 (type 4)
are ECDSA-signed formats, so they are refused. Ksarovar has its own blob
transaction, type `0x11`, signed with ML-DSA-44 and committed with hash-based
commitments instead of KZG. It is valid only on networks that turn it on in
their genesis; the default network does not. Send one with
[`ksr-wallet send-blob`](reference/ksr-wallet-cli.md). EIP-7702 has no
post-quantum form yet.

### Do block explorers work?

Yes. [Ksarovar Explorer](apps/explorer.md) runs entirely in the browser
against any node and checks each transaction's ML-DSA-44 signature itself.

Other explorers read the chain over standard JSON-RPC, and every read method
works. They need to accept transaction types `0x10` (and `0x11` on networks
with blobs) and take the sender from `from`. See [JSON-RPC differences](reference/json-rpc.md#for-indexer-and-explorer-authors).

### Is there a public testnet or faucet?

No public testnet yet. Ksarovar currently runs as a development network. Run
your own with the [local network guide](getting-started/local-network.md), and
add [Ksarovar Faucet](apps/faucet.md) to it if other people need test KSR.

### Can a server or script send transactions without the browser wallet?

Yes. Sign type `0x10` transactions with an ML-DSA-44 library: see
[Sign transactions in JavaScript](dapps/sign-transactions-js.md), or use the
[`ksr-wallet` CLI](reference/ksr-wallet-cli.md).

### Is there a hardware wallet?

Not yet. No hardware wallet implements ML-DSA today.

### What happens if Ethereum adopts a different post-quantum format?

Ksarovar can add it as another transaction type behind a new fork. The
versioned signing context (`ksarovar/tx/v1`) keeps formats unambiguous.
