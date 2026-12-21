package pqblob

import (
	"testing"

	"github.com/ethereum/go-ethereum/crypto/kzg4844"
)

// TestCommitAndProveCorrupt: the test hook's commitment is not of a code word.
// Cell 77 as computed from the blob does not match its proof (the consensus
// client publishes that column, and nobody stores it); every other cell does,
// and the extension check finds the commitment invalid.
func TestCommitAndProveCorrupt(t *testing.T) {
	blob := testBlob(31)
	c, proofs, err := CommitAndProveCorrupt(blob, 77)
	if err != nil {
		t.Fatal(err)
	}
	honest, err := Commit(blob)
	if err != nil {
		t.Fatal(err)
	}
	if c == honest {
		t.Fatal("corrupted commitment equals the honest one")
	}
	cells, err := ComputeCells(blob)
	if err != nil {
		t.Fatal(err)
	}
	for i := range cells {
		err := VerifyCell(c, uint64(i), &cells[i], &proofs[i])
		if (i == 77) != (err != nil) {
			t.Fatalf("cell %d: %v", i, err)
		}
	}
	if err := VerifyBlob(blob, c); err == nil {
		t.Fatal("VerifyBlob accepted the corrupted commitment")
	}
	if _, _, err := CommitAndProveCorrupt(blob, 3); err == nil {
		t.Fatal("data cell accepted")
	}
	if DevAcceptCorrupt(blob, c) {
		t.Fatal("hook active without " + DevCorruptEnv)
	}
	var zero kzg4844.Cell
	CorruptCell(&zero)
	if zero[31] != 1 {
		t.Fatal("CorruptCell")
	}
}
