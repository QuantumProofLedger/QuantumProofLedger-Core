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
	"crypto/ecdsa"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto/ecies"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
	"github.com/ethereum/go-ethereum/rlp"
)

func newPQKey(t testing.TB) *pqsig.PrivateKey {
	t.Helper()
	key, err := pqsig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

type hsResult struct {
	conn *Conn
	pub  *ecdsa.PublicKey
	err  error
}

// handshakePair runs Handshake on both ends of a TCP connection. Each end is
// closed if its handshake fails, as the p2p server does.
func handshakePair(t *testing.T, initKey, respKey *ecdsa.PrivateKey, setup func(init, resp *Conn)) (init, resp hsResult) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	fd1, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	fd2, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fd1.Close(); fd2.Close() })
	init.conn, resp.conn = NewConn(fd1, &respKey.PublicKey), NewConn(fd2, nil)
	setup(init.conn, resp.conn)

	run := func(r *hsResult, key *ecdsa.PrivateKey) {
		r.conn.SetDeadline(time.Now().Add(5 * time.Second))
		if r.pub, r.err = r.conn.Handshake(key); r.err != nil {
			r.conn.Close()
		}
	}
	done := make(chan struct{})
	go func() { run(&resp, respKey); close(done) }()
	run(&init, initKey)
	<-done
	return init, resp
}

func TestIdentityHandshake(t *testing.T) {
	pq1, pq2 := newPQKey(t), newPQKey(t)
	init, resp := handshakePair(t, newkey(), newkey(), func(i, r *Conn) {
		i.SetIdentity(pq1, false)
		r.SetIdentity(pq2, false)
	})
	if init.err != nil || resp.err != nil {
		t.Fatalf("handshake failed: initiator %v, recipient %v", init.err, resp.err)
	}
	if id, ok := init.conn.PeerIdentity(); !ok || id != pqnode.KeyID(pq2) {
		t.Fatalf("initiator: wrong peer identity %v %v", id, ok)
	}
	if id, ok := resp.conn.PeerIdentity(); !ok || id != pqnode.KeyID(pq1) {
		t.Fatalf("recipient: wrong peer identity %v %v", id, ok)
	}
	// The session works after the proofs, in both directions.
	checkMsgReadWrite(t, init.conn, resp.conn, 0, []byte("hello"))
	checkMsgReadWrite(t, resp.conn, init.conn, 0, []byte("hello back"))
}

// A peer without an identity (Phase 2a) is refused unless it is allowed, on
// either side of the connection. The peer itself is not affected by the new
// handshake field.
func TestIdentityMissing(t *testing.T) {
	for _, allow := range []bool{false, true} {
		for _, newSide := range []string{"initiator", "recipient"} {
			init, resp := handshakePair(t, newkey(), newkey(), func(i, r *Conn) {
				if newSide == "initiator" {
					i.SetIdentity(newPQKey(t), allow)
				} else {
					r.SetIdentity(newPQKey(t), allow)
				}
			})
			upgraded, old := init, resp
			if newSide == "recipient" {
				upgraded, old = resp, init
			}
			if old.err != nil {
				t.Fatalf("%s allow=%v: Phase 2a side failed: %v", newSide, allow, old.err)
			}
			if !allow {
				if !errors.Is(upgraded.err, errNoIdentity) {
					t.Fatalf("%s: want errNoIdentity, got %v", newSide, upgraded.err)
				}
				continue
			}
			if upgraded.err != nil {
				t.Fatalf("%s allow=true: %v", newSide, upgraded.err)
			}
			if _, ok := upgraded.conn.PeerIdentity(); ok {
				t.Fatalf("%s: identity reported for a peer that proved none", newSide)
			}
			if !upgraded.conn.PostQuantum() {
				t.Fatalf("%s: session is not hybrid", newSide)
			}
			checkMsgReadWrite(t, old.conn, upgraded.conn, 3, []byte("rolling upgrade"))
			checkMsgReadWrite(t, upgraded.conn, old.conn, 4, []byte("rolling upgrade"))
		}
	}
}

