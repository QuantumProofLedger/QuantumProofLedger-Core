// Package hashonion is a RESEARCH PROTOTYPE (post-quantum Phase 3c) of RANDAO
// contributions that are unpredictable AND cannot be ground, without BLS.
//
// Phase 3b mixes in sha256(label || proposer ID || epoch): a proposer cannot
// grind it (ML-DSA signatures are randomised, so mixing them in would let it
// try many), but everybody can predict it. Ethereum gets both properties from
// BLS signatures being unique. A hash onion gets them from a commitment:
//
//	v[L] = random seed (secret), v[k-1] = H(k, v[k]),   commitment = v[0]
//
// The validator registers v[0]. Its j-th reveal is v[j], checked by hashing
// down to the last value it revealed. Each value is fixed in advance (no
// grinding) and unknown to others until revealed (unpredictable). As with BLS
// RANDAO, a proposer can still withhold its block (one bit of bias).
//
// A proposer that missed reveals may skip ahead: revealing v[j+s] (s >= 1) is
// verified with s hash steps. Reveals are bounded by MaxSkip per block so that
// verification cost stays small. Hashes are domain-separated by position, so
// one value never verifies at two depths.
package hashonion

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

const MaxSkip = 1024

func step(k uint64, v [32]byte) [32]byte {
	var b [8 + 32 + 21]byte
	copy(b[:], "ksarovar/hashonion/v1")
	binary.BigEndian.PutUint64(b[21:], k)
	copy(b[29:], v[:])
	return sha256.Sum256(b[:61])
}

// Onion is the validator's secret side. It keeps one value every `every`
// positions, so a reveal costs at most `every` hashes and memory is L/every.
type Onion struct {
	length uint64
	every  uint64
	marks  map[uint64][32]byte // position -> value, positions multiple of every (and L)
}

// New builds an onion of `length` reveals from a 32-byte secret seed.
func New(seed [32]byte, length, every uint64) *Onion {
	if every == 0 {
		every = 1
	}
	o := &Onion{length: length, every: every, marks: map[uint64][32]byte{length: seed}}
	v := seed
	for k := length; k > 0; k-- {
		v = step(k, v)
		if (k-1)%every == 0 {
			o.marks[k-1] = v
		}
	}
	return o
}

// Commitment is v[0], registered with the validator.
func (o *Onion) Commitment() [32]byte { return o.marks[0] }

// Reveal returns v[j], 1 <= j <= length.
func (o *Onion) Reveal(j uint64) ([32]byte, error) {
	if j == 0 || j > o.length {
		return [32]byte{}, errors.New("hashonion: reveal out of range")
	}
	// Nearest stored value at or above j, then hash down.
	top := (j + o.every - 1) / o.every * o.every
	if top > o.length {
		top = o.length
	}
	v := o.marks[top]
	for k := top; k > j; k-- {
		v = step(k, v)
	}
	return v, nil
}

// State is what the chain stores per validator: the last revealed value and its position.
type State struct {
	Last  [32]byte
	Index uint64
}

var ErrBadReveal = errors.New("hashonion: reveal does not hash to the last revealed value")

// Accept checks a reveal at position st.Index+skip (1 <= skip <= MaxSkip) and returns the new state.
func Accept(st State, reveal [32]byte, skip uint64) (State, error) {
	if skip == 0 || skip > MaxSkip {
		return st, errors.New("hashonion: skip out of range")
	}
	j := st.Index + skip
	v := reveal
	for k := j; k > st.Index; k-- {
		v = step(k, v)
	}
	if v != st.Last {
		return st, ErrBadReveal
	}
	return State{Last: reveal, Index: j}, nil
}

// Contribution is what a block mixes into the RANDAO mix.
func Contribution(reveal [32]byte) [32]byte {
	return sha256.Sum256(append([]byte("ksarovar/randao/onion/v1"), reveal[:]...))
}
