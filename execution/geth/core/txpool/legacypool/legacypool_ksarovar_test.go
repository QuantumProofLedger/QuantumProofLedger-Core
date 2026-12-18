// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package legacypool

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
)

// TestLegacyPoolPostQuantum runs post-quantum and secp256k1 transactions
// through a real legacy pool on a chain that is post-quantum from genesis.
func TestLegacyPoolPostQuantum(t *testing.T) {
	zero := uint64(0)
	cfg := *params.MergedTestChainConfig
	cfg.ChainID = big.NewInt(8897)
	cfg.PostQuantumTime = &zero

	pool, ecKey := setupPoolWithConfig(&cfg)
	defer pool.Close()

	if !pool.Filter(types.NewTx(&types.PQTx{})) {
		t.Fatal("legacy pool does not claim post-quantum transactions")
	}
	key, _ := pqsig.GenerateKey()
	testAddBalance(pool, key.Address(), new(big.Int).Mul(big.NewInt(10), big.NewInt(params.Ether)))

	signer := types.LatestSigner(&cfg)
	to := common.Address{0xaa}
	for nonce := uint64(0); nonce < 3; nonce++ {
		tx, err := types.SignNewPQTx(key, signer, &types.PQTx{
			ChainID: cfg.ChainID, Nonce: nonce, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(1_000_000_000),
			Gas: params.TxGas + params.PQTxAuthGas, To: &to, Value: big.NewInt(1),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.addRemoteSync(tx); err != nil {
			t.Fatalf("nonce %d rejected: %v", nonce, err)
		}
	}
	pending, queued := pool.Stats()
	if pending != 3 || queued != 0 {
		t.Fatalf("pending %d queued %d, want 3/0", pending, queued)
	}
	if txs, _ := pool.Pending(txpool.PendingFilter{}); len(txs[key.Address()]) != 3 {
		t.Fatalf("sender has %d pending transactions", len(txs[key.Address()]))
	}
	// A secp256k1 transaction is refused.
	ecTx := types.MustSignNewTx(ecKey, types.NewPragueSigner(cfg.ChainID), &types.DynamicFeeTx{
		ChainID: cfg.ChainID, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(1_000_000_000), Gas: 21000, To: &to, Value: big.NewInt(1),
	})
	testAddBalance(pool, common.Address{}, big.NewInt(0))
	if err := pool.addRemoteSync(ecTx); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Fatalf("secp256k1 transaction: got %v", err)
	}
	if err := validatePoolInternals(pool); err != nil {
		t.Fatal(err)
	}
}