// --rlpx.allowclassical still admits peers without ML-KEM, which cannot prove
// an identity either.
func TestIdentityClassicalPeer(t *testing.T) {
	for _, allow := range []bool{false, true} {
		conn1, conn2 := net.Pipe()
		key1, key2 := newkey(), newkey()
		recipient := NewConn(conn2, nil)
		recipient.SetAllowClassical(allow)
		recipient.SetIdentity(newPQKey(t), false)
		errc := make(chan error, 1)
		go func() { _, err := recipient.Handshake(key2); errc <- err }()
		if _, _, err := classicalInitiator(conn1, key1, &key2.PublicKey); err != nil {
			t.Fatal(err)
		}
		err := <-errc
		if allow && err != nil {
			t.Fatalf("classical peer refused with allowclassical: %v", err)
		}
		if !allow && !errors.Is(err, errClassicalPeer) {
			t.Fatalf("want errClassicalPeer, got %v", err)
		}
		conn1.Close()
		conn2.Close()
	}
}

// identityStates runs the handshake messages without a network and returns both
// states with their transcripts set.
func identityStates(t *testing.T, initKey, respKey *ecdsa.PrivateKey, initPQ, respPQ *pqsig.PrivateKey) (init, resp *handshakeState) {
	t.Helper()
	init = &handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(&respKey.PublicKey)}
	init.setIdentity(initPQ, &initKey.PublicKey)
	resp = new(handshakeState)
	resp.setIdentity(respPQ, &respKey.PublicKey)

	auth, err := init.makeAuthMsg(initKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.handleAuthMsg(auth, respKey); err != nil {
		t.Fatal(err)
	}
	ack, err := resp.makeAuthResp()
	if err != nil {
		t.Fatal(err)
	}
	if err := init.handleAuthResp(ack); err != nil {
		t.Fatal(err)
	}
	authPacket, _ := rlp.EncodeToBytes(auth)
	ackPacket, _ := rlp.EncodeToBytes(ack)
	for _, h := range []*handshakeState{init, resp} {
		if _, err := h.secrets(authPacket, ackPacket); err != nil {
			t.Fatal(err)
		}
		if len(h.transcript) != 32 {
			t.Fatal("transcript not set")
		}
	}
	return init, resp
}

func mustProof(t *testing.T, h *handshakeState) []byte {
	t.Helper()
	proof, err := h.makeProof()
	if err != nil {
		t.Fatal(err)
	}
	return proof
}

// An attacker who knows both secp256k1 node keys (a broken curve) sits between
// two nodes, runs a handshake with each and forwards their genuine proofs. The
// nodes must notice, because the proofs sign different sessions.
func TestIdentityManInTheMiddle(t *testing.T) {
	key1, key2 := newkey(), newkey()
	pq1, pq2, pqAttacker := newPQKey(t), newPQKey(t), newPQKey(t)

	// node1 <-> attacker posing as node2; attacker posing as node1 <-> node2.
	node1, fake2 := identityStates(t, key1, key2, pq1, pqAttacker)
	fake1, node2 := identityStates(t, key1, key2, pqAttacker, pq2)

	// The attacker announces the victims' IDs instead of its own. Give it the
	// best case: both transcripts are computed over the announced IDs.
	id1, id2 := pqnode.KeyID(pq1), pqnode.KeyID(pq2)
	node1.remoteID, fake2.localID = &id2, id2
	node2.remoteID, fake1.localID = &id1, id1
	secret1, secret2 := []byte("secret shared with node1"), []byte("secret shared with node2")
	for _, h := range []*handshakeState{node1, fake2} {
		h.setTranscript(nil, nil, secret1)
	}
	for _, h := range []*handshakeState{node2, fake1} {
		h.setTranscript(nil, nil, secret2)
	}
	if err := node1.checkProof(mustProof(t, node2)); !errors.Is(err, errBadIDProof) {
		t.Fatalf("node1 accepted node2's proof from another session: %v", err)
	}
	if err := node2.checkProof(mustProof(t, node1)); !errors.Is(err, errBadIDProof) {
		t.Fatalf("node2 accepted node1's proof from another session: %v", err)
	}
	// Signing with its own key does not help either.
	if err := node1.checkProof(mustProof(t, fake2)); !errors.Is(err, errIDKeyMismatch) {
		t.Fatalf("node1 accepted the attacker's key for node2's ID: %v", err)
	}
}

