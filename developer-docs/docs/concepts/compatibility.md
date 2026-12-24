---
id: compatibility
title: Ethereum compatibility
description: Which Ethereum tools, libraries and patterns work on Ksarovar unchanged, which need a change, and which cannot work.
---

# Ethereum compatibility

The rule of thumb: **anything that reads the chain or runs the EVM works
unchanged. Anything that signs with an ECDSA key cannot send transactions.**

## What works unchanged

| Area | Status |
|---|---|
| Solidity, Vyper, EVM bytecode, all opcodes through Osaka | ✔ identical |
| Contract ABIs, events, logs, `eth_getLogs` filters | ✔ identical |
| JSON-RPC read methods (`eth_call`, `eth_getBalance`, `eth_getCode`, blocks, receipts, `eth_feeHistory`, …) | ✔ identical; transactions carry [two extra fields](../reference/json-rpc.md) |
| EIP-1559 fees, `eth_estimateGas`, `eth_maxPriorityFeePerGas` | ✔ (estimates include the [surcharge](gas-and-fees.md)) |
| `debug_trace*` tracers (callTracer, prestateTracer) | ✔ on nodes that expose the `debug` namespace |
| `ecrecover` precompile and all other precompiles | ✔ still present |
| Address format, EIP-55 checksums | ✔ 20 bytes |
| Proof of stake, finality, `finalized`/`safe` block tags | ✔ Ethereum Gasper |
| ethers, viem, web3.js as *readers* (`JsonRpcProvider`, `publicClient`) | ✔ |
| ethers, viem, web3.js sending through the **Ksarovar Wallet** provider | ✔ ethers v6 tested end to end |
| `forge build`, `forge test`, `cast call`, `cast balance`, `cast tx`, `cast receipt` | ✔ |
| Hardhat compile and test (in-process network) | ✔ |

## What needs a different tool

| Task | On Ethereum | On Ksarovar |
|---|---|---|
| Browser wallet | MetaMask, Rabby, … | [Ksarovar Wallet](../wallet/install-and-use.md) |
| Send from a script | `cast send`, ethers `Wallet` | [`ksr-wallet send`](../reference/ksr-wallet-cli.md) |
| Deploy a contract | `forge create`, `forge script --broadcast`, Hardhat deploy | compile as usual, then [`ksr-wallet deploy --artifact`](../contracts/deploy.md) |
| Sign a message in a dapp | `personal_sign`, `eth_signTypedData_v4` | [`ksr_signPersonalMessage`](../dapps/sign-in.md) |
| Verify a user signature in a contract | `ecrecover`, OpenZeppelin `ECDSA` / `SignatureChecker` | [`KsarovarSignatures`](../contracts/verify-signatures.md) (precompile `0x12`) |

## What cannot work

| Feature | Why |
|---|---|
| MetaMask, Ledger, Trezor and other ECDSA wallets sending transactions | They can only produce secp256k1 signatures. They can still display balances if you add the network. |
| `new ethers.Wallet(privateKey)`, viem `privateKeyToAccount`, web3 `accounts.privateKeyToAccount` | Local ECDSA signers. Use the wallet provider or `ksr-wallet` instead. |
| Importing Ethereum private keys or mnemonics | They are secp256k1 keys. Create a new ML-DSA-44 account. |
| Blob transactions (EIP-4844, type 3) | ECDSA-signed format; refused. Networks with blobs use the post-quantum type `0x11` instead ([Transactions](transactions.md#blob-transactions-type-0x11)). |
| EIP-7702 set-code transactions (type 4) | ECDSA-signed authorisations; disabled. |
| `personal_sign`, `eth_sign`, `eth_signTypedData*` | The wallet returns error `4200`; ECDSA signatures do not exist for Ksarovar accounts. |
| ERC-2612 `permit`, EIP-712 signatures, Permit2, Safe owner signatures, ERC-4337 ECDSA validators | They assume `ecrecover` can authenticate an account. See [ECDSA patterns](../contracts/ecdsa-patterns.md). |

## Block explorers and indexers

Explorers and indexers read the chain through standard JSON-RPC, and every
read method works. Two details matter:

* transactions have `type: "0x10"` and two extra fields, `pqPublicKey` and
  `pqSignature`; `v`, `r`, `s` are `0x0`;
* the sender is `keccak256(pqPublicKey)[12:]`, and the node already reports it
  in `from`. Software that recomputes the sender with `ecrecover` must use
  `from` instead.

[Ksarovar Explorer](../apps/explorer.md) is a ready-made explorer that handles
both and re-verifies the ML-DSA-44 signatures in the browser.

Tools that strictly validate the transaction type may need to accept `0x10`.

## Solidity compiler settings

Contracts compile with any recent solc. Every Ethereum fork up to **Osaka**
is active, so any `evmVersion` up to `osaka` targets opcodes the chain
supports. The reference contracts and tests use `prague`, the newest target
that all common toolchains support. Do not target a fork newer than Osaka.

## Gas assumptions

* A plain transfer costs 92,712 gas, not 21,000. Never hard-code `21000`.
* Every transaction costs 71,712 more gas than on Ethereum. Contracts
  that forward a fixed gas stipend (`transfer`, `send`: 2,300 gas) behave as
  before, because the surcharge is charged to the transaction, not to calls.
