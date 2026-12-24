// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package pqblob

// The fold check (Phase 4b): a one-round FRI that uses the cell layout of
// EIP-7594.
//
// The extended blob is the evaluation of a polynomial p of degree < 4096 over
// the 8192-th roots of unity in bit-reversed order. Cell i holds 64 of those
// evaluations, at the points h_i * mu^brp6(k) (k = 0..63) with
// h_i = omega^brp7(i) and mu = omega^128 of order 64: a coset of the subgroup of
// order 64. Write p(X) = sum_{r<64} X^r q_r(X^64) with deg q_r < 64 and, for a
// challenge beta, g(Y) = sum_{r<64} beta^r q_r(Y), so deg g < 64. The
// polynomial P_i of degree < 64 through cell i's values satisfies
// P_i(beta) = g(y_i) with y_i = h_i^64. So for a valid extension the 128
// "folds" P_i(beta) are the values of ONE polynomial of degree < 64 at the
// points y_i, and the first 64 of them (cells 0..63, whose y_i are the 64-th
// roots of unity) define it: they are G, the fold, which the commitment binds.
//
// If the committed cells are not a valid extension, then for all but at most
// 63 values of beta (out of ~2^255) some cell's fold is not on G: a cell whose
// fold check fails proves, on its own, that the commitment is invalid (a cell
// fraud proof). beta is derived from the Merkle root of the cells (Fiat-Shamir),
// so it is fixed only after the cells are.

import (
	"crypto/sha256"
	"errors"
	"math/big"
	"math/bits"
	"sync"

	"github.com/consensys/gnark-crypto/ecc/bls12-381/fr"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
)

const (
	// FoldLen is the number of field elements of the fold G (the degree bound
	// of the folded polynomial).
	FoldLen = 64
	// FoldSize is the byte size of the fold G.
	FoldSize = FoldLen * 32

	cosetSize    = 64   // field elements per cell
	extendedSize = 8192 // field elements of an extended blob

	challengeTag = "ksarovar/pqblob/v2/fold-challenge"
)

// Fold is G: the folds of cells 0..63 as 32-byte big-endian field elements.
type Fold [FoldSize]byte

var (
	ErrNonCanonical = errors.New("pqblob: field element is not canonical")
	ErrFoldMismatch = errors.New("pqblob: cell does not fold onto the committed polynomial")
)

// domain holds the precomputed points of the EIP-7594 cell layout.
type domain struct {
	cosetPts [CellsPerBlob][cosetSize]fr.Element // x_{i,k} = h_i * mu^brp6(k)
	y        [CellsPerBlob]fr.Element            // y_i = h_i^64
	inv64    fr.Element
}

var (
	domOnce sync.Once
	dom     *domain
)

func brp(x uint64, nbits int) uint64 { return bits.Reverse64(x) >> (64 - nbits) }

func getDomain() *domain {
	domOnce.Do(func() {
		// omega = 7^((r-1)/8192), the root of unity of EIP-7594.
		e := new(big.Int).Sub(fr.Modulus(), big.NewInt(1))
		e.Div(e, big.NewInt(extendedSize))
		var omega fr.Element
		omega.SetUint64(7)
		omega.Exp(omega, e)

		var mu fr.Element
		mu.Exp(omega, big.NewInt(CellsPerBlob))
		var muPow [cosetSize]fr.Element // mu^brp6(k)
		for k := range muPow {
			muPow[k].Exp(mu, new(big.Int).SetUint64(brp(uint64(k), 6)))
		}
		d := new(domain)
		for i := 0; i < CellsPerBlob; i++ {
			var h fr.Element
			h.Exp(omega, new(big.Int).SetUint64(brp(uint64(i), ProofDepth)))
			for k := range muPow {
				d.cosetPts[i][k].Mul(&h, &muPow[k])
			}
			d.y[i].Exp(h, big.NewInt(cosetSize))
		}
		d.inv64.SetUint64(cosetSize)
		d.inv64.Inverse(&d.inv64)
		dom = d
	})
	return dom
}

