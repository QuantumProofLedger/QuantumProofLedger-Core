// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package params

// Gas parameters of the Ksarovar post-quantum fork (ChainConfig.PostQuantumTime).
const (
	// PQTxPublicKeyBytes and PQTxSignatureBytes are the fixed ML-DSA-44
	// (FIPS 204) encoding sizes carried by every post-quantum transaction.
	PQTxPublicKeyBytes = 1312
	PQTxSignatureBytes = 2420

	// PQTxVerifyGas prices the ML-DSA-44 verification a node performs for
	// every transaction. It equals the VERIFY_MLDSA44 precompile base cost.
	PQTxVerifyGas uint64 = MLDSA44VerifyBaseGas

	// PQTxAuthGas is added to the intrinsic gas (and to the EIP-7623 floor)
	// of every transaction once the post-quantum fork is active. The 3,732
	// authentication bytes stay in block history forever, so they are priced
	// like non-zero calldata (16 gas per byte, EIP-2028), plus the verification
	// work. Because the sizes are fixed, the surcharge is a constant:
	//
	//	12,000 + 16 * (1,312 + 2,420) = 71,712 gas
	//
	// A plain value transfer therefore costs 21,000 + 71,712 = 92,712 gas. The
	// surcharge also bounds block size: at a 60M gas limit at most ~647 plain
	// transfers (about 2.5 MB of signatures and keys) fit in a block.
	PQTxAuthGas uint64 = PQTxVerifyGas + TxDataNonZeroGasEIP2028*(PQTxPublicKeyBytes+PQTxSignatureBytes)

	// ML-DSA verification precompiles. The interface is the EIP-8355 draft
	// (2026-07-30); the base costs are higher than the draft's 6,500 / 9,000 /
	// 13,500. They were measured against the Go standard library ML-DSA that
	// this client uses (pure Go, no assembly) and priced at ecrecover's
	// throughput (3,000 gas for one secp256k1 recovery), using the slower of
	// native arm64 and amd64, rounded up:
	//
	//	            arm64 native   amd64 (Rosetta)   gas at ecrecover parity
	//	ecrecover        23.5 µs           32.4 µs   3,000 (reference)
	//	ML-DSA-44        74 µs            117 µs     9,450 / 10,850 -> 12,000
	//	ML-DSA-65       117 µs            181 µs    14,950 / 16,750 -> 18,000
	//	ML-DSA-87       179 µs            283 µs    22,850 / 26,200 -> 27,000
	//
	// Pricing below cost would let a block of verifications take longer to
	// process than its gas suggests (a denial-of-service vector). Re-measure
	// before production on the real server hardware.
	MLDSA44VerifyBaseGas  uint64 = 12000
	MLDSA65VerifyBaseGas  uint64 = 18000
	MLDSA87VerifyBaseGas  uint64 = 27000
	MLDSAVerifyPerWordGas uint64 = 6 // per 32-byte message word (hashing), as in EIP-8355
)
