// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package core

import (
	"crypto/mldsa"
	"errors"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// pqConfig returns a merged (proof-of-stake) chain config with every fork
// through Osaka and the Ksarovar post-quantum fork at the given time.
func pqConfig(pqTime *uint64) *params.ChainConfig {
	c := *params.MergedTestChainConfig
	c.ChainID = big.NewInt(8897)
	c.PostQuantumTime = pqTime
	return &c
}

// verifierCode forwards its calldata to VERIFY_MLDSA44 (0x12) and stores the
// returned word in slot 0:
//
//	CALLDATACOPY(0, 0, CALLDATASIZE)
//	STATICCALL(GAS, 0x12, 0, CALLDATASIZE, 0, 32); POP
//	SSTORE(0, MLOAD(0)); STOP
var verifierCode = common.FromHex("365f5f3760205f365f60125afa505f515f5500")

var verifierAddr = common.HexToAddress("0x000000000000000000000000000000000000c0de")

func pqGenesis(config *params.ChainConfig, funded ...common.Address) *Genesis {
	alloc := types.GenesisAlloc{
		params.BeaconRootsAddress:        {Nonce: 1, Code: params.BeaconRootsCode, Balance: common.Big0},
		params.HistoryStorageAddress:     {Nonce: 1, Code: params.HistoryStorageCode, Balance: common.Big0},
		params.WithdrawalQueueAddress:    {Nonce: 1, Code: params.WithdrawalQueueCode, Balance: common.Big0},
		params.ConsolidationQueueAddress: {Nonce: 1, Code: params.ConsolidationQueueCode, Balance: common.Big0},
		verifierAddr:                     {Code: verifierCode, Balance: common.Big0},
	}
	for _, a := range funded {
		alloc[a] = types.Account{Balance: new(big.Int).Mul(big.NewInt(1000), big.NewInt(params.Ether))}
	}
	return &Genesis{Config: config, BaseFee: big.NewInt(params.InitialBaseFee), Alloc: alloc}
}

func newPQChain(t *testing.T, gspec *Genesis) *BlockChain {
	t.Helper()
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), gspec, beacon.New(ethash.NewFaker()), DefaultConfig().WithStateScheme(rawdb.HashScheme))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(chain.Stop)
	return chain
}

func TestPQIntrinsicGas(t *testing.T) {
	to := common.Address{1}
	pq := params.Rules{IsHomestead: true, IsIstanbul: true, IsBerlin: true, IsLondon: true, IsMerge: true, IsShanghai: true, IsPrague: true, IsOsaka: true, IsPostQuantum: true}
	classic := pq
	classic.IsPostQuantum = false

	if params.PQTxAuthGas != 71712 { // 12,000 + 16 * (1,312 + 2,420)
		t.Fatalf("PQTxAuthGas = %d", params.PQTxAuthGas)
	}
	for _, data := range [][]byte{nil, {1, 2, 3}, make([]byte, 1000), slices.Repeat([]byte{0xff}, 5000)} {
		a, err := IntrinsicGas(data, nil, nil, common.Address{}, &to, new(uint256.Int), pq)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := IntrinsicGas(data, nil, nil, common.Address{}, &to, new(uint256.Int), classic)
		if a != b+params.PQTxAuthGas {
			t.Errorf("intrinsic gas: pq %d, classic %d", a, b)
		}
		fa, _ := FloorDataGas(pq, common.Address{}, &to, new(uint256.Int), data, nil)
		fb, _ := FloorDataGas(classic, common.Address{}, &to, new(uint256.Int), data, nil)
		if fa != fb+params.PQTxAuthGas {
			t.Errorf("floor gas: pq %d, classic %d", fa, fb)
		}
	}
	if g, _ := IntrinsicGas(nil, nil, nil, common.Address{}, &to, new(uint256.Int), pq); g != 92712 {
		t.Fatalf("plain transfer intrinsic gas %d, want 92712", g)
	}
	// A transaction with the classic 21,000 gas limit is rejected.
	if _, _, err := CheckIntrinsicGas(nil, nil, nil, common.Address{}, &to, new(uint256.Int), 21000, pq, false); !errors.Is(err, ErrIntrinsicGas) {
		t.Fatalf("21000 gas limit: got %v", err)
	}
}

