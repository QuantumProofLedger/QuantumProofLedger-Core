// Copyright 2024 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package types

import (
	"fmt"
)

const (
	depositRequestSize = 192
)

// DepositLogToRequest unpacks a serialized DepositEvent.
func DepositLogToRequest(data []byte) ([]byte, error) {
	// Ksarovar: a network runs one of two deposit contracts. Their events have
	// the same signature (so the same topic) and differ in length.
	if len(data) == pqDepositLogSize {
		return pqDepositLogToRequest(data), nil
	}
	if len(data) != 576 {
		return nil, fmt.Errorf("deposit wrong length: want 576 (BLS) or %d (ML-DSA-44), have %d", pqDepositLogSize, len(data))
	}

	request := make([]byte, depositRequestSize)
	const (
		pubkeyOffset         = 0
		withdrawalCredOffset = pubkeyOffset + 48
		amountOffset         = withdrawalCredOffset + 32
		signatureOffset      = amountOffset + 8
		indexOffset          = signatureOffset + 96
	)
	// The ABI encodes the position of dynamic elements first. Since there are 5
	// elements, skip over the positional data. The first 32 bytes of dynamic
	// elements also encode their actual length. Skip over that value too.
	b := 32*5 + 32
	// PublicKey is the first element. ABI encoding pads values to 32 bytes, so
	// despite BLS public keys being length 48, the value length here is 64. Then
	// skip over the next length value.
	copy(request[pubkeyOffset:], data[b:b+48])
	b += 48 + 16 + 32
	// WithdrawalCredentials is 32 bytes. Read that value then skip over next
	// length.
	copy(request[withdrawalCredOffset:], data[b:b+32])
	b += 32 + 32
	// Amount is 8 bytes, but it is padded to 32. Skip over it and the next
	// length.
	copy(request[amountOffset:], data[b:b+8])
	b += 8 + 24 + 32
	// Signature is 96 bytes. Skip over it and the next length.
	copy(request[signatureOffset:], data[b:b+96])
	b += 96 + 32
	// Index is 8 bytes.
	copy(request[indexOffset:], data[b:b+8])
	return request, nil
}

// Ksarovar post-quantum Phase 3b: the DepositEvent of
// contracts/src/KsarovarDepositContract.sol carries a 1312-byte ML-DSA-44
// public key and a 2452-byte signature entry (validator ID || ML-DSA-44
// signature). Its EIP-6110 request is the SSZ DepositRequest of the patched
// beacon chain: pubkey(1312) || withdrawal_credentials(32) || amount(8) ||
// signature(2452) || index(8).
const (
	pqPubkeySize     = 1312
	pqSignatureSize  = 2452
	pqDepositReqSize = pqPubkeySize + 32 + 8 + pqSignatureSize + 8 // 3812
	pqDepositLogSize = 32*5 + (32 + pqPubkeySize) + (32 + 32) + (32 + 32) + (32 + (pqSignatureSize+31)/32*32) + (32 + 32)
	pqPubkeyAt       = 32*5 + 32
	pqWithdrawalAt   = pqPubkeyAt + pqPubkeySize + 32
	pqAmountAt       = pqWithdrawalAt + 32 + 32
	pqSignatureAt    = pqAmountAt + 32 + 32
	pqIndexAt        = pqSignatureAt + (pqSignatureSize+31)/32*32 + 32
	PQDepositLogSize = pqDepositLogSize
	PQDepositReqSize = pqDepositReqSize
)

// pqDepositLogToRequest unpacks an ABI-encoded DepositEvent of the ML-DSA-44
// deposit contract (len(data) == pqDepositLogSize). The contract emits the five
// byte strings in order, each length-prefixed and padded to 32 bytes, so the
// offsets are fixed.
func pqDepositLogToRequest(data []byte) []byte {
	r := make([]byte, 0, pqDepositReqSize)
	r = append(r, data[pqPubkeyAt:pqPubkeyAt+pqPubkeySize]...)
	r = append(r, data[pqWithdrawalAt:pqWithdrawalAt+32]...)
	r = append(r, data[pqAmountAt:pqAmountAt+8]...)
	r = append(r, data[pqSignatureAt:pqSignatureAt+pqSignatureSize]...)
	r = append(r, data[pqIndexAt:pqIndexAt+8]...)
	return r
}
