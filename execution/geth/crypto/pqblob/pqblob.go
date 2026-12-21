// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

// Package pqblob implements Ksarovar's post-quantum blob commitments: hash-based
// commitments that replace KZG (Phase 4a), with a fold check so that nodes
// which only sample cells can check them (Phase 4b, "pqblob v2").
//
// A blob is extended exactly as in EIP-7594 (PeerDAS) into 128 cells of 2,048
// bytes, the first 64 being the blob itself. That extension is a Reed-Solomon
// code over the BLS12-381 scalar field: plain field arithmetic, no pairings and
// no trusted setup secret, so it stays sound against a quantum attacker. Only
// the commitment changes:
//
//	leaf_j     = SHA-256(0x00 || cell_j)                  j = 0..127
//	node       = SHA-256(0x01 || left || right)
//	cellsRoot  = Merkle root of leaf_0..leaf_127           (7 levels)
//	beta       = FoldChallenge(cellsRoot)                  (Fiat-Shamir)
//	G          = the folds of cells 0..63 at beta          (64 field elements, fold.go)
//	top        = SHA-256(0x03 || cellsRoot || SHA-256(0x02 || G))
//	commitment = top || 16 zero bytes                      (48 bytes, the KZG slot)
//	proof_j    = 7 sibling hashes of leaf_j, bottom-up || G  (224 + 2048 bytes)
//	versioned  = 0x11 || SHA-256(commitment)[1:]
//
// The commitment keeps the 48-byte size of a KZG commitment so that block
// bodies, the Engine API and the transaction network form keep their shape. The
// 16 padding bytes must be zero.
//
// A cell is checked against a commitment with its proof (VerifyCell): the
// Merkle path gives cellsRoot, which with G must give the commitment, and the
// cell must fold onto G. A node that holds the blob or all 128 cells checks the
// whole extension (VerifyBlob, VerifyExtension). The two agree: if the committed
// cells are not a valid extension, some cell fails its fold check (except with
// probability < 2^-248 over beta), and that cell with its proof is a fraud
// proof anyone can check (CheckCellFraud). A node that samples k cells of a
// blob whose cells are a fraction d away from any valid extension catches it
// with probability >= 1-(1-d)^k by itself; closer cheats are caught by full
// nodes, whose fraud proofs reach sampling nodes in a later phase.
package pqblob

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
)

const (
	// VersionedHashVersion is the version byte of a blob versioned hash whose
	// commitment is a pqblob v2 commitment. KZG uses 0x01; pqblob v1 (Phase 4a,
	// no fold) used 0x10.
	VersionedHashVersion = 0x11

	// CellsPerBlob is the number of cells of an extended blob.
	CellsPerBlob = kzg4844.CellsPerBlob
	// ProofDepth is the number of sibling hashes in a cell proof (log2 CellsPerBlob).
	ProofDepth = 7
	// PathSize is the byte size of the Merkle path in a cell proof.
	PathSize = ProofDepth * 32
	// ProofSize is the byte size of a cell proof: the Merkle path and G.
	ProofSize = PathSize + FoldSize
	// RootSize is the byte size of the hash inside a commitment.
	RootSize = 32

	leafPrefix = 0x00
	nodePrefix = 0x01
	foldPrefix = 0x02
	topPrefix  = 0x03
)

// The tree is only correct for a power-of-two cell count of 2^ProofDepth.
var _ [CellsPerBlob]struct{} = [1 << ProofDepth]struct{}{}

// Proof is a cell proof: the ProofDepth sibling hashes of a leaf, bottom-up,
// followed by the fold G of the blob (the same in every proof of a blob).
type Proof [ProofSize]byte

// Fold returns the fold G carried by a proof.
func (p *Proof) Fold() *Fold { return (*Fold)(p[PathSize:]) }

func makeProof(path []byte, g *Fold) Proof {
	var p Proof
	copy(p[:PathSize], path)
	copy(p[PathSize:], g[:])
	return p
}

var (
	ErrBadPadding    = errors.New("pqblob: commitment padding is not zero")
	ErrBadCellIndex  = errors.New("pqblob: cell index out of range")
	ErrBadProof      = errors.New("pqblob: cell proof does not match commitment")
	ErrBadCommitment = errors.New("pqblob: commitment does not match blob")
	ErrBadCellCount  = errors.New("pqblob: wrong number of cells")
	ErrNotCodeword   = errors.New("pqblob: cells are not a valid extension of the blob")
)

// LeafHash returns the Merkle leaf of a cell.
func LeafHash(cell *kzg4844.Cell) [32]byte {
	h := sha256.New()
	h.Write([]byte{leafPrefix})
	h.Write(cell[:])
	var out [32]byte
	h.Sum(out[:0])
	return out
}

func nodeHash(left, right *[32]byte) [32]byte {
	var buf [65]byte
	buf[0] = nodePrefix
	copy(buf[1:33], left[:])
	copy(buf[33:], right[:])
	return sha256.Sum256(buf[:])
}

