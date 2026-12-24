// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package pqblob

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/crypto/kzg4844"
)

// testBlob returns a deterministic blob of valid field elements: every 32-byte
// element starts with a zero byte, the rest is SHA-256 of (seed, index).
func testBlob(seed byte) *kzg4844.Blob {
	var b kzg4844.Blob
	for i := 0; i < len(b)/32; i++ {
		var in [5]byte
		in[0] = seed
		binary.BigEndian.PutUint32(in[1:], uint32(i))
		h := sha256.Sum256(in[:])
		copy(b[i*32+1:(i+1)*32], h[1:])
	}
	return &b
}

func TestCommitProveVerify(t *testing.T) {
	blob := testBlob(1)
	cells, proofs, c, err := ComputeCellsAndProofs(blob)
	if err != nil {
		t.Fatal(err)
	}
	if c2, err := Commit(blob); err != nil || c2 != c {
		t.Fatalf("Commit differs from ComputeCellsAndProofs: %v", err)
	}
	if err := VerifyBlob(blob, c); err != nil {
		t.Fatalf("VerifyBlob: %v", err)
	}
	for i := range cells {
		if err := VerifyCell(c, uint64(i), &cells[i], &proofs[i]); err != nil {
			t.Fatalf("cell %d: %v", i, err)
		}
	}
	// The first DataPerBlob cells are the blob itself (systematic code).
	for i := 0; i < kzg4844.DataPerBlob; i++ {
		if string(cells[i][:]) != string(blob[i*2048:(i+1)*2048]) {
			t.Fatalf("cell %d is not blob data", i)
		}
	}
	if err := VerifyExtension(c, cells); err != nil {
		t.Fatalf("VerifyExtension: %v", err)
	}
}

func TestRejections(t *testing.T) {
	blob := testBlob(2)
	cells, proofs, c, err := ComputeCellsAndProofs(blob)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := Commit(testBlob(3))

	// Wrong blob.
	if err := VerifyBlob(testBlob(3), c); !errors.Is(err, ErrBadCommitment) {
		t.Errorf("wrong blob: %v", err)
	}
	// Cell at the wrong index.
	if err := VerifyCell(c, 6, &cells[5], &proofs[5]); !errors.Is(err, ErrBadProof) {
		t.Errorf("wrong index: %v", err)
	}
	// Tampered cell, tampered proof, other commitment.
	bad := cells[9]
	bad[100] ^= 1
	if err := VerifyCell(c, 9, &bad, &proofs[9]); !errors.Is(err, ErrBadProof) {
		t.Errorf("tampered cell: %v", err)
	}
	for _, at := range []int{3, PathSize + 5, ProofSize - 1} { // path, G
		badp := proofs[9]
		badp[at] ^= 1
		if err := VerifyCell(c, 9, &cells[9], &badp); !errors.Is(err, ErrBadProof) {
			t.Errorf("tampered proof byte %d: %v", at, err)
		}
	}
	if err := VerifyCell(other, 9, &cells[9], &proofs[9]); !errors.Is(err, ErrBadProof) {
		t.Errorf("other commitment: %v", err)
	}
	// Index out of range.
	if err := VerifyCell(c, CellsPerBlob, &cells[0], &proofs[0]); !errors.Is(err, ErrBadCellIndex) {
		t.Errorf("index 128: %v", err)
	}
	// Non-zero padding.
	padded := c
	padded[47] = 1
	if err := VerifyCell(padded, 0, &cells[0], &proofs[0]); !errors.Is(err, ErrBadPadding) {
		t.Errorf("padding: %v", err)
	}
	if err := VerifyBlob(blob, padded); !errors.Is(err, ErrBadPadding) {
		t.Errorf("padding (blob): %v", err)
	}
	// A blob element above the field modulus is not a valid blob.
	var invalid kzg4844.Blob
	for i := range invalid[:32] {
		invalid[i] = 0xff
	}
	if _, err := Commit(&invalid); err == nil {
		t.Error("blob with a non-canonical field element was committed")
	}
}

