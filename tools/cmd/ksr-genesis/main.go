// Command ksr-genesis builds the Ksarovar execution-layer genesis.json.
//
// Chain rules come from the ksarovar binary itself (params.KsarovarChainConfig);
// supply, gas and allocation parameters come from configs/network. The genesis
// stake of the validators (from deposit_data.json) is credited to the deposit
// contract, so that
//
//	sum(EL balances excluding deposit contract) + sum(CL validator balances) == TOTAL_GENESIS_SUPPLY
//	balance(deposit contract) == sum(CL validator balances at genesis)
//
// which is the same accounting Ethereum uses (deposited stake stays locked in
// the deposit contract while the consensus layer tracks it).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"

	"ksarovar.local/tools/internal/netcfg"
)

func main() {
	var (
		envPath   = flag.String("env", "configs/network/values.env", "network values file")
		allocPath = flag.String("allocations", "configs/network/allocations.json", "allocation policy")
		accPath   = flag.String("accounts", "secrets/accounts.json", "account name -> address map")
		depPath   = flag.String("deposits", "", "genesis validators' deposit_data.json (list)")
		timestamp = flag.Uint64("timestamp", 0, "genesis timestamp (unix seconds); must equal the CL genesis time")
		out       = flag.String("out", "configs/generated/el/genesis.json", "output path")
	)
	flag.Parse()
	if err := run(*envPath, *allocPath, *accPath, *depPath, *timestamp, *out); err != nil {
		fmt.Fprintln(os.Stderr, "ksr-genesis:", err)
		os.Exit(1)
	}
}

// Build constructs the genesis from already-loaded inputs (shared with tests).
func Build(env netcfg.Env, allocs []netcfg.Allocation, accounts netcfg.Accounts, deps []netcfg.Deposit, timestamp uint64) (*core.Genesis, []netcfg.ResolvedAllocation, error) {
	cfg := params.KsarovarChainConfig
	chainID, err := env.Uint("CHAIN_ID")
	if err != nil {
		return nil, nil, err
	}
	if chainID != cfg.ChainID.Uint64() {
		return nil, nil, fmt.Errorf("values.env CHAIN_ID=%d but the ksarovar binary is built for chain ID %v (edit params/chainspecs/ksarovar.json and rebuild to change it)", chainID, cfg.ChainID)
	}
	dep, err := env.Get("DEPOSIT_CONTRACT_ADDRESS")
	if err != nil {
		return nil, nil, err
	}
	if !strings.EqualFold(common.HexToAddress(dep).Hex(), cfg.DepositContractAddress.Hex()) {
		return nil, nil, fmt.Errorf("values.env DEPOSIT_CONTRACT_ADDRESS=%s but the binary uses %s", dep, cfg.DepositContractAddress)
	}
	totalKSR, err := env.Big("TOTAL_GENESIS_SUPPLY_KSR")
	if err != nil {
		return nil, nil, err
	}
	gasLimit, err := env.Uint("GENESIS_GAS_LIMIT")
	if err != nil {
		return nil, nil, err
	}
	baseFee, err := env.Big("GENESIS_BASE_FEE_WEI")
	if err != nil {
		return nil, nil, err
	}
	if timestamp == 0 {
		return nil, nil, fmt.Errorf("genesis timestamp is required")
	}
	if len(deps) == 0 {
		return nil, nil, fmt.Errorf("no genesis validators (deposit data is empty)")
	}
	totalWei := new(big.Int).Mul(totalKSR, netcfg.WeiPerKSR)
	stakeWei := netcfg.StakeWei(deps)
	resolved, err := netcfg.ResolveAllocations(allocs, accounts, totalWei, stakeWei)
	if err != nil {
		return nil, nil, err
	}
	alloc := core.SystemContractAllocs()
	// The deposit contract matches the validators' keys: Ethereum's for BLS,
	// contracts/src/KsarovarDepositContract.sol for ML-DSA-44 (Phase 3b).
	keyLen, err := netcfg.PubkeyLength(deps)
	if err != nil {
		return nil, nil, err
	}
	if keyLen == netcfg.MLDSAPubkeyLength {
		alloc[cfg.DepositContractAddress] = core.KsarovarPQDepositContractAlloc(stakeWei)
	} else {
		alloc[cfg.DepositContractAddress] = core.KsarovarDepositContractAlloc(stakeWei)
	}
	for _, r := range resolved {
		if _, clash := alloc[r.Address]; clash {
			return nil, nil, fmt.Errorf("account %q collides with a system contract", r.Name)
		}
		alloc[r.Address] = types.Account{Balance: r.Wei}
	}
	pqBlobTime, err := env.PQBlobTime(timestamp)
	if err != nil {
		return nil, nil, err
	}
	if pqBlobTime != nil {
		c := *cfg // never modify the binary's own chain config
		c.PQBlobTime = pqBlobTime
		cfg = &c
	}
	g := &core.Genesis{
		Config:     cfg,
		Nonce:      0,
		Timestamp:  timestamp,
		ExtraData:  []byte("ksarovar"),
		GasLimit:   gasLimit,
		Difficulty: big.NewInt(0),
		BaseFee:    baseFee,
		Alloc:      alloc,
	}
	if err := core.ValidateKsarovarGenesis(g); err != nil {
		return nil, nil, err
	}
	return g, resolved, nil
}

func run(envPath, allocPath, accPath, depPath string, timestamp uint64, out string) error {
	env, err := netcfg.LoadEnv(envPath)
	if err != nil {
		return err
	}
	allocs, err := netcfg.LoadAllocations(allocPath)
	if err != nil {
		return err
	}
	accounts, err := netcfg.LoadAccounts(accPath)
	if err != nil {
		return err
	}
	if depPath == "" {
		return fmt.Errorf("-deposits is required")
	}
	deps, err := netcfg.LoadDeposits(depPath)
	if err != nil {
		return err
	}
	g, resolved, err := Build(env, allocs, accounts, deps, timestamp)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("genesis written:   %s\n", out)
	fmt.Printf("genesis hash:      %s\n", g.ToBlock().Hash().Hex())
	fmt.Printf("chain id:          %v\n", g.Config.ChainID)
	fmt.Printf("timestamp:         %d\n", g.Timestamp)
	fmt.Printf("validator stake:   %s KSR (%d validators, locked in deposit contract)\n", netcfg.FormatKSR(netcfg.StakeWei(deps)), len(deps))
	for _, r := range resolved {
		fmt.Printf("alloc %-10s %s  %s KSR\n", r.Name, r.Address.Hex(), netcfg.FormatKSR(r.Wei))
	}
	return nil
}
