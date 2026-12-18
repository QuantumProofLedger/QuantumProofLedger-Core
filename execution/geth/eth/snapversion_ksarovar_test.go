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

package eth

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/ethereum/go-ethereum/eth/protocols/snap"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/params"
)

// TestSnapVersionWithoutAmsterdam checks that a node whose chain has no Amsterdam
// fork offers snap/1 only, whatever its sync mode. A node in full sync falls back
// to snap sync when it is far behind, and it can only do that over snap/1.
func TestSnapVersionWithoutAmsterdam(t *testing.T) {
	for _, mode := range []ethconfig.SyncMode{ethconfig.FullSync, ethconfig.SnapSync} {
		stack, err := node.New(&node.Config{})
		if err != nil {
			t.Fatal(err)
		}
		defer stack.Close()

		genesis := &core.Genesis{Config: params.MergedTestChainConfig, Difficulty: new(big.Int)}
		if genesis.Config.AmsterdamTime != nil {
			config := *genesis.Config
			config.AmsterdamTime = nil
			genesis.Config = &config
		}
		cfg := ethconfig.Defaults
		cfg.Genesis, cfg.SyncMode = genesis, mode
		backend, err := New(stack, &cfg)
		if err != nil {
			t.Fatal(err)
		}
		var versions []uint
		for _, proto := range backend.Protocols() {
			if proto.Name == snap.ProtocolName {
				versions = append(versions, proto.Version)
			}
		}
		if len(versions) != 1 || versions[0] != snap.SNAP1 {
			t.Errorf("%v sync: offered snap versions %v, want only %d", mode, versions, snap.SNAP1)
		}
	}
}
