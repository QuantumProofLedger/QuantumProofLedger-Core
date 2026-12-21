package pqvalidator

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto/pqsig"
)

// The BIP-39 test mnemonic "abandon" x 23 + "art". Its seed and the derived
// validator seeds were computed independently with Python's hashlib/hmac.
const testMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon " +
	"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon art"

const testBIP39Seed = "408b285c123836004f4b8842c89324c1f01382450c0d439af345ba7fc49acf705489c6fc77dbd4e3dc1dd8cc6bc9f043db8ada1e243c4a0eafb290d399480840"

var testSeeds = map[uint64]string{
	0:  "5fecaad8f3ec446681f396c1597a762347ccc65ddbb5f2311bf0ebe171ce8dd3",
	1:  "c57a5861b46b778a9f0abdb5d3764e3f7477a318c3b2cd1a9cdbf6d11adac29c",
	63: "3d771dd719c60cd21f97a0ea829afdf06696abb2ce5bd7139010b0f6f384b6d5",
}

// testdata/vector.json is shared with the consensus client's implementation
// (patches/prysm: crypto/pqvalidator/testdata/vector.json); both must accept it.
type vector struct {
	Mnemonic    string `json:"mnemonic"`
	Index       uint64 `json:"index"`
	Seed        string `json:"seed"`
	PublicKey   string `json:"public_key"`
	ID          string `json:"validator_id"`
	SigningRoot string `json:"signing_root"`
	Signature   string `json:"signature"`
	Entry       string `json:"entry"`
}

