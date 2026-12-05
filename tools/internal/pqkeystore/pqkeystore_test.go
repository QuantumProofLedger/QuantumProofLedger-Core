package pqkeystore

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
)

// Light scrypt parameters keep the tests fast.
const testN, testP = 1 << 10, 1

func newKey(t *testing.T) *pqsig.PrivateKey {
	t.Helper()
	k, err := pqsig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestRoundTrip(t *testing.T) {
	k := newKey(t)
	enc, err := Encrypt(k, "correct horse", testN, testP)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, []byte(strings.TrimPrefix(common.Bytes2Hex(k.Seed()), "0x"))) {
		t.Fatal("seed appears in plaintext")
	}
	got, err := Decrypt(enc, "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if got.Address() != k.Address() || !bytes.Equal(got.Seed(), k.Seed()) {
		t.Fatal("decrypted key differs")
	}
	var f File
	_ = json.Unmarshal(enc, &f)
	if f.Kind != Kind || f.Algorithm != "ML-DSA-44" || f.Address != k.Address() || f.Crypto.Cipher != "aes-256-gcm" {
		t.Fatalf("unexpected header: %+v", f)
	}
}

func TestRejects(t *testing.T) {
	k, other := newKey(t), newKey(t)
	enc, _ := Encrypt(k, "pw", testN, testP)

	if _, err := Decrypt(enc, "wrong"); !errors.Is(err, ErrDecrypt) {
		t.Errorf("wrong password: %v", err)
	}
	edit := func(f func(*File)) []byte {
		var doc File
		_ = json.Unmarshal(enc, &doc)
		f(&doc)
		out, _ := json.Marshal(doc)
		return out
	}
	// Swapping the address in the header is detected (GCM additional data).
	if _, err := Decrypt(edit(func(f *File) { f.Address = other.Address() }), "pw"); !errors.Is(err, ErrDecrypt) {
		t.Errorf("edited address: %v", err)
	}
	if _, err := Decrypt(edit(func(f *File) {
		b := []byte(f.Crypto.CipherText)
		if b[0] == 'a' {
			b[0] = 'b'
		} else {
			b[0] = 'a'
		}
		f.Crypto.CipherText = string(b)
	}), "pw"); !errors.Is(err, ErrDecrypt) {
		t.Errorf("edited ciphertext: %v", err)
	}
	if _, err := Decrypt(edit(func(f *File) { f.Algorithm = "ML-DSA-65" }), "pw"); !errors.Is(err, ErrFormat) {
		t.Errorf("edited algorithm: %v", err)
	}
	if _, err := Decrypt(edit(func(f *File) { f.Crypto.Cipher = "aes-128-ctr" }), "pw"); !errors.Is(err, ErrFormat) {
		t.Errorf("edited cipher: %v", err)
	}
	// An Ethereum V3 keystore is not accepted.
	if _, err := Decrypt([]byte(`{"address":"aa","crypto":{},"version":3}`), "pw"); !errors.Is(err, ErrFormat) {
		t.Errorf("v3 keystore: %v", err)
	}
}

func TestLoadAndReadAddress(t *testing.T) {
	dir := t.TempDir()
	k := newKey(t)
	enc, _ := Encrypt(k, "s3cret", testN, testP)
	ks, pw := filepath.Join(dir, "k.json"), filepath.Join(dir, "pw.txt")
	if err := os.WriteFile(ks, enc, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pw, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(ks, pw)
	if err != nil || got.Address() != k.Address() {
		t.Fatalf("load: %v", err)
	}
	if a, err := ReadAddress(ks); err != nil || a != k.Address() {
		t.Fatalf("read address: %v %v", a, err)
	}
}
