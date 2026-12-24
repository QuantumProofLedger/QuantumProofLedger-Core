// Package pqvalidator holds the post-quantum validator keys and signatures of
// Ksarovar's Phase 3 (replacing BLS12-381 in the consensus layer). It is the
// reference for the formats; the consensus client (patches/prysm,
// crypto/pqvalidator) implements the same ones and checks the same test vectors.
//
//	key          = ML-DSA-44.KeyGen(seed)                      FIPS 204, NIST level 2
//	bip39Seed    = BIP-39 seed of the validator mnemonic       (PBKDF2-SHA512, empty passphrase)
//	seed[i]      = HMAC-SHA256(key = bip39Seed, msg = "ksarovar/ml-dsa-44/validator/" || decimal(i))
//	signature    = ML-DSA-44.Sign(sk, signingRoot, context = "ksarovar/cl/v1")
//	validator ID = keccak256("ksarovar/validator/v1" || publicKey)
//	entry        = validator ID (32 bytes) || signature (2,420 bytes)       Phase 3b consensus encoding
//	aggregate    = entries sorted by validator ID, one per signer
//
// The signing root is the consensus layer's usual 32-byte
// hash_tree_root(SigningData(object_root, domain)); the domain already separates
// blocks, attestations, RANDAO reveals and the other message types. The FIPS 204
// context separates consensus signatures from every other use of an ML-DSA key
// (transactions "ksarovar/tx/v1", dapp messages with the empty context, node
// identities), so no signature is valid in two places.
//
// The derivation mirrors the browser wallet's account scheme
// ("ksarovar/ml-dsa-44/account/" || i) with its own label, so the same mnemonic
// never yields an account key and a validator key that are equal.
//
// ML-DSA signatures do not aggregate. On the chain (Phase 3b) every signature
// field holds entries: one for a single validator, one per distinct signer for
// an aggregate. The ID makes an aggregate independent of the order in which it
// was combined. VerifyBatch and VerifyAggregate check raw signatures in parallel.
package pqvalidator

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/tyler-smith/go-bip39"
)

const (
	Algorithm = pqsig.Algorithm // "ML-DSA-44"

	// Context is the FIPS 204 context string of every consensus-layer signature.
	Context = "ksarovar/cl/v1"

	// DerivationLabel prefixes the decimal validator index in the HMAC message.
	DerivationLabel = "ksarovar/ml-dsa-44/validator/"

	// IDLabel prefixes the public key when computing a validator ID.
	IDLabel = "ksarovar/validator/v1"

	SeedLength        = pqsig.SeedLength      // 32
	PublicKeyLength   = pqsig.PublicKeyLength // 1312
	SignatureLength   = pqsig.SignatureLength // 2420
	SigningRootLength = 32
	IDLength          = 32
	EntryLength       = IDLength + SignatureLength // 2452
)

var (
	ErrMnemonic        = errors.New("pqvalidator: invalid mnemonic")
	ErrLengthMismatch  = errors.New("pqvalidator: number of public keys and signatures differ")
	ErrEmptyAggregate  = errors.New("pqvalidator: empty aggregate")
	ErrInvalidSigInSet = errors.New("pqvalidator: invalid signature in set")
	ErrWeakKey         = errors.New("pqvalidator: public key has t1 = 0, so anyone can sign for it")
)

// ID is the 32-byte fingerprint of a validator's public key.
type ID [32]byte

// String returns the ID as 0x-prefixed hex.
func (id ID) String() string { return fmt.Sprintf("%#x", id[:]) }

// PubkeyToID returns keccak256("ksarovar/validator/v1" || pub).
func PubkeyToID(pub []byte) ID {
	return ID(crypto.Keccak256Hash([]byte(IDLabel), pub))
}

// BIP39Seed checks a mnemonic (word list and checksum) and returns its 64-byte
// BIP-39 seed with the empty passphrase. Words may be separated by any white
// space; case is ignored.
func BIP39Seed(mnemonic string) ([]byte, error) {
	m := strings.Join(strings.Fields(strings.ToLower(mnemonic)), " ")
	if n := len(strings.Fields(m)); n < 12 || n > 24 || n%3 != 0 {
		return nil, fmt.Errorf("%w: %d words, want 12, 15, 18, 21 or 24", ErrMnemonic, n)
	}
	if !bip39.IsMnemonicValid(m) {
		return nil, fmt.Errorf("%w: unknown word or bad checksum", ErrMnemonic)
	}
	return bip39.NewSeed(m, ""), nil
}

