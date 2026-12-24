# Ksarovar token economics: current configuration and open decisions

Everything marked **PROPOSAL** is a placeholder for the devnet and needs
explicit approval before any public network. Nothing here is an approved
economic policy.

## 1. Native currency

| | |
|---|---|
| Name / symbol | Ksarovar / KSR |
| Decimals | 18 (fixed by the EVM: 1 KSR = 10^18 wei; 1 gwei = 10^9 wei) |
| Used for | transaction fees, validator stake, validator rewards |

## 2. Genesis supply: 100,000,000 KSR (PROPOSAL)

The definition is enforced by `ksr-check`:

```
genesis supply = Σ EL balances (excluding the deposit contract) + Σ CL validator balances
deposit contract balance = Σ genesis validator stake   (locked, as on Ethereum)
```

Current devnet allocation (`configs/network/allocations.json`, **PLACEHOLDER**):

| Account | KSR | Purpose |
|---|---|---|
| treasury | 99,983,952 (remainder) | undistributed |
| node1..node4 | 1,000 each | operator: fee recipient, withdrawal address, gas |
| dev | 10,000 | developer testing |
| 64 genesis validators | 2,048 (64 × 32) | stake, held by the consensus layer |
| **Total** | **100,000,000** | verified exactly to the wei |

To change the distribution, edit `allocations.json`; one entry can use
`REMAINDER`, so the total always stays exact.

## 3. Transaction fees (Ethereum EIP-1559, unchanged)

* **Base fee:** set by the protocol and adjusted ±12.5% per block toward 50% gas usage. It is **burned**, which makes it deflationary. Initial base fee is 1 gwei; on an empty chain it falls toward its floor of 7 wei.
* **Priority fee (tip):** goes to the block proposer's fee recipient (each node's operator address). Nodes accept tips ≥ 1 wei (`--miner.gasprice 1`).
* Gas limit: 60M at genesis. Validators can vote it up or down by up to 1/1024 per block.
* **Post-quantum signatures:** every transaction pays a fixed 71,712 gas on top of its normal cost for its ML-DSA-44 signature and public key, so a plain transfer costs 92,712 gas instead of 21,000 (and at most ~647 transfers fit in a 60M block). This surcharge is ordinary gas: base fee burned, tip to the proposer. See [POST-QUANTUM.md](POST-QUANTUM.md) §5.
* Blobs: Prague parameters (target 6, max 9), and blob fees are burned. Only post-quantum blob transactions (type `0x11`) can carry blobs, and only on networks that turn them on (`PQ_BLOB_TIME`, POST-QUANTUM.md §15); Ethereum's type 3 is an ECDSA-signed format and is refused. The default network has no blobs.

Possible changes, each a protocol modification needing approval, a fork
change and tests: redirect the burned base fee to a treasury, or set a different
minimum base fee.

## 4. Staking (Ethereum mainnet preset)

| Parameter | Value | Configurable? |
|---|---|---|
| Minimum to activate a validator | 32 KSR (`MIN_ACTIVATION_BALANCE`) | **Preset constant:** changing it requires custom-built CL clients |
| Maximum effective balance | 32 KSR for 0x01 credentials; up to 2,048 KSR for 0x02 compounding | preset constant |
| Ejection balance | 16 KSR | runtime config (`EJECTION_BALANCE`) |
| Activation/exit churn | `MIN_PER_EPOCH_CHURN_LIMIT_ELECTRA`, `MAX_PER_EPOCH_ACTIVATION_EXIT_CHURN_LIMIT` | runtime config |
| Withdrawal delay after exit | 256 epochs (~27 h) | runtime config (`MIN_VALIDATOR_WITHDRAWABILITY_DELAY`) |
| Minimum time before exit | 256 epochs (`SHARD_COMMITTEE_PERIOD`) | runtime config |

**Decision needed:** keep the 32 KSR minimum, or fork the consensus client. The
value only matters relative to the KSR price and the desired validator count.

## 5. Rewards and issuance

Rewards follow the Altair formulas of the mainnet preset: `BASE_REWARD_FACTOR = 64`.
Per-validator yield falls with the square root of total stake, so annual
issuance ≈ 2.6 × 64 × √(total staked KSR). For example, about 7.5k KSR/year at
2,048 KSR staked, and about 166k KSR/year at 1M KSR staked. **Rewards are newly
minted.** The genesis supply is therefore not a cap. Net supply change =
issuance − burned fees.

Rewards accrue to validator balances on the consensus layer. With 0x01
credentials, any balance above 32 KSR is automatically withdrawn to the
withdrawal address (the node operator account), arriving on the execution
layer as EIP-4895 withdrawals.

`BASE_REWARD_FACTOR`, the proposer/attester/sync weights and the inactivity
penalty quotient are **preset constants**. Different rewards mean forking the
CL client. **Decision needed:** accept Ethereum's issuance curve, or design a
custom one, which is a major change requiring a CL client fork and audit.

## 6. Penalties

| Event | Consequence |
|---|---|
| Missed attestation | Loses roughly what it would have earned (observed on the devnet, see TEST-REPORT.md) |
| Prolonged non-finality (> 4 epochs) | Inactivity leak: offline validators lose stake quadratically until the online validators hold ≥ 2/3 |
| Equivocation (double proposal or vote) | Slashing: immediate penalty (1/4096 of effective balance in Electra), forced exit, and a correlation penalty proportional to how many others were slashed in the same window |
| Balance below 16 KSR | Ejected (exited) |

## 7. Open decisions (all required before a public launch)

1. Chain ID 8897 (or another unregistered ID) and registration in ethereum-lists/chains.
2. The real genesis distribution (team, treasury, ecosystem, investors, vesting) to replace the placeholder.
3. The staking minimum and whether to accept the preset reward and penalty curve.
4. Fee policy: burn the base fee (current) or redirect it.
5. The initial validator set and who operates it; a permissionless or gated deposit contract.
