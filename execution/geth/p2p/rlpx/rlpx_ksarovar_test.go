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

package rlpx

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/mlkem"
	"errors"
	"io"
	"net"
	"testing"

	"github.com/ethereum/go-ethereum/crypto/ecies"
	"github.com/ethereum/go-ethereum/rlp"
)

// Two patched nodes complete the hybrid exchange and can talk.
func TestHybridHandshake(t *testing.T) {
	p1, p2 := createPeers(t)
	defer p1.Close()
	defer p2.Close()
	if !p1.PostQuantum() || !p2.PostQuantum() {
		t.Fatalf("expected a post-quantum session, got initiator=%v recipient=%v", p1.PostQuantum(), p2.PostQuantum())
	}
	checkMsgReadWrite(t, p1, p2, 7, []byte("hybrid"))
	checkMsgReadWrite(t, p2, p1, 8, []byte("both ways"))
}

// classicalInitiator runs an RLPx v4 initiator that does not offer ML-KEM,
// like an unpatched node. It returns the secrets it derived.
func classicalInitiator(conn io.ReadWriter, prv *ecdsa.PrivateKey, remote *ecdsa.PublicKey) (Secrets, *authRespV4, error) {
	h := handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(remote)}
	msg, err := h.makeAuthMsg(prv)
	if err != nil {
		return Secrets{}, nil, err
	}
	msg.Version, msg.Rest = 4, nil
	h.hybridState = hybridState{}
	packet, err := h.sealEIP8(msg)
	if err != nil {
		return Secrets{}, nil, err
	}
	if _, err := conn.Write(packet); err != nil {
		return Secrets{}, nil, err
	}
	resp := new(authRespV4)
	respPacket, err := h.readMsg(resp, prv, conn)
	if err != nil {
		return Secrets{}, nil, err
	}
	if err := h.handleAuthResp(resp); err != nil {
		return Secrets{}, nil, err
	}
	sec, err := h.secrets(packet, respPacket)
	return sec, resp, err
}

// classicalRecipient runs an RLPx v4 recipient that ignores the ML-KEM offer,
// like an unpatched node.
func classicalRecipient(conn io.ReadWriter, prv *ecdsa.PrivateKey) (Secrets, error) {
	var h handshakeState
	auth := new(authMsgV4)
	authPacket, err := h.readMsg(auth, prv, conn)
	if err != nil {
		return Secrets{}, err
	}
	auth.Version, auth.Rest = 4, nil // ignore the EIP-8 extra field
	if err := h.handleAuthMsg(auth, prv); err != nil {
		return Secrets{}, err
	}
	resp, err := h.makeAuthResp()
	if err != nil {
		return Secrets{}, err
	}
	respPacket, err := h.sealEIP8(resp)
	if err != nil {
		return Secrets{}, err
	}
	if _, err := conn.Write(respPacket); err != nil {
		return Secrets{}, err
	}
	return h.secrets(authPacket, respPacket)
}

func TestClassicalInitiator(t *testing.T) {
	for _, allow := range []bool{false, true} {
		conn1, conn2 := net.Pipe()
		key1, key2 := newkey(), newkey()
		recipient := NewConn(conn2, nil)
		recipient.SetAllowClassical(allow)

		errc := make(chan error, 1)
		go func() { _, err := recipient.Handshake(key2); errc <- err }()

		sec, resp, err := classicalInitiator(conn1, key1, &key2.PublicKey)
		if err != nil {
			t.Fatalf("allow=%v: classical initiator: %v", allow, err)
		}
		if resp.Version != 4 || len(resp.Rest) != 0 {
			t.Fatalf("allow=%v: recipient answered a classical auth with ML-KEM fields (version %d)", allow, resp.Version)
		}
		herr := <-errc
		if !allow {
			if !errors.Is(herr, errClassicalPeer) {
				t.Fatalf("default policy: want errClassicalPeer, got %v", herr)
			}
			conn1.Close()
			conn2.Close()
			continue
		}
		if herr != nil {
			t.Fatalf("allow=true: recipient rejected classical peer: %v", herr)
		}
		if recipient.PostQuantum() {
			t.Fatal("classical session reported as post-quantum")
		}
		initiator := NewConn(conn1, nil)
		initiator.InitWithSecrets(sec)
		checkMsgReadWrite(t, recipient, initiator, 9, []byte("classical"))
		conn1.Close()
		conn2.Close()
	}
}

func TestClassicalRecipient(t *testing.T) {
	for _, allow := range []bool{false, true} {
		conn1, conn2 := net.Pipe()
		key1, key2 := newkey(), newkey()
		initiator := NewConn(conn1, &key2.PublicKey)
		initiator.SetAllowClassical(allow)

		type result struct {
			sec Secrets
			err error
		}
		resc := make(chan result, 1)
		go func() { s, err := classicalRecipient(conn2, key2); resc <- result{s, err} }()

		_, herr := initiator.Handshake(key1)
		res := <-resc
		if res.err != nil {
			t.Fatalf("allow=%v: classical recipient: %v", allow, res.err)
		}
		if !allow {
			if !errors.Is(herr, errClassicalPeer) {
				t.Fatalf("default policy: want errClassicalPeer, got %v", herr)
			}
			conn1.Close()
			conn2.Close()
			continue
		}
		if herr != nil {
			t.Fatalf("allow=true: initiator rejected classical peer: %v", herr)
		}
		if initiator.PostQuantum() {
			t.Fatal("classical session reported as post-quantum")
		}
		recipient := NewConn(conn2, nil)
		recipient.InitWithSecrets(res.sec)
		checkMsgReadWrite(t, recipient, initiator, 10, []byte("rolling upgrade"))
		conn1.Close()
		conn2.Close()
	}
}

