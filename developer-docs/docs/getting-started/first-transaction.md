---
id: first-transaction
title: Your first transaction
description: Send KSR with a post-quantum signature from the command line or the browser wallet, and inspect the result in the explorer or with JSON-RPC.
---

# Your first transaction

You need a running network: see [Run a local network](local-network.md). The
examples use the pre-funded `dev` account of the local network.

## Option A: command line

`ksr-wallet` is built together with the node (`bin/ksr-wallet`). It signs
type `0x10` transactions with ML-DSA-44.

```bash
# Your address (the dev account)
bin/ksr-wallet address --dev dev

# Send 1.5 KSR and wait for the receipt
bin/ksr-wallet send --dev dev --to 0xRecipientAddress --value 1.5ksr
```

`--dev dev` reads the `dev` account's seed from the local key file. For any
other account, use an encrypted keystore:

```bash
bin/ksr-wallet new --keystore my-key.json --password-file pw.txt     # create an account
bin/ksr-wallet address --keystore my-key.json --password-file pw.txt
bin/ksr-wallet send --dev dev --to 0xNewAddress --value 20ksr        # fund it
bin/ksr-wallet send --keystore my-key.json --password-file pw.txt --to 0xRecipientAddress --value 1ksr
```

All flags: [ksr-wallet CLI reference](../reference/ksr-wallet-cli.md).

## Option B: browser wallet

1. Install [Ksarovar Wallet](../wallet/install-and-use.md) and create a
   wallet (or choose **I already have a wallet**).
2. Get KSR, either way:
   * **Import the dev account:** account menu → **Import** → **Keystore**,
     select `secrets/el-keystore/dev.json` and enter the password from
     `secrets/el-passwords/dev.txt`;
   * **Use a faucet:** if the network runs [Ksarovar Faucet](../apps/faucet.md),
     click **Faucet** in the wallet, paste your address and request KSR.
3. Click **Send**, enter a recipient and an amount, click **Review**, then
   **Sign & send**.

The review screen shows the gas (92,712 for a plain transfer), the maximum
fee and the maximum total. When the transaction is in a block, **View in
explorer** opens it.

## Option C: JavaScript

A script can sign by itself with an ML-DSA-44 library: see
[Sign transactions in JavaScript](../dapps/sign-transactions-js.md).

## Inspect the transaction

**In the explorer.** With [Ksarovar Explorer](../apps/explorer.md) running
against your node, open `#/tx/0xTransactionHash`. The post-quantum signature
panel shows the public key and the signature, and your browser re-checks the
ML-DSA-44 signature and the sender address.

**With command-line tools.** Any Ethereum tool can read Ksarovar transactions.
With `cast` (installed in `bin/` by the setup):

```bash
bin/cast tx 0xTransactionHash --rpc-url http://127.0.0.1:8545
bin/cast receipt 0xTransactionHash --rpc-url http://127.0.0.1:8545
bin/cast balance 0xRecipientAddress --ether --rpc-url http://127.0.0.1:8545
```

Or with plain JSON-RPC:

```bash
curl -s -H 'content-type: application/json' --data \
  '{"jsonrpc":"2.0","id":1,"method":"eth_getTransactionByHash","params":["0xTransactionHash"]}' \
  http://127.0.0.1:8545
```

You will see `"type": "0x10"`, `v`, `r` and `s` equal to `0x0`, and two extra
fields, `pqPublicKey` (1,312 bytes) and `pqSignature` (2,420 bytes). The
`from` address is `keccak256(pqPublicKey)[12:]`. See
[JSON-RPC differences](../reference/json-rpc.md).

## What does not work, and why

```bash
bin/cast send --private-key 0x… 0xRecipientAddress --value 1ether --rpc-url http://127.0.0.1:8545
# Error: server returned an error response: error code -32000: transaction type not supported:
#   type 2 rejected, only post-quantum (type 16, ML-DSA-44) transactions are valid after the post-quantum fork
```

`cast send`, `forge create`, MetaMask and every other ECDSA signer produce
transaction types `0x00`–`0x04`, which Ksarovar rejects. This is the point of
the chain: no transaction can be authorised by a key that a quantum computer
could derive.

Next: [Accounts and keys](../concepts/accounts-and-keys.md).
