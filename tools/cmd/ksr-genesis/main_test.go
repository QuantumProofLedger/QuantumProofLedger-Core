package main

import (
	"bytes"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/params"

	"ksarovar.local/tools/internal/netcfg"
)

func inputs() (netcfg.Env, []netcfg.Allocation, netcfg.Accounts, []netcfg.Deposit) {
	env := netcfg.Env{
		"CHAIN_ID":                 "8897",
		"DEPOSIT_CONTRACT_ADDRESS": params.KsarovarChainConfig.DepositContractAddress.Hex(),
		"TOTAL_GENESIS_SUPPLY_KSR": "100000000",
		"GENESIS_GAS_LIMIT":        "60000000",
		"GENESIS_BASE_FEE_WEI":     "1000000000",
	}
	allocs := []netcfg.Allocation{{Account: "treasury", KSR: "REMAINDER"}, {Account: "dev", KSR: "10000"}}
	acc := netcfg.Accounts{"treasury": common.HexToAddress("0xaa"), "dev": common.HexToAddress("0xbb")}
	deps := make([]netcfg.Deposit, 4)
	for i := range deps {
		deps[i].Amount = 32_000_000_000
		deps[i].Pubkey = strings.Repeat("ab", netcfg.MLDSAPubkeyLength) // ML-DSA-44 (Phase 3b)
	}
	return env, allocs, acc, deps
}

func TestBuildGenesisSupplyAndRules(t *testing.T) {
	env, allocs, acc, deps := inputs()
	g, _, err := Build(env, allocs, acc, deps, 1_800_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.ValidateKsarovarGenesis(g); err != nil {
		t.Fatal(err)
	}
	dep := g.Alloc[params.KsarovarChainConfig.DepositContractAddress].Balance
	if dep.Cmp(netcfg.StakeWei(deps)) != 0 {
		t.Fatalf("deposit contract balance %v, want stake %v", dep, netcfg.StakeWei(deps))
	}
	// EL balances excluding the deposit contract + stake == total supply.
	sum := new(big.Int).Set(netcfg.StakeWei(deps))
	for addr, a := range g.Alloc {
		if a.Balance != nil && addr != params.KsarovarChainConfig.DepositContractAddress {
			sum.Add(sum, a.Balance)
		}
	}
	want := new(big.Int).Mul(big.NewInt(100_000_000), netcfg.WeiPerKSR)
	if sum.Cmp(want) != 0 {
		t.Fatalf("supply %v, want %v", sum, want)
	}
}

func TestBuildGenesisRejectsMismatches(t *testing.T) {
	env, allocs, acc, deps := inputs()
	env["CHAIN_ID"] = "8899"
	if _, _, err := Build(env, allocs, acc, deps, 1); err == nil || !strings.Contains(err.Error(), "chain ID") {
		t.Fatalf("expected chain ID error, got %v", err)
	}
	env, allocs, acc, deps = inputs()
	env["DEPOSIT_CONTRACT_ADDRESS"] = "0x0000000000000000000000000000000000000001"
	if _, _, err := Build(env, allocs, acc, deps, 1); err == nil || !strings.Contains(err.Error(), "DEPOSIT_CONTRACT_ADDRESS") {
		t.Fatalf("expected deposit address error, got %v", err)
	}
	env, allocs, acc, _ = inputs()
	if _, _, err := Build(env, allocs, acc, nil, 1); err == nil {
		t.Fatal("expected error without validators")
	}
	env, allocs, acc, deps = inputs()
	if _, _, err := Build(env, allocs, acc, deps, 0); err == nil {
		t.Fatal("expected error without timestamp")
	}
	env, allocs, _, deps = inputs()
	acc = netcfg.Accounts{"treasury": params.BeaconRootsAddress, "dev": common.HexToAddress("0xbb")}
	if _, _, err := Build(env, allocs, acc, deps, 1); err == nil || !strings.Contains(err.Error(), "system contract") {
		t.Fatalf("expected system contract collision error, got %v", err)
	}
}

// The deposit contract follows the validators' key type (Phase 3b).
func TestBuildGenesisDepositContractFollowsKeys(t *testing.T) {
	env, allocs, acc, deps := inputs()
	addr := params.KsarovarChainConfig.DepositContractAddress
	g, _, err := Build(env, allocs, acc, deps, 1_800_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(g.Alloc[addr].Code, core.KsarovarPQDepositContractCode) {
		t.Fatal("ML-DSA-44 validators did not get the ML-DSA-44 deposit contract")
	}
	for i := range deps {
		deps[i].Pubkey = strings.Repeat("ab", netcfg.BLSPubkeyLength)
	}
	if g, _, err = Build(env, allocs, acc, deps, 1_800_000_000); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(g.Alloc[addr].Code, core.KsarovarDepositContractCode) {
		t.Fatal("BLS validators did not get Ethereum's deposit contract")
	}
	deps[1].Pubkey = strings.Repeat("ab", netcfg.MLDSAPubkeyLength)
	if _, _, err = Build(env, allocs, acc, deps, 1_800_000_000); err == nil || !strings.Contains(err.Error(), "cannot share a network") {
		t.Fatalf("mixed key types: got %v", err)
	}
}

func TestBuildGenesisPQBlobTime(t *testing.T) {
	const ts = 1_800_000_000
	for _, tc := range []struct {
		value string
		want  *uint64
		err   bool
	}{
		{"", nil, false},
		{"genesis", ptr(ts), false},
		{"genesis+384", ptr(ts + 384), false},
		{"1800000000", nil, true},
		{"genesis-5", nil, true},
		{"genesis+x", nil, true},
	} {
		env, allocs, acc, deps := inputs()
		env["PQ_BLOB_TIME"] = tc.value
		g, _, err := Build(env, allocs, acc, deps, ts)
		if tc.err {
			if err == nil {
				t.Errorf("PQ_BLOB_TIME=%q: no error", tc.value)
			}
			continue
		}
		if err != nil {
			t.Fatalf("PQ_BLOB_TIME=%q: %v", tc.value, err)
		}
		got := g.Config.PQBlobTime
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("PQ_BLOB_TIME=%q: pqBlobTime %v, want %v", tc.value, got, tc.want)
		}
	}
	if params.KsarovarChainConfig.PQBlobTime != nil {
		t.Fatal("Build changed the binary's own chain config")
	}
}

func ptr(v uint64) *uint64 { return &v }
