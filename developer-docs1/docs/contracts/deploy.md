---
id: deploy
title: Deploy contracts
description: Compile with Foundry or Hardhat and deploy to Ksarovar with a post-quantum signed transaction.
---

# Deploy contracts

Contracts on Ksarovar are ordinary EVM contracts. **Compiling and testing do
not change.** Only the deployment transaction changes: it must be a type
`0x10` transaction signed with ML-DSA-44, so `forge create`,
`forge script --broadcast` and Hardhat's deploy tasks (which sign with ECDSA)
are replaced by one of these:

| From | Use |
|---|---|
| Terminal / CI | `ksr-wallet deploy` with a Foundry artifact or raw bytecode |
| Browser | ethers `ContractFactory` (or viem `deployContract`) through the Ksarovar Wallet |

## Foundry

```bash
cd contracts
forge build
forge test

cd ..
bin/ksr-wallet deploy --dev dev \
  --artifact contracts/out/KsarovarGuestbook.sol/KsarovarGuestbook.json
# tx 0x…  block 123  status 1  gas 512345  contract 0x…
```

`--artifact` takes a Foundry artifact (`out/<File>.sol/<Contract>.json`) and
uses its `bytecode.object`.

**Constructor arguments** are ABI-encoded and appended to the init code:

```bash
bin/ksr-wallet deploy --dev dev \
  --artifact contracts/out/MyToken.sol/MyToken.json \
  --args $(bin/cast abi-encode "constructor(string,string,uint256)" "My Token" "MTK" 1000000)
```

**Machine-readable output** for scripts:

```bash
ADDR=$(bin/ksr-wallet deploy --dev dev --artifact out/X.sol/X.json --json | jq -r .contractAddress)
```

The JSON contains `transactionHash`, `from`, `nonce`, `status`,
`blockNumber`, `blockHash`, `gasUsed`, `effectiveGasPrice`, `logs`, `size`
and `contractAddress`.

**Other accounts.** `--dev NAME` is for local test accounts. For a real key,
use an encrypted keystore:

```bash
bin/ksr-wallet deploy --keystore deployer.json --password-file deployer.pw \
  --rpc https://rpc.example --artifact out/X.sol/X.json
```

## Hardhat

Compile and test as usual (`npx hardhat compile`, `npx hardhat test` on the
in-process network). Hardhat artifacts store the bytecode as a plain string,
so pass it with `--bytecode`:

```bash
bin/ksr-wallet deploy --dev dev \
  --bytecode $(jq -r .bytecode artifacts/contracts/Lock.sol/Lock.json) \
  --args $(bin/cast abi-encode "constructor(uint256)" 1767225600)
```

## From the browser

```js
import { BrowserProvider, ContractFactory } from 'ethers';

const signer = await new BrowserProvider(window.ksarovar).getSigner();
const factory = new ContractFactory(abi, bytecode, signer);
const contract = await factory.deploy(...constructorArgs);   // approval window in the wallet
await contract.waitForDeployment();
console.log(await contract.getAddress());
```

## Check the deployment

Reading tools work unchanged:

```bash
bin/cast code 0xContract --rpc-url http://127.0.0.1:8545
bin/cast call 0xContract "count()(uint256)" --rpc-url http://127.0.0.1:8545
```

Call state-changing functions with `ksr-wallet send` and ABI-encoded data:

```bash
bin/ksr-wallet send --dev dev --to 0xContract \
  --data $(bin/cast calldata "sign(string)" "hello") --value 0.25ksr
```

## Gas

Deployment costs the normal EVM cost plus the
[71,712-gas post-quantum surcharge](../concepts/gas-and-fees.md), like every
transaction. `ksr-wallet` and the wallet estimate it automatically.

## Contract addresses

Contract addresses are derived exactly as on Ethereum:
`keccak256(rlp([sender, nonce]))[12:]` for `CREATE`, and the usual formula for
`CREATE2`. Deterministic deployment through a `CREATE2` factory works, but
the factory has to be deployed on Ksarovar first. Ethereum's pre-signed
"keyless" factory deployment transactions are ECDSA-signed and cannot be
replayed here.

## Solidity settings

Any `evmVersion` up to `osaka` is supported; the reference project uses
`prague`. See [Compatibility](../concepts/compatibility.md#solidity-compiler-settings).
