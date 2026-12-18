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

package node

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
)

func TestPQNodeKeyPersistency(t *testing.T) {
	dir := t.TempDir()
	keyfile := filepath.Join(dir, "unit-test", datadirPQPrivateKey)

	// A configured key is used and not stored.
	key, err := pqsig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	config := &Config{Name: "unit-test", DataDir: dir, P2P: p2p.Config{PQPrivateKey: key}}
	if config.PQNodeKey() != key {
		t.Fatal("configured key not used")
	}
	if _, err := os.Stat(keyfile); err == nil {
		t.Fatal("configured key was stored in the data directory")
	}
	// Without one, a key is generated once and reused.
	config = &Config{Name: "unit-test", DataDir: dir}
	first := pqnode.KeyID(config.PQNodeKey())
	if _, err := os.Stat(keyfile); err != nil {
		t.Fatalf("key was not stored: %v", err)
	}
	if second := pqnode.KeyID((&Config{Name: "unit-test", DataDir: dir}).PQNodeKey()); second != first {
		t.Fatal("identity changed after a restart")
	}
	// Without a data directory the key is temporary.
	config = &Config{Name: "unit-test"}
	if pqnode.KeyID(config.PQNodeKey()) == pqnode.KeyID(config.PQNodeKey()) {
		t.Fatal("ephemeral keys are equal")
	}
	// New passes the key to the p2p server.
	n, err := New(&Config{Name: "unit-test", DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	if pqnode.KeyID(n.Server().PQPrivateKey) != first {
		t.Fatal("p2p server does not use the node's key")
	}
}
