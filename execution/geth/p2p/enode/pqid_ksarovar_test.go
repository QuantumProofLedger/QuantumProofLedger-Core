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

package enode

import (
	"crypto/ecdsa"
	"net"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/p2p/enr"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
	"github.com/ethereum/go-ethereum/rlp"
)

func testKey(t *testing.T) *ecdsa.PrivateKey {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestPQIDInURL(t *testing.T) {
	key, pqid := testKey(t), pqnode.ID{0xab, 31: 0xcd}
	plain := NewV4(&key.PublicKey, net.IP{127, 0, 0, 1}, 30303, 30303)
	if _, ok := plain.PQID(); ok {
		t.Fatal("plain node has a PQ node ID")
	}
	for _, udp := range []int{30303, 30301} {
		n := NewV4PQ(&key.PublicKey, net.IP{127, 0, 0, 1}, 30303, udp, pqid)
		if n.ID() != plain.ID() {
			t.Fatal("the PQ node ID changed the node ID")
		}
		if !strings.Contains(n.URLv4(), "pqid="+pqid.String()) {
			t.Fatalf("URL without pqid: %s", n.URLv4())
		}
		for _, url := range []string{n.URLv4(), n.String()} {
			parsed, err := ParseV4(url)
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := parsed.PQID(); !ok || got != pqid || parsed.UDP() != udp || parsed.URLv4() != n.URLv4() {
				t.Fatalf("%s: parsed as %s", url, parsed.URLv4())
			}
		}
		text, err := n.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		var decoded Node
		if err := decoded.UnmarshalText(text); err != nil {
			t.Fatal(err)
		}
		if got, _ := decoded.PQID(); got != pqid {
			t.Fatal("config file encoding lost the PQ node ID")
		}
	}
	named, err := ParseV4(strings.Replace(NewV4PQ(&key.PublicKey, net.IP{127, 0, 0, 1}, 1, 1, pqid).URLv4(), "127.0.0.1", "node.example", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := named.PQID(); got != pqid || !strings.Contains(named.URLv4(), "pqid=") {
		t.Fatal("PQ node ID lost for a node with a DNS name")
	}
	// Anything that is not exactly one valid ID must fail, not be ignored.
	base := plain.URLv4()
	for _, query := range []string{
		"?pqid=", "?pqid=00", "?pqid=zz", "?pqid=" + pqid.String() + "00",
		"?pqid=" + pqid.String() + "&pqid=" + pqid.String(),
		"?discport=1;pqid=" + pqid.String(), "?pqid=%zz",
	} {
		if _, err := ParseV4(base + query); err == nil {
			t.Errorf("accepted %q", query)
		}
	}
}

// A signed record with every entry a Ksarovar node can publish stays within the
// 300-byte limit of EIP-778.
func TestPQIDInRecord(t *testing.T) {
	key, pqid := testKey(t), pqnode.ID{1, 2, 3}
	var r enr.Record
	r.Set(enr.IPv4{255, 255, 255, 255})
	r.Set(enr.IPv6(net.ParseIP("2001:db8:ffff:ffff:ffff:ffff:ffff:ffff")))
	r.Set(enr.TCP(65535))
	r.Set(enr.UDP(65535))
	r.Set(enr.UDP6(65535))
	r.Set(enr.TCP6(65535))
	r.Set(enr.WithEntry("eth", []struct {
		Hash [4]byte
		Next uint64
	}{{Next: 1 << 63}}))
	r.Set(enr.WithEntry("snap", []uint{}))
	r.Set(pqid)
	r.SetSeq(1 << 62)
	if err := SignV4(&r, key); err != nil {
		t.Fatal(err)
	}
	blob, err := rlp.EncodeToBytes(&r)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("record size %d of %d bytes", len(blob), enr.SizeLimit)
	n, err := New(ValidSchemes, &r)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(ValidSchemes, n.String())
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := parsed.PQID(); !ok || got != pqid {
		t.Fatalf("record lost the PQ node ID: %v %v", got, ok)
	}
}