// TestPQChain builds and imports blocks with post-quantum transfers, a
// contract creation and a contract that verifies an ML-DSA signature on chain.
func TestPQChain(t *testing.T) {
	key, err := pqsig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	config := pqConfig(u64(0))
	gspec := pqGenesis(config, key.Address())
	signer := types.LatestSigner(config)
	recipient := common.HexToAddress("0x00000000000000000000000000000000deadbeef")

	// A message signed by some other ML-DSA-44 key, verified by the contract.
	vk, _ := mldsa.GenerateKey(mldsa.MLDSA44())
	msg := []byte("ksarovar on-chain verification")
	vsig, _ := vk.Sign(nil, msg, nil)
	verifyInput := slices.Concat(vk.PublicKey().Bytes(), vsig, msg)

	initCode := common.FromHex("6001600a5f3960015ff300") // deploys runtime code 0x00
	fee := big.NewInt(params.InitialBaseFee * 2)

	_, blocks, receipts := GenerateChainWithGenesis(gspec, beacon.New(ethash.NewFaker()), 2, func(i int, b *BlockGen) {
		sign := func(nonce uint64, to *common.Address, value int64, data []byte, gas uint64) *types.Transaction {
			tx, err := types.SignNewPQTx(key, signer, &types.PQTx{
				ChainID: config.ChainID, Nonce: nonce, GasTipCap: big.NewInt(1), GasFeeCap: fee,
				Gas: gas, To: to, Value: big.NewInt(value), Data: data,
			})
			if err != nil {
				t.Fatal(err)
			}
			return tx
		}
		switch i {
		case 0:
			b.AddTx(sign(0, &recipient, 1000, nil, 92712)) // exactly the intrinsic gas
			b.AddTx(sign(1, nil, 0, initCode, 300_000))
		case 1:
			b.AddTx(sign(2, &verifierAddr, 0, verifyInput, 500_000))
		}
	})

	chain := newPQChain(t, gspec)
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d rejected: %v", n, err)
	}
	if chain.CurrentBlock().Number.Uint64() != 2 {
		t.Fatal("chain did not advance")
	}
	for i, rs := range receipts {
		for j, r := range rs {
			if r.Status != types.ReceiptStatusSuccessful {
				t.Fatalf("block %d tx %d failed", i+1, j)
			}
			if r.Type != types.PQTxType {
				t.Fatalf("receipt type %d", r.Type)
			}
		}
	}
	if g := receipts[0][0].GasUsed; g != 92712 {
		t.Errorf("transfer gas used %d, want 92712", g)
	}
	state, _ := chain.State()
	if bal := state.GetBalance(recipient); bal.Uint64() != 1000 {
		t.Errorf("recipient balance %v", bal)
	}
	if state.GetNonce(key.Address()) != 3 {
		t.Errorf("sender nonce %d", state.GetNonce(key.Address()))
	}
	created := crypto.CreateAddress(key.Address(), 1)
	if code := state.GetCode(created); len(code) != 1 || code[0] != 0 {
		t.Errorf("created contract code %x", code)
	}
	if v := state.GetState(verifierAddr, common.Hash{}); v != common.BigToHash(big.NewInt(1)) {
		t.Errorf("on-chain ML-DSA verification result %x, want 1", v)
	}
	// The block body round-trips through the database with PQ transactions.
	stored := chain.GetBlockByNumber(1)
	if stored == nil || len(stored.Transactions()) != 2 || stored.Transactions()[0].Hash() != blocks[0].Transactions()[0].Hash() {
		t.Fatal("stored block differs")
	}
	if from, err := types.Sender(types.MakeSigner(config, stored.Number(), stored.Time()), stored.Transactions()[0]); err != nil || from != key.Address() {
		t.Fatalf("sender of stored tx: %x %v", from, err)
	}
}

