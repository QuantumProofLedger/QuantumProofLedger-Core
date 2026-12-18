package main

import (
	"bytes"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/crypto/pqsig"
)

func TestParseValue(t *testing.T) {
	e18 := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	cases := map[string]*big.Int{
		"0":        big.NewInt(0),
		"1000":     big.NewInt(1000),
		"0x10":     big.NewInt(16),
		"1ether":   e18,
		"32ksr":    new(big.Int).Mul(big.NewInt(32), e18),
		"1.5ether": new(big.Int).Div(new(big.Int).Mul(big.NewInt(15), e18), big.NewInt(10)),
		"2gwei":    big.NewInt(2_000_000_000),
		"0.25 KSR": new(big.Int).Div(e18, big.NewInt(4)),
		"7wei":     big.NewInt(7),
	}
	for in, want := range cases {
		got, err := parseValue(in)
		if err != nil || got.Cmp(want) != 0 {
			t.Errorf("%q: got %v %v, want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-1", "1.5", "0.0000000000000000001ether", "abc", "1.2.3ether"} {
		if _, err := parseValue(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDevSeed(t *testing.T) {
	k, _ := pqsig.GenerateKey()
	f := filepath.Join(t.TempDir(), "keys.env")
	body := "# comment\nDEV_ADDRESS=" + k.Address().Hex() + "\nDEV_PQ_SEED=0x" + bytesHex(k.Seed()) + "\n"
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	seed, err := devSeed(f, "dev")
	if err != nil || !bytes.Equal(seed, k.Seed()) {
		t.Fatalf("dev seed: %v", err)
	}
	if _, err := devSeed(f, "node1"); err == nil {
		t.Fatal("missing name accepted")
	}
}

func TestCallDataArtifact(t *testing.T) {
	f := filepath.Join(t.TempDir(), "A.json")
	os.WriteFile(f, []byte(`{"bytecode":{"object":"0x6001"}}`), 0o600)
	b, err := callData("deploy", "", "", "", f, "0xaabb")
	if err != nil || !bytes.Equal(b, []byte{0x60, 0x01, 0xaa, 0xbb}) {
		t.Fatalf("artifact + args: %x %v", b, err)
	}
	if _, err := callData("deploy", "", "", "", "", ""); err == nil {
		t.Fatal("deploy without code accepted")
	}
	b, err = callData("send", "abcd", "", "", "", "")
	if err != nil || !bytes.Equal(b, []byte{0xab, 0xcd}) {
		t.Fatalf("data without 0x: %x %v", b, err)
	}
}

func bytesHex(b []byte) string {
	const h = "0123456789abcdef"
	out := make([]byte, 0, 2*len(b))
	for _, c := range b {
		out = append(out, h[c>>4], h[c&15])
	}
	return string(out)
}
