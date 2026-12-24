// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package txpool

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/crypto/pqblob"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func pqPoolBlob(seed byte) kzg4844.Blob {
	var b kzg4844.Blob
	for i := 0; i < len(b); i += 32 {
		b[i+2] = seed
		b[i+30] = byte(i / 32)
	}
	return b
}

func TestValidateTransactionPQBlob(t *testing.T) {
	zero := uint64(0)
	cfg := *params.MergedTestChainConfig
	cfg.ChainID = big.NewInt(8897)
	cfg.PostQuantumTime = &zero
	cfg.PQBlobTime = &zero
	noBlobCfg := cfg
	noBlobCfg.PQBlobTime = nil

	head := &types.Header{Number: big.NewInt(1), Difficulty: common.Big0, Time: 12, GasLimit: 60_000_000, BaseFee: big.NewInt(params.InitialBaseFee)}
	opts := func(c *params.ChainConfig) *ValidationOptions {
		return &ValidationOptions{
			Config:       c,
			Accept:       1<<types.BlobTxType | 1<<types.PQBlobTxType,
			MaxSize:      4 * 1024 * 1024,
			MinTip:       big.NewInt(1),
			MaxBlobCount: 6,
		}
	}
	key, _ := pqsig.GenerateKey()
	signer := types.LatestSigner(&cfg)

	sign := func(inner *types.PQBlobTx) *types.Transaction {
		tx, err := types.SignPQBlobTx(types.NewTx(inner), signer, key)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	base := func(sc *types.BlobTxSidecar, hashes []common.Hash) *types.PQBlobTx {
		return &types.PQBlobTx{
			ChainID: uint256.MustFromBig(cfg.ChainID), GasTipCap: uint256.NewInt(1), GasFeeCap: uint256.NewInt(params.InitialBaseFee * 2),
			Gas: params.TxGas + params.PQTxAuthGas, To: common.Address{0xcc}, Value: uint256.NewInt(0),
			BlobFeeCap: uint256.NewInt(1_000_000), BlobHashes: hashes, Sidecar: sc,
		}
	}
	sc, err := types.NewPQBlobTxSidecar([]kzg4844.Blob{pqPoolBlob(1), pqPoolBlob(2)})
	if err != nil {
		t.Fatal(err)
	}
	good := sign(base(sc, sc.BlobHashes()))

	// The sidecar's commitment does not belong to its blob.
	other, _ := types.NewPQBlobTxSidecar([]kzg4844.Blob{pqPoolBlob(3), pqPoolBlob(2)})
	swapped := &types.BlobTxSidecar{Version: types.BlobSidecarVersionPQ, Blobs: sc.Blobs, Commitments: other.Commitments}
	wrongBlob := sign(base(swapped, swapped.BlobHashes()))

	// KZG-style (0x01) versioned hashes over the same commitments.
	kzgHashes := make([]common.Hash, len(sc.Commitments))
	for i, h := range sc.BlobHashes() {
		kzgHashes[i] = h
		kzgHashes[i][0] = 0x01
	}
	kzgVersioned := sign(base(sc, kzgHashes))

	// A non-zero commitment padding byte.
	padded := &types.BlobTxSidecar{Version: types.BlobSidecarVersionPQ, Blobs: sc.Blobs, Commitments: append([]kzg4844.Commitment(nil), sc.Commitments...)}
	padded.Commitments[0][47] = 1
	paddedTx := sign(base(padded, padded.BlobHashes()))

	// Too many blobs.
	many := make([]kzg4844.Blob, 7)
	for i := range many {
		many[i] = pqPoolBlob(byte(10 + i))
	}
	manySC, _ := types.NewPQBlobTxSidecar(many)
	tooMany := sign(base(manySC, manySC.BlobHashes()))

	cases := []struct {
		name string
		cfg  *params.ChainConfig
		tx   *types.Transaction
		want string // substring of the error, "" = valid
	}{
		{"valid", &cfg, good, ""},
		{"blob does not match commitment", &cfg, wrongBlob, "does not match"},
		{"kzg versioned hashes", &cfg, kzgVersioned, "computed hash"},
		{"commitment padding", &cfg, paddedTx, "padding"},
		{"too many blobs", &cfg, tooMany, "blob count"},
		{"before the blob fork", &noBlobCfg, good, "type 17 rejected"},
	}
	for _, tc := range cases {
		err := ValidateTransaction(tc.tx, head, types.LatestSigner(tc.cfg), opts(tc.cfg))
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: got %v, want error containing %q", tc.name, err, tc.want)
		}
	}
	// Before the blob fork the signer itself does not know the type.
	if _, err := types.Sender(types.LatestSigner(&noBlobCfg), good); !errors.Is(err, types.ErrTxTypeNotSupported) {
		t.Errorf("signer before the fork: %v", err)
	}
	// After the blob fork, type 3 (ECDSA, KZG) stays invalid.
	if err := ValidateTransaction(types.NewTx(&types.BlobTx{}), head, signer, opts(&cfg)); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Errorf("type 3 after the blob fork: %v", err)
	}
}

