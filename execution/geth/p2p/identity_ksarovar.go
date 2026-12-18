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

// Ksarovar Phase 2b: post-quantum identities of peers.
//
// Every RLPx connection proves the ML-DSA-44 identity of both nodes (package
// p2p/rlpx). A proof alone only says that the peer owns some identity. To stop
// an attacker who can break secp256k1 from connecting as a known node, the
// server also has to know which identity belongs to that node. It takes this
// from the enode URL (?pqid=) or node record of static and trusted peers and
// pins it: a connection in either direction that claims such a node's ID is
// refused unless it proves the pinned identity.
//
// The pin is kept apart from the node objects on purpose. Discovery may replace
// a static node's record with a newer one, and records are signed with
// secp256k1 only, so a record must never change a pin.

package p2p

import (
	"fmt"
	"sync"

	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/p2p/enode"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
)

// identityPins holds the required post-quantum identities of configured peers.
type identityPins struct {
	mu      sync.Mutex
	static  map[enode.ID]pqnode.ID
	trusted map[enode.ID]pqnode.ID
}

// pinStatic pins the identity of a static node. A node without one leaves an
// existing pin in place, so a pin is only lifted by removing the peer.
func (p *identityPins) pinStatic(n *enode.Node) { p.pin(&p.static, n) }

// pinTrusted pins the identity of a trusted node.
func (p *identityPins) pinTrusted(n *enode.Node) { p.pin(&p.trusted, n) }

func (p *identityPins) pin(set *map[enode.ID]pqnode.ID, n *enode.Node) {
	id, ok := n.PQID()
	if !ok {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if *set == nil {
		*set = make(map[enode.ID]pqnode.ID)
	}
	(*set)[n.ID()] = id
}

func (p *identityPins) unpinStatic(id enode.ID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.static, id)
}

func (p *identityPins) unpinTrusted(id enode.ID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.trusted, id)
}

// required returns the identities that the node must prove. There can be two,
// one from each set; if they differ, no connection satisfies both.
func (p *identityPins) required(id enode.ID) (ids []pqnode.ID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if pqid, ok := p.static[id]; ok {
		ids = append(ids, pqid)
	}
	if pqid, ok := p.trusted[id]; ok {
		ids = append(ids, pqid)
	}
	return ids
}

// pqIdentity returns the post-quantum node ID that the peer proved in the
// encryption handshake.
func (t *rlpxTransport) pqIdentity() (pqnode.ID, bool) {
	return t.conn.PeerIdentity()
}

// pqIdentity returns the proven post-quantum node ID of the remote node.
func (c *conn) pqIdentity() (pqnode.ID, bool) {
	if t, ok := c.transport.(interface{ pqIdentity() (pqnode.ID, bool) }); ok {
		return t.pqIdentity()
	}
	return pqnode.ID{}, false
}

// checkIdentity verifies that the connection proved every identity that is
// known for its node: the pins and, for a connection we dialed, the one in the
// dialed node's record. The pins apply even if --rlpx.allowclassical or
// --rlpx.allowclassicalid accept peers without an identity.
func (srv *Server) checkIdentity(c *conn) error {
	want := srv.pins.required(c.node.ID())
	if !c.is(inboundConn) {
		if pqid, ok := c.node.PQID(); ok {
			want = append(want, pqid)
		}
	}
	got, proven := c.pqIdentity()
	for _, w := range want {
		if !proven || got != w {
			have := "none"
			if proven {
				have = got.String()
			}
			srv.log.Warn("Refused peer with wrong post-quantum identity", "id", c.node.ID(), "addr", c.fd.RemoteAddr(), "conn", c.flags, "want", w, "have", have)
			return DiscUnexpectedIdentity
		}
	}
	return nil
}

// enforcePins disconnects the node if it is connected without the identity that
// is now pinned for it.
func (srv *Server) enforcePins(id enode.ID) {
	srv.doPeerOp(func(peers map[enode.ID]*Peer) {
		if p := peers[id]; p != nil && srv.checkIdentity(p.rw) != nil {
			// Disconnect waits for the peer's loop, which may be waiting for us.
			go p.Disconnect(DiscUnexpectedIdentity)
		}
	})
}

// setupIdentity prepares the local post-quantum identity and the pins of the
// configured peers.
func (srv *Server) setupIdentity() error {
	if srv.PQPrivateKey == nil {
		key, err := pqsig.GenerateKey()
		if err != nil {
			return fmt.Errorf("can't generate post-quantum node key: %v", err)
		}
		srv.PQPrivateKey = key
		srv.log.Debug("Using a temporary post-quantum node identity", "pqid", pqnode.KeyID(key))
	}
	unpinned := make(map[enode.ID]struct{})
	for _, n := range srv.StaticNodes {
		srv.pins.pinStatic(n)
		unpinned[n.ID()] = struct{}{}
	}
	for _, n := range srv.TrustedNodes {
		srv.pins.pinTrusted(n)
		unpinned[n.ID()] = struct{}{}
	}
	for id := range unpinned {
		switch ids := srv.pins.required(id); {
		case len(ids) == 2 && ids[0] != ids[1]:
			return fmt.Errorf("node %v has different post-quantum identities in StaticNodes and TrustedNodes", id)
		case len(ids) > 0:
			delete(unpinned, id)
		}
	}
	if len(unpinned) > 0 {
		srv.log.Warn("Static or trusted peers without a pinned post-quantum identity (no pqid in the enode URL)", "count", len(unpinned))
	}
	return nil
}
