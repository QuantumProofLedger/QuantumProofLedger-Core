// Package hbsig is a RESEARCH PROTOTYPE of a stateful hash-based signature for
// Ksarovar validators (post-quantum Phase 3c). It is not used by any node.
//
// Construction: XMSS-style. A key is a Merkle tree of 2^H one-time WOTS+ keys
// (Winternitz w = 16, n = 32 bytes, 67 hash chains), all hashes are a
// tweakable SHA-256 (public seed, 32-byte address, input) as in SPHINCS+
// "simple". Ethereum's Lean consensus direction (leanSig) uses the same shape
// with a SNARK-friendly hash (Poseidon2) so that many signatures can be
// aggregated into one proof; SHA-256 is used here because it needs no new
// primitive and gives honest CPU and size numbers for the signature itself.
//
// Synchronized signing: leaf i may sign only in time slot i (a validator signs
// at most once per slot per message type, and signing twice in a slot is
// slashable anyway). The index is therefore not secret state that a backup
// could roll back: a restored validator cannot reuse a one-time key unless it
// signs two different messages in one slot. A key lives for 2^H slots, then a
// new one must be registered.
//
// Sizes (H = 20, one key per ~145 days of 12-s slots): public key 64 bytes,
// signature 4 + 32 + 67*32 + 20*32 = 2820 bytes. Not reviewed, not
// constant-time, not interoperable with anything.
package hbsig

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	N        = 32 // hash output and seed length
	W        = 16 // Winternitz parameter
	logW     = 4
	len1     = 8 * N / logW // 64 message digits
	len2     = 3            // checksum digits: floor(log_16(64*15)) + 1
	Chains   = len1 + len2  // 67
	MaxH     = 24
	addrSize = 32
)

// Address types (domain separation of the tweakable hash).
const (
	typeChain uint32 = iota
	typeLeaf
	typeTree
	typeSecret
	typeMsg
)

type address [addrSize]byte

func addr(typ, leaf, chain, step, height, index uint32) address {
	var a address
	binary.BigEndian.PutUint32(a[0:], typ)
	binary.BigEndian.PutUint32(a[4:], leaf)
	binary.BigEndian.PutUint32(a[8:], chain)
	binary.BigEndian.PutUint32(a[12:], step)
	binary.BigEndian.PutUint32(a[16:], height)
	binary.BigEndian.PutUint32(a[20:], index)
	copy(a[24:], "ksr-hbs1")
	return a
}

func th(pubSeed []byte, a address, in ...[]byte) [N]byte {
	h := sha256.New()
	h.Write(pubSeed)
	h.Write(a[:])
	for _, b := range in {
		h.Write(b)
	}
	var out [N]byte
	h.Sum(out[:0])
	return out
}

// PublicKey: the public seed and the Merkle root, with the tree height.
type PublicKey struct {
	H       int
	PubSeed [N]byte
	Root    [N]byte
}

// Marshal returns PubSeed || Root (64 bytes); H is a parameter of the scheme instance.
func (p *PublicKey) Marshal() []byte { return append(p.PubSeed[:], p.Root[:]...) }

// SecretKey holds the seeds and the tree (kept to sign fast; 2^(H+1) nodes).
type SecretKey struct {
	pub    PublicKey
	skSeed [N]byte
	prf    [N]byte
	tree   [][][N]byte // tree[height][index]
}

func (s *SecretKey) Public() *PublicKey { return &s.pub }

// GenerateKey derives a key of height h from a 32-byte seed.
func GenerateKey(seed []byte, h int) (*SecretKey, error) {
	if len(seed) != N {
		return nil, fmt.Errorf("hbsig: seed must be %d bytes", N)
	}
	if h < 1 || h > MaxH {
		return nil, fmt.Errorf("hbsig: height must be 1..%d", MaxH)
	}
	expand := func(label string) (out [N]byte) {
		m := hmac.New(sha256.New, seed)
		m.Write([]byte("ksarovar/hbsig/v1/" + label))
		m.Sum(out[:0])
		return
	}
	s := &SecretKey{skSeed: expand("sk"), prf: expand("prf")}
	s.pub.H = h
	s.pub.PubSeed = expand("pub")
	leaves := make([][N]byte, 1<<h)
	for i := range leaves {
		leaves[i] = s.leaf(uint32(i))
	}
	s.tree = [][][N]byte{leaves}
	for height := 0; height < h; height++ {
		lower := s.tree[height]
		upper := make([][N]byte, len(lower)/2)
		for j := range upper {
			upper[j] = th(s.pub.PubSeed[:], addr(typeTree, 0, 0, 0, uint32(height+1), uint32(j)), lower[2*j][:], lower[2*j+1][:])
		}
		s.tree = append(s.tree, upper)
	}
	s.pub.Root = s.tree[h][0]
	return s, nil
}