// A version 5 auth whose ML-KEM field is malformed is an error, not a silent
// fallback to the classical handshake.
func TestHybridMalformedAuth(t *testing.T) {
	key1, key2 := newkey(), newkey()
	bad := map[string][]byte{
		"short key":    make([]byte, mlkem.EncapsulationKeySize768-1),
		"long key":     make([]byte, mlkem.EncapsulationKeySize768+1),
		"not a string": nil,
	}
	for name, field := range bad {
		init := handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(&key2.PublicKey)}
		msg, err := init.makeAuthMsg(key1)
		if err != nil {
			t.Fatal(err)
		}
		if field == nil {
			msg.Rest = []rlp.RawValue{{0xc0}} // empty list
		} else {
			enc, _ := rlp.EncodeToBytes(field)
			msg.Rest = []rlp.RawValue{enc}
		}
		var recv handshakeState
		if err := recv.handleAuthMsg(msg, key2); !errors.Is(err, errBadKEMField) {
			t.Errorf("%s: want errBadKEMField, got %v", name, err)
		}
	}
}

func TestHybridMalformedResp(t *testing.T) {
	key1, key2 := newkey(), newkey()
	init := handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(&key2.PublicKey)}
	if _, err := init.makeAuthMsg(key1); err != nil {
		t.Fatal(err)
	}
	resp := &authRespV4{Version: hybridVersion}
	copy(resp.RandomPubkey[:], exportPubkey(&init.randomPrivKey.PublicKey))
	enc, _ := rlp.EncodeToBytes(make([]byte, mlkem.CiphertextSize768-1))
	resp.Rest = []rlp.RawValue{enc}
	if err := init.handleAuthResp(resp); !errors.Is(err, errBadKEMField) {
		t.Fatalf("want errBadKEMField, got %v", err)
	}
}

// The hybrid handshake messages must fit the 2048-byte limit that every RLPx
// implementation (including unpatched geth) applies, even with maximum padding.
func TestHybridMessageSize(t *testing.T) {
	key1, key2 := newkey(), newkey()
	init := handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(&key2.PublicKey)}
	auth, err := init.makeAuthMsg(key1)
	if err != nil {
		t.Fatal(err)
	}
	var recv handshakeState
	if err := recv.handleAuthMsg(auth, key2); err != nil {
		t.Fatal(err)
	}
	ack, err := recv.makeAuthResp()
	if err != nil {
		t.Fatal(err)
	}
	const maxPadding = 199
	for name, msg := range map[string]interface{}{"auth": auth, "auth-ack": ack} {
		enc, err := rlp.EncodeToBytes(msg)
		if err != nil {
			t.Fatal(err)
		}
		if size := len(enc) + maxPadding + eciesOverhead; size > 2048 {
			t.Errorf("%s: worst-case size %d exceeds 2048", name, size)
		} else {
			t.Logf("%s: worst-case size %d bytes", name, size)
		}
	}
}

// Both sides derive the same hybrid secret, it differs from the classical one,
// and it depends on the ML-KEM secret.
func TestHybridSecret(t *testing.T) {
	key1, key2 := newkey(), newkey()
	init := handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(&key2.PublicKey)}
	auth, err := init.makeAuthMsg(key1)
	if err != nil {
		t.Fatal(err)
	}
	var recv handshakeState
	if err := recv.handleAuthMsg(auth, key2); err != nil {
		t.Fatal(err)
	}
	ack, err := recv.makeAuthResp()
	if err != nil {
		t.Fatal(err)
	}
	if err := init.handleAuthResp(ack); err != nil {
		t.Fatal(err)
	}
	if !init.hybrid() || !recv.hybrid() {
		t.Fatal("ML-KEM exchange did not complete")
	}
	if !bytes.Equal(init.kemSecret, recv.kemSecret) {
		t.Fatal("ML-KEM secrets differ")
	}
	ecdhe := bytes.Repeat([]byte{0x42}, 32)
	a, b := init.hybridSecret(ecdhe), recv.hybridSecret(ecdhe)
	if !bytes.Equal(a, b) {
		t.Fatal("hybrid secrets differ between initiator and recipient")
	}
	if bytes.Equal(a, ecdhe) {
		t.Fatal("hybrid secret equals the ECDH secret")
	}
	recv.kemSecret = append([]byte(nil), recv.kemSecret...)
	recv.kemSecret[0] ^= 1
	if bytes.Equal(a, recv.hybridSecret(ecdhe)) {
		t.Fatal("hybrid secret does not depend on the ML-KEM secret")
	}
	var classical handshakeState
	if !bytes.Equal(classical.hybridSecret(ecdhe), ecdhe) {
		t.Fatal("classical handshake must keep the RLPx v4 secret")
	}
}