// tree holds every level of the Merkle tree: levels[0] are the 128 leaves,
// levels[ProofDepth] is the root.
type tree [ProofDepth + 1][][32]byte

func buildTree(cells []kzg4844.Cell) (*tree, error) {
	if len(cells) != CellsPerBlob {
		return nil, fmt.Errorf("%w: %d, want %d", ErrBadCellCount, len(cells), CellsPerBlob)
	}
	var t tree
	t[0] = make([][32]byte, CellsPerBlob)
	for i := range cells {
		t[0][i] = LeafHash(&cells[i])
	}
	for l := 1; l <= ProofDepth; l++ {
		prev := t[l-1]
		t[l] = make([][32]byte, len(prev)/2)
		for i := range t[l] {
			t[l][i] = nodeHash(&prev[2*i], &prev[2*i+1])
		}
	}
	return &t, nil
}

func (t *tree) root() [32]byte { return t[ProofDepth][0] }

func (t *tree) path(index int) []byte {
	p := make([]byte, PathSize)
	for l := 0; l < ProofDepth; l++ {
		sib := t[l][index^1]
		copy(p[l*32:(l+1)*32], sib[:])
		index >>= 1
	}
	return p
}

// MakeCommitment returns the 48-byte commitment of a cells root and a fold.
func MakeCommitment(cellsRoot [32]byte, g *Fold) kzg4844.Commitment {
	gh := sha256.New()
	gh.Write([]byte{foldPrefix})
	gh.Write(g[:])
	var buf [65]byte
	buf[0] = topPrefix
	copy(buf[1:33], cellsRoot[:])
	gh.Sum(buf[33:33])
	top := sha256.Sum256(buf[:])
	var c kzg4844.Commitment
	copy(c[:RootSize], top[:])
	return c
}

// Root returns the hash in a commitment, checking its zero padding.
func Root(c kzg4844.Commitment) ([32]byte, error) {
	for _, b := range c[RootSize:] {
		if b != 0 {
			return [32]byte{}, ErrBadPadding
		}
	}
	var r [32]byte
	copy(r[:], c[:RootSize])
	return r, nil
}

// ComputeCells extends a blob into its CellsPerBlob cells (EIP-7594 extension).
func ComputeCells(blob *kzg4844.Blob) ([]kzg4844.Cell, error) {
	cells, err := kzg4844.ComputeCells([]kzg4844.Blob{*blob})
	if err != nil {
		return nil, err
	}
	if len(cells) != CellsPerBlob {
		return nil, fmt.Errorf("%w: extension gave %d", ErrBadCellCount, len(cells))
	}
	return cells, nil
}

// CommitCells returns the commitment of the CellsPerBlob cells of a blob. It
// does not check that the cells are a valid extension (see VerifyExtension).
func CommitCells(cells []kzg4844.Cell) (kzg4844.Commitment, error) {
	c, _, err := commitAndProveCells(cells)
	return c, err
}

// Commit returns the commitment of a blob.
func Commit(blob *kzg4844.Blob) (kzg4844.Commitment, error) {
	c, _, err := CommitAndProve(blob)
	return c, err
}

// CommitAndProve returns the commitment of a blob and the proofs of its
// CellsPerBlob cells.
func CommitAndProve(blob *kzg4844.Blob) (kzg4844.Commitment, []Proof, error) {
	cells, err := ComputeCells(blob)
	if err != nil {
		return kzg4844.Commitment{}, nil, err
	}
	return commitAndProveCells(cells)
}

func commitAndProveCells(cells []kzg4844.Cell) (kzg4844.Commitment, []Proof, error) {
	t, err := buildTree(cells)
	if err != nil {
		return kzg4844.Commitment{}, nil, err
	}
	_, g, err := computeFolds(cells, t.root())
	if err != nil {
		return kzg4844.Commitment{}, nil, err
	}
	proofs := make([]Proof, CellsPerBlob)
	for i := range proofs {
		proofs[i] = makeProof(t.path(i), &g)
	}
	return MakeCommitment(t.root(), &g), proofs, nil
}

// ComputeCellsAndProofs returns the cells of a blob, their proofs and the commitment.
func ComputeCellsAndProofs(blob *kzg4844.Blob) ([]kzg4844.Cell, []Proof, kzg4844.Commitment, error) {
	cells, err := ComputeCells(blob)
	if err != nil {
		return nil, nil, kzg4844.Commitment{}, err
	}
	c, proofs, err := commitAndProveCells(cells)
	return cells, proofs, c, err
}

// VerifyBlob checks that commitment is the commitment of blob. Because the
// cells are recomputed from the blob, this also covers the extension.
func VerifyBlob(blob *kzg4844.Blob, commitment kzg4844.Commitment) error {
	if _, err := Root(commitment); err != nil {
		return err
	}
	got, err := Commit(blob)
	if err != nil {
		return err
	}
	if got != commitment {
		return ErrBadCommitment
	}
	return nil
}

