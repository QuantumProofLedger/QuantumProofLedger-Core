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

package p2p

import (
	"crypto/ecdsa"
	"net"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/internal/testlog"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/p2p/enode"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
)

type idKeys struct {
	ec *ecdsa.PrivateKey
	pq *pqsig.PrivateKey
}

func newIDKeys(t *testing.T) idKeys {
	t.Helper()
	pq, err := pqsig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return idKeys{newkey(), pq}
}

// node returns the node as listed in a peer table, with or without its pin.
func (k idKeys) node(srv *Server, pinned bool) *enode.Node {
	addr := srv.listener.Addr().(*net.TCPAddr)
	if pinned {
		return enode.NewV4PQ(&k.ec.PublicKey, addr.IP, addr.Port, 0, pqnode.KeyID(k.pq))
	}
	return enode.NewV4(&k.ec.PublicKey, addr.IP, addr.Port, 0)
}

func (k idKeys) id() enode.ID { return enode.PubkeyToIDV4(&k.ec.PublicKey) }

// startIDServer starts a server with the real RLPx transport.
func startIDServer(t *testing.T, keys idKeys, mod func(*Config)) *Server {
	t.Helper()
	cfg := Config{
		Name: "test", MaxPeers: 10, ListenAddr: "127.0.0.1:0", NoDiscovery: true,
		PrivateKey: keys.ec, PQPrivateKey: keys.pq,
		Logger: testlog.Logger(t, log.LevelWarn),
		Protocols: []Protocol{{Name: "idle", Version: 1, Length: 1, Run: func(p *Peer, rw MsgReadWriter) error {
			_, err := rw.ReadMsg()
			return err
		}}},
	}
	if mod != nil {
		mod(&cfg)
	}
	srv := &Server{Config: cfg}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	return srv
}

func findPeer(srv *Server, id enode.ID) *Peer {
	for _, p := range srv.Peers() {
		if p.ID() == id {
			return p
		}
	}
	return nil
}

func waitPeer(t *testing.T, srv *Server, id enode.ID) *Peer {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if p := findPeer(srv, id); p != nil {
			return p
		}
	}
	t.Fatal("peer did not connect")
	return nil
}

func waitNoPeer(t *testing.T, srv *Server, id enode.ID) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if findPeer(srv, id) == nil {
			return
		}
	}
	t.Fatal("peer is still connected")
}

// dial connects from one server to another once, outside the dial scheduler,
// and returns the result of the connection setup on the dialing side.
func dial(t *testing.T, from *Server, to *enode.Node) error {
	t.Helper()
	ep, _ := to.TCPEndpoint()
	fd, err := net.Dial("tcp", ep.String())
	if err != nil {
		t.Fatal(err)
	}
	return from.SetupConn(fd, dynDialedConn, to)
}

// neverConnects checks that id does not become (or stay) a peer.
func neverConnects(t *testing.T, srv *Server, id enode.ID) {
	t.Helper()
	time.Sleep(300 * time.Millisecond)
	if findPeer(srv, id) != nil {
		t.Fatal("peer with the wrong post-quantum identity connected")
	}
}

func TestServerIdentity(t *testing.T) {
	a, b := newIDKeys(t), newIDKeys(t)
	srvB := startIDServer(t, b, nil)
	srvA := startIDServer(t, a, func(c *Config) {
		c.StaticNodes = []*enode.Node{b.node(srvB, true)}
		c.TrustedNodes = c.StaticNodes
	})
	pb, pa := waitPeer(t, srvA, b.id()), waitPeer(t, srvB, a.id())
	for _, test := range []struct {
		p    *Peer
		want pqnode.ID
	}{{pb, pqnode.KeyID(b.pq)}, {pa, pqnode.KeyID(a.pq)}} {
		info := test.p.Info()
		if !info.Network.PostQuantum || info.Network.PQIdentity != test.want.String() {
			t.Fatalf("peer info: postQuantum=%v pqIdentity=%q, want %v", info.Network.PostQuantum, info.Network.PQIdentity, test.want)
		}
	}
	// The inbound peer's enode URL shows the identity, so it can be copied.
	if got, _ := pa.Node().PQID(); got != pqnode.KeyID(a.pq) {
		t.Fatal("inbound peer's node has no PQ node ID")
	}
	// The local record and enode URL publish the identity.
	if got, _ := srvA.Self().PQID(); got != pqnode.KeyID(a.pq) {
		t.Fatal("local node record has no PQ node ID")
	}
}