// A proposer who commits to cells that are not a code word (here: an
// extension half that belongs to another blob) is caught cell by cell: the
// data cells still verify, the extension cells do not fold onto G, and each of
// them is a fraud proof. VerifyExtension (full nodes) rejects it too.
func TestNonCodewordFailsFoldCheck(t *testing.T) {
	a, err := ComputeCells(testBlob(4))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ComputeCells(testBlob(5))
	if err != nil {
		t.Fatal(err)
	}
	mixed := make([]kzg4844.Cell, CellsPerBlob)
	copy(mixed[:64], a[:64])
	copy(mixed[64:], b[64:])
	c, proofs, err := commitAndProveCells(mixed)
	if err != nil {
		t.Fatal(err)
	}
	for i := range mixed {
		err := VerifyCell(c, uint64(i), &mixed[i], &proofs[i])
		switch {
		case i < 64 && err != nil:
			t.Fatalf("data cell %d: %v", i, err)
		case i >= 64 && !errors.Is(err, ErrFoldMismatch):
			t.Fatalf("extension cell %d: got %v, want ErrFoldMismatch", i, err)
		}
	}
	if err := CheckCellFraud(c, 100, &mixed[100], &proofs[100]); err != nil {
		t.Fatalf("fraud proof for cell 100 rejected: %v", err)
	}
	if i, err := FindCellFraud(c, mixed, proofs); err != nil || i != 64 {
		t.Fatalf("FindCellFraud = %d, %v; want 64", i, err)
	}
	if err := VerifyExtension(c, mixed); !errors.Is(err, ErrNotCodeword) {
		t.Fatalf("VerifyExtension: got %v, want ErrNotCodeword", err)
	}
	if err := VerifyExtension(c, mixed[:10]); !errors.Is(err, ErrBadCellCount) {
		t.Fatalf("short: %v", err)
	}
}

// The smallest cheat: one corrupted cell, committed honestly by Merkle path and
// fold. Exactly that cell fails, wherever it is: an extension cell fails its own
// check; a data cell changes G, and then the extension cells fail.
func TestOneCorruptCell(t *testing.T) {
	honest, err := ComputeCells(testBlob(10))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int{77, 127, 10} {
		cells := append([]kzg4844.Cell(nil), honest...)
		cells[bad][1000] ^= 1
		c, proofs, err := commitAndProveCells(cells)
		if err != nil {
			t.Fatal(err)
		}
		var failed []int
		for i := range cells {
			if err := VerifyCell(c, uint64(i), &cells[i], &proofs[i]); err != nil {
				if !errors.Is(err, ErrFoldMismatch) {
					t.Fatalf("corrupt %d, cell %d: %v", bad, i, err)
				}
				failed = append(failed, i)
			}
		}
		if bad >= 64 && (len(failed) != 1 || failed[0] != bad) {
			t.Fatalf("corrupt extension cell %d: failing cells %v", bad, failed)
		}
		if bad < 64 && (len(failed) != 64 || failed[0] != 64) {
			t.Fatalf("corrupt data cell %d: %d failing cells, first %v", bad, len(failed), failed[:1])
		}
		if i, _ := FindCellFraud(c, cells, proofs); i != failed[0] {
			t.Fatalf("FindCellFraud %d, want %d", i, failed[0])
		}
	}
}

// A valid commitment has no fraud proof, and a fraud proof needs a committed cell.
func TestNoFraudProofForValidCommitment(t *testing.T) {
	cells, proofs, c, err := ComputeCellsAndProofs(testBlob(11))
	if err != nil {
		t.Fatal(err)
	}
	for i := range cells {
		if err := CheckCellFraud(c, uint64(i), &cells[i], &proofs[i]); err == nil {
			t.Fatalf("honest cell %d accepted as fraud proof", i)
		}
	}
	if i, err := FindCellFraud(c, cells, proofs); err != nil || i != -1 {
		t.Fatalf("FindCellFraud = %d, %v", i, err)
	}
	// An uncommitted (altered) cell is no fraud proof either.
	bad := cells[80]
	bad[5] ^= 1
	if err := CheckCellFraud(c, 80, &bad, &proofs[80]); err == nil {
		t.Fatal("uncommitted cell accepted as fraud proof")
	}
}

