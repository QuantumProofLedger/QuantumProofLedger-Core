// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package params

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func ksarovarCopy() *ChainConfig {
	c := *KsarovarChainConfig
	bs := *KsarovarChainConfig.BlobScheduleConfig
	c.BlobScheduleConfig = &bs
	return &c
}

func TestKsarovarChainConfigBasics(t *testing.T) {
	c := KsarovarChainConfig
	if c.ChainID.Uint64() != 8897 {
		t.Fatalf("chain ID = %v, want 8897", c.ChainID)
	}
	if NetworkNames[c.ChainID.String()] != "ksarovar" {
		t.Fatalf("network name not registered")
	}
	if err := c.CheckConfigForkOrder(); err != nil {
		t.Fatalf("fork order: %v", err)
	}
	if c.TerminalTotalDifficulty == nil || c.TerminalTotalDifficulty.Sign() != 0 {
		t.Fatal("ksarovar must be merged at genesis (TTD 0)")
	}
	if c.Clique != nil || c.Ethash != nil {
		t.Fatal("ksarovar must not configure clique or ethash")
	}
	if c.DepositContractAddress == (common.Address{}) {
		t.Fatal("deposit contract address required for EIP-6110")
	}
	// Every fork up to and including Osaka is active at genesis.
	rules := c.Rules(big.NewInt(0), true, 0)
	if !rules.IsMerge || !rules.IsShanghai || !rules.IsCancun || !rules.IsPrague || !rules.IsOsaka {
		t.Fatalf("expected all forks through Osaka active at genesis: %+v", rules)
	}
	if rules.IsAmsterdam {
		t.Fatal("Amsterdam must not be scheduled until it is live on Ethereum mainnet")
	}
	// The Ksarovar chain must not collide with the Ethereum networks.
	for _, other := range []*ChainConfig{MainnetChainConfig, SepoliaChainConfig, HoodiChainConfig} {
		if other.ChainID.Cmp(c.ChainID) == 0 {
			t.Fatalf("chain ID collides with %v", other.ChainID)
		}
	}
}

func TestValidateKsarovarChainConfig(t *testing.T) {
	if err := ValidateKsarovarChainConfig(ksarovarCopy()); err != nil {
		t.Fatalf("built-in config rejected: %v", err)
	}
	one := uint64(1)
	cases := []struct {
		name   string
		mutate func(c *ChainConfig)
		errSub string
	}{
		{"chain id", func(c *ChainConfig) { c.ChainID = big.NewInt(1) }, "chain ID"},
		{"clique", func(c *ChainConfig) { c.Clique = &CliqueConfig{Period: 5, Epoch: 30000} }, "clique"},
		{"ethash", func(c *ChainConfig) { c.Ethash = new(EthashConfig) }, "ethash"},
		{"ttd", func(c *ChainConfig) { c.TerminalTotalDifficulty = big.NewInt(100) }, "terminalTotalDifficulty"},
		{"deposit", func(c *ChainConfig) { c.DepositContractAddress = common.HexToAddress("0x01") }, "depositContractAddress"},
		{"london", func(c *ChainConfig) { c.LondonBlock = big.NewInt(5) }, "londonBlock"},
		{"osaka", func(c *ChainConfig) { c.OsakaTime = &one }, "osakaTime"},
		{"amsterdam", func(c *ChainConfig) { c.AmsterdamTime = &one }, "amsterdamTime"},
		{"post-quantum later", func(c *ChainConfig) { c.PostQuantumTime = &one }, "postQuantumTime"},
		{"post-quantum unset", func(c *ChainConfig) { c.PostQuantumTime = nil }, "postQuantumTime"},
		{"blobs", func(c *ChainConfig) { c.BlobScheduleConfig.Prague = &BlobConfig{Target: 1, Max: 2, UpdateFraction: 3} }, "blobSchedule"},
	}
	for _, tc := range cases {
		c := ksarovarCopy()
		tc.mutate(c)
		err := ValidateKsarovarChainConfig(c)
		if err == nil || !strings.Contains(err.Error(), tc.errSub) {
			t.Errorf("%s: got err %v, want containing %q", tc.name, err, tc.errSub)
		}
	}
}

func TestKsarovarPostQuantumFromGenesis(t *testing.T) {
	c := KsarovarChainConfig
	if c.PostQuantumTime == nil || *c.PostQuantumTime != 0 {
		t.Fatalf("postQuantumTime = %s, want 0 (post-quantum from genesis)", fmtUint64Ptr(c.PostQuantumTime))
	}
	if !c.Rules(big.NewInt(0), true, 0).IsPostQuantum {
		t.Fatal("post-quantum rules not active at genesis")
	}
	// The rule needs the merge (it is a post-merge, timestamp-based fork).
	if c.Rules(big.NewInt(0), false, 0).IsPostQuantum {
		t.Fatal("post-quantum rules active without the merge")
	}
	// Upstream networks are unaffected.
	for _, other := range []*ChainConfig{MainnetChainConfig, SepoliaChainConfig, HoodiChainConfig, MergedTestChainConfig} {
		if other.PostQuantumTime != nil || other.Rules(big.NewInt(0), true, ^uint64(0)).IsPostQuantum {
			t.Fatalf("post-quantum fork leaked into chain %v", other.ChainID)
		}
	}
	if !strings.Contains(c.Description(), "Post-quantum") || !strings.Contains(c.String(), "PostQuantumTime: 0") {
		t.Fatal("post-quantum fork missing from the config description")
	}
}

func TestKsarovarPostQuantumCompatibility(t *testing.T) {
	stored := ksarovarCopy()
	// Removing or moving the fork after the head passed it must be refused.
	for name, mutate := range map[string]func(*ChainConfig){
		"removed": func(c *ChainConfig) { c.PostQuantumTime = nil },
		"moved":   func(c *ChainConfig) { v := uint64(500); c.PostQuantumTime = &v },
	} {
		newcfg := ksarovarCopy()
		mutate(newcfg)
		err := stored.CheckCompatible(newcfg, 100, 1000)
		if err == nil || !strings.Contains(err.What, "Post-quantum") {
			t.Errorf("%s: got %v, want a post-quantum compatibility error", name, err)
		}
	}
	if err := stored.CheckCompatible(ksarovarCopy(), 100, 1000); err != nil {
		t.Fatalf("identical config incompatible: %v", err)
	}
}