// DeriveSeed returns the 32-byte ML-DSA-44 seed of validator index i.
func DeriveSeed(bip39Seed []byte, index uint64) []byte {
	mac := hmac.New(sha256.New, bip39Seed)
	mac.Write([]byte(DerivationLabel + strconv.FormatUint(index, 10)))
	return mac.Sum(nil)
}

// DeriveKey returns the ML-DSA-44 key of validator index i.
func DeriveKey(bip39Seed []byte, index uint64) (*pqsig.PrivateKey, error) {
	return pqsig.NewKeyFromSeed(DeriveSeed(bip39Seed, index))
}

// Sign signs a 32-byte signing root under the consensus context.
func Sign(key *pqsig.PrivateKey, signingRoot [32]byte) ([]byte, error) {
	return key.Sign(signingRoot[:], Context)
}

// Entry returns the consensus encoding of one validator's signature:
// validator ID || signature.
func Entry(pub, sig []byte) []byte {
	id := PubkeyToID(pub)
	return append(id[:], sig...)
}

// SignEntry signs a signing root and returns the entry.
func SignEntry(key *pqsig.PrivateKey, signingRoot [32]byte) ([]byte, error) {
	sig, err := Sign(key, signingRoot)
	if err != nil {
		return nil, err
	}
	return Entry(key.PublicKey(), sig), nil
}

// VerifyEntry checks an entry: its ID must be the key's and its signature valid.
func VerifyEntry(pub []byte, signingRoot [32]byte, entry []byte) error {
	if len(entry) != EntryLength {
		return fmt.Errorf("%w: entry length %d, want %d", ErrInvalidSigInSet, len(entry), EntryLength)
	}
	if id := PubkeyToID(pub); !bytes.Equal(entry[:IDLength], id[:]) {
		return fmt.Errorf("%w: entry names another validator", ErrInvalidSigInSet)
	}
	return Verify(pub, signingRoot, entry[IDLength:])
}

// Verify checks one signature over a signing root. Like the consensus client,
// it refuses a key whose t1 part (every byte after the 32-byte rho) is zero:
// for such a key ML-DSA verification does not depend on the challenge, and a
// signature on any message can be made without the secret key.
func Verify(pub []byte, signingRoot [32]byte, sig []byte) error {
	if Degenerate(pub) {
		return ErrWeakKey
	}
	return pqsig.Verify(pub, signingRoot[:], sig, Context)
}

// Degenerate reports whether a public key of the right length has t1 = 0.
// Key generation gives such a key with negligible probability.
func Degenerate(pub []byte) bool {
	if len(pub) != PublicKeyLength {
		return false
	}
	for _, b := range pub[32:] {
		if b != 0 {
			return false
		}
	}
	return true
}

// Item is one (public key, signing root, signature) triple of a batch.
type Item struct {
	PublicKey   []byte
	SigningRoot [32]byte
	Signature   []byte
}

// VerifyBatch checks every item, using up to workers goroutines (0 means
// GOMAXPROCS). It returns nil only if all signatures are valid; otherwise the
// error names the first invalid item by position.
func VerifyBatch(items []Item, workers int) error {
	if len(items) == 0 {
		return ErrEmptyAggregate
	}
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	workers = min(workers, len(items))
	errs := make([]error, len(items))
	var (
		wg   sync.WaitGroup
		next = make(chan int)
	)
	for range workers {
		wg.Go(func() {
			for i := range next {
				errs[i] = Verify(items[i].PublicKey, items[i].SigningRoot, items[i].Signature)
			}
		})
	}
	for i := range items {
		next <- i
	}
	close(next)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return fmt.Errorf("%w: item %d: %v", ErrInvalidSigInSet, i, err)
		}
	}
	return nil
}

// VerifyAggregate is the post-quantum replacement of BLS FastAggregateVerify:
// every signer signed the same root (an attestation), and sigs[i] belongs to
// pubs[i]. All signatures must be valid.
func VerifyAggregate(pubs [][]byte, signingRoot [32]byte, sigs [][]byte, workers int) error {
	if len(pubs) != len(sigs) {
		return fmt.Errorf("%w: %d keys, %d signatures", ErrLengthMismatch, len(pubs), len(sigs))
	}
	items := make([]Item, len(pubs))
	for i := range pubs {
		items[i] = Item{PublicKey: pubs[i], SigningRoot: signingRoot, Signature: sigs[i]}
	}
	return VerifyBatch(items, workers)
}
