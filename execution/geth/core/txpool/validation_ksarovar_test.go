// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package txpool

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
)

func TestValidateTransactionPostQuantum(t *testing.T) {
	zero := uint64(0)
	pqCfg := *params.MergedTestChainConfig
	pqCfg.ChainID = big.NewInt(8897)
	pqCfg.PostQuantumTime = &zero
	classicCfg := pqCfg
	classicCfg.PostQuantumTime = nil

	head := &types.Header{Number: big.NewInt(1), Difficulty: common.Big0, Time: 12, GasLimit: 60_000_000, BaseFee: big.NewInt(params.InitialBaseFee)}
	opts := func(cfg *params.ChainConfig) *ValidationOptions {
		return &ValidationOptions{
			Config:  cfg,
			Accept:  1<<types.LegacyTxType | 1<<types.AccessListTxType | 1<<types.DynamicFeeTxType | 1<<types.SetCodeTxType | 1<<types.PQTxType,
			MaxSize: 128 * 1024,
			MinTip:  big.NewInt(1),
		}
	}
	key, _ := pqsig.GenerateKey()
	ecKey, _ := crypto.GenerateKey()
	to := common.Address{0xaa}
	fee := big.NewInt(params.InitialBaseFee * 2)
	pqSigner := types.LatestSigner(&pqCfg)

	pqTx := func(gas uint64) *types.Transaction {
		tx, err := types.SignNewPQTx(key, pqSigner, &types.PQTx{ChainID: pqCfg.ChainID, GasTipCap: big.NewInt(1), GasFeeCap: fee, Gas: gas, To: &to, Value: big.NewInt(1)})
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	ecTx := types.MustSignNewTx(ecKey, types.LatestSigner(&classicCfg), &types.DynamicFeeTx{ChainID: pqCfg.ChainID, GasTipCap: big.NewInt(1), GasFeeCap: fee, Gas: 21000, To: &to, Value: big.NewInt(1)})
	legacyTx := types.MustSignNewTx(ecKey, types.LatestSigner(&classicCfg), &types.LegacyTx{GasPrice: fee, Gas: 21000, To: &to, Value: big.NewInt(1)})

	good := pqTx(params.TxGas + params.PQTxAuthGas)
	tampered := types.NewTx(&types.PQTx{ChainID: pqCfg.ChainID, GasTipCap: big.NewInt(1), GasFeeCap: fee, Gas: 100_000, To: &to, Value: big.NewInt(2), PublicKey: good.PQPublicKey(), Signature: good.PQSignature()})

	cases := []struct {
		name   string
		cfg    *params.ChainConfig
		tx     *types.Transaction
		signer types.Signer
		want   error
	}{
		{"pq tx after fork", &pqCfg, good, pqSigner, nil},
		{"pq tx with 21000 gas", &pqCfg, pqTx(21000), pqSigner, core.ErrIntrinsicGas},
		{"pq tx one gas short", &pqCfg, pqTx(params.TxGas + params.PQTxAuthGas - 1), pqSigner, core.ErrIntrinsicGas},
		{"tampered pq tx", &pqCfg, tampered, pqSigner, ErrInvalidSender},
		{"dynamic fee tx after fork", &pqCfg, ecTx, pqSigner, core.ErrTxTypeNotSupported},
		{"legacy tx after fork", &pqCfg, legacyTx, pqSigner, core.ErrTxTypeNotSupported},
		{"pq tx without fork", &classicCfg, good, types.LatestSigner(&classicCfg), core.ErrTxTypeNotSupported},
		{"dynamic fee tx without fork", &classicCfg, ecTx, types.LatestSigner(&classicCfg), nil},
	}
	for _, tc := range cases {
		err := ValidateTransaction(tc.tx, head, tc.signer, opts(tc.cfg))
		if tc.want == nil && err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	// The blob pool never takes post-quantum transactions.
	blobOpts := opts(&pqCfg)
	blobOpts.Accept = 1 << types.BlobTxType
	if err := ValidateTransaction(good, head, pqSigner, blobOpts); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Errorf("blob pool: got %v", err)
	}
}