func (s *SecretKey) chainSecret(leaf, chain uint32) [N]byte {
	return th(s.skSeed[:], addr(typeSecret, leaf, chain, 0, 0, 0))
}

// chain applies steps [start, start+steps) of chain `chain` of leaf `leaf`.
func chain(pubSeed []byte, x [N]byte, leaf, ch uint32, start, steps int) [N]byte {
	for j := start; j < start+steps; j++ {
		x = th(pubSeed, addr(typeChain, leaf, ch, uint32(j), 0, 0), x[:])
	}
	return x
}

func (s *SecretKey) leaf(i uint32) [N]byte {
	ends := make([]byte, 0, Chains*N)
	for c := uint32(0); c < Chains; c++ {
		e := chain(s.pub.PubSeed[:], s.chainSecret(i, c), i, c, 0, W-1)
		ends = append(ends, e[:]...)
	}
	return th(s.pub.PubSeed[:], addr(typeLeaf, i, 0, 0, 0, 0), ends)
}

// digits returns the 67 base-16 digits signed for a 32-byte message digest.
func digits(d [N]byte) [Chains]int {
	var out [Chains]int
	sum := 0
	for i := 0; i < len1; i++ {
		v := int(d[i/2] >> (4 * (1 - uint(i%2))) & 0xf)
		out[i] = v
		sum += W - 1 - v
	}
	for i := 0; i < len2; i++ {
		out[len1+i] = (sum >> (4 * uint(len2-1-i))) & 0xf
	}
	return out
}

func msgDigest(pub *PublicKey, r []byte, slot uint32, msg []byte) [N]byte {
	var idx [4]byte
	binary.BigEndian.PutUint32(idx[:], slot)
	return th(pub.PubSeed[:], addr(typeMsg, slot, 0, 0, 0, 0), r, pub.Root[:], idx[:], msg)
}

// SignatureSize is the size of a signature for tree height h.
func SignatureSize(h int) int { return 4 + N + Chains*N + h*N }

// Sign signs msg in time slot `slot` with one-time key `slot`.
func (s *SecretKey) Sign(slot uint64, msg []byte) ([]byte, error) {
	if slot >= 1<<uint(s.pub.H) {
		return nil, fmt.Errorf("hbsig: slot %d is past the key's lifetime of %d slots", slot, 1<<uint(s.pub.H))
	}
	i := uint32(slot)
	m := hmac.New(sha256.New, s.prf[:])
	binary.Write(m, binary.BigEndian, i)
	m.Write(msg)
	r := m.Sum(nil)
	d := digits(msgDigest(&s.pub, r, i, msg))
	sig := make([]byte, 0, SignatureSize(s.pub.H))
	sig = binary.BigEndian.AppendUint32(sig, i)
	sig = append(sig, r...)
	for c := 0; c < Chains; c++ {
		v := chain(s.pub.PubSeed[:], s.chainSecret(i, uint32(c)), i, uint32(c), 0, d[c])
		sig = append(sig, v[:]...)
	}
	for height := 0; height < s.pub.H; height++ {
		sib := s.tree[height][(i>>uint(height))^1]
		sig = append(sig, sib[:]...)
	}
	return sig, nil
}

var ErrInvalid = errors.New("hbsig: invalid signature")

// Verify checks sig on msg for slot `slot` under pub.
func Verify(pub *PublicKey, slot uint64, msg, sig []byte) error {
	if len(sig) != SignatureSize(pub.H) || slot >= 1<<uint(pub.H) {
		return ErrInvalid
	}
	i := binary.BigEndian.Uint32(sig)
	if uint64(i) != slot {
		return ErrInvalid
	}
	r := sig[4 : 4+N]
	d := digits(msgDigest(pub, r, i, msg))
	ends := make([]byte, 0, Chains*N)
	off := 4 + N
	for c := 0; c < Chains; c++ {
		var x [N]byte
		copy(x[:], sig[off+c*N:])
		e := chain(pub.PubSeed[:], x, i, uint32(c), d[c], W-1-d[c])
		ends = append(ends, e[:]...)
	}
	node := th(pub.PubSeed[:], addr(typeLeaf, i, 0, 0, 0, 0), ends)
	off += Chains * N
	for height := 0; height < pub.H; height++ {
		sib := sig[off+height*N : off+(height+1)*N]
		j := i >> uint(height)
		if j&1 == 0 {
			node = th(pub.PubSeed[:], addr(typeTree, 0, 0, 0, uint32(height+1), j>>1), node[:], sib)
		} else {
			node = th(pub.PubSeed[:], addr(typeTree, 0, 0, 0, uint32(height+1), j>>1), sib, node[:])
		}
	}
	if node != pub.Root {
		return ErrInvalid
	}
	return nil
}
