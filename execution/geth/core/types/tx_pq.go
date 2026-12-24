// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package types

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/rlp"
)

// PQTx is the Ksarovar post-quantum transaction (type PQTxType = 0x10).
//
// It carries the same fields and fee semantics as an EIP-1559 dynamic fee
// transaction, but it is authenticated with an ML-DSA-44 (FIPS 204) signature
// instead of a secp256k1 ECDSA signature. Because ML-DSA has no public key
// recovery, the transaction carries the sender's public key; the sender address
// is keccak256(PublicKey)[12:].
//
// The signed message is the signature hash
//
//	keccak256(0x10 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
//	                       gas, to, value, data, accessList, publicKey]))
//
// signed with the FIPS 204 context string pqsig.TxContext. The public key is
// part of the signed message, so a signature cannot be re-attributed to a
// different key.
type PQTx struct {
	ChainID    *big.Int
	Nonce      uint64
	GasTipCap  *big.Int // a.k.a. maxPriorityFeePerGas
	GasFeeCap  *big.Int // a.k.a. maxFeePerGas
	Gas        uint64
	To         *common.Address `rlp:"nil"` // nil means contract creation
	Value      *big.Int
	Data       []byte
	AccessList AccessList

	// Authentication: ML-DSA-44 public key (1312 bytes) and signature (2420 bytes).
	PublicKey []byte
	Signature []byte
}

var (
	// ErrPQSignerRequired is returned when a post-quantum transaction is
	// handed to the secp256k1 signing path (SignTx / WithSignature).
	ErrPQSignerRequired = errors.New("post-quantum transaction must be signed with SignPQTx")
	// ErrNotPQTx is returned by SignPQTx for any other transaction type.
	ErrNotPQTx = errors.New("not a post-quantum transaction")
)

// copy creates a deep copy of the transaction data and initializes all fields.
func (tx *PQTx) copy() TxData {
	cpy := &PQTx{
		Nonce: tx.Nonce,
		To:    copyAddressPtr(tx.To),
		Data:  common.CopyBytes(tx.Data),
		Gas:   tx.Gas,
		// These are copied below.
		AccessList: make(AccessList, len(tx.AccessList)),
		Value:      new(big.Int),
		ChainID:    new(big.Int),
		GasTipCap:  new(big.Int),
		GasFeeCap:  new(big.Int),
		PublicKey:  common.CopyBytes(tx.PublicKey),
		Signature:  common.CopyBytes(tx.Signature),
	}
	copy(cpy.AccessList, tx.AccessList)
	if tx.Value != nil {
		cpy.Value.Set(tx.Value)
	}
	if tx.ChainID != nil {
		cpy.ChainID.Set(tx.ChainID)
	}
	if tx.GasTipCap != nil {
		cpy.GasTipCap.Set(tx.GasTipCap)
	}
	if tx.GasFeeCap != nil {
		cpy.GasFeeCap.Set(tx.GasFeeCap)
	}
	return cpy
}

// accessors for innerTx.
func (tx *PQTx) txType() byte           { return PQTxType }
func (tx *PQTx) chainID() *big.Int      { return tx.ChainID }
func (tx *PQTx) accessList() AccessList { return tx.AccessList }
func (tx *PQTx) data() []byte           { return tx.Data }
func (tx *PQTx) gas() uint64            { return tx.Gas }
func (tx *PQTx) gasFeeCap() *big.Int    { return tx.GasFeeCap }
func (tx *PQTx) gasTipCap() *big.Int    { return tx.GasTipCap }
func (tx *PQTx) gasPrice() *big.Int     { return tx.GasFeeCap }
func (tx *PQTx) value() *big.Int        { return tx.Value }
func (tx *PQTx) nonce() uint64          { return tx.Nonce }
func (tx *PQTx) to() *common.Address    { return tx.To }

func (tx *PQTx) effectiveGasPrice(dst *big.Int, baseFee *big.Int) *big.Int {
	if baseFee == nil {
		return dst.Set(tx.GasFeeCap)
	}
	tip := dst.Sub(tx.GasFeeCap, baseFee)
	if tip.Cmp(tx.GasTipCap) > 0 {
		tip.Set(tx.GasTipCap)
	}
	return tip.Add(tip, baseFee)
}

