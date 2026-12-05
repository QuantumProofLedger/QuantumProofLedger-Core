// Package walletcore is the signing core of the Ksarovar browser wallet.
//
// It is compiled to WebAssembly (tools/cmd/ksr-wallet-wasm) and runs inside
// the extension's service worker. It deliberately depends only on small geth
// packages (common, rlp, crypto/pqsig) and the pqkeystore format, not on
// core/types, to keep the WebAssembly module small. The tests check that every
// transaction it builds is byte-for-byte what core/types produces and that the
// node recovers the right sender from it.
//
// The private key never leaves Go except as the 32-byte seed, which the
// extension keeps only in chrome.storage.session (memory) while unlocked.
package walletcore

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/rlp"
	"ksarovar.local/tools/internal/pqkeystore"
)

// PQTxType is the EIP-2718 type byte of a Ksarovar post-quantum transaction.
const PQTxType = 0x10

// MessagePrefix is prepended to messages signed with SignPersonalMessage so a
// dapp cannot make the wallet sign bytes that mean something else elsewhere.
// Transactions are additionally separated by the FIPS 204 context string
// pqsig.TxContext, which message signatures never use.
const MessagePrefix = "\x19Ksarovar Signed Message:\n"

// MaxMessageBytes caps what a dapp can ask the wallet to sign.
const MaxMessageBytes = 64 * 1024

var (
	ErrBadSeed    = errors.New("walletcore: seed must be 32 bytes of hex")
	ErrBadField   = errors.New("walletcore: invalid transaction field")
	ErrMsgTooLong = errors.New("walletcore: message too long")
)

// Account is the public part of a key.
type Account struct {
	Address   string `json:"address"`
	PublicKey string `json:"publicKey"`
}

// TxRequest is a fully specified transaction to sign. Quantities are JSON-RPC
// hex quantities ("0x1a") or decimal strings; to is empty for contract creation.
type TxRequest struct {
	ChainID              string `json:"chainId"`
	Nonce                string `json:"nonce"`
	MaxPriorityFeePerGas string `json:"maxPriorityFeePerGas"`
	MaxFeePerGas         string `json:"maxFeePerGas"`
	Gas                  string `json:"gas"`
	To                   string `json:"to,omitempty"`
	Value                string `json:"value"`
	Data                 string `json:"data"`
}

// SignedTx is the result of SignTx.
type SignedTx struct {
	Raw  string `json:"raw"`  // EIP-2718 envelope, ready for eth_sendRawTransaction
	Hash string `json:"hash"` // transaction hash
	From string `json:"from"`
	Size int    `json:"size"`
}

// SignedMessage is the result of SignPersonalMessage.
type SignedMessage struct {
	Address         string `json:"address"`
	PublicKey       string `json:"publicKey"`
	Signature       string `json:"signature"`
	Message         string `json:"message"`         // the exact bytes signed (prefix included), hex
	PrecompileInput string `json:"precompileInput"` // pk ++ sig ++ message for VERIFY_MLDSA44 (0x12)
}

// pqTx mirrors core/types.PQTx field for field; RLP encoding depends on the order.
type pqTx struct {
	ChainID    *big.Int
	Nonce      uint64
	GasTipCap  *big.Int
	GasFeeCap  *big.Int
	Gas        uint64
	To         *common.Address `rlp:"nil"`
	Value      *big.Int
	Data       []byte
	AccessList []accessTuple
	PublicKey  []byte
	Signature  []byte
}

type accessTuple struct {
	Address     common.Address
	StorageKeys []common.Hash
}

// GenerateSeed returns a new random key seed (hex).
func GenerateSeed() (string, error) {
	k, err := pqsig.GenerateKey()
	if err != nil {
		return "", err
	}
	return hexutil.Encode(k.Seed()), nil
}

// KeyFromSeed parses a hex seed.
func KeyFromSeed(seedHex string) (*pqsig.PrivateKey, error) {
	b, err := hexutil.Decode(withPrefix(strings.TrimSpace(seedHex)))
	if err != nil || len(b) != pqsig.SeedLength {
		return nil, ErrBadSeed
	}
	return pqsig.NewKeyFromSeed(b)
}

// AccountOf returns the address and public key of a seed.
func AccountOf(seedHex string) (Account, error) {
	k, err := KeyFromSeed(seedHex)
	if err != nil {
		return Account{}, err
	}
	return Account{Address: k.Address().Hex(), PublicKey: hexutil.Encode(k.PublicKey())}, nil
}

