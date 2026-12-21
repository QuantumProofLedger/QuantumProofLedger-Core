// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package blobpool

import (
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/crypto/pqblob"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/billy"
	"github.com/holiman/uint256"
)

// A pooled post-quantum blob transaction (type 0x11) is announced with its own
// type. Announcing it as type 3 made every peer drop it ("Announced transaction
// type mismatch"), so only the node that received it over RPC could include it.
func TestGetMetadataPQBlobType(t *testing.T) {
	zero := uint64(0)
	config := *params.MergedTestChainConfig
	config.ChainID = big.NewInt(8897)
	config.PostQuantumTime = &zero
	config.PQBlobTime = &zero

	key, _ := pqsig.GenerateKey()
	sc, err := types.NewPQBlobTxSidecar([]kzg4844.Blob{{0, 7}})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := types.SignPQBlobTx(types.NewTx(&types.PQBlobTx{
		ChainID: uint256.MustFromBig(config.ChainID), Nonce: 0, GasTipCap: uint256.NewInt(1),
		GasFeeCap: uint256.NewInt(1000), Gas: params.TxGas + params.PQTxAuthGas, To: common.Address{0xbb},
		Value: uint256.NewInt(0), BlobFeeCap: uint256.NewInt(100), BlobHashes: sc.BlobHashes(), Sidecar: sc,
	}), types.LatestSigner(&config), key)
	if err != nil {
		t.Fatal(err)
	}

	storage := t.TempDir()
	os.MkdirAll(filepath.Join(storage, pendingTransactionStore), 0700)
	store, _ := billy.Open(billy.Options{Path: filepath.Join(storage, pendingTransactionStore)}, newSlotterEIP7594(params.BlobTxMaxBlobs), nil)
	store.Put(encodeForPool(tx))
	store.Close()

	statedb, _ := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	statedb.AddBalance(key.Address(), uint256.NewInt(1_000_000_000_000), tracing.BalanceChangeUnspecified)
	statedb.Commit(params.Rules{IsEIP158: true}, 0)
	chain := &testBlockChain{config: &config, basefee: uint256.NewInt(10), blobfee: uint256.NewInt(10), statedb: statedb}
	pool := New(Config{Datadir: storage}, chain, nil)
	if err := pool.Init(1, chain.CurrentBlock(), newReserver()); err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	meta := pool.GetMetadata(tx.Hash())
	if meta == nil {
		t.Fatal("the pool did not keep the post-quantum blob transaction")
	}
	if meta.Type != types.PQBlobTxType {
		t.Fatalf("announced type %d, want %d", meta.Type, types.PQBlobTxType)
	}
}

// pqCells returns two post-quantum blobs, their sidecar and all their cells.
func pqCells(t *testing.T) (*types.BlobTxSidecar, [][]kzg4844.Cell) {
	t.Helper()
	blobs := []kzg4844.Blob{{0, 1, 2, 3}, {0, 9, 8, 7}}
	sc, err := types.NewPQBlobTxSidecar(blobs)
	if err != nil {
		t.Fatal(err)
	}
	all := make([][]kzg4844.Cell, len(blobs))
	for i := range blobs {
		if all[i], err = pqblob.ComputeCells(&blobs[i]); err != nil {
			t.Fatal(err)
		}
	}
	return sc, all
}

// pick lays out the cells at the given indices as the buffer does: blob-major.
func pick(all [][]kzg4844.Cell, indices []uint64) []kzg4844.Cell {
	var out []kzg4844.Cell
	for b := range all {
		for _, i := range indices {
			out = append(out, all[b][i])
		}
	}
	return out
}

func span(from, to uint64) []uint64 {
	var out []uint64
	for i := from; i < to; i++ {
		out = append(out, i)
	}
	return out
}

func TestCompleteCellsPQ(t *testing.T) {
	sc, all := pqCells(t)
	want := append(append([]kzg4844.Cell{}, all[0]...), all[1]...)

	for name, indices := range map[string][]uint64{
		"data cells":      span(0, 64),
		"extension cells": span(64, 128),
		"mixed 70 cells":  append(span(10, 70), span(100, 110)...),
		"all cells":       span(0, 128),
	} {
		got, err := completeCellsPQ(sc, pick(all, indices), types.NewCustodyBitmap(indices))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %d cells, want %d", name, len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: cell %d differs", name, i)
			}
		}
	}

	// Too few cells to check: refused.
	if _, err := completeCellsPQ(sc, pick(all, span(0, 63)), types.NewCustodyBitmap(span(0, 63))); err == nil {
		t.Error("63 cells accepted")
	}
	// A held cell that is not part of the codeword (beyond the 64 used to
	// recover, or among them): refused.
	indices := append(span(0, 64), 90)
	cells := pick(all, indices)
	cells[64][5] ^= 1 // blob 0, cell 90
	if _, err := completeCellsPQ(sc, cells, types.NewCustodyBitmap(indices)); err == nil {
		t.Error("corrupt extension cell accepted")
	}
	indices = span(64, 128)
	cells = pick(all, indices)
	cells[len(indices)+3][0] ^= 1 // blob 1, cell 67
	if _, err := completeCellsPQ(sc, cells, types.NewCustodyBitmap(indices)); err == nil {
		t.Error("corrupt cell accepted")
	}
	// Cells of another blob under this commitment: refused.
	other := *sc
	other.Commitments = []kzg4844.Commitment{sc.Commitments[1], sc.Commitments[0]}
	if _, err := completeCellsPQ(&other, pick(all, span(0, 64)), types.NewCustodyBitmap(span(0, 64))); err == nil {
		t.Error("cells accepted under the wrong commitments")
	}
}

// Per-peer checks: a post-quantum delivery holding the data cells is checked
// (and its peer dropped if wrong); a partial one cannot be and is not blamed.
func TestVerifyCellsPQ(t *testing.T) {
	sc, all := pqCells(t)
	bad := pick(all, span(0, 64))
	bad[3][0] ^= 1
	entry := &cellEntry{deliveries: map[string]*PeerDelivery{
		"good-data":    {Cells: pick(all, span(0, 64)), Indices: span(0, 64)},
		"bad-data":     {Cells: bad, Indices: span(0, 64)},
		"partial":      {Cells: pick(all, span(64, 80)), Indices: span(64, 80)},
		"partial-junk": {Cells: make([]kzg4844.Cell, 2*16), Indices: span(80, 96)},
	}}
	b := &BlobBuffer{}
	got := b.verifyCells(entry, sc)
	if len(got) != 1 || got[0] != "bad-data" {
		t.Fatalf("bad peers %v, want [bad-data]", got)
	}
}
