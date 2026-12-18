---
id: sign-in
title: Sign-in with Ksarovar
description: Authenticate users with post-quantum message signatures - request, verify on a server, verify in a contract.
---

# Sign-in with Ksarovar

On Ethereum, "Sign-In with Ethereum" uses `personal_sign` and `ecrecover`. On
Ksarovar the same flow uses **`ksr_signPersonalMessage`** and an ML-DSA-44
verification. Because a Ksarovar address is a hash of the public key, the
signature always comes **together with the public key**, and the verifier
checks both.

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser (dapp)
    participant W as Ksarovar Wallet
    participant S as Your server
    B->>S: GET /nonce
    S-->>B: nonce (random, single use)
    B->>W: ksr_signPersonalMessage(message with domain, nonce, expiry)
    W->>W: user approves
    W-->>B: {address, publicKey, signature, message, precompileInput}
    B->>S: POST /login {address, publicKey, signature, text}
    S->>S: rebuild message, check domain, nonce, expiry
    S->>S: verify ML-DSA-44 + keccak256(publicKey)[12:] == address
    S-->>B: session
```

## 1. Request the signature

```js
const [address] = await provider.request({ method: 'eth_requestAccounts' });

const { nonce } = await (await fetch('/nonce')).json();
const text = [
  'example.org wants you to sign in with your Ksarovar account:',
  address,
  '',
  `Nonce: ${nonce}`,
  `Issued At: ${new Date().toISOString()}`,
  `Expiration Time: ${new Date(Date.now() + 5 * 60_000).toISOString()}`,
  'Chain ID: 8897',
].join('\n');

const signed = await provider.request({ method: 'ksr_signPersonalMessage', params: [text, address] });

await fetch('/login', {
  method: 'POST',
  headers: { 'content-type': 'application/json' },
  body: JSON.stringify({ address, text, publicKey: signed.publicKey, signature: signed.signature }),
});
```

Always include your **domain**, a **single-use nonce** and an **expiry** in
the text, so a signature cannot be replayed on another site or later.

## 2. What exactly is signed

```text
bytes  = "\x19Ksarovar Signed Message:\n" ‖ decimal(len(message)) ‖ message
sig    = ML-DSA-44.Sign(seed, bytes, context = "")      // empty FIPS 204 context
valid  = ML-DSA-44.Verify(publicKey, bytes, sig, "") && keccak256(publicKey)[12:] == address
```

`message` is the UTF-8 encoding of the text (or the raw bytes, if the dapp
passed `0x…` hex). The length is the number of **bytes**, written in decimal.

## 3. Verify on your server

Verify on your server: do not trust a "valid" flag sent by the browser.
Choose one of these methods.

### a. Ask a node (any language)

The `0x12` precompile can be called directly with `eth_call`. Its input is
`publicKey ‖ signature ‖ bytes`, which the wallet also returns as
`precompileInput`. Rebuild it from the parts on the server:

```js
import { JsonRpcProvider, concat, getAddress, keccak256, toUtf8Bytes } from 'ethers';

const node = new JsonRpcProvider('http://127.0.0.1:8545', 8897);
const PREFIX = toUtf8Bytes('\x19Ksarovar Signed Message:\n');

export async function verifyLogin({ address, text, publicKey, signature }) {
  if (getAddress('0x' + keccak256(publicKey).slice(-40)) !== getAddress(address)) return false;
  const msg = toUtf8Bytes(text);
  const bytes = concat([PREFIX, toUtf8Bytes(String(msg.length)), msg]);
  const out = await node.call({ to: '0x0000000000000000000000000000000000000012', data: concat([publicKey, signature, bytes]) });
  return BigInt(out) === 1n;
}
```

The call never reverts: invalid input simply returns zero. Then check the
nonce, domain and expiry from `text` yourself.

### b. Verify locally in Go

Go 1.27+ has ML-DSA in the standard library (`crypto/mldsa`):

```go
import (
	"crypto/mldsa"
	"strconv"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func VerifyLogin(address common.Address, text string, publicKey, signature []byte) bool {
	if common.BytesToAddress(crypto.Keccak256(publicKey)[12:]) != address {
		return false
	}
	pk, err := mldsa.NewPublicKey(mldsa.MLDSA44(), publicKey)
	if err != nil {
		return false
	}
	msg := []byte(text)
	signed := append([]byte("\x19Ksarovar Signed Message:\n"+strconv.Itoa(len(msg))), msg...)
	return mldsa.Verify(pk, signed, signature, &mldsa.Options{Context: ""}) == nil
}
```

### c. Any FIPS 204 library

Any conformant ML-DSA-44 implementation works. Use the **pure** ML-DSA
variant (not HashML-DSA) with an **empty context string**, and check the
address separately.

### d. Through the wallet (client side only)

`ksr_verifyPersonalMessage [address, message, publicKey, signature]` returns
`true`/`false` without a key or an approval. It is handy for UI checks, but it
runs in the user's browser, so never rely on it for authentication.

## 4. Verify in a contract

Use the [`KsarovarSignatures`](../contracts/verify-signatures.md) library:

```solidity
require(
    KsarovarSignatures.isValidPersonalSignature(user, publicKey, signature, message),
    "bad signature"
);
```

## Security checklist

* The text contains your domain, a fresh nonce and an expiry, and the server
  checks all three.
* The server marks each nonce as used.
* The address is derived from the public key (`keccak256(publicKey)[12:]`),
  never taken on trust.
* The verification uses the **empty** context. Transaction signatures use
  `ksarovar/tx/v1`, so a login signature can never be turned into a
  transaction, and the reverse.
