package hashonion

import (
	"crypto/sha256"
	"testing"
)

func TestRevealChain(t *testing.T) {
	seed := sha256.Sum256([]byte("validator 7"))
	for _, every := range []uint64{1, 7, 64} {
		o := New(seed, 200, every)
		st := State{Last: o.Commitment()}
		for j := uint64(1); j <= 200; j++ {
			v, err := o.Reveal(j)
			if err != nil {
				t.Fatal(err)
			}
			if st, err = Accept(st, v, 1); err != nil {
				t.Fatalf("every=%d reveal %d: %v", every, j, err)
			}
		}
		if _, err := o.Reveal(201); err == nil {
			t.Fatal("revealed past the end")
		}
	}
}

func TestSkipAndRejections(t *testing.T) {
	o := New(sha256.Sum256([]byte("x")), 100, 10)
	st := State{Last: o.Commitment()}
	v3, _ := o.Reveal(3)
	// Missed reveals 1 and 2: reveal 3 with skip 3.
	st2, err := Accept(st, v3, 3)
	if err != nil || st2.Index != 3 {
		t.Fatalf("skip: %v %d", err, st2.Index)
	}
	// The same value at the wrong depth fails (positions are hashed in).
	if _, err := Accept(st, v3, 2); err == nil {
		t.Fatal("accepted a reveal at the wrong depth")
	}
	// Replaying an old value fails.
	v2, _ := o.Reveal(2)
	if _, err := Accept(st2, v2, 1); err == nil {
		t.Fatal("accepted an earlier value")
	}
	// Another onion's value fails.
	w1, _ := New(sha256.Sum256([]byte("y")), 100, 10).Reveal(1)
	if _, err := Accept(st, w1, 1); err == nil {
		t.Fatal("accepted another validator's value")
	}
	if _, err := Accept(st, v3, MaxSkip+1); err == nil {
		t.Fatal("accepted a skip above MaxSkip")
	}
}

func BenchmarkReveal(b *testing.B) {
	o := New(sha256.Sum256([]byte("x")), 1<<16, 256)
	for i := 0; i < b.N; i++ {
		o.Reveal(uint64(i%(1<<16)) + 1)
	}
}
