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

// Ksarovar Phase 2b: post-quantum node identities in the RLPx handshake.
//
// The RLPx handshake authenticates the peers with their static secp256k1 node
// keys. An attacker who can break secp256k1 could impersonate a node while a
// connection is being made. In Phase 2b each node also has an ML-DSA-44 node
// key (package p2p/pqnode) and proves possession of it in every handshake.
//
// An ML-DSA-44 public key and signature (3,732 bytes) do not fit the 2,048-byte
// handshake messages, so those only announce the 32-byte PQ node IDs. The keys
// and signatures follow as the first frame in each direction, inside the new
// encrypted session and before the devp2p Hello. The two frames cross on the
// wire, so this costs no extra round trip:
//
//	auth      initiator -> recipient: ..., ML-KEM-768 encapsulation key, PQ node ID
//	auth-ack  recipient -> initiator: ..., ML-KEM-768 ciphertext, PQ node ID
//	proof     both directions:        [ML-DSA-44 public key, signature]
//
// The signature covers the role of the signer and the whole handshake:
//
//	transcript = keccak256(
//	    initiator static key || recipient static key ||            secp256k1
//	    initiator ephemeral key || recipient ephemeral key ||      secp256k1
//	    keccak256(auth packet) || keccak256(auth-ack packet) ||
//	    keccak256(ek) || keccak256(ct) ||                          ML-KEM-768
//	    initiator PQ node ID || recipient PQ node ID ||
//	    keccak256(binderLabel || hybrid session secret))
//
// Every input has a fixed size. Both identities are signed, so a signature is
// valid for one pair of nodes only; the role keeps a signature from being
// reflected to its signer; and the fresh keys and the session secret tie it to
// this one session, so an attacker in the middle, who shares a different secret
// with each side, cannot forward it.
//
// The fields are a compatible extension: a Phase 2a node ignores the PQ node
// ID, and no proof is exchanged unless both sides announced one. By default a
// node with an identity refuses a peer without one.

package rlpx

import (
	"crypto/ecdsa"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/ecies"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
	"github.com/ethereum/go-ethereum/rlp"
)

const (
	// identityContext is the FIPS 204 context string of identity signatures. It
	// keeps them apart from every other use of ML-DSA keys in Ksarovar.
	identityContext = "ksarovar/rlpx/identity/v1"

	// binderLabel separates the session binder from the RLPx session keys,
	// which are derived from the same secret.
	binderLabel = "ksarovar/rlpx/identity-binder/v1"

	// identityMsg is the message code of the proof frame. It is the last code
	// of the devp2p base protocol range, which no base protocol message uses.
	identityMsg = 0x0f

	roleInitiator = "initiator"
	roleRecipient = "recipient"
)

var (
	errNoIdentity    = errors.New("peer did not prove a post-quantum (ML-DSA-44) node identity")
	errBadIDField    = errors.New("invalid PQ node ID field in handshake message")
	errBadIDProof    = errors.New("invalid post-quantum identity proof")
	errIDKeyMismatch = errors.New("post-quantum node key does not match the announced PQ node ID")
)

// identityState holds the ML-DSA half of the handshake.
type identityState struct {
	idKey      *pqsig.PrivateKey // nil: this side has no PQ identity
	static     *ecdsa.PublicKey  // our static secp256k1 key
	localID    pqnode.ID
	remoteID   *pqnode.ID // as announced by the peer; nil if it did not
	transcript []byte     // set by secrets if both sides announced an ID
}

// identityProof is the message that proves a PQ node identity.
type identityProof struct {
	PublicKey []byte
	Signature []byte

	// Ignore additional fields (forward compatibility)
	Rest []rlp.RawValue `rlp:"tail"`
}

// SetIdentity gives this side of the connection a post-quantum node identity.
// The peer must then prove its own, unless allowMissing is set. It must be
// called before Handshake. Without an identity the connection behaves like a
// Phase 2a node.
func (c *Conn) SetIdentity(key *pqsig.PrivateKey, allowMissing bool) {
	c.identity = key
	c.allowNoIdentity = allowMissing
}

// PeerIdentity returns the post-quantum node ID that the peer proved to own.
// It returns false if the handshake did not include a proof.
func (c *Conn) PeerIdentity() (pqnode.ID, bool) {
	if c.peerIdentity == nil {
		return pqnode.ID{}, false
	}
	return *c.peerIdentity, true
}

func (h *identityState) setIdentity(key *pqsig.PrivateKey, static *ecdsa.PublicKey) {
	if key != nil {
		h.idKey, h.static, h.localID = key, static, pqnode.KeyID(key)
	}
}

