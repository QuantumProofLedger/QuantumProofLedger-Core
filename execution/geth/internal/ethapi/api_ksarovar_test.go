// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package ethapi

import (
	"bytes"
	"encoding/json"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
)

func TestRPCTransactionPostQuantum(t *testing.T) {
	cfg := params.KsarovarChainConfig
	key, _ := pqsig.GenerateKey()
	to := common.Address{0xaa}
	tx, err := types.SignNewPQTx(key, types.LatestSigner(cfg), &types.PQTx{
		ChainID: cfg.ChainID, Nonce: 5, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(3_000_000_000),
		Gas: 92712, To: &to, Value: big.NewInt(7), AccessList: types.AccessList{},
	})
	if err != nil {
		t.Fatal(err)
	}
	baseFee := big.NewInt(1_000_000_000)
	rpcTx := newRPCTransaction(tx, common.Hash{1}, 10, 120, 0, baseFee, cfg)
	if rpcTx.From != key.Address() {
		t.Fatalf("from %x, want %x", rpcTx.From, key.Address())
	}
	if uint64(rpcTx.Type) != types.PQTxType || rpcTx.ChainID.ToInt().Cmp(cfg.ChainID) != 0 {
		t.Fatal("type or chain id wrong")
	}
	if !bytes.Equal(rpcTx.PublicKey, key.PublicKey()) || len(rpcTx.PQSignature) != pqsig.SignatureLength {
		t.Fatal("public key or signature missing")
	}
	// Mined: effective gas price = min(tip + baseFee, feeCap).
	if rpcTx.GasPrice.ToInt().Cmp(big.NewInt(1_000_000_001)) != 0 {
		t.Fatalf("gas price %v", rpcTx.GasPrice.ToInt())
	}
	js, _ := json.Marshal(rpcTx)
	var m map[string]any
	_ = json.Unmarshal(js, &m)
	for _, f := range []string{"pqPublicKey", "pqSignature", "maxFeePerGas", "maxPriorityFeePerGas", "accessList", "chainId"} {
		if _, ok := m[f]; !ok {
			t.Errorf("field %q missing from %s", f, js)
		}
	}
	// A plain "signature" field would be parsed as an ECDSA signature by
	// ethers.js (and rejected), so the ML-DSA fields carry a "pq" prefix.
	for _, f := range []string{"signature", "publicKey"} {
		if _, ok := m[f]; ok {
			t.Errorf("field %q must not be present (Ethereum libraries interpret it): %s", f, js)
		}
	}
	if _, ok := m["yParity"]; ok {
		t.Error("yParity must not be present for a post-quantum transaction")
	}
	// The JSON decodes back into the same transaction (as ethclient does).
	var back types.Transaction
	if err := json.Unmarshal(js, &back); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if back.Hash() != tx.Hash() {
		t.Fatal("hash differs after JSON round trip")
	}
}
