// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package core_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

const pqDepositABI = `[{"type":"function","name":"deposit","stateMutability":"payable","inputs":[
 {"name":"pubkey","type":"bytes"},{"name":"withdrawal_credentials","type":"bytes"},
 {"name":"signature","type":"bytes"},{"name":"deposit_data_root","type":"bytes32"}],"outputs":[]}]`

type pqDepositVector struct {
	Pubkey, WithdrawalCredentials, Signature, DepositDataRoot string
	AmountGwei                                                uint64 `json:"amount_gwei"`
}

func (v *pqDepositVector) UnmarshalJSON(b []byte) error {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	v.Pubkey, v.WithdrawalCredentials = m["pubkey"].(string), m["withdrawal_credentials"].(string)
	v.Signature, v.DepositDataRoot = m["signature"].(string), m["deposit_data_root"].(string)
	v.AmountGwei = uint64(m["amount_gwei"].(float64))
	return nil
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.TrimPrefix(s, "0x"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A deposit through the Phase 3b contract code that genesis installs yields
// the 3812-byte EIP-6110 request the patched beacon chain decodes.
func TestKsarovarPQDepositContractToRequest(t *testing.T) {
	raw, err := os.ReadFile("testdata/ksarovar_pq_deposit.json")
	if err != nil {
		t.Fatal(err)
	}
	var v pqDepositVector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	pub, wc, sig := mustHex(t, v.Pubkey), mustHex(t, v.WithdrawalCredentials), mustHex(t, v.Signature)
	root := common.BytesToHash(mustHex(t, v.DepositDataRoot))

	cfg := params.KsarovarChainConfig
	addr := cfg.DepositContractAddress
	st, _ := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	alloc := core.KsarovarPQDepositContractAlloc(big.NewInt(0))
	st.SetCode(addr, alloc.Code, tracing.CodeChangeUnspecified)
	for k, val := range alloc.Storage {
		st.SetState(addr, k, val)
	}
	from := common.HexToAddress("0x1000000000000000000000000000000000000001")
	value := new(big.Int).Mul(new(big.Int).SetUint64(v.AmountGwei), big.NewInt(1e9))
	st.AddBalance(from, uint256.MustFromBig(new(big.Int).Mul(value, big.NewInt(2))), tracing.BalanceChangeUnspecified)

	a, err := abi.JSON(strings.NewReader(pqDepositABI))
	if err != nil {
		t.Fatal(err)
	}
	call := func(r common.Hash) error {
		input, err := a.Pack("deposit", pub, wc, sig, r)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = runtime.Call(addr, input, &runtime.Config{
			ChainConfig: cfg, State: st, Origin: from, Value: value, GasLimit: 10_000_000,
			BlockNumber: big.NewInt(1), Time: 1_800_000_000, BaseFee: big.NewInt(1),
			Random: &common.Hash{},
		})
		return err
	}
	// A wrong root reverts (the contract recomputes it from the data).
	bad := root
	bad[0] ^= 1
	if err := call(bad); err == nil {
		t.Fatal("deposit with a wrong deposit_data_root did not revert")
	}
	if err := call(root); err != nil {
		t.Fatalf("deposit reverted: %v", err)
	}
	logs := st.Logs()
	if len(logs) != 1 {
		t.Fatalf("got %d logs, want 1", len(logs))
	}
	if len(logs[0].Data) != types.PQDepositLogSize {
		t.Fatalf("log data is %d bytes, want %d", len(logs[0].Data), types.PQDepositLogSize)
	}
	var requests [][]byte
	if err := core.ParseDepositLogs(&requests, logs, cfg); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0][0] != 0x00 || len(requests[0]) != 1+types.PQDepositReqSize {
		t.Fatalf("requests %d, first %d bytes; want one deposit request of 1+%d bytes", len(requests), len(requests[0]), types.PQDepositReqSize)
	}
	want := append([]byte{}, pub...)
	want = append(want, wc...)
	want = binary.LittleEndian.AppendUint64(want, v.AmountGwei)
	want = append(want, sig...)
	want = binary.LittleEndian.AppendUint64(want, 0) // first deposit: index 0
	if !bytes.Equal(requests[0][1:], want) {
		t.Fatal("deposit request differs from pubkey || withdrawal_credentials || amount || signature || index")
	}
}

func TestValidateKsarovarGenesisPQDepositContract(t *testing.T) {
	alloc := core.SystemContractAllocs()
	alloc[params.KsarovarChainConfig.DepositContractAddress] = core.KsarovarPQDepositContractAlloc(big.NewInt(0))
	g := &core.Genesis{
		Config: params.KsarovarChainConfig, Timestamp: 1_800_000_000, GasLimit: 60_000_000,
		Difficulty: big.NewInt(0), BaseFee: big.NewInt(params.InitialBaseFee), Alloc: alloc,
	}
	if err := core.ValidateKsarovarGenesis(g); err != nil {
		t.Fatalf("genesis with the ML-DSA-44 deposit contract rejected: %v", err)
	}
	if bytes.Equal(core.KsarovarPQDepositContractCode, core.KsarovarDepositContractCode) {
		t.Fatal("the two deposit contracts have the same code")
	}
}