// rawSignatureValues returns zero V, R, S: a post-quantum transaction has no
// secp256k1 signature. Fresh values are returned so callers may mutate them.
func (tx *PQTx) rawSignatureValues() (v, r, s *big.Int) {
	return new(big.Int), new(big.Int), new(big.Int)
}

// setSignatureValues only records the chain ID. The secp256k1 values have no
// meaning for this type; the ML-DSA signature is attached by SignPQTx.
func (tx *PQTx) setSignatureValues(chainID, v, r, s *big.Int) {
	tx.ChainID = chainID
}

func (tx *PQTx) encode(b *bytes.Buffer) error {
	return rlp.Encode(b, tx)
}

func (tx *PQTx) decode(input []byte) error {
	return rlp.DecodeBytes(input, tx)
}

func (tx *PQTx) sigHash(chainID *big.Int) common.Hash {
	return prefixedRlpHash(
		PQTxType,
		[]any{
			chainID,
			tx.Nonce,
			tx.GasTipCap,
			tx.GasFeeCap,
			tx.Gas,
			tx.To,
			tx.Value,
			tx.Data,
			tx.AccessList,
			tx.PublicKey,
		})
}

// PQPublicKey returns a copy of the ML-DSA-44 public key of a post-quantum
// transaction, or nil for any other transaction type.
func (tx *Transaction) PQPublicKey() []byte {
	if inner, ok := tx.inner.(*PQTx); ok {
		return common.CopyBytes(inner.PublicKey)
	}
	if inner, ok := tx.inner.(*PQBlobTx); ok {
		return common.CopyBytes(inner.PublicKey)
	}
	return nil
}

// PQSignature returns a copy of the ML-DSA-44 signature of a post-quantum
// transaction, or nil for any other transaction type.
func (tx *Transaction) PQSignature() []byte {
	if inner, ok := tx.inner.(*PQTx); ok {
		return common.CopyBytes(inner.Signature)
	}
	if inner, ok := tx.inner.(*PQBlobTx); ok {
		return common.CopyBytes(inner.Signature)
	}
	return nil
}

// SignPQTx signs a post-quantum transaction with an ML-DSA-44 key. It sets the
// transaction's public key (and its chain ID, if zero) and returns a new signed
// transaction; tx itself is not modified.
func SignPQTx(tx *Transaction, s Signer, key *pqsig.PrivateKey) (*Transaction, error) {
	inner, ok := tx.inner.(*PQTx)
	if !ok {
		return nil, fmt.Errorf("%w: type %d", ErrNotPQTx, tx.Type())
	}
	cpy := inner.copy().(*PQTx)
	if cpy.ChainID.Sign() == 0 {
		cpy.ChainID = new(big.Int).Set(s.ChainID())
	} else if cpy.ChainID.Cmp(s.ChainID()) != 0 {
		return nil, errInvalidChainID(cpy.ChainID, s.ChainID())
	}
	cpy.PublicKey = key.PublicKey()
	cpy.Signature = nil
	h := cpy.sigHash(s.ChainID())
	sig, err := key.Sign(h[:], pqsig.TxContext)
	if err != nil {
		return nil, err
	}
	cpy.Signature = sig
	return &Transaction{inner: cpy, time: tx.time}, nil
}

// SignNewPQTx creates a post-quantum transaction and signs it.
func SignNewPQTx(key *pqsig.PrivateKey, s Signer, txdata *PQTx) (*Transaction, error) {
	return SignPQTx(NewTx(txdata), s, key)
}

// pqSender verifies the ML-DSA-44 signature of a post-quantum transaction and
// returns the address of the signing key.
func pqSender(tx *Transaction, sighash common.Hash) (common.Address, error) {
	inner, ok := tx.inner.(*PQTx)
	if !ok {
		return common.Address{}, ErrTxTypeNotSupported
	}
	if err := pqsig.Verify(inner.PublicKey, sighash[:], inner.Signature, pqsig.TxContext); err != nil {
		return common.Address{}, fmt.Errorf("%w: %v", ErrInvalidSig, err)
	}
	return pqsig.PubkeyToAddress(inner.PublicKey), nil
}