// TestPQChainRejectsSecp256k1Block checks the consensus rule: a block that
// contains a secp256k1-signed transaction is invalid after the fork.
func TestPQChainRejectsSecp256k1Block(t *testing.T) {
	ecKey, _ := crypto.GenerateKey()
	ecAddr := crypto.PubkeyToAddress(ecKey.PublicKey)
	to := common.Address{0xaa}

	classic := pqGenesis(pqConfig(nil), ecAddr)
	_, blocks, _ := GenerateChainWithGenesis(classic, beacon.New(ethash.NewFaker()), 1, func(i int, b *BlockGen) {
		b.AddTx(types.MustSignNewTx(ecKey, types.LatestSigner(classic.Config), &types.DynamicFeeTx{
			ChainID: classic.Config.ChainID, Nonce: 0, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(params.InitialBaseFee * 2),
			Gas: 21000, To: &to, Value: big.NewInt(1),
		}))
	})
	// Same genesis block (the config is not part of it), but post-quantum rules.
	pq := pqGenesis(pqConfig(u64(0)), ecAddr)
	if pq.ToBlock().Hash() != classic.ToBlock().Hash() {
		t.Fatal("test setup: genesis differs")
	}
	chain := newPQChain(t, pq)
	_, err := chain.InsertChain(blocks)
	if err == nil {
		t.Fatal("block with a secp256k1 transaction accepted after the post-quantum fork")
	}
	if !strings.Contains(err.Error(), types.ErrTxTypeNotSupported.Error()) {
		t.Fatalf("unexpected error: %v", err)
	}
	if chain.CurrentBlock().Number.Uint64() != 0 {
		t.Fatal("chain advanced")
	}
}

// TestPQChainRejectsPQTxBeforeFork checks the opposite: without the fork a
// post-quantum transaction makes the block invalid.
func TestPQChainRejectsPQTxBeforeFork(t *testing.T) {
	key, _ := pqsig.GenerateKey()
	to := common.Address{0xaa}
	pq := pqGenesis(pqConfig(u64(0)), key.Address())
	_, blocks, _ := GenerateChainWithGenesis(pq, beacon.New(ethash.NewFaker()), 1, func(i int, b *BlockGen) {
		tx, _ := types.SignNewPQTx(key, types.LatestSigner(pq.Config), &types.PQTx{
			ChainID: pq.Config.ChainID, GasTipCap: big.NewInt(1), GasFeeCap: big.NewInt(params.InitialBaseFee * 2),
			Gas: 100_000, To: &to, Value: big.NewInt(1),
		})
		b.AddTx(tx)
	})
	chain := newPQChain(t, pqGenesis(pqConfig(nil), key.Address()))
	_, err := chain.InsertChain(blocks)
	if err == nil {
		t.Fatal("post-quantum transaction accepted on a chain without the fork")
	}
	if !strings.Contains(err.Error(), types.ErrTxTypeNotSupported.Error()) {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestPQForkTransition activates the fork at block 2 (time 20): block 1 still
// takes secp256k1 transactions, block 2 only post-quantum ones.
func TestPQForkTransition(t *testing.T) {
	ecKey, _ := crypto.GenerateKey()
	ecAddr := crypto.PubkeyToAddress(ecKey.PublicKey)
	pqKey, _ := pqsig.GenerateKey()
	to := common.Address{0xaa}
	config := pqConfig(u64(20))
	gspec := pqGenesis(config, ecAddr, pqKey.Address())
	fee := big.NewInt(params.InitialBaseFee * 2)

	_, blocks, _ := GenerateChainWithGenesis(gspec, beacon.New(ethash.NewFaker()), 2, func(i int, b *BlockGen) {
		signer := types.MakeSigner(config, b.Number(), b.Timestamp())
		switch i {
		case 0:
			if b.Timestamp() >= 20 {
				t.Fatalf("unexpected block time %d", b.Timestamp())
			}
			b.AddTx(types.MustSignNewTx(ecKey, signer, &types.DynamicFeeTx{
				ChainID: config.ChainID, GasTipCap: big.NewInt(1), GasFeeCap: fee, Gas: 21000, To: &to, Value: big.NewInt(1),
			}))
		case 1:
			tx, err := types.SignNewPQTx(pqKey, signer, &types.PQTx{
				ChainID: config.ChainID, GasTipCap: big.NewInt(1), GasFeeCap: fee, Gas: 92712, To: &to, Value: big.NewInt(1),
			})
			if err != nil {
				t.Fatal(err)
			}
			b.AddTx(tx)
		}
	})
	chain := newPQChain(t, gspec)
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d rejected: %v", n, err)
	}
	state, _ := chain.State()
	if state.GetBalance(to).Uint64() != 2 {
		t.Fatalf("recipient balance %v", state.GetBalance(to))
	}
}