func TestVersionedHash(t *testing.T) {
	c, err := Commit(testBlob(6))
	if err != nil {
		t.Fatal(err)
	}
	vh := VersionedHash(c)
	want := sha256.Sum256(c[:])
	if vh[0] != 0x11 || string(vh[1:]) != string(want[1:]) {
		t.Fatalf("versioned hash %x", vh)
	}
	if !IsValidVersionedHash(vh[:]) {
		t.Fatal("not valid")
	}
	if kzgHash := kzg4844.CalcBlobHashV1(sha256.New(), &c); IsValidVersionedHash(kzgHash[:]) {
		t.Fatal("KZG (0x01) versioned hash accepted")
	}
}

// vector is the shared test vector (testdata/vector.json). The Prysm patch
// checks the same file, so both clients agree byte for byte.
type vector struct {
	Description   string   `json:"description"`
	BlobSeed      byte     `json:"blob_seed"`
	BlobSHA256    string   `json:"blob_sha256"`
	Commitment    string   `json:"commitment"`
	VersionedHash string   `json:"versioned_hash"`
	CellIndices   []uint64 `json:"cell_indices"`
	CellSHA256    []string `json:"cell_sha256"`
	FoldChallenge string   `json:"fold_challenge"`
	Proofs        []string `json:"proofs"`
}

var vectorIndices = []uint64{0, 1, 63, 64, 127}

func makeVector(t *testing.T) vector {
	blob := testBlob(7)
	cells, proofs, c, err := ComputeCellsAndProofs(blob)
	if err != nil {
		t.Fatal(err)
	}
	bs := sha256.Sum256(blob[:])
	vh := VersionedHash(c)
	v := vector{
		Description: "Ksarovar pqblob v2. Blob: 4096 field elements; element i = 0x00 || SHA-256(seed || uint32_be(i))[1:]. " +
			"leaf = SHA-256(0x00 || cell), node = SHA-256(0x01 || l || r), cellsRoot = Merkle root, " +
			"fold_challenge = (SHA-256(tag || cellsRoot || 0x00) || SHA-256(tag || cellsRoot || 0x01)) mod r with tag " + challengeTag + ", " +
			"G = folds of cells 0..63 at fold_challenge, commitment = SHA-256(0x03 || cellsRoot || SHA-256(0x02 || G)) || 16 zero bytes, " +
			"versioned hash = 0x11 || SHA-256(commitment)[1:], proof = 7 sibling hashes bottom-up || G.",
		BlobSeed:      7,
		BlobSHA256:    hex.EncodeToString(bs[:]),
		Commitment:    hex.EncodeToString(c[:]),
		VersionedHash: hex.EncodeToString(vh[:]),
		CellIndices:   vectorIndices,
	}
	tr, err := buildTree(cells)
	if err != nil {
		t.Fatal(err)
	}
	beta := FoldChallenge(tr.root())
	bb := beta.Bytes()
	v.FoldChallenge = hex.EncodeToString(bb[:])
	for _, i := range vectorIndices {
		cs := sha256.Sum256(cells[i][:])
		v.CellSHA256 = append(v.CellSHA256, hex.EncodeToString(cs[:]))
		v.Proofs = append(v.Proofs, hex.EncodeToString(proofs[i][:]))
	}
	return v
}

func TestVector(t *testing.T) {
	got := makeVector(t)
	if os.Getenv("PQBLOB_WRITE_VECTOR") != "" {
		out, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile("testdata/vector.json", append(out, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile("testdata/vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var want vector
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	gj, _ := json.Marshal(got)
	wj, _ := json.Marshal(want)
	if string(gj) != string(wj) {
		t.Fatalf("vector mismatch:\n got %s\nwant %s", gj, wj)
	}
}

func BenchmarkCommit(b *testing.B) {
	blob := testBlob(8)
	for b.Loop() {
		if _, err := Commit(blob); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkVerifyCell(b *testing.B) {
	cells, proofs, c, _ := ComputeCellsAndProofs(testBlob(9))
	for b.Loop() {
		if err := VerifyCell(c, 77, &cells[77], &proofs[77]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkKZGCellProofs(b *testing.B) {
	blob := testBlob(8)
	for b.Loop() {
		if _, err := kzg4844.ComputeCellProofs(blob); err != nil {
			b.Fatal(err)
		}
	}
}
