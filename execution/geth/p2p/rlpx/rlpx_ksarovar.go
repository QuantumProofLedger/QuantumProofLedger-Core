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

// Ksarovar Phase 2a: hybrid post-quantum RLPx handshake.
//
// The RLPx v4 handshake derives the session keys from an ephemeral secp256k1
// ECDH exchange. Anyone who records a session today and can later break
// secp256k1 (a quantum computer running Shor's algorithm) can decrypt it.
// Ksarovar adds an ML-KEM-768 (FIPS 203) key encapsulation to the same two
// handshake messages, so no extra round trip is needed:
//
//	auth      initiator -> recipient: a fresh ML-KEM-768 encapsulation key
//	auth-ack  recipient -> initiator: the ML-KEM-768 ciphertext for that key
//
// Both sides then replace the ECDH secret in the RLPx key schedule with
//
//	keccak256("ksarovar/rlpx/hybrid/v1" || ecdhe || mlkem || keccak256(ek) || keccak256(ct))
//
// so the session keys stay secret unless both secp256k1 and ML-KEM-768 are
// broken. The ML-KEM values travel as the first EIP-8 extra list element of
// a version 5 message; RLPx implementations without this change ignore it.
//
// By default a Ksarovar node refuses a peer that does not complete the hybrid
// exchange. Conn.SetAllowClassical (geth flag --rlpx.allowclassical) accepts
// such peers, for a rolling upgrade only.
//
// This file does not change who the peers are: the post-quantum node identities
// of Phase 2b are in identity_ksarovar.go.

package rlpx

import (
	"crypto/mlkem"
	"errors"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rlp"
)

const (
	// hybridVersion is the auth/auth-ack version that carries the ML-KEM field.
	hybridVersion = 5

	// hybridLabel separates the hybrid key derivation from any other use of
	// the same secrets.
	hybridLabel = "ksarovar/rlpx/hybrid/v1"
)

var (
	errClassicalPeer = errors.New("peer did not complete the hybrid post-quantum (ML-KEM-768) handshake")
	errBadKEMField   = errors.New("invalid ML-KEM-768 field in handshake message")
)

// hybridState holds the ML-KEM half of the handshake.
type hybridState struct {
	kemKey        *mlkem.DecapsulationKey768 // initiator only
	kemEncapKey   []byte                     // ek, as sent in auth
	kemCiphertext []byte                     // ct, as sent in auth-ack
	kemSecret     []byte                     // ML-KEM shared secret; nil for a classical handshake
}

// SetAllowClassical sets whether a peer that does not complete the hybrid
// post-quantum key exchange is accepted. It must be called before Handshake.
func (c *Conn) SetAllowClassical(allow bool) {
	c.allowClassical = allow
}

// PostQuantum reports whether the session keys of this connection were derived
// with the hybrid secp256k1 + ML-KEM-768 exchange. Valid after Handshake.
func (c *Conn) PostQuantum() bool {
	return c.postQuantum
}

// hybrid reports whether the ML-KEM exchange completed.
func (h *handshakeState) hybrid() bool {
	return h.kemSecret != nil
}

// offerHybrid generates the initiator's ML-KEM-768 key and attaches its
// encapsulation key to the auth message.
func (h *handshakeState) offerHybrid(msg *authMsgV4) error {
	dk, err := mlkem.GenerateKey768()
	if err != nil {
		return err
	}
	ek := dk.EncapsulationKey().Bytes()
	field, err := rlp.EncodeToBytes(ek)
	if err != nil {
		return err
	}
	h.kemKey, h.kemEncapKey = dk, ek
	msg.Version = hybridVersion
	msg.Rest, err = h.appendIdentity([]rlp.RawValue{field})
	return err
}

// handleHybridAuth runs on the recipient. If the initiator offered an
// encapsulation key, it encapsulates to it. A classical auth is left alone;
// the policy check in Conn.Handshake decides whether it is accepted.
func (h *handshakeState) handleHybridAuth(msg *authMsgV4) error {
	if msg.Version < hybridVersion || len(msg.Rest) == 0 {
		return nil
	}
	var ekBytes []byte
	if err := rlp.DecodeBytes(msg.Rest[0], &ekBytes); err != nil || len(ekBytes) != mlkem.EncapsulationKeySize768 {
		return errBadKEMField
	}
	ek, err := mlkem.NewEncapsulationKey768(ekBytes)
	if err != nil {
		return errBadKEMField
	}
	h.kemEncapKey = ekBytes
	h.kemSecret, h.kemCiphertext = ek.Encapsulate()
	return h.readIdentity(msg.Rest)
}

// answerHybrid attaches the ML-KEM ciphertext to the auth-ack, if the
// initiator offered the hybrid exchange.
func (h *handshakeState) answerHybrid(msg *authRespV4) error {
	if h.kemCiphertext == nil {
		return nil
	}
	field, err := rlp.EncodeToBytes(h.kemCiphertext)
	if err != nil {
		return err
	}
	msg.Version = hybridVersion
	if h.remoteID == nil {
		// The initiator announced no PQ node ID, so it will not read a proof.
		msg.Rest = []rlp.RawValue{field}
		return nil
	}
	msg.Rest, err = h.appendIdentity([]rlp.RawValue{field})
	return err
}

// handleHybridResp runs on the initiator and decapsulates the recipient's
// ciphertext. A classical auth-ack is left alone for the policy check.
func (h *handshakeState) handleHybridResp(msg *authRespV4) error {
	if h.kemKey == nil || msg.Version < hybridVersion || len(msg.Rest) == 0 {
		return nil
	}
	var ct []byte
	if err := rlp.DecodeBytes(msg.Rest[0], &ct); err != nil || len(ct) != mlkem.CiphertextSize768 {
		return errBadKEMField
	}
	secret, err := h.kemKey.Decapsulate(ct)
	if err != nil {
		return errBadKEMField
	}
	h.kemCiphertext, h.kemSecret = ct, secret
	return h.readIdentity(msg.Rest)
}

// hybridSecret mixes the ML-KEM shared secret into the ECDH secret. For a
// classical handshake it returns the ECDH secret unchanged, so the RLPx v4 key
// schedule (and its test vectors) is unaffected.
func (h *handshakeState) hybridSecret(ecdhe []byte) []byte {
	if !h.hybrid() {
		return ecdhe
	}
	return crypto.Keccak256(
		[]byte(hybridLabel),
		ecdhe,
		h.kemSecret,
		crypto.Keccak256(h.kemEncapKey),
		crypto.Keccak256(h.kemCiphertext),
	)
}
