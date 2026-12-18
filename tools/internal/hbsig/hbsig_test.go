package hbsig

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func key(t testing.TB, h int, label string) *SecretKey {
	t.Helper()
	seed := sha256.Sum256([]byte(label))
	k, err := GenerateKey(seed[:], h)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSignVerifyEverySlot(t *testing.T) {
	k := key(t, 4, "a")
	for slot := uint64(0); slot < 16; slot++ {
		msg := []byte{byte(slot), 1, 2, 3}
		sig, err := k.Sign(slot, msg)
		if err != nil {
			t.Fatal(err)
		}
		if len(sig) != SignatureSize(4) {
			t.Fatalf("signature is %d bytes, want %d", len(sig), SignatureSize(4))
		}
		if err := Verify(k.Public(), slot, msg, sig); err != nil {
			t.Fatalf("slot %d: %v", slot, err)
		}
		if Verify(k.Public(), slot, append(msg, 0), sig) == nil {
			t.Fatal("verified another message")
		}
		if slot > 0 && Verify(k.Public(), slot-1, msg, sig) == nil {
			t.Fatal("verified in another slot")
		}
	}
}

func TestRejectsTamperingAndOtherKeys(t *testing.T) {
	k, other := key(t, 3, "a"), key(t, 3, "b")
	msg := []byte("block root")
	sig, _ := k.Sign(5, msg)
	if Verify(other.Public(), 5, msg, sig) == nil {
		t.Fatal("verified under another key")
	}
	for i := 0; i < len(sig); i++ {
		bad := bytes.Clone(sig)
		bad[i] ^= 0x01
		if Verify(k.Public(), 5, msg, bad) == nil {
			t.Fatalf("verified with byte %d altered", i)
		}
	}
	if Verify(k.Public(), 5, msg, sig[:len(sig)-1]) == nil {
		t.Fatal("verified a short signature")
	}
}

func TestLifetimeAndDeterminism(t *testing.T) {
	k := key(t, 3, "a")
	if _, err := k.Sign(8, []byte("x")); err == nil {
		t.Fatal("signed past the key's 8 slots")
	}
	s1, _ := k.Sign(2, []byte("x"))
	s2, _ := k.Sign(2, []byte("x"))
	if !bytes.Equal(s1, s2) {
		t.Fatal("same slot and message must give the same signature (no extra one-time key use)")
	}
	if k2 := key(t, 3, "a"); k2.Public().Root != k.Public().Root {
		t.Fatal("key generation is not deterministic")
	}
	if _, err := GenerateKey(make([]byte, 31), 3); err == nil {
		t.Fatal("accepted a short seed")
	}
}

// Raising any message digit lowers the checksum: a forger who advances chains
// (all it can do without inverting the hash) breaks the checksum chains.
func TestChecksumProperty(t *testing.T) {
	var d [N]byte
	for i := range d {
		d[i] = byte(i * 37)
	}
	base := digits(d)
	for i := 0; i < len1; i++ {
		if base[i] == W-1 {
			continue
		}
		var e [N]byte = d
		e[i/2] += byte(1) << (4 * (1 - uint(i%2)))
		up := digits(e)
		cs := func(x [Chains]int) int { return x[len1]*256 + x[len1+1]*16 + x[len1+2] }
		if up[i] != base[i]+1 || cs(up) >= cs(base) {
			t.Fatalf("digit %d: %d->%d, checksum %d->%d", i, base[i], up[i], cs(base), cs(up))
		}
	}
}

func BenchmarkKeyGenH10(b *testing.B) {
	for i := 0; i < b.N; i++ {
		key(b, 10, "bench")
	}
}

func BenchmarkSignH10(b *testing.B) {
	k := key(b, 10, "bench")
	msg := sha256.Sum256([]byte("m"))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k.Sign(uint64(i%1024), msg[:])
	}
}

func BenchmarkVerifyH10(b *testing.B) {
	k := key(b, 10, "bench")
	msg := sha256.Sum256([]byte("m"))
	sig, _ := k.Sign(7, msg[:])
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if Verify(k.Public(), 7, msg[:], sig) != nil {
			b.Fatal("verify")
		}
	}
}
