---
id: ksr-wallet-cli
title: ksr-wallet CLI
description: Reference for ksr-wallet, the command-line tool that creates Ksarovar accounts and signs, sends and deploys post-quantum transactions.
---

# `ksr-wallet` CLI

`ksr-wallet` signs and sends Ksarovar transactions (type `0x10`, ML-DSA-44)
from the command line. It replaces `cast send` and `forge create`, which sign
with ECDSA. It is built with the node (`scripts/build.sh` → `bin/ksr-wallet`).

```text
ksr-wallet address      KEY
ksr-wallet pubkey       KEY
ksr-wallet send         KEY --to ADDR [--value V] [--data HEX] [--gas N] [--json]
ksr-wallet deploy       KEY (--bytecode HEX | --artifact FOUNDRY.json) [--args HEX] [--value V]
ksr-wallet sign-tx      KEY [--to ADDR] ...     print the signed raw transaction, do not send
ksr-wallet send-blob    KEY --to ADDR (--text S | --file F | --random N) [--blob-fee-cap V]
ksr-wallet sign-message KEY --msg HEX [--context S]
ksr-wallet new          --keystore FILE --password-file FILE
```

## Choosing the key (`KEY`)

| Option | Use |
|---|---|
| `--keystore FILE --password-file FILE` | An encrypted [keystore](keystore-format.md). The normal choice. |
| `--dev NAME [--keys-file FILE]` | Local networks only: the seed `NAME_PQ_SEED` from a devnet key file (default `secrets/devnet-private-keys.env`). |
| environment `KSR_PQ_SEED=0x…` | A raw 32-byte seed, for CI on test networks. |

:::warning
Never put a real seed in shell history or CI logs. Prefer keystores with a
password file readable only by you.
:::

## Commands

### `new`

Creates a new random account and writes an encrypted keystore. The file must
not exist yet.

```bash
bin/ksr-wallet new --keystore my-key.json --password-file pw.txt
```

### `address`, `pubkey`

Print the address, or the 1,312-byte public key in hex.

```bash
bin/ksr-wallet address --keystore my-key.json --password-file pw.txt
```

### `send`

Signs and sends a transaction, then waits for the receipt.

```bash
bin/ksr-wallet send --dev dev --to 0xRecipient --value 1.5ksr
bin/ksr-wallet send --dev dev --to 0xContract --data $(bin/cast calldata "sign(string)" "hi") --value 0.25ksr
```

Output: `tx 0x…  block N  status 1  gas N`. With `--json`, an object with
`transactionHash`, `from`, `nonce`, `status`, `blockNumber`, `blockHash`,
`gasUsed`, `effectiveGasPrice`, `logs`, `size` (and `contractAddress` for
deployments). The command exits with an error if the transaction reverts
(status 0).

### `deploy`

Deploys a contract. See [Deploy contracts](../contracts/deploy.md).

```bash
bin/ksr-wallet deploy --dev dev --artifact out/MyToken.sol/MyToken.json \
  --args $(bin/cast abi-encode "constructor(uint256)" 1000000) --json
```

| Flag | Meaning |
|---|---|
| `--artifact FILE` | Foundry artifact JSON; uses `bytecode.object` |
| `--bytecode HEX` | Raw creation code (for Hardhat: the artifact's `bytecode` string) |
| `--args HEX` | ABI-encoded constructor arguments, appended to the code |

### `send-blob`

Sends a post-quantum blob transaction (type `0x11`). Only on networks that turn
blobs on in their genesis; the default network refuses it.

```bash
bin/ksr-wallet send-blob --dev dev --to 0xRecipient --text "hello"
bin/ksr-wallet send-blob --dev dev --to 0xRecipient --file data.bin
bin/ksr-wallet send-blob --dev dev --to 0xRecipient --random 3 --json
```

| Flag | Meaning |
|---|---|
| `--text S`, `--file F`, `--random N` | Blob payload: a text, the bytes of a file, or N blobs of random bytes |
| `--blob-fee-cap V` | Max fee per blob gas (default: 2 × the blob base fee, at least 1 gwei) |
| `--sign-only` | Print the signed transaction in its network form (with the blobs) instead of sending it |

The tool computes the hash-based commitments and versioned hashes (starting
with `0x11`) itself. With `--json` the output adds `blobCount`,
`blobVersionedHashes` and `blobGasUsed`. `--dev-corrupt-cell` exists only for
fraud-proof tests on a devnet; honest nodes refuse such transactions.

### `sign-tx`

Builds and signs a transaction like `send`, but prints the raw signed
transaction (hex) instead of sending it. Submit it later with any tool's
`eth_sendRawTransaction`.

```bash
RAW=$(bin/ksr-wallet sign-tx --dev dev --to 0xRecipient --value 1ksr)
bin/cast publish "$RAW" --rpc-url http://127.0.0.1:8545
```

`sign-tx` still contacts the node: it always checks the chain ID, and it
fetches the nonce, fees and gas estimate unless you pass `--nonce`, `--gas`,
`--tip` and `--fee-cap`.

### `sign-message`

Signs raw bytes with ML-DSA-44 and prints `{address, publicKey, signature,
precompileInput}` as JSON.

```bash
bin/ksr-wallet sign-message --dev dev --msg 0x68656c6c6f
```

* The default context is **empty**: the result verifies in the
  [`0x12` precompile](precompiles.md).
* `--msg` is signed **as is**. To produce the same signature as the wallet's
  `ksr_signPersonalMessage`, pass the prefixed bytes
  `"\x19Ksarovar Signed Message:\n" + length + message` yourself.
* `--context S` sets another FIPS 204 context string. The transaction context
  `ksarovar/tx/v1` is refused, so `sign-message` can never produce a
  transaction signature.

## Common flags (`send`, `deploy`, `sign-tx`)

| Flag | Default | Meaning |
|---|---|---|
| `--rpc URL` | `http://127.0.0.1:8545` | Node JSON-RPC endpoint |
| `--chain-id N` | `8897` | Expected chain ID. The command stops if the node reports another one. |
| `--to ADDR` | – | Recipient; omit for contract creation |
| `--value V` | `0` | Wei, or a decimal with a unit: `1.5ksr`, `1.5ether`, `2gwei` |
| `--data HEX` / `--data-file FILE` | – | Call data |
| `--gas N` | `0` = estimate | Gas limit |
| `--tip WEI` | node's suggestion | Max priority fee per gas |
| `--fee-cap WEI` | `2 × baseFee + tip` | Max fee per gas |
| `--nonce N` | `-1` = pending nonce from the node | Nonce |
| `--wait` | `true` | Wait for the receipt (`--wait=false` prints the hash and exits) |
| `--timeout D` | `3m` | How long to wait for the receipt |
| `--json` | `false` | Machine-readable output |

## Safety checks

Before sending, `ksr-wallet`

* checks that the node's chain ID matches `--chain-id`;
* verifies its own signature;
* waits for the receipt and reports a failed (reverted) transaction as an error.
