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

// fraudVectorBlob is the blob of testdata/fraud_vector.json: element i is
// SHA-256("ksarovar/pqblob/fraud-vector" || uint32_be(i)) with its first byte
// zeroed (so it is below the field modulus).
func fraudVectorBlob() *kzg4844.Blob {
	var blob kzg4844.Blob
	for i := 0; i < 4096; i++ {
		h := sha256.New()
		h.Write([]byte("ksarovar/pqblob/fraud-vector"))
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(i))
		h.Write(n[:])
		e := h.Sum(nil)
		e[0] = 0
		copy(blob[i*32:], e)
	}
	return &blob
}

type fraudVector struct {
	Description   string `json:"description"`
	CorruptCell   int    `json:"corrupt_cell"`
	Commitment    string `json:"commitment"`
	VersionedHash string `json:"versioned_hash"`
	DataSHA256    string `json:"data_cells_sha256"`
	ProofSHA256   string `json:"proof_sha256"`
	ExtensionRoot string `json:"extension_root"`
}

func makeFraudVector(t *testing.T) (fraudVector, kzg4844.Commitment, []kzg4844.Cell, Proof) {
	t.Helper()
	const cell = 77
	blob := fraudVectorBlob()
	c, _, err := CommitAndProveCorrupt(blob, cell)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := ComputeCells(blob)
	if err != nil {
		t.Fatal(err)
	}
	CorruptCell(&cells[cell])
	t2, err := buildTree(cells)
	if err != nil {
		t.Fatal(err)
	}
	_, g, err := computeFolds(cells, t2.root())
	if err != nil {
		t.Fatal(err)
	}
	data, proof, err := MakeBlobFraudProof(cells, &g)
	if err != nil {
		t.Fatal(err)
	}
	dh := sha256.New()
	for i := range data {
		dh.Write(data[i][:])
	}
	ph := sha256.Sum256(proof[:])
	vh := VersionedHash(c)
	return fraudVector{
		Description: "Ksarovar pqblob v2 blob fraud proof (Phase 4b). Blob: element i = SHA-256(\"ksarovar/pqblob/fraud-vector\" || uint32_be(i)) " +
			"with the first byte zeroed. Commitment: of its extension with cell corrupt_cell's byte 31 XOR 1. " +
			"Proof: the 64 data cells and extension_root || 192 zero bytes || G.",
		CorruptCell:   cell,
		Commitment:    hex.EncodeToString(c[:]),
		VersionedHash: hex.EncodeToString(vh[:]),
		DataSHA256:    hex.EncodeToString(dh.Sum(nil)),
		ProofSHA256:   hex.EncodeToString(ph[:]),
		ExtensionRoot: hex.EncodeToString(proof[:32]),
	}, c, data, proof
}

func TestFraudVector(t *testing.T) {
	got, c, data, proof := makeFraudVector(t)
	if err := CheckBlobFraud(c, data, &proof); err != nil {
		t.Fatalf("vector proof rejected: %v", err)
	}
	if os.Getenv("PQBLOB_WRITE_VECTOR") != "" {
		out, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile("testdata/fraud_vector.json", append(out, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile("testdata/fraud_vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var want fraudVector
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("vector mismatch:\n got %+v\nwant %+v", got, want)
	}
}

func TestCheckBlobFraud(t *testing.T) {
	_, c, data, proof := makeFraudVector(t)

	// Bound to the commitment: any change to the data, the root or G.
	bad := append([]kzg4844.Cell(nil), data...)
	bad[9][100] ^= 1
	p := proof
	p[5] ^= 1
	g := proof
	g[PathSize+64] ^= 1
	pad := proof
	pad[40] = 1
	other := c
	other[1] ^= 1
	for name, err := range map[string]error{
		"data":       CheckBlobFraud(c, bad, &proof),
		"root":       CheckBlobFraud(c, data, &p),
		"fold":       CheckBlobFraud(c, data, &g),
		"padding":    CheckBlobFraud(c, data, &pad),
		"commitment": CheckBlobFraud(other, data, &proof),
		"short":      CheckBlobFraud(c, data[1:], &proof),
	} {
		if !errors.Is(err, ErrNotFraud) {
			t.Errorf("%s: %v, want ErrNotFraud", name, err)
		}
	}

	// A valid commitment has no proof.
	blob := testBlob(12)
	cells, proofs, vc, err := ComputeCellsAndProofs(blob)
	if err != nil {
		t.Fatal(err)
	}
	hd, hp, err := MakeBlobFraudProof(cells, proofs[0].Fold())
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckBlobFraud(vc, hd, &hp); !errors.Is(err, ErrNotFraud) {
		t.Fatalf("valid commitment: %v", err)
	}

	// A code word committed with a wrong G.
	tr, _ := buildTree(cells)
	_, wg, _ := computeFolds(cells, tr.root())
	wg[31] ^= 1
	wc := MakeCommitment(tr.root(), &wg)
	wd, wp, _ := MakeBlobFraudProof(cells, &wg)
	if err := CheckBlobFraud(wc, wd, &wp); err != nil {
		t.Fatalf("wrong fold: %v", err)
	}
}
