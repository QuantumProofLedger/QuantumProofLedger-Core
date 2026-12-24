package pqblob

import (
	"fmt"
	"os"
	"strconv"
	"sync"

	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/log"
)

// DevCorruptEnv names the environment variable of a test hook for devnets
// (Ksarovar Phase 4b, step 2): set to an extension cell index (64..127), it
// makes the node a dishonest blob producer. Its pool admits blob transactions
// whose commitment is that of the blob's extension with that cell changed
// (CommitAndProveCorrupt), and it hands its consensus client the cell proofs
// of that changed extension. The consensus client computes the cells from the
// blob, so the column at that index does not match its proof and no node
// stores it; the commitment is invalid, nodes that hold half of the columns
// find that out, and they gossip a fraud proof to the nodes that sample.
// Honest peers refuse such transactions. Never set it outside a test network.
const DevCorruptEnv = "KSAROVAR_DEV_CORRUPT_PQBLOB_CELL"

var (
	devCorruptOnce sync.Once
	devCorruptCell = -1
)

// DevCorruptCell returns the cell index of the DevCorruptEnv test hook, if set.
func DevCorruptCell() (int, bool) {
	devCorruptOnce.Do(func() {
		v := os.Getenv(DevCorruptEnv)
		if v == "" {
			return
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < kzg4844.DataPerBlob || n >= CellsPerBlob {
			log.Error("Ignoring "+DevCorruptEnv+": want an extension cell index", "value", v, "min", kzg4844.DataPerBlob, "max", CellsPerBlob-1)
			return
		}
		log.Warn("TEST HOOK: this node produces invalid post-quantum blob commitments", "env", DevCorruptEnv, "cell", n)
		devCorruptCell = n
	})
	return devCorruptCell, devCorruptCell >= 0
}

// DevAcceptCorrupt reports whether the DevCorruptEnv test hook is set and the
// commitment is the blob's with the hook's cell changed.
func DevAcceptCorrupt(blob *kzg4844.Blob, commitment kzg4844.Commitment) bool {
	cell, ok := DevCorruptCell()
	if !ok {
		return false
	}
	c, _, err := CommitAndProveCorrupt(blob, cell)
	return err == nil && c == commitment
}

// CorruptCell changes a cell the way the DevCorruptEnv test hook does: the
// lowest bit of its first field element (the element stays canonical unless
// it was the field's largest element).
func CorruptCell(c *kzg4844.Cell) { c[31] ^= 1 }

// CommitAndProveCorrupt returns the commitment and cell proofs of a blob's
// extension with one extension cell changed (CorruptCell): a commitment that
// is not of a code word, for tests of fraud proofs.
func CommitAndProveCorrupt(blob *kzg4844.Blob, cell int) (kzg4844.Commitment, []Proof, error) {
	if cell < kzg4844.DataPerBlob || cell >= CellsPerBlob {
		return kzg4844.Commitment{}, nil, fmt.Errorf("pqblob: corrupt cell %d is not an extension cell", cell)
	}
	cells, err := ComputeCells(blob)
	if err != nil {
		return kzg4844.Commitment{}, nil, err
	}
	CorruptCell(&cells[cell])
	return commitAndProveCells(cells)
}