func mustSeed(t *testing.T) []byte {
	t.Helper()
	s, err := BIP39Seed(testMnemonic)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBIP39Seed(t *testing.T) {
	s := mustSeed(t)
	if hex.EncodeToString(s) != testBIP39Seed {
		t.Fatalf("bip39 seed %x", s)
	}
	// White space and case do not matter.
	s2, err := BIP39Seed("  " + strings.ToUpper(strings.ReplaceAll(testMnemonic, " ", "\n\t")) + "\n")
	if err != nil || !bytes.Equal(s, s2) {
		t.Fatalf("normalisation: %v", err)
	}
	bad := []string{
		"",
		"abandon abandon abandon",
		strings.Replace(testMnemonic, " art", " abandon", 1),   // bad checksum
		strings.Replace(testMnemonic, "abandon", "abandom", 1), // not a word
	}
	for _, m := range bad {
		if _, err := BIP39Seed(m); !errors.Is(err, ErrMnemonic) {
			t.Errorf("%q: got %v, want ErrMnemonic", m, err)
		}
	}
}

func TestDeriveSeed(t *testing.T) {
	s := mustSeed(t)
	for i, want := range testSeeds {
		if got := hex.EncodeToString(DeriveSeed(s, i)); got != want {
			t.Errorf("index %d: %s, want %s", i, got, want)
		}
	}
	// The validator label must never give the wallet's account key 0.
	if hex.EncodeToString(DeriveSeed(s, 0)) == "ed8472c156d4d99e3a829f0908519cc879959623f9515a9ca93cea702477c6a7" {
		t.Fatal("validator seed equals account seed")
	}
}

func TestSignVerify(t *testing.T) {
	key, err := DeriveKey(mustSeed(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	root := sha256.Sum256([]byte("block"))
	sig, err := Sign(key, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != SignatureLength || len(key.PublicKey()) != PublicKeyLength {
		t.Fatalf("sizes %d %d", len(sig), len(key.PublicKey()))
	}
	if err := Verify(key.PublicKey(), root, sig); err != nil {
		t.Fatal(err)
	}
	other := sha256.Sum256([]byte("other"))
	if Verify(key.PublicKey(), other, sig) == nil {
		t.Fatal("verified for another root")
	}
	// Context separation: a transaction-context or empty-context signature
	// over the same bytes is not a consensus signature, and the reverse.
	txSig, _ := key.Sign(root[:], pqsig.TxContext)
	msgSig, _ := key.Sign(root[:], "")
	if Verify(key.PublicKey(), root, txSig) == nil || Verify(key.PublicKey(), root, msgSig) == nil {
		t.Fatal("accepted a signature made under another context")
	}
	if pqsig.Verify(key.PublicKey(), root[:], sig, pqsig.TxContext) == nil {
		t.Fatal("consensus signature valid as a transaction signature")
	}
}

func TestVerifyAggregate(t *testing.T) {
	s := mustSeed(t)
	root := sha256.Sum256([]byte("attestation data"))
	const n = 9
	pubs := make([][]byte, n)
	sigs := make([][]byte, n)
	for i := range n {
		k, err := DeriveKey(s, uint64(i))
		if err != nil {
			t.Fatal(err)
		}
		pubs[i] = k.PublicKey()
		if sigs[i], err = Sign(k, root); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []int{0, 1, 4, 100} {
		if err := VerifyAggregate(pubs, root, sigs, w); err != nil {
			t.Fatalf("workers %d: %v", w, err)
		}
	}
	// One swapped pair, one corrupted signature, a missing signature, nothing.
	swapped := append([][]byte(nil), sigs...)
	swapped[2], swapped[3] = swapped[3], swapped[2]
	if !errors.Is(VerifyAggregate(pubs, root, swapped, 0), ErrInvalidSigInSet) {
		t.Fatal("accepted swapped signatures")
	}
	bad := append([][]byte(nil), sigs...)
	bad[n-1] = append([]byte(nil), sigs[n-1]...)
	bad[n-1][100] ^= 1
	if !errors.Is(VerifyAggregate(pubs, root, bad, 0), ErrInvalidSigInSet) {
		t.Fatal("accepted a corrupted signature")
	}
	if !errors.Is(VerifyAggregate(pubs, root, sigs[:n-1], 0), ErrLengthMismatch) {
		t.Fatal("accepted a missing signature")
	}
	if !errors.Is(VerifyAggregate(nil, root, nil, 0), ErrEmptyAggregate) {
		t.Fatal("accepted an empty aggregate")
	}
}

func TestVector(t *testing.T) {
	if os.Getenv("KSR_WRITE_VECTOR") != "" {
		writeVector(t)
	}
	raw, err := os.ReadFile("testdata/vector.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	s, err := BIP39Seed(v.Mnemonic)
	if err != nil {
		t.Fatal(err)
	}
	key, err := DeriveKey(s, v.Index)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(key.Seed()) != v.Seed {
		t.Fatal("seed differs from vector")
	}
	if hex.EncodeToString(key.PublicKey()) != v.PublicKey {
		t.Fatal("public key differs from vector")
	}
	if PubkeyToID(key.PublicKey()).String() != v.ID {
		t.Fatalf("validator ID %s, vector %s", PubkeyToID(key.PublicKey()), v.ID)
	}
	rootBytes, _ := hex.DecodeString(v.SigningRoot)
	sig, _ := hex.DecodeString(v.Signature)
	if err := Verify(key.PublicKey(), [32]byte(rootBytes), sig); err != nil {
		t.Fatalf("vector signature: %v", err)
	}
	entry, _ := hex.DecodeString(v.Entry)
	if err := VerifyEntry(key.PublicKey(), [32]byte(rootBytes), entry); err != nil {
		t.Fatalf("vector entry: %v", err)
	}
	if !bytes.Equal(entry, Entry(key.PublicKey(), sig)) {
		t.Fatal("vector entry is not ID || signature")
	}
	other, _ := DeriveKey(s, 1)
	if VerifyEntry(other.PublicKey(), [32]byte(rootBytes), entry) == nil {
		t.Fatal("entry accepted for another key")
	}
}

// writeVector regenerates testdata/vector.json (KSR_WRITE_VECTOR=1 go test).
// Signing is randomised, so a new file has a different but equally valid
// signature; copy it to the consensus client's testdata as well.
func writeVector(t *testing.T) {
	s := mustSeed(t)
	key, err := DeriveKey(s, 0)
	if err != nil {
		t.Fatal(err)
	}
	root := sha256.Sum256([]byte("ksarovar phase 3 test vector"))
	sig, err := Sign(key, root)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.MarshalIndent(vector{
		Mnemonic:    testMnemonic,
		Index:       0,
		Seed:        hex.EncodeToString(key.Seed()),
		PublicKey:   hex.EncodeToString(key.PublicKey()),
		ID:          PubkeyToID(key.PublicKey()).String(),
		SigningRoot: hex.EncodeToString(root[:]),
		Signature:   hex.EncodeToString(sig),
		Entry:       hex.EncodeToString(Entry(key.PublicKey(), sig)),
	}, "", "  ")
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("testdata/vector.json", append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkVerify(b *testing.B) {
	s, _ := BIP39Seed(testMnemonic)
	key, _ := DeriveKey(s, 0)
	root := sha256.Sum256([]byte("bench"))
	sig, _ := Sign(key, root)
	pub := key.PublicKey()
	for b.Loop() {
		if err := Verify(pub, root, sig); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSign(b *testing.B) {
	s, _ := BIP39Seed(testMnemonic)
	key, _ := DeriveKey(s, 0)
	root := sha256.Sum256([]byte("bench"))
	for b.Loop() {
		if _, err := Sign(key, root); err != nil {
			b.Fatal(err)
		}
	}
}

func TestWeakKeyRefused(t *testing.T) {
	pub := make([]byte, PublicKeyLength)
	pub[0] = 0xc0 // any rho; t1 = 0
	if !Degenerate(pub) {
		t.Fatal("t1 = 0 not detected")
	}
	if err := Verify(pub, [32]byte{}, make([]byte, SignatureLength)); !errors.Is(err, ErrWeakKey) {
		t.Fatalf("got %v, want ErrWeakKey", err)
	}
	pub[PublicKeyLength-1] = 1
	if Degenerate(pub) {
		t.Fatal("a key with a nonzero t1 byte is not degenerate")
	}
}
