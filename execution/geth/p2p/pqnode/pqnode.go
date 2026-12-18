// Copyright 2026 The Ksarovar Authors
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

// Package pqnode implements the post-quantum identity of a Ksarovar network
// node (Phase 2b).
//
// A node keeps its secp256k1 node key: the node ID, the enode URL, the node
// record signature and the discovery protocols are built on it. Next to it, the
// node has a persistent ML-DSA-44 (FIPS 204) node key. The node proves
// possession of that key in every RLPx handshake (package p2p/rlpx).
//
// An ML-DSA-44 public key is 1,312 bytes, too large for a node record (300
// bytes) or an enode URL. Both carry its 32-byte fingerprint instead, the PQ
// node ID:
//
//	keccak256("ksarovar/node/v1" || ML-DSA-44 public key)
//
// in the node record under the key "pqid" and in the enode URL as the query
// parameter "pqid" (64 hex digits).
package pqnode

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
)

// idLabel separates node fingerprints from account addresses, which hash the
// bare public key.
const idLabel = "ksarovar/node/v1"

// URLParam is the enode URL query parameter that holds the PQ node ID.
const URLParam = "pqid"

// ID is the fingerprint of a node's ML-DSA-44 public key.
type ID [32]byte

// ENRKey implements enr.Entry. The record value is the 32-byte ID.
func (ID) ENRKey() string { return "pqid" }

// String returns the ID as 64 hex digits, the form used in enode URLs.
func (id ID) String() string { return hex.EncodeToString(id[:]) }

// ParseID parses the 64 hex digit form of an ID.
func ParseID(s string) (ID, error) {
	var id ID
	b, err := hex.DecodeString(s)
	if err != nil {
		return id, fmt.Errorf("invalid PQ node ID: %v", err)
	}
	if len(b) != len(id) {
		return id, fmt.Errorf("invalid PQ node ID: length %d, want %d hex digits", len(s), 2*len(id))
	}
	copy(id[:], b)
	return id, nil
}

// PubkeyToID returns the ID of an encoded ML-DSA-44 public key. It does not
// validate the key.
func PubkeyToID(pub []byte) ID {
	return ID(crypto.Keccak256Hash([]byte(idLabel), pub))
}

// KeyID returns the ID of a node key.
func KeyID(key *pqsig.PrivateKey) ID {
	return PubkeyToID(key.PublicKey())
}

// LoadKey reads a node key file: the 32-byte ML-DSA-44 seed as 64 hex digits,
// optionally followed by a newline.
func LoadKey(file string) (*pqsig.PrivateKey, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimRight(raw, "\r\n")
	seed := make([]byte, hex.DecodedLen(len(raw)))
	if _, err := hex.Decode(seed, raw); err != nil {
		// Do not wrap err: it quotes a byte of the secret.
		return nil, errors.New("invalid ML-DSA-44 node key file: not hexadecimal")
	}
	return pqsig.NewKeyFromSeed(seed)
}

// SaveKey writes the key to a new file readable only by its owner. It refuses
// to overwrite an existing file, because other nodes pin the identity.
func SaveKey(file string, key *pqsig.PrivateKey) error {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(hex.EncodeToString(key.Seed()) + "\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