func TestValidateCellsPQ(t *testing.T) {
	blob := pqPoolBlob(5)
	cells, err := pqblob.ComputeCells(&blob)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := pqblob.Commit(&blob)
	full := &types.BlobTxCellSidecar{Version: types.BlobSidecarVersionPQ, Cells: cells, Commitments: []kzg4844.Commitment{c}, Custody: types.CustodyBitmapAll}
	if err := ValidateCells(full); err != nil {
		t.Fatalf("full custody: %v", err)
	}
	// Only the data half: enough to recompute the commitment.
	var halfIdx, upperIdx []uint64
	for i := 0; i < 128; i++ {
		if i < kzg4844.DataPerBlob {
			halfIdx = append(halfIdx, uint64(i))
		} else {
			upperIdx = append(upperIdx, uint64(i))
		}
	}
	half, upper := types.NewCustodyBitmap(halfIdx), types.NewCustodyBitmap(upperIdx)
	if err := ValidateCells(&types.BlobTxCellSidecar{Version: types.BlobSidecarVersionPQ, Cells: cells[:64], Commitments: []kzg4844.Commitment{c}, Custody: half}); err != nil {
		t.Fatalf("data half: %v", err)
	}
	// A forged extension cell is caught even though the data half is intact.
	forged := append([]kzg4844.Cell(nil), cells...)
	forged[100][7] ^= 1
	if err := ValidateCells(&types.BlobTxCellSidecar{Version: types.BlobSidecarVersionPQ, Cells: forged, Commitments: []kzg4844.Commitment{c}, Custody: types.CustodyBitmapAll}); err == nil || !strings.Contains(err.Error(), "extension") {
		t.Fatalf("forged extension cell: %v", err)
	}
	// A forged data cell changes the commitment.
	forged = append([]kzg4844.Cell(nil), cells...)
	forged[3][7] ^= 1
	if err := ValidateCells(&types.BlobTxCellSidecar{Version: types.BlobSidecarVersionPQ, Cells: forged, Commitments: []kzg4844.Commitment{c}, Custody: types.CustodyBitmapAll}); !errors.Is(err, ErrKZGVerificationError) {
		t.Fatalf("forged data cell: %v", err)
	}
	// Partial custody without the data half cannot be verified and is refused.
	if err := ValidateCells(&types.BlobTxCellSidecar{Version: types.BlobSidecarVersionPQ, Cells: cells[64:], Commitments: []kzg4844.Commitment{c}, Custody: upper}); err == nil || !strings.Contains(err.Error(), "need the data cells") {
		t.Fatalf("upper half only: %v", err)
	}
	// Proofs are not allowed.
	if err := ValidateCells(&types.BlobTxCellSidecar{Version: types.BlobSidecarVersionPQ, Cells: cells, Commitments: []kzg4844.Commitment{c}, Proofs: make([]kzg4844.Proof, 128), Custody: types.CustodyBitmapAll}); err == nil {
		t.Fatal("proofs accepted")
	}
}
