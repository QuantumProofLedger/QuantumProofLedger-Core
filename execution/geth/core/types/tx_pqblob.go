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
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/crypto/pqblob"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/holiman/uint256"
)

// BlobSidecarVersionPQ marks the sidecar of a post-quantum blob transaction
// (PQBlobTx). Its commitments are pqblob Merkle commitments and it carries no
// proofs: every node holds the whole blob and recomputes the commitment, and
// cell proofs (Merkle paths) are derived from the blob when the consensus
// layer asks for them.
const BlobSidecarVersionPQ = byte(0x10)

// PQBlobTx is the Ksarovar post-quantum blob transaction (type PQBlobTxType =
// 0x11, Phase 4a). It has the fields and fee rules of an EIP-4844 blob
// transaction and the authentication of a PQTx: the sender's ML-DSA-44 public
// key and signature instead of v, r, s. Its blob versioned hashes use version
// pqblob.VersionedHashVersion (0x11 since pqblob v2; 0x10 in Phase 4a), not
// KZG's 0x01.
//
// The signed message is
//
//	keccak256(0x11 || rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas,
//	                       gas, to, value, data, accessList, maxFeePerBlobGas,
//	                       blobVersionedHashes, publicKey]))
//
// signed with the FIPS 204 context pqsig.TxContext. The type byte separates it
// from a PQTx signature.
//
// The network form (in the transaction pool and on the wire) is
//
//	0x11 || rlp([[fields...], 0x10, blobs, commitments, proofs])
//
// where proofs must be empty.
type PQBlobTx struct {
	ChainID    *uint256.Int
	Nonce      uint64
	GasTipCap  *uint256.Int // a.k.a. maxPriorityFeePerGas
	GasFeeCap  *uint256.Int // a.k.a. maxFeePerGas
	Gas        uint64
	To         common.Address
	Value      *uint256.Int
	Data       []byte
	AccessList AccessList
	BlobFeeCap *uint256.Int // a.k.a. maxFeePerBlobGas
	BlobHashes []common.Hash

	// Authentication: ML-DSA-44 public key (1312 bytes) and signature (2420 bytes).
	PublicKey []byte
	Signature []byte

	// Sidecar holds the blobs while the transaction is in the pool.
	Sidecar *BlobTxSidecar `rlp:"-"`
}

type pqBlobTxWithBlobs struct {
	Tx          *PQBlobTx
	Version     byte
	Blobs       []kzg4844.Blob
	Commitments []kzg4844.Commitment
	Proofs      []kzg4844.Proof
}

func (tx *PQBlobTx) copy() TxData {
	cpy := &PQBlobTx{
		Nonce:      tx.Nonce,
		To:         tx.To,
		Data:       common.CopyBytes(tx.Data),
		Gas:        tx.Gas,
		AccessList: make(AccessList, len(tx.AccessList)),
		BlobHashes: make([]common.Hash, len(tx.BlobHashes)),
		Value:      new(uint256.Int),
		ChainID:    new(uint256.Int),
		GasTipCap:  new(uint256.Int),
		GasFeeCap:  new(uint256.Int),
		BlobFeeCap: new(uint256.Int),
		PublicKey:  common.CopyBytes(tx.PublicKey),
		Signature:  common.CopyBytes(tx.Signature),
	}
	copy(cpy.AccessList, tx.AccessList)
	copy(cpy.BlobHashes, tx.BlobHashes)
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
	if tx.BlobFeeCap != nil {
		cpy.BlobFeeCap.Set(tx.BlobFeeCap)
	}
	if tx.Sidecar != nil {
		cpy.Sidecar = tx.Sidecar.Copy()
	}
	return cpy
}