// EncryptSeed returns a pqkeystore JSON document for the seed.
func EncryptSeed(seedHex, password string, scryptN int) (string, error) {
	k, err := KeyFromSeed(seedHex)
	if err != nil {
		return "", err
	}
	if scryptN == 0 {
		scryptN = pqkeystore.StandardScryptN
	}
	b, err := pqkeystore.Encrypt(k, password, scryptN, pqkeystore.StandardScryptP)
	return string(b), err
}

// DecryptKeystore decrypts a pqkeystore JSON document (also those written by
// ksr-keygen and ksr-wallet new) and returns the seed and account.
func DecryptKeystore(keystoreJSON, password string) (seedHex string, acct Account, err error) {
	k, err := pqkeystore.Decrypt([]byte(keystoreJSON), password)
	if err != nil {
		return "", Account{}, err
	}
	return hexutil.Encode(k.Seed()), Account{Address: k.Address().Hex(), PublicKey: hexutil.Encode(k.PublicKey())}, nil
}

// KeystoreAddress reads the address of a keystore without decrypting it.
func KeystoreAddress(keystoreJSON string) (string, error) {
	var f pqkeystore.File
	if err := json.Unmarshal([]byte(keystoreJSON), &f); err != nil || f.Kind != pqkeystore.Kind {
		return "", pqkeystore.ErrFormat
	}
	return f.Address.Hex(), nil
}

// SignTx signs a post-quantum transaction (type 0x10) and verifies the result
// before returning it.
func SignTx(seedHex string, req TxRequest) (SignedTx, error) {
	key, err := KeyFromSeed(seedHex)
	if err != nil {
		return SignedTx{}, err
	}
	tx, err := req.toTx()
	if err != nil {
		return SignedTx{}, err
	}
	tx.PublicKey = key.PublicKey()
	h := SigHash(tx)
	sig, err := key.Sign(h[:], pqsig.TxContext)
	if err != nil {
		return SignedTx{}, err
	}
	tx.Signature = sig
	// Self-check: the node will do exactly this to find the sender.
	if err := pqsig.Verify(tx.PublicKey, h[:], sig, pqsig.TxContext); err != nil {
		return SignedTx{}, fmt.Errorf("walletcore: signature self-check failed: %v", err)
	}
	body, err := rlp.EncodeToBytes(tx)
	if err != nil {
		return SignedTx{}, err
	}
	raw := append([]byte{PQTxType}, body...)
	return SignedTx{
		Raw:  hexutil.Encode(raw),
		Hash: crypto.Keccak256Hash(raw).Hex(),
		From: key.Address().Hex(),
		Size: len(raw),
	}, nil
}

// SigHash is the hash a post-quantum transaction signature covers. It matches
// core/types.PQTx.sigHash: every field except the signature, public key included.
func SigHash(tx *pqTx) common.Hash {
	enc, _ := rlp.EncodeToBytes([]any{
		tx.ChainID, tx.Nonce, tx.GasTipCap, tx.GasFeeCap, tx.Gas,
		tx.To, tx.Value, tx.Data, tx.AccessList, tx.PublicKey,
	})
	return crypto.Keccak256Hash(append([]byte{PQTxType}, enc...))
}

// PersonalMessage returns the bytes SignPersonalMessage signs for msg.
func PersonalMessage(msg []byte) []byte {
	out := []byte(MessagePrefix + strconv.Itoa(len(msg)))
	return append(out, msg...)
}

// SignPersonalMessage signs PersonalMessage(msg) with the empty FIPS 204
// context, which is what the VERIFY_MLDSA44 precompile checks. A contract
// verifies it by calling 0x12 with PrecompileInput and comparing the
// public key's keccak256 with the expected address.
func SignPersonalMessage(seedHex, msgHex string) (SignedMessage, error) {
	key, err := KeyFromSeed(seedHex)
	if err != nil {
		return SignedMessage{}, err
	}
	msg, err := hexutil.Decode(withPrefix(msgHex))
	if err != nil {
		return SignedMessage{}, fmt.Errorf("%w: message: %v", ErrBadField, err)
	}
	if len(msg) > MaxMessageBytes {
		return SignedMessage{}, ErrMsgTooLong
	}
	m := PersonalMessage(msg)
	sig, err := key.Sign(m, "")
	if err != nil {
		return SignedMessage{}, err
	}
	pk := key.PublicKey()
	return SignedMessage{
		Address:         key.Address().Hex(),
		PublicKey:       hexutil.Encode(pk),
		Signature:       hexutil.Encode(sig),
		Message:         hexutil.Encode(m),
		PrecompileInput: hexutil.Encode(append(append(append([]byte{}, pk...), sig...), m...)),
	}, nil
}

