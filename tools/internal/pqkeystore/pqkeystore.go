// Package pqkeystore stores Ksarovar post-quantum (ML-DSA-44) account keys
// encrypted with a password.
//
// Only the 32-byte FIPS 204 seed is stored; the key pair is re-derived from it.
// The seed is encrypted with AES-256-GCM under a key derived from the password
// with scrypt. A 256-bit symmetric key keeps a 128-bit security margin against
// Grover's algorithm, unlike the AES-128-CTR of the Ethereum V3 keystore.
// The GCM additional data binds the format, algorithm and address to the
// ciphertext, so editing the plaintext header is detected on decryption.
//
//	{
//	  "version": 1,
//	  "kind": "ksarovar-pq-keystore",
//	  "algorithm": "ML-DSA-44",
//	  "address": "0x…",
//	  "id": "<uuid>",
//	  "crypto": {
//	    "kdf": "scrypt",
//	    "kdfparams": {"n": 262144, "r": 8, "p": 1, "dklen": 32, "salt": "<32 bytes hex>"},
//	    "cipher": "aes-256-gcm",
//	    "cipherparams": {"nonce": "<12 bytes hex>"},
//	    "ciphertext": "<seed + 16-byte tag, hex>"
//	  }
//	}
package pqkeystore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/google/uuid"
	"golang.org/x/crypto/scrypt"
)

const (
	Kind    = "ksarovar-pq-keystore"
	Version = 1

	// StandardScryptN/P match the strength of geth's standard keystore.
	StandardScryptN = 1 << 18
	StandardScryptP = 1
	scryptR         = 8
	keyLen          = 32 // AES-256
	saltLen         = 32
)

var (
	ErrDecrypt = errors.New("pqkeystore: could not decrypt key with given password (or the file was modified)")
	ErrFormat  = errors.New("pqkeystore: not a Ksarovar post-quantum keystore")
)

type kdfParams struct {
	N     int    `json:"n"`
	R     int    `json:"r"`
	P     int    `json:"p"`
	DKLen int    `json:"dklen"`
	Salt  string `json:"salt"`
}

type cryptoJSON struct {
	KDF          string            `json:"kdf"`
	KDFParams    kdfParams         `json:"kdfparams"`
	Cipher       string            `json:"cipher"`
	CipherParams map[string]string `json:"cipherparams"`
	CipherText   string            `json:"ciphertext"`
}

// File is the JSON keystore document.
type File struct {
	Version   int            `json:"version"`
	Kind      string         `json:"kind"`
	Algorithm string         `json:"algorithm"`
	Address   common.Address `json:"address"`
	ID        string         `json:"id"`
	Crypto    cryptoJSON     `json:"crypto"`
}

func additionalData(addr common.Address) []byte {
	return []byte(fmt.Sprintf("%s/%d|%s|%s", Kind, Version, pqsig.Algorithm, strings.ToLower(addr.Hex())))
}

func gcmFor(password string, salt []byte, n, p int) (cipher.AEAD, error) {
	dk, err := scrypt.Key([]byte(password), salt, n, scryptR, p, keyLen)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(dk)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Encrypt returns the encrypted keystore JSON of key.
func Encrypt(key *pqsig.PrivateKey, password string, scryptN, scryptP int) ([]byte, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	aead, err := gcmFor(password, salt, scryptN, scryptP)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return nil, err
	}
	addr := key.Address()
	f := File{
		Version:   Version,
		Kind:      Kind,
		Algorithm: pqsig.Algorithm,
		Address:   addr,
		ID:        id.String(),
		Crypto: cryptoJSON{
			KDF:          "scrypt",
			KDFParams:    kdfParams{N: scryptN, R: scryptR, P: scryptP, DKLen: keyLen, Salt: hex.EncodeToString(salt)},
			Cipher:       "aes-256-gcm",
			CipherParams: map[string]string{"nonce": hex.EncodeToString(nonce)},
			CipherText:   hex.EncodeToString(aead.Seal(nil, nonce, key.Seed(), additionalData(addr))),
		},
	}
	return json.MarshalIndent(f, "", "  ")
}

// Decrypt parses keystore JSON and decrypts the key with password. It also
// checks that the decrypted key controls the address in the header.
func Decrypt(data []byte, password string) (*pqsig.PrivateKey, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	if f.Kind != Kind || f.Version != Version || f.Algorithm != pqsig.Algorithm {
		return nil, fmt.Errorf("%w (kind %q, version %d, algorithm %q)", ErrFormat, f.Kind, f.Version, f.Algorithm)
	}
	c := f.Crypto
	if c.KDF != "scrypt" || c.Cipher != "aes-256-gcm" || c.KDFParams.DKLen != keyLen || c.KDFParams.R != scryptR {
		return nil, fmt.Errorf("%w: unsupported kdf/cipher", ErrFormat)
	}
	salt, err1 := hex.DecodeString(c.KDFParams.Salt)
	nonce, err2 := hex.DecodeString(c.CipherParams["nonce"])
	ct, err3 := hex.DecodeString(c.CipherText)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	aead, err := gcmFor(password, salt, c.KDFParams.N, c.KDFParams.P)
	if err != nil {
		return nil, err
	}
	if len(nonce) != aead.NonceSize() {
		return nil, fmt.Errorf("%w: bad nonce length", ErrFormat)
	}
	seed, err := aead.Open(nil, nonce, ct, additionalData(f.Address))
	if err != nil {
		return nil, ErrDecrypt
	}
	key, err := pqsig.NewKeyFromSeed(seed)
	if err != nil {
		return nil, err
	}
	if key.Address() != f.Address {
		return nil, fmt.Errorf("pqkeystore: key does not match address %s", f.Address.Hex())
	}
	return key, nil
}

// ReadAddress returns the address in a keystore file without decrypting it.
func ReadAddress(path string) (common.Address, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return common.Address{}, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil || f.Kind != Kind {
		return common.Address{}, ErrFormat
	}
	return f.Address, nil
}

// Load decrypts the keystore at path with the password in passwordFile (one
// line; surrounding whitespace is ignored).
func Load(path, passwordFile string) (*pqsig.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	pw, err := os.ReadFile(passwordFile)
	if err != nil {
		return nil, err
	}
	return Decrypt(data, strings.TrimSpace(string(pw)))
}
