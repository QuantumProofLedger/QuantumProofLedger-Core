package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/p2p/enode"
	"github.com/ethereum/go-ethereum/p2p/pqnode"
)

func TestBase58(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"\x00":          "1",
		"\x00\x00\x01":  "112",
		"hello world":   "StV1DL6CwTryKyV",
		"\x00\x00hello": "11Cn8eVZg",
	}
	for in, want := range cases {
		if got := base58([]byte(in)); got != want {
			t.Errorf("base58(%q) = %q, want %q", in, got, want)
		}
	}
}

// secp256k1 libp2p peer IDs are identity multihashes of a 37-byte protobuf key
// and always start with "16Uiu2HA". The value for this fixed key was confirmed
// against a running Prysm v7.3.2 node (its peer list reports the same ID).
func TestLibP2PPeerIDFormat(t *testing.T) {
	key, err := crypto.HexToECDSA("4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318")
	if err != nil {
		t.Fatal(err)
	}
	id := LibP2PPeerID(&key.PublicKey)
	if !strings.HasPrefix(id, "16Uiu2HA") || len(id) != 53 {
		t.Fatalf("unexpected peer id %q (len %d)", id, len(id))
	}
	if LibP2PPeerID(&key.PublicKey) != id {
		t.Fatal("peer id must be deterministic")
	}
}

// The expected ID belongs to the all-zero seed. The same value is checked in
// patches/prysm/prysm.patch (TestPQNodeID) against the beacon node's own code.
func TestLibP2PPQPeerID(t *testing.T) {
	key, err := pqsig.NewKeyFromSeed(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := LibP2PPQPeerID(key.PublicKey()), "QmUM8oQwjK8YDC7GhYQUkxuPtEmy4rG5LxD8XEJG6R9Tu7"; got != want {
		t.Fatalf("peer ID %s, want %s", got, want)
	}
}

// TestSingleNodeMode: -node adds one node to an existing table without touching
// the others, reuses existing keys (same identity, new address), and computes
// ports from the node number.
func TestSingleNodeMode(t *testing.T) {
	dir := t.TempDir()
	env := filepath.Join(dir, "values.env")
	os.WriteFile(env, []byte("NODE_COUNT=2\nPORT_OFFSET=10\nEL_P2P_PORT_BASE=30303\nCL_P2P_TCP_PORT_BASE=13000\nCL_P2P_QUIC_PORT_BASE=13100\nBIND_ADDRESS=127.0.0.1\n"), 0o644)
	secrets, out := filepath.Join(dir, "secrets"), filepath.Join(dir, "p2p.json")
	read := func() map[string]Peer {
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]Peer{}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if err := run(env, secrets, out, "", "", 0); err != nil {
		t.Fatal(err)
	}
	before := read()
	if len(before) != 2 {
		t.Fatalf("want 2 nodes, got %d", len(before))
	}
	if err := run(env, secrets, out, "10.0.0.5", "node5", 0); err != nil {
		t.Fatal(err)
	}
	after := read()
	if len(after) != 3 || after["node1"] != before["node1"] || after["node2"] != before["node2"] {
		t.Fatalf("existing nodes changed or node5 missing: %+v", after)
	}
	if !strings.Contains(after["node5"].Enode, "@10.0.0.5:30343?pqid=") || !strings.HasPrefix(after["node5"].CLMultiaddr, "/ip4/10.0.0.5/tcp/13040/p2p/") {
		t.Fatalf("node5 address/ports wrong: %+v", after["node5"])
	}
	if want := "/ip4/10.0.0.5/udp/13140/quic-v1/p2p/" + after["node5"].CLPeerID; after["node5"].CLMultiaddrQUIC != want {
		t.Fatalf("node5 QUIC address: got %q, want %q", after["node5"].CLMultiaddrQUIC, want)
	}
	if want := "/ip4/10.0.0.5/udp/13140/quic-v1/p2p/" + after["node5"].CLPQPeerID; after["node5"].CLMultiaddrPQ != want {
		t.Fatalf("node5 post-quantum address: got %q, want %q", after["node5"].CLMultiaddrPQ, want)
	}
	// Re-running with a new host keeps the identity (keys are reused).
	if err := run(env, secrets, out, "10.0.0.6", "node5", 0); err != nil {
		t.Fatal(err)
	}
	moved := read()["node5"]
	if moved.CLPeerID != after["node5"].CLPeerID || moved.CLPQPeerID != after["node5"].CLPQPeerID || !strings.Contains(moved.Enode, "@10.0.0.6:30343?pqid=") ||
		strings.Split(moved.Enode, "@")[0] != strings.Split(after["node5"].Enode, "@")[0] {
		t.Fatalf("identity changed or address not updated: %+v -> %+v", after["node5"], moved)
	}
	if strings.Split(moved.Enode, "?")[1] != strings.Split(after["node5"].Enode, "?")[1] {
		t.Fatalf("post-quantum identity changed: %s -> %s", after["node5"].Enode, moved.Enode)
	}
	for _, bad := range []string{"nodeX", "node0", "web"} {
		if err := run(env, secrets, out, "", bad, 0); err == nil {
			t.Fatalf("name %q accepted", bad)
		}
	}
	if err := run(env, secrets, out, "not-an-ip", "node6", 0); err == nil {
		t.Fatal("invalid -host accepted")
	}
}

// The enode URL pins the identity of the key file that the node is started
// with (--nodekeypq), and a damaged key file is never replaced.
func TestPQIdentity(t *testing.T) {
	dir := t.TempDir()
	p, err := makePeer(dir, "127.0.0.1", 30303, 13000, 0)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "el-nodekey-pq")
	key, err := pqnode.LoadKey(file)
	if err != nil {
		t.Fatal(err)
	}
	n, err := enode.ParseV4(p.Enode)
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := n.PQID(); !ok || id != pqnode.KeyID(key) {
		t.Fatalf("enode %s does not pin the key in el-nodekey-pq", p.Enode)
	}
	clFile := filepath.Join(dir, "cl-p2p-key-pq")
	clKey, err := pqnode.LoadKey(clFile)
	if err != nil {
		t.Fatal(err)
	}
	if p.CLPQPeerID != LibP2PPQPeerID(clKey.PublicKey()) {
		t.Fatalf("peer ID %s is not the one of the key in cl-p2p-key-pq", p.CLPQPeerID)
	}
	if string(clKey.Seed()) == string(key.Seed()) {
		t.Fatal("both layers use the same key")
	}
	for _, file := range []string{file, clFile} {
		if st, _ := os.Stat(file); st.Mode().Perm() != 0o600 {
			t.Fatalf("%s: mode %v, want 0600", file, st.Mode().Perm())
		}
		good, _ := os.ReadFile(file)
		if err := os.WriteFile(file, []byte("damaged"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := makePeer(dir, "127.0.0.1", 30303, 13000, 0); err == nil {
			t.Fatalf("damaged key %s was accepted or replaced", file)
		}
		os.WriteFile(file, good, 0o600)
	}
}