// VerifyPersonalMessage checks a SignPersonalMessage signature against an
// address. It is what a dapp backend does off-chain.
func VerifyPersonalMessage(address, msgHex, pubHex, sigHex string) (bool, error) {
	msg, err1 := hexutil.Decode(withPrefix(msgHex))
	pk, err2 := hexutil.Decode(withPrefix(pubHex))
	sig, err3 := hexutil.Decode(withPrefix(sigHex))
	if err := errors.Join(err1, err2, err3); err != nil {
		return false, fmt.Errorf("%w: %v", ErrBadField, err)
	}
	if !common.IsHexAddress(address) || pqsig.PubkeyToAddress(pk) != common.HexToAddress(address) {
		return false, nil
	}
	return pqsig.Verify(pk, PersonalMessage(msg), sig, "") == nil, nil
}

func (r TxRequest) toTx() (*pqTx, error) {
	chainID, err := quantity("chainId", r.ChainID, true)
	if err != nil {
		return nil, err
	}
	if chainID.Sign() <= 0 {
		return nil, fmt.Errorf("%w: chainId must be positive", ErrBadField)
	}
	nonce, err := uquantity("nonce", r.Nonce)
	if err != nil {
		return nil, err
	}
	gas, err := uquantity("gas", r.Gas)
	if err != nil {
		return nil, err
	}
	if gas == 0 {
		return nil, fmt.Errorf("%w: gas must be set", ErrBadField)
	}
	tip, err := quantity("maxPriorityFeePerGas", r.MaxPriorityFeePerGas, true)
	if err != nil {
		return nil, err
	}
	feeCap, err := quantity("maxFeePerGas", r.MaxFeePerGas, true)
	if err != nil {
		return nil, err
	}
	if feeCap.Cmp(tip) < 0 {
		return nil, fmt.Errorf("%w: maxFeePerGas below maxPriorityFeePerGas", ErrBadField)
	}
	value, err := quantity("value", r.Value, false)
	if err != nil {
		return nil, err
	}
	data, err := hexutil.Decode(withPrefix(r.Data))
	if err != nil {
		return nil, fmt.Errorf("%w: data: %v", ErrBadField, err)
	}
	tx := &pqTx{ChainID: chainID, Nonce: nonce, GasTipCap: tip, GasFeeCap: feeCap, Gas: gas, Value: value, Data: data}
	if r.To != "" {
		if !common.IsHexAddress(r.To) || len(strings.TrimPrefix(r.To, "0x")) != 40 {
			return nil, fmt.Errorf("%w: to: %q", ErrBadField, r.To)
		}
		a := common.HexToAddress(r.To)
		tx.To = &a
	}
	return tx, nil
}

// quantity parses a hex quantity ("0x..") or a decimal string.
func quantity(name, s string, required bool) (*big.Int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		if required {
			return nil, fmt.Errorf("%w: %s is required", ErrBadField, name)
		}
		return new(big.Int), nil
	}
	v, ok := new(big.Int), false
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		if len(s) == 2 {
			return nil, fmt.Errorf("%w: %s: empty hex", ErrBadField, name)
		}
		v, ok = v.SetString(s[2:], 16)
	} else {
		v, ok = v.SetString(s, 10)
	}
	if !ok || v.Sign() < 0 || v.BitLen() > 256 {
		return nil, fmt.Errorf("%w: %s: %q", ErrBadField, name, s)
	}
	return v, nil
}

func uquantity(name, s string) (uint64, error) {
	v, err := quantity(name, s, true)
	if err != nil {
		return 0, err
	}
	if !v.IsUint64() {
		return 0, fmt.Errorf("%w: %s too large", ErrBadField, name)
	}
	return v.Uint64(), nil
}

func withPrefix(s string) string {
	if s == "" {
		return "0x"
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		return "0x" + s[2:]
	}
	return "0x" + s
}
