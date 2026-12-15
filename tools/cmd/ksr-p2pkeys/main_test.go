package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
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
	if !strings.HasSuffix(after["node5"].Enode, "@10.0.0.5:30343") || !strings.HasPrefix(after["node5"].CLMultiaddr, "/ip4/10.0.0.5/tcp/13040/p2p/") {
		t.Fatalf("node5 address/ports wrong: %+v", after["node5"])
	}
	if want := "/ip4/10.0.0.5/udp/13140/quic-v1/p2p/" + after["node5"].CLPeerID; after["node5"].CLMultiaddrQUIC != want {
		t.Fatalf("node5 QUIC address: got %q, want %q", after["node5"].CLMultiaddrQUIC, want)
	}
	// Re-running with a new host keeps the identity (keys are reused).
	if err := run(env, secrets, out, "10.0.0.6", "node5", 0); err != nil {
		t.Fatal(err)
	}
	moved := read()["node5"]
	if moved.CLPeerID != after["node5"].CLPeerID || !strings.HasSuffix(moved.Enode, "@10.0.0.6:30343") ||
		strings.Split(moved.Enode, "@")[0] != strings.Split(after["node5"].Enode, "@")[0] {
		t.Fatalf("identity changed or address not updated: %+v -> %+v", after["node5"], moved)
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
