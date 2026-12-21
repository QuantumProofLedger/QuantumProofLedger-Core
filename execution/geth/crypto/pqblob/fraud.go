package pqblob

import (
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/crypto/kzg4844"
)

// Blob fraud proofs (Ksarovar Phase 4b, step 2). The consensus client gossips
// them; this is the reference implementation, and testdata/fraud_vector.json
// is shared with the consensus client.
//
// A cell fraud proof (CheckCellFraud) needs the offending cell to be
// published. A blob fraud proof does not: it gives the 64 committed data
// cells of a blob and a proof laid out like a cell proof, whose path holds
// only the committed root of the extension half (cells 64..127) in its first
// 32 bytes, the other 192 bytes zero, followed by the committed G. The data
// cells and that root give the cells root; with G it must give the
// commitment, which binds the proof to the committed data. The commitment is
// then invalid if a data cell is not field elements, if G is not the fold of
// the data cells, or if the root of the data's extension half differs.

// ErrNotFraud is returned by CheckBlobFraud for a proof that proves nothing.
var ErrNotFraud = errors.New("pqblob: not a fraud proof")

func halfRoot(cells []kzg4844.Cell) [32]byte {
	level := make([][32]byte, len(cells))
	for i := range cells {
		level[i] = LeafHash(&cells[i])
	}
	for len(level) > 1 {
		next := make([][32]byte, len(level)/2)
		for i := range next {
			next[i] = nodeHash(&level[2*i], &level[2*i+1])
		}
		level = next
	}
	return level[0]
}

// MakeBlobFraudProof returns the blob fraud proof of a commitment made with
// the given CellsPerBlob cells (whatever they are) and fold.
func MakeBlobFraudProof(cells []kzg4844.Cell, g *Fold) ([]kzg4844.Cell, Proof, error) {
	if len(cells) != CellsPerBlob {
		return nil, Proof{}, fmt.Errorf("%w: %d, want %d", ErrBadCellCount, len(cells), CellsPerBlob)
	}
	var p Proof
	ext := halfRoot(cells[kzg4844.DataPerBlob:])
	copy(p[:32], ext[:])
	copy(p[PathSize:], g[:])
	return append([]kzg4844.Cell(nil), cells[:kzg4844.DataPerBlob]...), p, nil
}

// CheckBlobFraud returns nil if the data cells and proof show the commitment
// invalid, and an error wrapping ErrNotFraud otherwise. A valid commitment has
// no such proof.
func CheckBlobFraud(commitment kzg4844.Commitment, dataCells []kzg4844.Cell, proof *Proof) error {
	top, err := Root(commitment)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotFraud, err)
	}
	if len(dataCells) != kzg4844.DataPerBlob {
		return fmt.Errorf("%w: %d data cells, want %d", ErrNotFraud, len(dataCells), kzg4844.DataPerBlob)
	}
	for _, b := range proof[32:PathSize] {
		if b != 0 {
			return fmt.Errorf("%w: padding is not zero", ErrNotFraud)
		}
	}
	var ext [32]byte
	copy(ext[:], proof[:32])
	data := halfRoot(dataCells)
	cellsRoot := nodeHash(&data, &ext)
	if got := MakeCommitment(cellsRoot, proof.Fold()); [32]byte(got[:32]) != top {
		return fmt.Errorf("%w: cells do not match the commitment", ErrNotFraud)
	}
	cells := make([]kzg4844.Cell, CellsPerBlob)
	copy(cells, dataCells)
	for j := range kzg4844.DataPerBlob {
		if _, err := cellElements(&cells[j]); err != nil {
			return nil // a committed data cell is not field elements
		}
	}
	_, g, err := computeFolds(cells, cellsRoot)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotFraud, err)
	}
	if g != *proof.Fold() {
		return nil // G is not the fold of the data cells
	}
	var blob kzg4844.Blob
	for j := range kzg4844.DataPerBlob {
		copy(blob[j*len(kzg4844.Cell{}):], dataCells[j][:])
	}
	full, err := ComputeCells(&blob)
	if err != nil {
		return fmt.Errorf("%w: extend blob: %v", ErrNotFraud, err)
	}
	if halfRoot(full[kzg4844.DataPerBlob:]) != ext {
		return nil // the committed extension is not the extension of the data
	}
	return fmt.Errorf("%w: the commitment is valid", ErrNotFraud)
}
