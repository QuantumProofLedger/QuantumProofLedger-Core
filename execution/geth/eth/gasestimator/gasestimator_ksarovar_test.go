// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package gasestimator

import (
	"context"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// TestEstimatePlainTransferPostQuantum checks that a plain transfer on a
// post-quantum chain is estimated exactly (21000 + PQTxAuthGas), as it is
// exactly 21000 on a classic chain.
func TestEstimatePlainTransferPostQuantum(t *testing.T) {
	zero := uint64(0)
	pq := *params.MergedTestChainConfig
	pq.PostQuantumTime = &zero

	from, to := common.Address{0x01}, common.Address{0x02}
	for _, tc := range []struct {
		name   string
		config *params.ChainConfig
		want   uint64
	}{
		{"classic", params.MergedTestChainConfig, params.TxGas},
		{"post-quantum", &pq, params.TxGas + params.PQTxAuthGas},
	} {
		gspec := &core.Genesis{
			Config:     tc.config,
			Difficulty: common.Big0, // proof-of-stake from genesis, as Ksarovar
			BaseFee:    big.NewInt(params.InitialBaseFee),
			Alloc:      types.GenesisAlloc{from: {Balance: big.NewInt(params.Ether)}},
		}
		chain, err := core.NewBlockChain(rawdb.NewMemoryDatabase(), gspec, beacon.New(ethash.NewFaker()), core.DefaultConfig().WithStateScheme(rawdb.HashScheme))
		if err != nil {
			t.Fatal(err)
		}
		statedb, _ := chain.State()
		opts := &Options{Config: tc.config, Chain: chain, Header: chain.CurrentHeader(), State: statedb, ErrorRatio: 0.015}
		call := &core.Message{From: from, To: &to, Value: uint256.NewInt(1), GasPrice: new(uint256.Int), GasFeeCap: new(uint256.Int), GasTipCap: new(uint256.Int)}
		got, _, err := Estimate(context.Background(), call, opts, 30_000_000)
		chain.Stop()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s: estimate %d, want %d", tc.name, got, tc.want)
		}
	}
}
