package walletcore

import (
	"bytes"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
)

func newSeed(t *testing.T) string {
	t.Helper()
	s, err := GenerateSeed()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The wallet's transactions must be exactly what the node expects: decodable
// by core/types, same hash, same signing hash, sender = the wallet's address.
func TestSignTxMatchesCoreTypes(t *testing.T) {
	seed := newSeed(t)
	acct, err := AccountOf(seed)
	if err != nil {
		t.Fatal(err)
	}
	cases := []TxRequest{
		{ChainID: "0x22c1", Nonce: "0x0", MaxPriorityFeePerGas: "0x1", MaxFeePerGas: "0x3b9aca00", Gas: "0x16a28",
			To: "0x00000000000000000000000000000000000000aA", Value: "0xde0b6b3a7640000", Data: "0x"},
		// decimal quantities, calldata, large nonce
		{ChainID: "8897", Nonce: "123456", MaxPriorityFeePerGas: "2", MaxFeePerGas: "1000000000", Gas: "300000",
			To: "0x00000000219ab540356cBB839Cbe05303d7705Fa", Value: "32000000000000000000", Data: "0x22895118deadbeef"},
		// contract creation (no to), zero value
		{ChainID: "0x22c1", Nonce: "0x7", MaxPriorityFeePerGas: "0x1", MaxFeePerGas: "0x1", Gas: "0x100000",
			Value: "", Data: "6080604052348015600e575f5ffd5b50"},
	}
	for i, req := range cases {
		st, err := SignTx(seed, req)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		raw := hexutil.MustDecode(st.Raw)
		var tx types.Transaction
		if err := tx.UnmarshalBinary(raw); err != nil {
			t.Fatalf("case %d: core/types cannot decode: %v", i, err)
		}
		if tx.Type() != types.PQTxType {
			t.Fatalf("case %d: type %d", i, tx.Type())
		}
		signer := types.NewPostQuantumSigner(tx.ChainId())
		from, err := types.Sender(signer, &tx)
		if err != nil || from.Hex() != acct.Address || st.From != acct.Address {
			t.Fatalf("case %d: sender %v (%v), want %s", i, from, err, acct.Address)
		}
		if tx.Hash().Hex() != st.Hash {
			t.Fatalf("case %d: hash %s, wallet says %s", i, tx.Hash().Hex(), st.Hash)
		}
		inner, _ := req.toTx()
		inner.PublicKey = tx.PQPublicKey()
		if got, want := SigHash(inner), signer.Hash(&tx); got != want {
			t.Fatalf("case %d: sighash %s, core/types %s", i, got, want)
		}
		again, _ := tx.MarshalBinary()
		if !bytes.Equal(again, raw) || st.Size != len(raw) {
			t.Fatalf("case %d: re-encoding differs", i)
		}
		if (req.To == "") != (tx.To() == nil) {
			t.Fatalf("case %d: to mismatch", i)
		}
		if len(tx.PQSignature()) != pqsig.SignatureLength || hexutil.Encode(tx.PQPublicKey()) != acct.PublicKey {
			t.Fatalf("case %d: key material", i)
		}
	}
}

// A transaction for another chain must not verify on Ksarovar.
func TestSignTxChainBinding(t *testing.T) {
	st, err := SignTx(newSeed(t), TxRequest{ChainID: "1", Nonce: "0", MaxPriorityFeePerGas: "1", MaxFeePerGas: "1", Gas: "92712", To: "0x00000000000000000000000000000000000000aa"})
	if err != nil {
		t.Fatal(err)
	}
	var tx types.Transaction
	_ = tx.UnmarshalBinary(hexutil.MustDecode(st.Raw))
	if _, err := types.Sender(types.NewPostQuantumSigner(big.NewInt(8897)), &tx); err == nil {
		t.Fatal("chain 1 transaction accepted by the chain 8897 signer")
	}
}

func TestSignTxRejects(t *testing.T) {
	seed := newSeed(t)
	ok := TxRequest{ChainID: "0x22c1", Nonce: "0", MaxPriorityFeePerGas: "1", MaxFeePerGas: "2", Gas: "92712", To: "0x00000000000000000000000000000000000000aa"}
	if _, err := SignTx(seed, ok); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*TxRequest){
		"no chain id":        func(r *TxRequest) { r.ChainID = "" },
		"chain id 0":         func(r *TxRequest) { r.ChainID = "0" },
		"no gas":             func(r *TxRequest) { r.Gas = "" },
		"gas 0":              func(r *TxRequest) { r.Gas = "0x0" },
		"gas overflow":       func(r *TxRequest) { r.Gas = "0x10000000000000000" },
		"fee cap below tip":  func(r *TxRequest) { r.MaxPriorityFeePerGas = "3" },
		"negative value":     func(r *TxRequest) { r.Value = "-1" },
		"value > 256 bits":   func(r *TxRequest) { r.Value = "0x1" + strings.Repeat("0", 64) },
		"bad hex value":      func(r *TxRequest) { r.Value = "0xzz" },
		"empty hex":          func(r *TxRequest) { r.Nonce = "0x" },
		"short to":           func(r *TxRequest) { r.To = "0x1234" },
		"non-hex to":         func(r *TxRequest) { r.To = "0x00000000000000000000000000000000000000zz" },
		"odd-length data":    func(r *TxRequest) { r.Data = "0x123" },
		"no fee cap":         func(r *TxRequest) { r.MaxFeePerGas = "" },
		"no priority fee":    func(r *TxRequest) { r.MaxPriorityFeePerGas = "" },
		"decimal with space": func(r *TxRequest) { r.Nonce = "1 2" },
	}
	for name, f := range bad {
		r := ok
		f(&r)
		if _, err := SignTx(seed, r); !errors.Is(err, ErrBadField) {
			t.Errorf("%s: want ErrBadField, got %v", name, err)
		}
	}
	for _, s := range []string{"", "0x", "0x1234", "zz", "0x" + strings.Repeat("ab", 33)} {
		if _, err := SignTx(s, ok); !errors.Is(err, ErrBadSeed) {
			t.Errorf("seed %q: %v", s, err)
		}
	}
}