func TestIdentityProofChecks(t *testing.T) {
	pq1, pq2 := newPQKey(t), newPQKey(t)
	init, resp := identityStates(t, newkey(), newkey(), pq1, pq2)
	if string(init.transcript) != string(resp.transcript) {
		t.Fatal("the two sides computed different transcripts")
	}
	good := mustProof(t, init)
	if err := resp.checkProof(good); err != nil {
		t.Fatalf("valid proof refused: %v", err)
	}
	if err := init.checkProof(mustProof(t, resp)); err != nil {
		t.Fatalf("valid proof refused: %v", err)
	}

	encode := func(pub, sig []byte) []byte {
		b, err := rlp.EncodeToBytes(&identityProof{PublicKey: pub, Signature: sig})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sign := func(key *pqsig.PrivateKey, role, ctx string) []byte {
		sig, err := key.Sign(identityMessage(role, resp.transcript), ctx)
		if err != nil {
			t.Fatal(err)
		}
		return sig
	}
	var proof identityProof
	if err := rlp.DecodeBytes(good, &proof); err != nil {
		t.Fatal(err)
	}
	flipped := append([]byte(nil), proof.Signature...)
	flipped[100] ^= 1
	attacker := newPQKey(t)
	for name, test := range map[string]struct {
		data []byte
		want error
	}{
		"empty":                {nil, errBadIDProof},
		"not rlp":              {[]byte{0xff, 0xff}, errBadIDProof},
		"trailing data":        {append(append([]byte(nil), good...), 0x80), errBadIDProof},
		"other key":            {encode(attacker.PublicKey(), sign(attacker, roleInitiator, identityContext)), errIDKeyMismatch},
		"stolen public key":    {encode(pq1.PublicKey(), sign(attacker, roleInitiator, identityContext)), errBadIDProof},
		"modified signature":   {encode(pq1.PublicKey(), flipped), errBadIDProof},
		"no signature":         {encode(pq1.PublicKey(), nil), errBadIDProof},
		"wrong role":           {encode(pq1.PublicKey(), sign(pq1, roleRecipient, identityContext)), errBadIDProof},
		"transaction context":  {encode(pq1.PublicKey(), sign(pq1, roleInitiator, pqsig.TxContext)), errBadIDProof},
		"empty context":        {encode(pq1.PublicKey(), sign(pq1, roleInitiator, "")), errBadIDProof},
		"reflected own proof":  {mustProof(t, resp), errIDKeyMismatch},
		"truncated public key": {encode(pq1.PublicKey()[:1311], proof.Signature), errIDKeyMismatch},
	} {
		if err := resp.checkProof(test.data); !errors.Is(err, test.want) {
			t.Errorf("%s: want %q, got %v", name, test.want, err)
		}
	}

	// A node that connects to its own identity key cannot be fooled by its
	// reflected signature: the role differs.
	self1, self2 := identityStates(t, newkey(), newkey(), pq1, pq1)
	if err := self1.checkProof(mustProof(t, self1)); !errors.Is(err, errBadIDProof) {
		t.Fatalf("reflected signature accepted: %v", err)
	}
	if err := self1.checkProof(mustProof(t, self2)); err != nil {
		t.Fatal(err)
	}
}

// Every input of the transcript changes it.
func TestIdentityTranscriptBinding(t *testing.T) {
	pq1, pq2 := newPQKey(t), newPQKey(t)
	init, _ := identityStates(t, newkey(), newkey(), pq1, pq2)
	auth, ack, secret := []byte("auth"), []byte("ack"), []byte("secret")
	compute := func(h handshakeState, auth, ack, secret []byte) string {
		h.setTranscript(auth, ack, secret)
		return string(h.transcript)
	}
	base := compute(*init, auth, ack, secret)
	if compute(*init, auth, ack, secret) != base {
		t.Fatal("transcript is not deterministic")
	}
	otherID := pqnode.ID{1}
	for name, got := range map[string]string{
		"auth packet": compute(*init, []byte("autH"), ack, secret),
		"ack packet":  compute(*init, auth, []byte("acK"), secret),
		"secret":      compute(*init, auth, ack, []byte("secreT")),
		"static key": func() string {
			h := *init
			h.static = &newkey().PublicKey
			return compute(h, auth, ack, secret)
		}(),
		"remote static key": func() string {
			h := *init
			h.remote = ecies.ImportECDSAPublic(&newkey().PublicKey)
			return compute(h, auth, ack, secret)
		}(),
		"ephemeral key": func() string {
			h := *init
			h.randomPrivKey = ecies.ImportECDSA(newkey())
			return compute(h, auth, ack, secret)
		}(),
		"remote ephemeral key": func() string {
			h := *init
			h.remoteRandomPub = ecies.ImportECDSAPublic(&newkey().PublicKey)
			return compute(h, auth, ack, secret)
		}(),
		"encapsulation key": func() string {
			h := *init
			h.kemEncapKey = []byte("ek")
			return compute(h, auth, ack, secret)
		}(),
		"ciphertext": func() string {
			h := *init
			h.kemCiphertext = []byte("ct")
			return compute(h, auth, ack, secret)
		}(),
		"local ID": func() string {
			h := *init
			h.localID = otherID
			return compute(h, auth, ack, secret)
		}(),
		"remote ID": func() string {
			h := *init
			h.remoteID = &otherID
			return compute(h, auth, ack, secret)
		}(),
	} {
		if got == base {
			t.Errorf("transcript does not cover the %s", name)
		}
	}
}

// A malformed PQ node ID is an error, not a handshake without identity.
func TestIdentityMalformedField(t *testing.T) {
	key1, key2 := newkey(), newkey()
	short, _ := rlp.EncodeToBytes(make([]byte, 31))
	long, _ := rlp.EncodeToBytes(make([]byte, 33))
	for name, field := range map[string]rlp.RawValue{"short": short, "long": long, "list": {0xc0}, "empty": {0x80}} {
		init := handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(&key2.PublicKey)}
		init.setIdentity(newPQKey(t), &key1.PublicKey)
		auth, err := init.makeAuthMsg(key1)
		if err != nil {
			t.Fatal(err)
		}
		good := auth.Rest[1]
		auth.Rest[1] = field
		var resp handshakeState
		resp.setIdentity(newPQKey(t), &key2.PublicKey)
		if err := resp.handleAuthMsg(auth, key2); !errors.Is(err, errBadIDField) {
			t.Errorf("auth, %s: want errBadIDField, got %v", name, err)
		}

		auth.Rest[1] = good
		resp = handshakeState{}
		resp.setIdentity(newPQKey(t), &key2.PublicKey)
		if err := resp.handleAuthMsg(auth, key2); err != nil {
			t.Fatal(err)
		}
		ack, err := resp.makeAuthResp()
		if err != nil {
			t.Fatal(err)
		}
		ack.Rest[1] = field
		if err := init.handleAuthResp(ack); !errors.Is(err, errBadIDField) {
			t.Errorf("auth-ack, %s: want errBadIDField, got %v", name, err)
		}
	}
}