// accessors for innerTx.
func (tx *PQBlobTx) txType() byte           { return PQBlobTxType }
func (tx *PQBlobTx) chainID() *big.Int      { return tx.ChainID.ToBig() }
func (tx *PQBlobTx) accessList() AccessList { return tx.AccessList }
func (tx *PQBlobTx) data() []byte           { return tx.Data }
func (tx *PQBlobTx) gas() uint64            { return tx.Gas }
func (tx *PQBlobTx) gasFeeCap() *big.Int    { return tx.GasFeeCap.ToBig() }
func (tx *PQBlobTx) gasTipCap() *big.Int    { return tx.GasTipCap.ToBig() }
func (tx *PQBlobTx) gasPrice() *big.Int     { return tx.GasFeeCap.ToBig() }
func (tx *PQBlobTx) value() *big.Int        { return tx.Value.ToBig() }
func (tx *PQBlobTx) nonce() uint64          { return tx.Nonce }
func (tx *PQBlobTx) to() *common.Address    { tmp := tx.To; return &tmp }

func (tx *PQBlobTx) effectiveGasPrice(dst *big.Int, baseFee *big.Int) *big.Int {
	if baseFee == nil {
		return dst.Set(tx.GasFeeCap.ToBig())
	}
	tip := dst.Sub(tx.GasFeeCap.ToBig(), baseFee)
	if tip.Cmp(tx.GasTipCap.ToBig()) > 0 {
		tip.Set(tx.GasTipCap.ToBig())
	}
	return tip.Add(tip, baseFee)
}

// rawSignatureValues returns zero V, R, S: there is no secp256k1 signature.
func (tx *PQBlobTx) rawSignatureValues() (v, r, s *big.Int) {
	return new(big.Int), new(big.Int), new(big.Int)
}

// setSignatureValues only records the chain ID (see PQTx).
func (tx *PQBlobTx) setSignatureValues(chainID, v, r, s *big.Int) {
	tx.ChainID.SetFromBig(chainID)
}

func (tx *PQBlobTx) encode(b *bytes.Buffer) error {
	if tx.Sidecar == nil {
		return rlp.Encode(b, tx)
	}
	if tx.Sidecar.Version != BlobSidecarVersionPQ {
		return fmt.Errorf("post-quantum blob transaction with sidecar version %d", tx.Sidecar.Version)
	}
	return rlp.Encode(b, &pqBlobTxWithBlobs{
		Tx:          tx,
		Version:     tx.Sidecar.Version,
		Blobs:       tx.Sidecar.Blobs,
		Commitments: tx.Sidecar.Commitments,
		Proofs:      tx.Sidecar.Proofs,
	})
}

func (tx *PQBlobTx) decode(input []byte) error {
	// Canonical form [chainID, nonce, ...] or network form [[chainID, ...], version, ...]
	// (see BlobTx.decode).
	firstElem, _, err := rlp.SplitList(input)
	if err != nil {
		return err
	}
	kind, _, _, err := rlp.Split(firstElem)
	if err != nil {
		return err
	}
	if kind != rlp.List {
		return rlp.DecodeBytes(input, tx)
	}
	var payload pqBlobTxWithBlobs
	if err := rlp.DecodeBytes(input, &payload); err != nil {
		return err
	}
	if payload.Version != BlobSidecarVersionPQ {
		return fmt.Errorf("post-quantum blob transaction with sidecar version %d", payload.Version)
	}
	if len(payload.Proofs) != 0 {
		return errors.New("post-quantum blob transaction sidecar must not carry proofs")
	}
	*tx = *payload.Tx
	tx.Sidecar = &BlobTxSidecar{
		Version:     payload.Version,
		Blobs:       payload.Blobs,
		Commitments: payload.Commitments,
	}
	return nil
}

func (tx *PQBlobTx) sigHash(chainID *big.Int) common.Hash {
	return prefixedRlpHash(
		PQBlobTxType,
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
			tx.BlobFeeCap,
			tx.BlobHashes,
			tx.PublicKey,
		})
}

// blobTxData is implemented by the transaction types that carry blobs (BlobTx
// and PQBlobTx). The blob accessors of Transaction go through it.
type blobTxData interface {
	TxData
	blobGas() uint64
	blobFeeCapU256() *uint256.Int
	blobHashList() []common.Hash
	blobSidecar() *BlobTxSidecar
	withoutBlobSidecar() TxData
	withBlobSidecar(*BlobTxSidecar) TxData
}

