// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package pqsig

import (
	"bytes"
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func mustKey(t *testing.T) *PrivateKey {
	t.Helper()
	k, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSizes(t *testing.T) {
	// FIPS 204 ML-DSA-44 sizes.
	if SeedLength != 32 || PublicKeyLength != 1312 || SignatureLength != 2420 {
		t.Fatal("unexpected ML-DSA-44 size constants")
	}
	k := mustKey(t)
	if n := len(k.Seed()); n != SeedLength {
		t.Fatalf("seed length %d", n)
	}
	if n := len(k.PublicKey()); n != PublicKeyLength {
		t.Fatalf("public key length %d", n)
	}
	sig, err := k.Sign([]byte("m"), TxContext)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(sig); n != SignatureLength {
		t.Fatalf("signature length %d", n)
	}
}

func TestSignVerify(t *testing.T) {
	k := mustKey(t)
	msg := crypto.Keccak256([]byte("ksarovar"))
	sig, err := k.Sign(msg, TxContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(k.PublicKey(), msg, sig, TxContext); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	// Hedged signing: a second signature differs but also verifies.
	sig2, _ := k.Sign(msg, TxContext)
	if bytes.Equal(sig, sig2) {
		t.Error("expected hedged (randomised) signatures to differ")
	}
	if err := Verify(k.PublicKey(), msg, sig2, TxContext); err != nil {
		t.Fatalf("second signature rejected: %v", err)
	}
}

func TestVerifyRejects(t *testing.T) {
	k, other := mustKey(t), mustKey(t)
	msg := crypto.Keccak256([]byte("ksarovar"))
	sig, _ := k.Sign(msg, TxContext)

	flip := func(b []byte, i int) []byte { c := bytes.Clone(b); c[i] ^= 1; return c }
	cases := []struct {
		name          string
		pub, msg, sig []byte
		ctx           string
		want          error
	}{
		{"wrong context (empty, as the precompile uses)", k.PublicKey(), msg, sig, "", ErrInvalidSignature},
		{"wrong context", k.PublicKey(), msg, sig, "ksarovar/tx/v2", ErrInvalidSignature},
		{"other key", other.PublicKey(), msg, sig, TxContext, ErrInvalidSignature},
		{"tampered message", k.PublicKey(), flip(msg, 0), sig, TxContext, ErrInvalidSignature},
		{"tampered signature start", k.PublicKey(), msg, flip(sig, 0), TxContext, ErrInvalidSignature},
		{"tampered signature end", k.PublicKey(), msg, flip(sig, len(sig)-1), TxContext, ErrInvalidSignature},
		{"tampered public key", flip(k.PublicKey(), 100), msg, sig, TxContext, ErrInvalidSignature},
		{"short signature", k.PublicKey(), msg, sig[:len(sig)-1], TxContext, ErrInvalidSignature},
		{"long signature", k.PublicKey(), msg, append(bytes.Clone(sig), 0), TxContext, ErrInvalidSignature},
		{"short public key", k.PublicKey()[:100], msg, sig, TxContext, ErrInvalidPublicKey},
		{"empty", nil, msg, nil, TxContext, ErrInvalidPublicKey},
		{"zero signature", k.PublicKey(), msg, make([]byte, SignatureLength), TxContext, ErrInvalidSignature},
	}
	for _, tc := range cases {
		err := Verify(tc.pub, tc.msg, tc.sig, tc.ctx)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestSeedRoundTrip(t *testing.T) {
	k := mustKey(t)
	k2, err := NewKeyFromSeed(k.Seed())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(k.PublicKey(), k2.PublicKey()) || k.Address() != k2.Address() {
		t.Fatal("key reconstructed from seed differs")
	}
	if _, err := NewKeyFromSeed(make([]byte, 31)); !errors.Is(err, ErrInvalidSeed) {
		t.Fatalf("short seed: got %v", err)
	}
	// A fixed seed always yields the same key (FIPS 204 ML-DSA.KeyGen_internal).
	seed := bytes.Repeat([]byte{7}, 32)
	a, _ := NewKeyFromSeed(seed)
	b, _ := NewKeyFromSeed(seed)
	if a.Address() != b.Address() {
		t.Fatal("key generation from seed is not deterministic")
	}
}

func TestAddress(t *testing.T) {
	k := mustKey(t)
	want := common.BytesToAddress(crypto.Keccak256(k.PublicKey())[12:])
	if k.Address() != want || PubkeyToAddress(k.PublicKey()) != want {
		t.Fatal("address is not keccak256(publicKey)[12:]")
	}
}

func BenchmarkVerify(b *testing.B) {
	k, _ := GenerateKey()
	msg := crypto.Keccak256([]byte("bench"))
	sig, _ := k.Sign(msg, TxContext)
	pub := k.PublicKey()
	for b.Loop() {
		if err := Verify(pub, msg, sig, TxContext); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSign(b *testing.B) {
	k, _ := GenerateKey()
	msg := crypto.Keccak256([]byte("bench"))
	for b.Loop() {
		if _, err := k.Sign(msg, TxContext); err != nil {
			b.Fatal(err)
		}
	}
}