// VerifyCell checks one cell against a commitment with its proof: that it is
// the committed cell at index (Merkle path and fold binding), and that it folds
// onto the committed fold G. This is the whole check a sampling node makes.
func VerifyCell(commitment kzg4844.Commitment, index uint64, cell *kzg4844.Cell, proof *Proof) error {
	cellsRoot, err := verifyInclusion(commitment, index, cell, proof)
	if err != nil {
		return err
	}
	return checkFold(int(index), cell, cellsRoot, proof.Fold())
}

// verifyInclusion checks the Merkle path and the fold binding of a cell and
// returns the cells root.
func verifyInclusion(commitment kzg4844.Commitment, index uint64, cell *kzg4844.Cell, proof *Proof) ([32]byte, error) {
	top, err := Root(commitment)
	if err != nil {
		return [32]byte{}, err
	}
	if index >= CellsPerBlob {
		return [32]byte{}, ErrBadCellIndex
	}
	h := LeafHash(cell)
	idx := index
	for l := 0; l < ProofDepth; l++ {
		var sib [32]byte
		copy(sib[:], proof[l*32:(l+1)*32])
		if idx&1 == 0 {
			h = nodeHash(&h, &sib)
		} else {
			h = nodeHash(&sib, &h)
		}
		idx >>= 1
	}
	if got := MakeCommitment(h, proof.Fold()); [32]byte(got[:RootSize]) != top {
		return [32]byte{}, ErrBadProof
	}
	return h, nil
}

// CheckCellFraud checks a cell fraud proof: a cell with its proof that IS
// committed under commitment (path and fold binding check out) but does NOT
// fold onto the committed G. It returns nil when the proof shows that the
// commitment is invalid, and an error saying why it does not otherwise. A
// valid commitment (cells that are an extension) has no such proof.
func CheckCellFraud(commitment kzg4844.Commitment, index uint64, cell *kzg4844.Cell, proof *Proof) error {
	cellsRoot, err := verifyInclusion(commitment, index, cell, proof)
	if err != nil {
		return fmt.Errorf("not a fraud proof: %w", err)
	}
	switch err := checkFold(int(index), cell, cellsRoot, proof.Fold()); {
	case errors.Is(err, ErrFoldMismatch), errors.Is(err, ErrNonCanonical):
		return nil
	case err != nil:
		return fmt.Errorf("not a fraud proof: %w", err)
	default:
		return errors.New("not a fraud proof: the cell folds onto the committed polynomial")
	}
}

// FindCellFraud returns the index of the first committed cell that does not
// fold onto G, or -1 if every cell does. cells and proofs are all CellsPerBlob
// cells of a blob with their proofs, each already checked with VerifyCell or
// verifyInclusion by the caller.
func FindCellFraud(commitment kzg4844.Commitment, cells []kzg4844.Cell, proofs []Proof) (int, error) {
	if len(cells) != CellsPerBlob || len(proofs) != CellsPerBlob {
		return -1, fmt.Errorf("%w: %d cells, %d proofs", ErrBadCellCount, len(cells), len(proofs))
	}
	for i := range cells {
		if err := CheckCellFraud(commitment, uint64(i), &cells[i], &proofs[i]); err == nil {
			return i, nil
		}
	}
	return -1, nil
}

// VerifyExtension checks that the CellsPerBlob cells are the extension of their
// first half (a valid Reed-Solomon code word) and that they match commitment.
// A node that holds every cell of a blob runs this before it treats the blob
// as available; with it, a proposer cannot publish cells whose halves decode
// to different data.
func VerifyExtension(commitment kzg4844.Commitment, cells []kzg4844.Cell) error {
	if len(cells) != CellsPerBlob {
		return fmt.Errorf("%w: %d, want %d", ErrBadCellCount, len(cells), CellsPerBlob)
	}
	var blob kzg4844.Blob
	for i := 0; i < kzg4844.DataPerBlob; i++ {
		copy(blob[i*len(kzg4844.Cell{}):], cells[i][:])
	}
	ext, err := ComputeCells(&blob)
	if err != nil {
		return err
	}
	for i := kzg4844.DataPerBlob; i < CellsPerBlob; i++ {
		if ext[i] != cells[i] {
			return fmt.Errorf("%w: cell %d", ErrNotCodeword, i)
		}
	}
	return VerifyBlob(&blob, commitment)
}

// VersionedHash returns the versioned hash of a commitment:
// 0x11 || SHA-256(commitment)[1:].
func VersionedHash(commitment kzg4844.Commitment) common.Hash {
	h := sha256.Sum256(commitment[:])
	h[0] = VersionedHashVersion
	return h
}

// IsValidVersionedHash reports whether h is structurally a pqblob versioned hash.
func IsValidVersionedHash(h []byte) bool {
	return len(h) == 32 && h[0] == VersionedHashVersion
}