func (tx *BlobTx) blobFeeCapU256() *uint256.Int { return tx.BlobFeeCap }
func (tx *BlobTx) blobHashList() []common.Hash  { return tx.BlobHashes }
func (tx *BlobTx) blobSidecar() *BlobTxSidecar  { return tx.Sidecar }
func (tx *BlobTx) withoutBlobSidecar() TxData   { return tx.withoutSidecar() }
func (tx *BlobTx) withBlobSidecar(sc *BlobTxSidecar) TxData {
	return tx.withSidecar(sc)
}

func (tx *PQBlobTx) blobGas() uint64 {
	return params.BlobTxBlobGasPerBlob * uint64(len(tx.BlobHashes))
}
func (tx *PQBlobTx) blobFeeCapU256() *uint256.Int { return tx.BlobFeeCap }
func (tx *PQBlobTx) blobHashList() []common.Hash  { return tx.BlobHashes }
func (tx *PQBlobTx) blobSidecar() *BlobTxSidecar  { return tx.Sidecar }
func (tx *PQBlobTx) withoutBlobSidecar() TxData {
	cpy := *tx
	cpy.Sidecar = nil
	return &cpy
}
func (tx *PQBlobTx) withBlobSidecar(sc *BlobTxSidecar) TxData {
	cpy := *tx
	cpy.Sidecar = sc
	return &cpy
}

// IsBlobTxType reports whether a transaction type carries blobs: the EIP-4844
// type and the Ksarovar post-quantum blob type.
func IsBlobTxType(t byte) bool {
	return t == BlobTxType || t == PQBlobTxType
}

// IsBlobTx reports whether the transaction carries blobs (see IsBlobTxType).
func (tx *Transaction) IsBlobTx() bool {
	return IsBlobTxType(tx.Type())
}

// NewPQBlobTxSidecar builds the sidecar of a post-quantum blob transaction:
// the blobs and their pqblob commitments.
func NewPQBlobTxSidecar(blobs []kzg4844.Blob) (*BlobTxSidecar, error) {
	commitments := make([]kzg4844.Commitment, len(blobs))
	for i := range blobs {
		c, err := pqblob.Commit(&blobs[i])
		if err != nil {
			return nil, fmt.Errorf("blob %d: %w", i, err)
		}
		commitments[i] = c
	}
	return &BlobTxSidecar{Version: BlobSidecarVersionPQ, Blobs: blobs, Commitments: commitments}, nil
}

// SignPQBlobTx signs a post-quantum blob transaction with an ML-DSA-44 key
// (see SignPQTx). The sidecar is kept.
func SignPQBlobTx(tx *Transaction, s Signer, key *pqsig.PrivateKey) (*Transaction, error) {
	inner, ok := tx.inner.(*PQBlobTx)
	if !ok {
		return nil, fmt.Errorf("%w: type %d", ErrNotPQTx, tx.Type())
	}
	cpy := inner.copy().(*PQBlobTx)
	if cpy.ChainID.IsZero() {
		cpy.ChainID = uint256.MustFromBig(s.ChainID())
	} else if cpy.ChainID.ToBig().Cmp(s.ChainID()) != 0 {
		return nil, errInvalidChainID(cpy.ChainID.ToBig(), s.ChainID())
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

// pqBlobSender verifies the ML-DSA-44 signature of a post-quantum blob
// transaction and returns the address of the signing key.
func pqBlobSender(tx *Transaction, sighash common.Hash) (common.Address, error) {
	inner, ok := tx.inner.(*PQBlobTx)
	if !ok {
		return common.Address{}, ErrTxTypeNotSupported
	}
	if err := pqsig.Verify(inner.PublicKey, sighash[:], inner.Signature, pqsig.TxContext); err != nil {
		return common.Address{}, fmt.Errorf("%w: %v", ErrInvalidSig, err)
	}
	return pqsig.PubkeyToAddress(inner.PublicKey), nil
}
