// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

// Package pqsig implements the post-quantum account signature scheme of the
// Ksarovar network: ML-DSA-44 as specified in NIST FIPS 204.
//
// The lattice arithmetic is provided by the Go standard library (crypto/mldsa).
// This package only fixes the parameter set, the encodings, the FIPS 204
// context string used for transaction signatures, and the address derivation.
//
//	private key:  32-byte FIPS 204 seed (ξ); the expanded key is derived from it
//	public key:   1312 bytes, FIPS 204 pkEncode(ρ, t1)
//	signature:    2420 bytes, FIPS 204 sigEncode
//	address:      keccak256(publicKey)[12:]
package pqsig

import (
	"crypto/mldsa"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	// SeedLength is the length of a private key seed.
	SeedLength = mldsa.PrivateKeySize // 32
	// PublicKeyLength is the length of an encoded ML-DSA-44 public key.
	PublicKeyLength = mldsa.MLDSA44PublicKeySize // 1312
	// SignatureLength is the length of an encoded ML-DSA-44 signature.
	SignatureLength = mldsa.MLDSA44SignatureSize // 2420

	// Algorithm is the human-readable name of the scheme.
	Algorithm = "ML-DSA-44"

	// TxContext is the FIPS 204 context string bound into every transaction
	// signature. It domain-separates transaction signatures from any other
	// use of the same key (for example messages verified by the ML-DSA
	// precompile, which always uses the empty context), so a signature
	// produced for one purpose can never be replayed as the other.
	TxContext = "ksarovar/tx/v1"
)

var (
	ErrInvalidPublicKey = errors.New("pqsig: invalid ML-DSA-44 public key")
	ErrInvalidSignature = errors.New("pqsig: invalid ML-DSA-44 signature")
	ErrInvalidSeed      = errors.New("pqsig: invalid ML-DSA-44 seed")
)

func params() mldsa.Parameters { return mldsa.MLDSA44() }

// PrivateKey is an ML-DSA-44 private key.
type PrivateKey struct {
	sk *mldsa.PrivateKey
}

// GenerateKey creates a new private key from the operating system's
// cryptographically secure random source.
func GenerateKey() (*PrivateKey, error) {
	sk, err := mldsa.GenerateKey(params())
	if err != nil {
		return nil, err
	}
	return &PrivateKey{sk: sk}, nil
}

// NewKeyFromSeed reconstructs a private key from its 32-byte seed.
func NewKeyFromSeed(seed []byte) (*PrivateKey, error) {
	if len(seed) != SeedLength {
		return nil, fmt.Errorf("%w: length %d, want %d", ErrInvalidSeed, len(seed), SeedLength)
	}
	sk, err := mldsa.NewPrivateKey(params(), seed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSeed, err)
	}
	return &PrivateKey{sk: sk}, nil
}

// Seed returns the 32-byte seed from which the key can be reconstructed. It is
// the only secret that needs to be stored.
func (k *PrivateKey) Seed() []byte { return k.sk.Bytes() }

// PublicKey returns the encoded public key.
func (k *PrivateKey) PublicKey() []byte { return k.sk.PublicKey().Bytes() }

// Address returns the account address controlled by the key.
func (k *PrivateKey) Address() common.Address { return PubkeyToAddress(k.PublicKey()) }

// Sign signs msg under the given FIPS 204 context string. Signing is hedged
// (randomised), as FIPS 204 recommends, so two signatures of the same message
// differ; both verify.
func (k *PrivateKey) Sign(msg []byte, context string) ([]byte, error) {
	return k.sk.Sign(nil, msg, &mldsa.Options{Context: context})
}

// PubkeyToAddress derives the account address of an encoded public key. It
// does not validate the key; Verify does.
func PubkeyToAddress(pub []byte) common.Address {
	return common.BytesToAddress(crypto.Keccak256(pub)[12:])
}

// Verify checks sig over msg under the given context string. It returns nil
// only for a valid signature by a well-formed public key.
func Verify(pub, msg, sig []byte, context string) error {
	if len(pub) != PublicKeyLength {
		return fmt.Errorf("%w: length %d, want %d", ErrInvalidPublicKey, len(pub), PublicKeyLength)
	}
	if len(sig) != SignatureLength {
		return fmt.Errorf("%w: length %d, want %d", ErrInvalidSignature, len(sig), SignatureLength)
	}
	pk, err := mldsa.NewPublicKey(params(), pub)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPublicKey, err)
	}
	if err := mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}); err != nil {
		return ErrInvalidSignature
	}
	return nil
}