// appendIdentity adds our PQ node ID to the extra fields of a handshake message.
func (h *identityState) appendIdentity(rest []rlp.RawValue) ([]rlp.RawValue, error) {
	if h.idKey == nil {
		return rest, nil
	}
	field, err := rlp.EncodeToBytes(h.localID)
	if err != nil {
		return nil, err
	}
	return append(rest, field), nil
}

// readIdentity reads the peer's PQ node ID, the second extra field of a hybrid
// handshake message.
func (h *identityState) readIdentity(rest []rlp.RawValue) error {
	if len(rest) < 2 {
		return nil
	}
	var id pqnode.ID
	if err := rlp.DecodeBytes(rest[1], &id); err != nil {
		return errBadIDField
	}
	h.remoteID = &id
	return nil
}

// provesIdentity reports whether both sides announced a PQ node ID, so that
// the proofs are exchanged.
func (h *handshakeState) provesIdentity() bool {
	return h.hybrid() && h.idKey != nil && h.remoteID != nil
}

// setTranscript computes the hash that both sides sign. secret is the hybrid
// session secret.
func (h *handshakeState) setTranscript(auth, authResp, secret []byte) {
	if !h.provesIdentity() {
		return
	}
	var (
		initStatic, respStatic = exportPubkey(h.remote), exportPubkey(ecies.ImportECDSAPublic(h.static))
		initEph, respEph       = exportPubkey(h.remoteRandomPub), exportPubkey(&h.randomPrivKey.PublicKey)
		initID, respID         = *h.remoteID, h.localID
	)
	if h.initiator {
		initStatic, respStatic = respStatic, initStatic
		initEph, respEph = respEph, initEph
		initID, respID = respID, initID
	}
	h.transcript = crypto.Keccak256(
		initStatic, respStatic,
		initEph, respEph,
		crypto.Keccak256(auth), crypto.Keccak256(authResp),
		crypto.Keccak256(h.kemEncapKey), crypto.Keccak256(h.kemCiphertext),
		initID[:], respID[:],
		crypto.Keccak256([]byte(binderLabel), secret),
	)
}

// identityMessage is the message signed by the side with the given role.
func identityMessage(role string, transcript []byte) []byte {
	return append([]byte(role), transcript...)
}

// makeProof signs the transcript with our node key.
func (h *handshakeState) makeProof() ([]byte, error) {
	role := roleRecipient
	if h.initiator {
		role = roleInitiator
	}
	sig, err := h.idKey.Sign(identityMessage(role, h.transcript), identityContext)
	if err != nil {
		return nil, err
	}
	return rlp.EncodeToBytes(&identityProof{PublicKey: h.idKey.PublicKey(), Signature: sig})
}

// checkProof verifies the peer's proof against the PQ node ID it announced.
func (h *handshakeState) checkProof(data []byte) error {
	var proof identityProof
	if err := rlp.DecodeBytes(data, &proof); err != nil {
		return errBadIDProof
	}
	if pqnode.PubkeyToID(proof.PublicKey) != *h.remoteID {
		return errIDKeyMismatch
	}
	role := roleInitiator
	if h.initiator {
		role = roleRecipient
	}
	if err := pqsig.Verify(proof.PublicKey, identityMessage(role, h.transcript), proof.Signature, identityContext); err != nil {
		return fmt.Errorf("%w: %v", errBadIDProof, err)
	}
	return nil
}

// proveIdentity exchanges and checks the identity proofs. It runs after the
// session keys are set up and before any other message.
func (c *Conn) proveIdentity(h *handshakeState) error {
	if !h.provesIdentity() {
		if c.identity != nil && h.hybrid() && !c.allowNoIdentity {
			return errNoIdentity
		}
		// Either we have no identity, or the peer is accepted without one. A
		// peer without ML-KEM only gets here if SetAllowClassical is on.
		return nil
	}
	proof, err := h.makeProof()
	if err != nil {
		return err
	}
	// Both sides write first, so the write must not block the read.
	werr := make(chan error, 1)
	go func() {
		_, err := c.Write(identityMsg, proof)
		werr <- err
	}()
	code, data, _, rerr := c.Read()
	if rerr == nil {
		if code != identityMsg {
			rerr = fmt.Errorf("%w: unexpected message code %d", errBadIDProof, code)
		} else {
			rerr = h.checkProof(data)
		}
	}
	err = <-werr
	if rerr != nil {
		return rerr
	}
	if err != nil {
		return err
	}
	c.peerIdentity = h.remoteID
	return nil
}
