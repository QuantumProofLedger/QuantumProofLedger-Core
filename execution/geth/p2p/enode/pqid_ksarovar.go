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

	"github.com/ethereum/go-ethereum/p2p/enr"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
)

// NewV4PQ is NewV4 for a node whose post-quantum identity is known (Ksarovar
// Phase 2b).
func NewV4PQ(pubkey *ecdsa.PublicKey, ip net.IP, tcp, udp int, pqid pqnode.ID) *Node {
	return newV4(pubkey, ip, tcp, udp, pqid)
}

// PQID returns the post-quantum node ID in the node's record or enode URL. The
// value is a claim: the node proves it in the RLPx handshake.
func (n *Node) PQID() (pqnode.ID, bool) {
	var id pqnode.ID
	if err := n.Load(&id); err != nil {
		return pqnode.ID{}, false
	}
	return id, true
}

var _ enr.Entry = pqnode.ID{}