// The attacker knows node b's secp256k1 key, as if the curve were broken, but
// not its ML-DSA key.
func TestServerImpersonation(t *testing.T) {
	a, b := newIDKeys(t), newIDKeys(t)
	attacker := idKeys{ec: b.ec, pq: newIDKeys(t).pq}

	for _, set := range []string{"static", "trusted", "addPeer", "addTrustedPeer"} {
		t.Run("inbound/"+set, func(t *testing.T) {
			fake := startIDServer(t, attacker, nil)
			// b's table entry points to a port that nobody answers.
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			dead := ln.Addr().(*net.TCPAddr)
			ln.Close()
			real := enode.NewV4PQ(&b.ec.PublicKey, dead.IP, dead.Port, 0, pqnode.KeyID(b.pq))
			srv := startIDServer(t, a, func(c *Config) {
				switch set {
				case "static":
					c.StaticNodes = []*enode.Node{real}
				case "trusted":
					c.TrustedNodes = []*enode.Node{real}
				}
			})
			switch set {
			case "addPeer":
				srv.AddPeer(real)
			case "addTrustedPeer":
				srv.AddTrustedPeer(real)
			}
			dial(t, fake, a.node(srv, true))
			neverConnects(t, srv, b.id())

			// Lifting the pin lets the connection through: it was the pin that
			// stopped it.
			switch set {
			case "static", "addPeer":
				srv.RemovePeer(real)
			default:
				srv.RemoveTrustedPeer(real)
			}
			if err := dial(t, fake, a.node(srv, true)); err != nil {
				t.Fatal(err)
			}
			waitPeer(t, srv, b.id())
		})
	}
	t.Run("outbound", func(t *testing.T) {
		fake := startIDServer(t, attacker, nil) // answers at b's address
		srv := startIDServer(t, a, func(c *Config) {
			c.StaticNodes = []*enode.Node{b.node(fake, true)}
		})
		neverConnects(t, srv, b.id())
	})
	t.Run("outbound/record", func(t *testing.T) {
		// A dialed node that is not configured is checked against its record.
		fake, srv := startIDServer(t, attacker, nil), startIDServer(t, a, nil)
		if err := dial(t, srv, b.node(fake, true)); err != DiscUnexpectedIdentity {
			t.Fatalf("want %v, got %v", DiscUnexpectedIdentity, err)
		}
	})
	t.Run("forged record", func(t *testing.T) {
		// Discovery delivers a record with the attacker's identity for a pinned
		// node. The pin wins, although the record matches the proof.
		fake := startIDServer(t, attacker, nil)
		srv := startIDServer(t, a, func(c *Config) {
			c.TrustedNodes = []*enode.Node{b.node(fake, true)}
		})
		if err := dial(t, srv, attacker.node(fake, true)); err != DiscUnexpectedIdentity {
			t.Fatalf("want %v, got %v", DiscUnexpectedIdentity, err)
		}
	})
}

// Pinning an identity for a node that is already connected with another one
// disconnects it, and adding the node again without a pin does not lift it.
func TestServerPinConnectedPeer(t *testing.T) {
	a, b := newIDKeys(t), newIDKeys(t)
	attacker := idKeys{ec: b.ec, pq: newIDKeys(t).pq}
	fake, srv := startIDServer(t, attacker, nil), startIDServer(t, a, nil)
	if err := dial(t, fake, a.node(srv, true)); err != nil {
		t.Fatal(err)
	}
	waitPeer(t, srv, b.id())
	srv.AddTrustedPeer(b.node(fake, true))
	waitNoPeer(t, srv, b.id())

	srv.AddTrustedPeer(b.node(fake, false))
	dial(t, fake, a.node(srv, true))
	neverConnects(t, srv, b.id())

	// A correct pin keeps the peer connected.
	srv.AddTrustedPeer(attacker.node(fake, true))
	if err := dial(t, fake, a.node(srv, true)); err != nil {
		t.Fatal(err)
	}
	waitPeer(t, srv, b.id())
	srv.AddTrustedPeer(attacker.node(fake, true))
	time.Sleep(200 * time.Millisecond)
	if findPeer(srv, b.id()) == nil {
		t.Fatal("peer with the pinned identity was disconnected")
	}
}