// With the PQ node ID, the handshake messages still fit the 2048-byte limit of
// every RLPx implementation, even with maximum padding.
func TestIdentityMessageSize(t *testing.T) {
	key1, key2 := newkey(), newkey()
	init := handshakeState{initiator: true, remote: ecies.ImportECDSAPublic(&key2.PublicKey)}
	init.setIdentity(newPQKey(t), &key1.PublicKey)
	auth, err := init.makeAuthMsg(key1)
	if err != nil {
		t.Fatal(err)
	}
	var resp handshakeState
	resp.setIdentity(newPQKey(t), &key2.PublicKey)
	if err := resp.handleAuthMsg(auth, key2); err != nil {
		t.Fatal(err)
	}
	ack, err := resp.makeAuthResp()
	if err != nil {
		t.Fatal(err)
	}
	const maxPadding = 199
	for name, msg := range map[string]interface{}{"auth": auth, "auth-ack": ack} {
		enc, err := rlp.EncodeToBytes(msg)
		if err != nil {
			t.Fatal(err)
		}
		size := len(enc) + maxPadding + eciesOverhead
		if size > 2048 {
			t.Errorf("%s: worst-case size %d exceeds 2048", name, size)
		}
		t.Logf("%s: worst-case size %d bytes", name, size)
	}
}

func BenchmarkIdentityHandshake(b *testing.B) {
	for _, withID := range []bool{false, true} {
		name := "2a"
		if withID {
			name = "2b"
		}
		b.Run(name, func(b *testing.B) {
			key1, key2, pq1, pq2 := newkey(), newkey(), newPQKey(b), newPQKey(b)
			for i := 0; i < b.N; i++ {
				fd1, fd2 := net.Pipe()
				c1, c2 := NewConn(fd1, &key2.PublicKey), NewConn(fd2, nil)
				if withID {
					c1.SetIdentity(pq1, false)
					c2.SetIdentity(pq2, false)
				}
				errc := make(chan error, 1)
				go func() { _, err := c2.Handshake(key2); errc <- err }()
				if _, err := c1.Handshake(key1); err != nil {
					b.Fatal(err)
				}
				if err := <-errc; err != nil {
					b.Fatal(err)
				}
				fd1.Close()
				fd2.Close()
			}
		})
	}
}