// FoldChallenge derives beta from the Merkle root of the cells.
func FoldChallenge(cellsRoot [32]byte) fr.Element {
	var wide [64]byte
	for i := byte(0); i < 2; i++ {
		h := sha256.New()
		h.Write([]byte(challengeTag))
		h.Write(cellsRoot[:])
		h.Write([]byte{i})
		h.Sum(wide[32*int(i) : 32*int(i)])
	}
	var beta fr.Element
	beta.SetBigInt(new(big.Int).SetBytes(wide[:])) // reduces mod r; bias < 2^-250
	return beta
}

// evalCoset evaluates at z the polynomial of degree < n through the values vs
// at the points xs, which form a coset h*<mu> of the subgroup of order n, with
// hn = h^n (barycentric formula).
func evalCoset(xs, vs []fr.Element, hn *fr.Element, z *fr.Element, inv64 *fr.Element) fr.Element {
	den := make([]fr.Element, len(xs))
	for k := range xs {
		den[k].Sub(z, &xs[k])
		if den[k].IsZero() {
			return vs[k]
		}
	}
	den = fr.BatchInvert(den)
	var sum, t fr.Element
	for k := range xs {
		t.Mul(&vs[k], &xs[k])
		t.Mul(&t, &den[k])
		sum.Add(&sum, &t)
	}
	// (z^n - h^n) / (n * h^n)
	var zn, f fr.Element
	zn.Exp(*z, big.NewInt(int64(len(xs))))
	f.Sub(&zn, hn)
	var nhn fr.Element
	nhn.Inverse(hn)
	f.Mul(&f, &nhn)
	f.Mul(&f, inv64)
	sum.Mul(&sum, &f)
	return sum
}

func cellElements(cell *kzg4844.Cell) ([]fr.Element, error) {
	vs := make([]fr.Element, cosetSize)
	for k := range vs {
		if err := vs[k].SetBytesCanonical(cell[k*32 : (k+1)*32]); err != nil {
			return nil, ErrNonCanonical
		}
	}
	return vs, nil
}

// foldCell returns P_index(beta) for a cell.
func foldCell(index int, cell *kzg4844.Cell, beta *fr.Element) (fr.Element, error) {
	d := getDomain()
	vs, err := cellElements(cell)
	if err != nil {
		return fr.Element{}, err
	}
	return evalCoset(d.cosetPts[index][:], vs, &d.y[index], beta, &d.inv64), nil
}

// foldElements decodes G.
func foldElements(g *Fold) ([]fr.Element, error) {
	gs := make([]fr.Element, FoldLen)
	for j := range gs {
		if err := gs[j].SetBytesCanonical(g[j*32 : (j+1)*32]); err != nil {
			return nil, ErrNonCanonical
		}
	}
	return gs, nil
}

// expectedFold returns G's polynomial at y_index: G[index] for a data cell,
// the interpolation for an extension cell (the y of cells 0..63 are the 64-th
// roots of unity, a coset with h^64 = 1).
func expectedFold(gs []fr.Element, index int) fr.Element {
	if index < FoldLen {
		return gs[index]
	}
	d := getDomain()
	one := fr.One()
	return evalCoset(d.y[:FoldLen], gs, &one, &d.y[index], &d.inv64)
}

// computeFolds returns the folds of all cells and G (the first FoldLen).
func computeFolds(cells []kzg4844.Cell, cellsRoot [32]byte) ([]fr.Element, Fold, error) {
	beta := FoldChallenge(cellsRoot)
	folds := make([]fr.Element, len(cells))
	for i := range cells {
		f, err := foldCell(i, &cells[i], &beta)
		if err != nil {
			return nil, Fold{}, err
		}
		folds[i] = f
	}
	var g Fold
	for j := 0; j < FoldLen; j++ {
		b := folds[j].Bytes()
		copy(g[j*32:], b[:])
	}
	return folds, g, nil
}

// checkFold checks one cell's fold against G.
func checkFold(index int, cell *kzg4844.Cell, cellsRoot [32]byte, g *Fold) error {
	gs, err := foldElements(g)
	if err != nil {
		return err
	}
	beta := FoldChallenge(cellsRoot)
	f, err := foldCell(index, cell, &beta)
	if err != nil {
		return err
	}
	want := expectedFold(gs, index)
	if !f.Equal(&want) {
		return ErrFoldMismatch
	}
	return nil
}