// phase2aTransport is the transport of a node without Phase 2b.
func phase2aTransport(fd net.Conn, dialDest *ecdsa.PublicKey) transport { return newRLPX(fd, dialDest) }

func TestServerAllowClassicalIdentity(t *testing.T) {
	for _, test := range []struct {
		name          string
		allow, pinned bool
		connects      bool
	}{
		{"default", false, false, false},
		{"allowed", true, false, true},
		{"allowed but pinned", true, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, old := newIDKeys(t), newIDKeys(t)
			oldSrv := &Server{
				Config: Config{Name: "2a", MaxPeers: 5, ListenAddr: "127.0.0.1:0", NoDiscovery: true, PrivateKey: old.ec,
					Logger: testlog.Logger(t, log.LevelWarn)},
				newTransport: phase2aTransport,
			}
			if err := oldSrv.Start(); err != nil {
				t.Fatal(err)
			}
			defer oldSrv.Stop()
			srv := startIDServer(t, a, func(c *Config) {
				c.AllowClassicalIdentity = test.allow
				c.Protocols = nil
				if test.pinned {
					c.TrustedNodes = []*enode.Node{old.node(oldSrv, true)}
				}
			})
			err := dial(t, srv, old.node(oldSrv, false))
			if test.connects {
				if err != nil {
					t.Fatal(err)
				}
				if info := waitPeer(t, srv, old.id()).Info(); !info.Network.PostQuantum || info.Network.PQIdentity != "" {
					t.Fatalf("unexpected peer info %+v", info.Network)
				}
				return
			}
			if err == nil {
				t.Fatal("Phase 2a node accepted")
			}
			neverConnects(t, srv, old.id())
		})
	}
}

// Conflicting pins are a configuration error.
func TestServerConflictingPins(t *testing.T) {
	k, ip := newkey(), net.IP{127, 0, 0, 1}
	srv := &Server{Config: Config{
		PrivateKey: newkey(), NoDiscovery: true, MaxPeers: 1, Logger: testlog.Logger(t, log.LevelWarn),
		StaticNodes:  []*enode.Node{enode.NewV4PQ(&k.PublicKey, ip, 1, 0, pqnode.ID{1})},
		TrustedNodes: []*enode.Node{enode.NewV4PQ(&k.PublicKey, ip, 1, 0, pqnode.ID{2})},
	}}
	if err := srv.Start(); err == nil {
		srv.Stop()
		t.Fatal("server started with conflicting pins")
	}
}

// Nodes find each other through a bootnode with either discovery protocol, get
// the PQ node ID from the discovered record, and connect with proven
// identities.
func TestServerIdentityDiscovery(t *testing.T) {
	for name, v5 := range map[string]bool{"v4": false, "v5": true} {
		t.Run(name, func(t *testing.T) {
			disc := func(boot ...*enode.Node) func(*Config) {
				return func(c *Config) {
					c.NoDiscovery, c.DiscoveryV4, c.DiscoveryV5 = false, !v5, v5
					c.BootstrapNodes, c.BootstrapNodesV5 = boot, boot
					c.DialRatio = 2 // half of the slots for inbound peers
				}
			}
			a, b, boot := newIDKeys(t), newIDKeys(t), newIDKeys(t)
			bootSrv := startIDServer(t, boot, disc())
			srvA := startIDServer(t, a, disc(bootSrv.Self()))
			srvB := startIDServer(t, b, disc(bootSrv.Self()))

			var p *Peer
			for end := time.Now().Add(45 * time.Second); time.Now().Before(end) && p == nil; time.Sleep(50 * time.Millisecond) {
				p = findPeer(srvA, b.id())
			}
			if p == nil {
				t.Fatal("nodes did not connect through discovery")
			}
			if got := p.Info().Network.PQIdentity; got != pqnode.KeyID(b.pq).String() {
				t.Fatalf("wrong identity %q", got)
			}
			// The signed record obtained over the network carries the identity.
			var rec *enode.Node
			var err error
			if v5 {
				rec, err = srvA.DiscoveryV5().RequestENR(srvB.Self())
			} else {
				rec, err = srvA.DiscoveryV4().RequestENR(srvB.Self())
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := rec.PQID(); !ok || got != pqnode.KeyID(b.pq) {
				t.Fatalf("record of b has PQ node ID %v %v", got, ok)
			}
		})
	}
}
