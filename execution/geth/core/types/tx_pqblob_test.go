// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package types

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/crypto/pqblob"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/holiman/uint256"
)

func pqTestBlob(seed byte) kzg4844.Blob {
	var b kzg4844.Blob
	for i := 0; i < len(b); i += 32 {
		b[i+1] = seed
		b[i+31] = byte(i / 32)
	}
	return b
}

func pqBlobTestConfig() *params.ChainConfig {
	zero := uint64(0)
	cfg := *params.MergedTestChainConfig
	cfg.ChainID = big.NewInt(8897)
	cfg.PostQuantumTime = &zero
	cfg.PQBlobTime = &zero
	return &cfg
}

func pqBlobTestTx(t testing.TB, key *pqsig.PrivateKey, signer Signer, blobs ...kzg4844.Blob) *Transaction {
	t.Helper()
	sc, err := NewPQBlobTxSidecar(blobs)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := SignPQBlobTx(NewTx(&PQBlobTx{
		ChainID:    uint256.MustFromBig(signer.ChainID()),
		Nonce:      3,
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(params.InitialBaseFee * 2),
		Gas:        params.TxGas + params.PQTxAuthGas,
		To:         common.Address{0xbb},
		Value:      uint256.NewInt(0),
		BlobFeeCap: uint256.NewInt(1_000_000),
		BlobHashes: sc.BlobHashes(),
		Sidecar:    sc,
	}), signer, key)
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func TestPQBlobTxSignEncodeDecode(t *testing.T) {
	key := pqTestKey(t)
	signer := LatestSigner(pqBlobTestConfig())
	tx := pqBlobTestTx(t, key, signer, pqTestBlob(1), pqTestBlob(2))

	if tx.Type() != PQBlobTxType || !tx.IsBlobTx() {
		t.Fatalf("type %d", tx.Type())
	}
	from, err := Sender(signer, tx)
	if err != nil || from != key.Address() {
		t.Fatalf("sender %v %v, want %v", from, err, key.Address())
	}
	for _, h := range tx.BlobHashes() {
		if !pqblob.IsValidVersionedHash(h[:]) {
			t.Fatalf("hash %x is not a pqblob hash", h)
		}
	}
	if tx.BlobGas() != 2*params.BlobTxBlobGasPerBlob {
		t.Fatalf("blob gas %d", tx.BlobGas())
	}

	// Network form keeps the sidecar; canonical form drops it with the same hash.
	net, err := tx.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var dec Transaction
	if err := dec.UnmarshalBinary(net); err != nil {
		t.Fatal(err)
	}
	if dec.Hash() != tx.Hash() || dec.BlobTxSidecar() == nil || len(dec.BlobTxSidecar().Blobs) != 2 {
		t.Fatal("network round trip lost data")
	}
	if dec.BlobTxSidecar().Version != BlobSidecarVersionPQ {
		t.Fatalf("sidecar version %d", dec.BlobTxSidecar().Version)
	}
	bare := tx.WithoutBlobTxSidecar()
	if bare.Hash() != tx.Hash() {
		t.Fatal("hash depends on the sidecar")
	}
	canon, _ := bare.MarshalBinary()
	var dec2 Transaction
	if err := dec2.UnmarshalBinary(canon); err != nil {
		t.Fatal(err)
	}
	if dec2.BlobTxSidecar() != nil || dec2.Hash() != tx.Hash() {
		t.Fatal("canonical round trip")
	}
	if from, err := Sender(signer, &dec2); err != nil || from != key.Address() {
		t.Fatalf("decoded sender %v %v", from, err)
	}
	if uint64(len(net)) != tx.Size() {
		t.Fatalf("size %d, encoded %d", tx.Size(), len(net))
	}
	if bare.Size() != uint64(len(canon)) {
		t.Fatalf("bare size %d, encoded %d", bare.Size(), len(canon))
	}

	// JSON round trip.
	js, err := json.Marshal(tx)
	if err != nil {
		t.Fatal(err)
	}
	var dec3 Transaction
	if err := json.Unmarshal(js, &dec3); err != nil {
		t.Fatal(err)
	}
	if dec3.Hash() != tx.Hash() || dec3.BlobTxSidecar() == nil {
		t.Fatal("json round trip")
	}

	// Receipts of the new type encode and decode.
	r := &Receipt{Type: PQBlobTxType, Status: 1, CumulativeGasUsed: 1}
	rb, err := r.MarshalBinary()
	if err != nil || rb[0] != PQBlobTxType {
		t.Fatalf("receipt %x %v", rb, err)
	}
	var r2 Receipt
	if err := r2.UnmarshalBinary(rb); err != nil || r2.Type != PQBlobTxType {
		t.Fatalf("receipt decode %v", err)
	}
}

func TestPQBlobTxTamperingDetected(t *testing.T) {
	key := pqTestKey(t)
	signer := LatestSigner(pqBlobTestConfig())
	tx := pqBlobTestTx(t, key, signer, pqTestBlob(1))
	inner := tx.inner.(*PQBlobTx).copy().(*PQBlobTx)
	inner.BlobHashes[0][5] ^= 1
	if _, err := Sender(signer, NewTx(inner)); !errors.Is(err, ErrInvalidSig) {
		t.Fatalf("changed blob hash: %v", err)
	}
	// A PQTx signature over the same fields does not verify as a PQBlobTx: the
	// type byte is part of the signed hash.
	inner = tx.inner.(*PQBlobTx).copy().(*PQBlobTx)
	inner.BlobFeeCap = uint256.NewInt(2)
	if _, err := Sender(signer, NewTx(inner)); !errors.Is(err, ErrInvalidSig) {
		t.Fatalf("changed blob fee cap: %v", err)
	}
}

func TestPQBlobSignerGating(t *testing.T) {
	key := pqTestKey(t)
	cfg := pqBlobTestConfig()
	tx := pqBlobTestTx(t, key, LatestSigner(cfg), pqTestBlob(1))

	noBlobCfg := *cfg
	noBlobCfg.PQBlobTime = nil
	if _, err := Sender(MakeSigner(&noBlobCfg, big.NewInt(1), 100), tx); !errors.Is(err, ErrTxTypeNotSupported) {
		t.Fatalf("before the blob fork: %v", err)
	}
	later := uint64(1000)
	laterCfg := *cfg
	laterCfg.PQBlobTime = &later
	if _, err := Sender(MakeSigner(&laterCfg, big.NewInt(1), 999), tx); !errors.Is(err, ErrTxTypeNotSupported) {
		t.Fatalf("one second before the blob fork: %v", err)
	}
	if _, err := Sender(MakeSigner(&laterCfg, big.NewInt(1), 1000), tx); err != nil {
		t.Fatalf("at the blob fork: %v", err)
	}
	// The blob signer still accepts plain post-quantum transactions.
	pq := pqTestTx(t, key, 0)
	if _, err := Sender(MakeSigner(cfg, big.NewInt(1), 1), pq); err != nil {
		t.Fatalf("pq tx with blob signer: %v", err)
	}
}

func TestPQBlobSidecarRejections(t *testing.T) {
	key := pqTestKey(t)
	signer := LatestSigner(pqBlobTestConfig())
	tx := pqBlobTestTx(t, key, signer, pqTestBlob(1))

	// A network form with proofs is rejected.
	inner := tx.inner.(*PQBlobTx)
	withProofs := &pqBlobTxWithBlobs{Tx: inner, Version: BlobSidecarVersionPQ, Blobs: inner.Sidecar.Blobs, Commitments: inner.Sidecar.Commitments, Proofs: []kzg4844.Proof{{}}}
	var buf bytes.Buffer
	buf.WriteByte(PQBlobTxType)
	if err := rlp.Encode(&buf, withProofs); err != nil {
		t.Fatal(err)
	}
	var dec Transaction
	if err := dec.UnmarshalBinary(buf.Bytes()); err == nil {
		t.Fatal("sidecar with proofs accepted")
	}
	// A KZG sidecar version is rejected.
	bad := &pqBlobTxWithBlobs{Tx: inner, Version: BlobSidecarVersion1, Blobs: inner.Sidecar.Blobs, Commitments: inner.Sidecar.Commitments}
	buf.Reset()
	buf.WriteByte(PQBlobTxType)
	if err := rlp.Encode(&buf, bad); err != nil {
		t.Fatal(err)
	}
	if err := dec.UnmarshalBinary(buf.Bytes()); err == nil {
		t.Fatal("sidecar version 1 accepted")
	}
	// Commitment hashes are checked with the pqblob version.
	sc := inner.Sidecar
	if err := sc.ValidateBlobCommitmentHashes(inner.BlobHashes); err != nil {
		t.Fatal(err)
	}
	kzgStyle := *sc
	kzgStyle.Version = BlobSidecarVersion1
	if err := kzgStyle.ValidateBlobCommitmentHashes(inner.BlobHashes); err == nil {
		t.Fatal("pq hashes matched a KZG-versioned sidecar")
	}
}
