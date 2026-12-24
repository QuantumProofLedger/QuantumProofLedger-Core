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
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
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

// Phase 4a: a post-quantum blob transaction (type 0x11) shows its fees, blob
// fields and ML-DSA key and signature, as type 0x10 and type 3 do.
func TestRPCTransactionPQBlob(t *testing.T) {
	zero := uint64(0)
	cfg := *params.KsarovarChainConfig
	cfg.PQBlobTime = &zero
	key, _ := pqsig.GenerateKey()
	sc, err := types.NewPQBlobTxSidecar([]kzg4844.Blob{{0, 1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	signer := types.LatestSigner(&cfg)
	tx, err := types.SignPQBlobTx(types.NewTx(&types.PQBlobTx{
		ChainID: uint256.MustFromBig(cfg.ChainID), Nonce: 1, GasTipCap: uint256.NewInt(1),
		GasFeeCap: uint256.NewInt(3_000_000_000), Gas: 92712, To: common.Address{0xaa},
		Value: uint256.NewInt(0), BlobFeeCap: uint256.NewInt(7), BlobHashes: sc.BlobHashes(), Sidecar: sc,
	}), signer, key)
	if err != nil {
		t.Fatal(err)
	}
	rpcTx := newRPCTransaction(tx, common.Hash{1}, 10, 120, 0, big.NewInt(1_000_000_000), &cfg)
	if rpcTx.From != key.Address() || uint64(rpcTx.Type) != types.PQBlobTxType {
		t.Fatalf("from %x type %d", rpcTx.From, rpcTx.Type)
	}
	if !bytes.Equal(rpcTx.PublicKey, key.PublicKey()) || len(rpcTx.PQSignature) != pqsig.SignatureLength {
		t.Fatal("public key or signature missing")
	}
	if len(rpcTx.BlobVersionedHashes) != 1 || rpcTx.BlobVersionedHashes[0][0] != 0x11 || rpcTx.MaxFeePerBlobGas.ToInt().Int64() != 7 {
		t.Fatalf("blob fields %v %v", rpcTx.BlobVersionedHashes, rpcTx.MaxFeePerBlobGas)
	}
	if rpcTx.GasPrice.ToInt().Cmp(big.NewInt(1_000_000_001)) != 0 {
		t.Fatalf("gas price %v", rpcTx.GasPrice.ToInt())
	}
	js, _ := json.Marshal(rpcTx)
	var m map[string]any
	_ = json.Unmarshal(js, &m)
	for _, f := range []string{"pqPublicKey", "pqSignature", "maxFeePerGas", "maxPriorityFeePerGas", "maxFeePerBlobGas", "blobVersionedHashes", "accessList", "chainId"} {
		if _, ok := m[f]; !ok {
			t.Errorf("field %q missing from %s", f, js)
		}
	}
	for _, f := range []string{"signature", "publicKey", "yParity"} {
		if _, ok := m[f]; ok {
			t.Errorf("field %q must not be present: %s", f, js)
		}
	}
	// The RPC form carries no sidecar; it decodes back to the same hash.
	var back types.Transaction
	if err := json.Unmarshal(js, &back); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if back.Hash() != tx.Hash() {
		t.Fatal("hash differs after JSON round trip")
	}
}
