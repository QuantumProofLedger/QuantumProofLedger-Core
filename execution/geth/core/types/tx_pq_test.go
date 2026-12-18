// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package types

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rlp"
)

var pqTestChainID = big.NewInt(8897)

func pqTestKey(t testing.TB) *pqsig.PrivateKey {
	t.Helper()
	k, err := pqsig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pqTestTx(t testing.TB, key *pqsig.PrivateKey, nonce uint64) *Transaction {
	t.Helper()
	to := common.HexToAddress("0x00000000000000000000000000000000000000aa")
	tx, err := SignNewPQTx(key, NewPostQuantumSigner(pqTestChainID), &PQTx{
		ChainID:    pqTestChainID,
		Nonce:      nonce,
		GasTipCap:  big.NewInt(1),
		GasFeeCap:  big.NewInt(2_000_000_000),
		Gas:        100_000,
		To:         &to,
		Value:      big.NewInt(12345),
		Data:       []byte{0xde, 0xad, 0xbe, 0xef},
		AccessList: AccessList{{Address: to, StorageKeys: []common.Hash{{1}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func TestPQTxSignAndSender(t *testing.T) {
	key := pqTestKey(t)
	tx := pqTestTx(t, key, 7)
	if tx.Type() != PQTxType {
		t.Fatalf("type %d", tx.Type())
	}
	if len(tx.PQPublicKey()) != pqsig.PublicKeyLength || len(tx.PQSignature()) != pqsig.SignatureLength {
		t.Fatal("public key or signature missing")
	}
	from, err := Sender(NewPostQuantumSigner(pqTestChainID), tx)
	if err != nil {
		t.Fatalf("sender: %v", err)
	}
	if from != key.Address() {
		t.Fatalf("sender %x, want %x", from, key.Address())
	}
	// V, R, S are zero for this type.
	v, r, s := tx.RawSignatureValues()
	if v.Sign() != 0 || r.Sign() != 0 || s.Sign() != 0 {
		t.Fatal("expected zero secp256k1 signature values")
	}
	// The transaction-level getters expose the EIP-1559 fields.
	if tx.Nonce() != 7 || tx.Gas() != 100_000 || tx.Value().Int64() != 12345 || tx.GasTipCap().Int64() != 1 {
		t.Fatal("field getters returned wrong values")
	}
	// Signing does not mutate the unsigned input transaction.
	unsigned := NewTx(&PQTx{ChainID: pqTestChainID, GasTipCap: big.NewInt(0), GasFeeCap: big.NewInt(0), Value: big.NewInt(0)})
	if _, err := SignPQTx(unsigned, NewPostQuantumSigner(pqTestChainID), key); err != nil {
		t.Fatal(err)
	}
	if unsigned.PQPublicKey() != nil || unsigned.PQSignature() != nil {
		t.Fatal("SignPQTx mutated its input")
	}
}

func TestPQTxEncodingRoundTrip(t *testing.T) {
	key := pqTestKey(t)
	tx := pqTestTx(t, key, 1)

	// Canonical (binary) encoding.
	enc, err := tx.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if enc[0] != PQTxType {
		t.Fatalf("envelope type byte %#x", enc[0])
	}
	var dec Transaction
	if err := dec.UnmarshalBinary(enc); err != nil {
		t.Fatal(err)
	}
	if dec.Hash() != tx.Hash() {
		t.Fatal("hash changed across binary round trip")
	}
	from, err := Sender(NewPostQuantumSigner(pqTestChainID), &dec)
	if err != nil || from != key.Address() {
		t.Fatalf("sender after decode: %x %v", from, err)
	}
	// Network (RLP) encoding, as used in block bodies.
	rlpEnc, err := rlp.EncodeToBytes(tx)
	if err != nil {
		t.Fatal(err)
	}
	var dec2 Transaction
	if err := rlp.DecodeBytes(rlpEnc, &dec2); err != nil {
		t.Fatal(err)
	}
	if dec2.Hash() != tx.Hash() {
		t.Fatal("hash changed across RLP round trip")
	}
	// Size includes the 3,732 authentication bytes.
	if tx.Size() < pqsig.PublicKeyLength+pqsig.SignatureLength || tx.Size() != uint64(len(enc)) {
		t.Fatalf("size %d, encoding %d", tx.Size(), len(enc))
	}
	// JSON.
	js, err := json.Marshal(tx)
	if err != nil {
		t.Fatal(err)
	}
	var dec3 Transaction
	if err := json.Unmarshal(js, &dec3); err != nil {
		t.Fatalf("json decode: %v\n%s", err, js)
	}
	if dec3.Hash() != tx.Hash() {
		t.Fatal("hash changed across JSON round trip")
	}
	var fields map[string]any
	_ = json.Unmarshal(js, &fields)
	if fields["type"] != "0x10" || fields["pqPublicKey"] == nil || fields["pqSignature"] == nil || fields["signature"] != nil {
		t.Fatalf("unexpected JSON fields: %s", js)
	}
}

func TestPQTxTamperingDetected(t *testing.T) {
	key, other := pqTestKey(t), pqTestKey(t)
	signer := NewPostQuantumSigner(pqTestChainID)
	tx := pqTestTx(t, key, 3)
	base := tx.inner.(*PQTx)

	mutate := func(f func(*PQTx)) *Transaction {
		cpy := base.copy().(*PQTx)
		f(cpy)
		return NewTx(cpy)
	}
	cases := map[string]*Transaction{
		"nonce":       mutate(func(p *PQTx) { p.Nonce++ }),
		"value":       mutate(func(p *PQTx) { p.Value = big.NewInt(1) }),
		"recipient":   mutate(func(p *PQTx) { p.To = &common.Address{1} }),
		"data":        mutate(func(p *PQTx) { p.Data = []byte{1} }),
		"gas":         mutate(func(p *PQTx) { p.Gas++ }),
		"fee cap":     mutate(func(p *PQTx) { p.GasFeeCap = big.NewInt(1) }),
		"tip":         mutate(func(p *PQTx) { p.GasTipCap = big.NewInt(2) }),
		"access list": mutate(func(p *PQTx) { p.AccessList = nil }),
		// Swapping in another public key must not re-attribute the signature.
		"public key": mutate(func(p *PQTx) { p.PublicKey = other.PublicKey() }),
		"signature":  mutate(func(p *PQTx) { p.Signature[10] ^= 0xff }),
		"no sig":     mutate(func(p *PQTx) { p.Signature = nil }),
		"no key":     mutate(func(p *PQTx) { p.PublicKey = nil }),
	}
	for name, bad := range cases {
		if _, err := Sender(signer, bad); !errors.Is(err, ErrInvalidSig) {
			t.Errorf("%s: tampered transaction accepted (err %v)", name, err)
		}
	}
	// A signature made for one chain is invalid on another.
	if _, err := Sender(NewPostQuantumSigner(big.NewInt(1)), tx); !errors.Is(err, ErrInvalidChainId) {
		t.Errorf("cross-chain replay: got %v", err)
	}
	wrongChain := mutate(func(p *PQTx) { p.ChainID = big.NewInt(1) })
	if _, err := Sender(signer, wrongChain); !errors.Is(err, ErrInvalidChainId) {
		t.Errorf("chain id mismatch: got %v", err)
	}
}

func TestPQTxNotVerifiableWithEmptyContext(t *testing.T) {
	// Transaction signatures use the context "ksarovar/tx/v1". The ML-DSA
	// precompile uses the empty context, so a transaction signature must not
	// verify there (and vice versa).
	key := pqTestKey(t)
	tx := pqTestTx(t, key, 0)
	h := NewPostQuantumSigner(pqTestChainID).Hash(tx)
	if err := pqsig.Verify(tx.PQPublicKey(), h[:], tx.PQSignature(), ""); err == nil {
		t.Fatal("transaction signature verified under the empty context")
	}
	if err := pqsig.Verify(tx.PQPublicKey(), h[:], tx.PQSignature(), pqsig.TxContext); err != nil {
		t.Fatalf("transaction signature rejected under its own context: %v", err)
	}
}

func TestPQSignerRejectsSecp256k1(t *testing.T) {
	ecKey, _ := crypto.GenerateKey()
	pqSigner := NewPostQuantumSigner(pqTestChainID)
	prague := NewPragueSigner(pqTestChainID)
	to := common.Address{0xaa}

	ecdsaTxs := map[string]TxData{
		"legacy":      &LegacyTx{Nonce: 0, GasPrice: big.NewInt(1), Gas: 21000, To: &to, Value: big.NewInt(1)},
		"access list": &AccessListTx{ChainID: pqTestChainID, GasPrice: big.NewInt(1), Gas: 21000, To: &to, Value: big.NewInt(1)},
		"dynamic fee": &DynamicFeeTx{ChainID: pqTestChainID, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(1), Gas: 21000, To: &to, Value: big.NewInt(1)},
	}
	for name, data := range ecdsaTxs {
		tx := MustSignNewTx(ecKey, prague, data)
		if _, err := Sender(prague, tx); err != nil {
			t.Fatalf("%s: prague signer rejects its own tx: %v", name, err)
		}
		if _, err := Sender(pqSigner, tx); !errors.Is(err, ErrTxTypeNotSupported) {
			t.Errorf("%s: post-quantum signer accepted a secp256k1 transaction (err %v)", name, err)
		}
	}
	// The secp256k1 signers do not know the post-quantum type.
	pqTx := pqTestTx(t, pqTestKey(t), 0)
	if _, err := Sender(prague, pqTx); !errors.Is(err, ErrTxTypeNotSupported) {
		t.Errorf("prague signer accepted a post-quantum transaction (err %v)", err)
	}
	// The secp256k1 signing path refuses post-quantum transactions.
	if _, err := SignTx(pqTx, pqSigner, ecKey); !errors.Is(err, ErrPQSignerRequired) {
		t.Errorf("SignTx on post-quantum tx: got %v", err)
	}
	if _, err := SignPQTx(MustSignNewTx(ecKey, prague, ecdsaTxs["dynamic fee"]), pqSigner, pqTestKey(t)); !errors.Is(err, ErrNotPQTx) {
		t.Errorf("SignPQTx on dynamic fee tx: got %v", err)
	}
}

func TestPQSignerSelection(t *testing.T) {
	zero, later := uint64(0), uint64(1000)

	pqGenesis := *params.MergedTestChainConfig
	pqGenesis.ChainID = pqTestChainID
	pqGenesis.PostQuantumTime = &zero

	scheduled := pqGenesis
	scheduled.PostQuantumTime = &later

	pqTx := pqTestTx(t, pqTestKey(t), 0)
	ecKey, _ := crypto.GenerateKey()
	ecTx := MustSignNewTx(ecKey, NewPragueSigner(pqTestChainID), &DynamicFeeTx{ChainID: pqTestChainID, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(1), Gas: 21000})

	accepts := func(s Signer, tx *Transaction) bool { _, err := s.Sender(tx); return err == nil }

	// Post-quantum from genesis: MakeSigner and LatestSigner are strict.
	for name, s := range map[string]Signer{
		"MakeSigner":   MakeSigner(&pqGenesis, big.NewInt(1), 0),
		"LatestSigner": LatestSigner(&pqGenesis),
	} {
		if !accepts(s, pqTx) || accepts(s, ecTx) {
			t.Errorf("pq-from-genesis %s: pq=%v ecdsa=%v", name, accepts(s, pqTx), accepts(s, ecTx))
		}
	}
	// Scheduled fork: before activation only secp256k1, after only post-quantum.
	before := MakeSigner(&scheduled, big.NewInt(1), later-1)
	after := MakeSigner(&scheduled, big.NewInt(1), later)
	if accepts(before, pqTx) || !accepts(before, ecTx) {
		t.Error("before the fork: wrong acceptance")
	}
	if !accepts(after, pqTx) || accepts(after, ecTx) {
		t.Error("after the fork: wrong acceptance")
	}
	// LatestSigner of a scheduled fork accepts both (transaction pools).
	latest := LatestSigner(&scheduled)
	if !accepts(latest, pqTx) || !accepts(latest, ecTx) {
		t.Error("transition LatestSigner must accept both types")
	}
	// Without the fork nothing changes.
	if accepts(MakeSigner(params.MergedTestChainConfig, big.NewInt(1), 0), pqTx) {
		t.Error("non-post-quantum chain accepted a post-quantum transaction")
	}
	// Signers compare by accepted types.
	if NewPostQuantumSigner(pqTestChainID).Equal(NewPragueSigner(pqTestChainID)) ||
		!NewPostQuantumSigner(pqTestChainID).Equal(NewPostQuantumSigner(pqTestChainID)) {
		t.Error("signer equality is wrong")
	}
}

func TestPQReceiptEncoding(t *testing.T) {
	r := &Receipt{Type: PQTxType, Status: ReceiptStatusSuccessful, CumulativeGasUsed: 87212, Logs: []*Log{}}
	enc, err := r.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if enc[0] != PQTxType {
		t.Fatalf("receipt envelope byte %#x", enc[0])
	}
	var dec Receipt
	if err := dec.UnmarshalBinary(enc); err != nil {
		t.Fatal(err)
	}
	if dec.Type != PQTxType || dec.CumulativeGasUsed != 87212 || dec.Status != ReceiptStatusSuccessful {
		t.Fatalf("receipt round trip: %+v", dec)
	}
	// DeriveSha encoding (used for the receipts root) must include the body.
	var buf bytes.Buffer
	Receipts{r}.EncodeIndex(0, &buf)
	if !bytes.Equal(buf.Bytes(), enc) {
		t.Fatal("EncodeIndex differs from MarshalBinary")
	}
}

func BenchmarkPQSender(b *testing.B) {
	key, _ := pqsig.GenerateKey()
	tx := pqTestTx(b, key, 0)
	signer := NewPostQuantumSigner(pqTestChainID)
	for b.Loop() {
		if _, err := signer.Sender(tx); err != nil {
			b.Fatal(err)
		}
	}
}
