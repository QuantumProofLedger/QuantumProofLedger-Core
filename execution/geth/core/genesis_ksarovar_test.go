// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package core

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/triedb"
)

func validKsarovarGenesis() *Genesis {
	alloc := SystemContractAllocs()
	alloc[params.KsarovarChainConfig.DepositContractAddress] = KsarovarDepositContractAlloc(big.NewInt(0))
	alloc[common.HexToAddress("0x1000000000000000000000000000000000000001")] = types.Account{Balance: big.NewInt(1)}
	return &Genesis{
		Config:     params.KsarovarChainConfig,
		Timestamp:  1_800_000_000,
		GasLimit:   60_000_000,
		Difficulty: big.NewInt(0),
		BaseFee:    big.NewInt(params.InitialBaseFee),
		Alloc:      alloc,
	}
}

// The empty-tree storage must equal what the deposit contract constructor writes
// (values cross-checked with the mainnet deposit contract / consensus specs).
func TestKsarovarDepositContractStorage(t *testing.T) {
	s := KsarovarDepositContractStorage()
	if len(s) != 31 {
		t.Fatalf("got %d storage slots, want 31", len(s))
	}
	known := map[common.Hash]common.Hash{
		common.HexToHash("0x22"): common.HexToHash("0xf5a5fd42d16a20302798ef6ed309979b43003d2320d9f0e8ea9831a92759fb4b"),
		common.HexToHash("0x23"): common.HexToHash("0xdb56114e00fdd4c1f85c892bf35ac9a89289aaecb1ebd0a96cde606a748b5d71"),
		common.HexToHash("0x40"): common.HexToHash("0x985e929f70af28d0bdd1a90a808f977f597c7c778c489e98d3bd8910d31ac0f7"),
	}
	for k, v := range known {
		if s[k] != v {
			t.Errorf("slot %v = %v, want %v", k, s[k], v)
		}
	}
	if _, ok := s[common.HexToHash("0x21")]; ok {
		t.Error("zero_hashes[0] must not be stored")
	}
}

func TestKsarovarDepositContractCode(t *testing.T) {
	// keccak256 of the runtime code deployed at 0x00000000219ab540356cBB839Cbe05303d7705Fa on Ethereum mainnet.
	want := common.HexToHash("0x6c029a231254fadb724d63be769f75eedd66362df034a3e663252b49d062a666")
	if got := crypto.Keccak256Hash(KsarovarDepositContractCode); got != want {
		t.Fatalf("deposit contract code hash %v, want %v", got, want)
	}
}

func TestValidateKsarovarGenesis(t *testing.T) {
	if err := ValidateKsarovarGenesis(validKsarovarGenesis()); err != nil {
		t.Fatalf("valid genesis rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(g *Genesis)
		errSub string
	}{
		{"difficulty", func(g *Genesis) { g.Difficulty = big.NewInt(1) }, "difficulty"},
		{"basefee", func(g *Genesis) { g.BaseFee = nil }, "baseFeePerGas"},
		{"beacon roots", func(g *Genesis) { delete(g.Alloc, params.BeaconRootsAddress) }, "system contract"},
		{"history", func(g *Genesis) {
			a := g.Alloc[params.HistoryStorageAddress]
			a.Code = []byte{0x00}
			g.Alloc[params.HistoryStorageAddress] = a
		}, "unexpected code"},
		{"deposit missing", func(g *Genesis) { delete(g.Alloc, params.KsarovarChainConfig.DepositContractAddress) }, "deposit contract"},
		{"deposit storage", func(g *Genesis) {
			a := g.Alloc[params.KsarovarChainConfig.DepositContractAddress]
			a.Storage = map[common.Hash]common.Hash{}
			g.Alloc[params.KsarovarChainConfig.DepositContractAddress] = a
		}, "storage slot"},
		{"chain rules", func(g *Genesis) {
			c := *params.KsarovarChainConfig
			c.Clique = &params.CliqueConfig{Period: 1}
			g.Config = &c
		}, "clique"},
	}
	for _, tc := range cases {
		g := validKsarovarGenesis()
		tc.mutate(g)
		err := ValidateKsarovarGenesis(g)
		if err == nil || !strings.Contains(err.Error(), tc.errSub) {
			t.Errorf("%s: got %v, want error containing %q", tc.name, err, tc.errSub)
		}
	}
}

// A valid Ksarovar genesis must commit cleanly and produce a PoS genesis block.
func TestKsarovarGenesisCommit(t *testing.T) {
	db := rawdb.NewMemoryDatabase()
	tdb := triedb.NewDatabase(db, triedb.HashDefaults)
	cfg, hash, _, err := SetupGenesisBlock(db, tdb, validKsarovarGenesis())
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if !params.IsKsarovar(cfg) {
		t.Fatal("stored config is not Ksarovar")
	}
	block := rawdb.ReadBlock(db, hash, 0)
	if block == nil || block.Difficulty().Sign() != 0 || block.BaseFee() == nil {
		t.Fatal("genesis block must be a post-merge block with a base fee")
	}
	if block.Header().RequestsHash == nil || block.Header().ParentBeaconRoot == nil || block.Header().WithdrawalsHash == nil {
		t.Fatal("genesis header must carry Shanghai/Cancun/Prague fields")
	}
}

// With an empty database and no genesis, Ksarovar refuses to fall back to mainnet.
func TestKsarovarNoMainnetFallback(t *testing.T) {
	db := rawdb.NewMemoryDatabase()
	tdb := triedb.NewDatabase(db, triedb.HashDefaults)
	_, _, _, err := SetupGenesisBlock(db, tdb, nil)
	if !errors.Is(err, ErrKsarovarNoGenesis) {
		t.Fatalf("got %v, want ErrKsarovarNoGenesis", err)
	}
	if rawdb.ReadCanonicalHash(db, 0) != (common.Hash{}) {
		t.Fatal("nothing must be written to the database")
	}
}