func TestSeedFormats(t *testing.T) {
	seed := newSeed(t)
	a, _ := AccountOf(seed)
	for _, s := range []string{strings.TrimPrefix(seed, "0x"), "0X" + seed[2:], "  " + seed + "\n"} {
		b, err := AccountOf(s)
		if err != nil || b != a {
			t.Fatalf("seed form %q: %v", s, err)
		}
	}
	k, _ := KeyFromSeed(seed)
	if k.Address().Hex() != a.Address || pqsig.PubkeyToAddress(k.PublicKey()).Hex() != a.Address {
		t.Fatal("address derivation")
	}
}

// Message signatures verify off-chain and through the VERIFY_MLDSA44 precompile,
// and cannot be confused with transaction signatures.
func TestPersonalMessage(t *testing.T) {
	seed := newSeed(t)
	msg := hexutil.Encode([]byte("Sign in to example.ksr\nNonce: 42"))
	sm, err := SignPersonalMessage(seed, msg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(hexutil.MustDecode(sm.Message)), "\x19Ksarovar Signed Message:\n32Sign in") {
		t.Fatalf("prefix: %q", hexutil.MustDecode(sm.Message))
	}
	if ok, err := VerifyPersonalMessage(sm.Address, msg, sm.PublicKey, sm.Signature); !ok || err != nil {
		t.Fatalf("verify: %v %v", ok, err)
	}
	other, _ := AccountOf(newSeed(t))
	if ok, _ := VerifyPersonalMessage(other.Address, msg, sm.PublicKey, sm.Signature); ok {
		t.Fatal("verified against another address")
	}
	if ok, _ := VerifyPersonalMessage(sm.Address, hexutil.Encode([]byte("Sign in to evil.ksr\nNonce: 42")), sm.PublicKey, sm.Signature); ok {
		t.Fatal("verified a different message")
	}
	// The precompile accepts the ready-made input...
	p := vm.PrecompiledContractsKsarovarPQ[common.BytesToAddress([]byte{0x12})]
	out, err := p.Run(hexutil.MustDecode(sm.PrecompileInput))
	if err != nil || new(big.Int).SetBytes(out).Int64() != 1 {
		t.Fatalf("precompile: %x %v", out, err)
	}
	// ...and the signature is not valid for the same bytes under the tx context.
	if pqsig.Verify(hexutil.MustDecode(sm.PublicKey), hexutil.MustDecode(sm.Message), hexutil.MustDecode(sm.Signature), pqsig.TxContext) == nil {
		t.Fatal("message signature valid under the transaction context")
	}
	big := hexutil.Encode(make([]byte, MaxMessageBytes+1))
	if _, err := SignPersonalMessage(seed, big); !errors.Is(err, ErrMsgTooLong) {
		t.Fatalf("long message: %v", err)
	}
	if _, err := SignPersonalMessage(seed, "0xz"); !errors.Is(err, ErrBadField) {
		t.Fatalf("bad hex: %v", err)
	}
}

func TestKeystore(t *testing.T) {
	seed := newSeed(t)
	acct, _ := AccountOf(seed)
	ks, err := EncryptSeed(seed, "pa55word!", 1<<10)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ks, strings.TrimPrefix(seed, "0x")) {
		t.Fatal("seed in plaintext")
	}
	if a, err := KeystoreAddress(ks); err != nil || a != acct.Address {
		t.Fatalf("address: %v %v", a, err)
	}
	got, a2, err := DecryptKeystore(ks, "pa55word!")
	if err != nil || got != seed || a2 != acct {
		t.Fatalf("decrypt: %v", err)
	}
	if _, _, err := DecryptKeystore(ks, "wrong"); err == nil {
		t.Fatal("wrong password accepted")
	}
	if _, err := KeystoreAddress(`{"version":3}`); err == nil {
		t.Fatal("V3 keystore accepted")
	}
}
