// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package vm

import (
	"crypto/mldsa"
	"maps"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
)

// Ksarovar post-quantum fork: ML-DSA verification precompiles.
//
// The interface follows the EIP-8355 draft (2026-07-30) exactly, so contracts
// written against it stay compatible if Ethereum adopts it:
//
//	address 0x12 VERIFY_MLDSA44, 0x13 VERIFY_MLDSA65, 0x14 VERIFY_MLDSA87
//	input   pubkey (PK_LEN) ++ signature (SIG_LEN) ++ message (rest, may be empty)
//	output  always 32 bytes: 0x00..01 valid, 0x00..00 invalid/malformed/short
//	gas     BASE + 6 * ceil(max(0, len - PK_LEN - SIG_LEN) / 32)
//	context always the empty FIPS 204 context string
//
// The precompile never returns an error, so a call never reverts because of a
// bad signature or bad input; only running out of gas ends it abnormally.
//
// Transaction signatures use the context string "ksarovar/tx/v1" (see
// crypto/pqsig), so a transaction signature never verifies here and a message
// signed for a contract can never be replayed as a transaction.
var (
	mldsa44VerifyAddress = common.BytesToAddress([]byte{0x12})
	mldsa65VerifyAddress = common.BytesToAddress([]byte{0x13})
	mldsa87VerifyAddress = common.BytesToAddress([]byte{0x14})

	// PrecompiledContractsKsarovarPQ is the Osaka set plus the three ML-DSA
	// verifiers. It is active when the post-quantum fork is.
	PrecompiledContractsKsarovarPQ = func() PrecompiledContracts {
		pc := maps.Clone(PrecompiledContractsOsaka)
		pc[mldsa44VerifyAddress] = &mldsaVerify{params: mldsa.MLDSA44(), baseGas: params.MLDSA44VerifyBaseGas, name: "VERIFY_MLDSA44"}
		pc[mldsa65VerifyAddress] = &mldsaVerify{params: mldsa.MLDSA65(), baseGas: params.MLDSA65VerifyBaseGas, name: "VERIFY_MLDSA65"}
		pc[mldsa87VerifyAddress] = &mldsaVerify{params: mldsa.MLDSA87(), baseGas: params.MLDSA87VerifyBaseGas, name: "VERIFY_MLDSA87"}
		return pc
	}()

	PrecompiledAddressesKsarovarPQ = func() []common.Address {
		addrs := make([]common.Address, 0, len(PrecompiledContractsKsarovarPQ))
		for k := range PrecompiledContractsKsarovarPQ {
			addrs = append(addrs, k)
		}
		return addrs
	}()
)

type mldsaVerify struct {
	params  mldsa.Parameters
	baseGas uint64
	name    string
}

func (c *mldsaVerify) fixedLen() int {
	return c.params.PublicKeySize() + c.params.SignatureSize()
}

// RequiredGas returns BASE + 6 per (rounded-up) 32-byte word of message.
func (c *mldsaVerify) RequiredGas(input []byte) uint64 {
	msgLen := len(input) - c.fixedLen()
	if msgLen <= 0 {
		return c.baseGas
	}
	return c.baseGas + params.MLDSAVerifyPerWordGas*toWordSize(uint64(msgLen))
}

func (c *mldsaVerify) Run(input []byte) ([]byte, error) {
	pkLen, fixed := c.params.PublicKeySize(), c.fixedLen()
	if len(input) < fixed {
		return make([]byte, 32), nil
	}
	pk, err := mldsa.NewPublicKey(c.params, input[:pkLen])
	if err != nil {
		return make([]byte, 32), nil
	}
	if err := mldsa.Verify(pk, input[fixed:], input[pkLen:fixed], nil); err != nil {
		return make([]byte, 32), nil
	}
	return common.LeftPadBytes([]byte{1}, 32), nil
}

func (c *mldsaVerify) Name() string { return c.name }
