// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.

package vm

import (
	"bytes"
	"crypto/mldsa"
	"math/big"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

var (
	pqValid   = common.LeftPadBytes([]byte{1}, 32)
	pqInvalid = make([]byte, 32)
)

type mldsaCase struct {
	addr    common.Address
	params  mldsa.Parameters
	baseGas uint64
}

var mldsaCases = []mldsaCase{
	{mldsa44VerifyAddress, mldsa.MLDSA44(), params.MLDSA44VerifyBaseGas},
	{mldsa65VerifyAddress, mldsa.MLDSA65(), params.MLDSA65VerifyBaseGas},
	{mldsa87VerifyAddress, mldsa.MLDSA87(), params.MLDSA87VerifyBaseGas},
}

func pqInput(t testing.TB, p mldsa.Parameters, msg []byte, ctx string) ([]byte, *mldsa.PrivateKey) {
	t.Helper()
	sk, err := mldsa.GenerateKey(p)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := sk.Sign(nil, msg, &mldsa.Options{Context: ctx})
	if err != nil {
		t.Fatal(err)
	}
	return slices.Concat(sk.PublicKey().Bytes(), sig, msg), sk
}

func TestMLDSAPrecompileAddresses(t *testing.T) {
	if mldsa44VerifyAddress != common.HexToAddress("0x12") ||
		mldsa65VerifyAddress != common.HexToAddress("0x13") ||
		mldsa87VerifyAddress != common.HexToAddress("0x14") {
		t.Fatal("addresses differ from EIP-8355")
	}
	pq := params.Rules{IsMerge: true, IsShanghai: true, IsCancun: true, IsPrague: true, IsOsaka: true, IsPostQuantum: true}
	osaka := pq
	osaka.IsPostQuantum = false

	active := ActivePrecompiledContracts(pq)
	for _, c := range mldsaCases {
		if _, ok := active[c.addr]; !ok {
			t.Errorf("%x not active after the post-quantum fork", c.addr)
		}
		if !slices.Contains(ActivePrecompiles(pq), c.addr) {
			t.Errorf("%x missing from the warm precompile address list", c.addr)
		}
		if _, ok := ActivePrecompiledContracts(osaka)[c.addr]; ok {
			t.Errorf("%x active without the post-quantum fork", c.addr)
		}
		if slices.Contains(ActivePrecompiles(osaka), c.addr) {
			t.Errorf("%x listed without the post-quantum fork", c.addr)
		}
	}
	// Every Osaka precompile is still there.
	for addr := range PrecompiledContractsOsaka {
		if _, ok := active[addr]; !ok {
			t.Errorf("Osaka precompile %x lost", addr)
		}
	}
	if len(active) != len(PrecompiledContractsOsaka)+3 || len(ActivePrecompiles(pq)) != len(active) {
		t.Fatalf("unexpected precompile count %d", len(active))
	}
}

func TestMLDSAPrecompile(t *testing.T) {
	msg := []byte("ksarovar contract message, longer than one 32-byte word........")
	for _, c := range mldsaCases {
		t.Run(c.params.String(), func(t *testing.T) {
			p := PrecompiledContractsKsarovarPQ[c.addr]
			input, sk := pqInput(t, c.params, msg, "")
			fixed := c.params.PublicKeySize() + c.params.SignatureSize()

			check := func(name string, in, want []byte) {
				t.Helper()
				gas := p.RequiredGas(in)
				out, remaining, err := RunPrecompiledContract(nil, p, common.Address{}, in, NewGasBudget(gas, 0), nil, params.Rules{}, nil)
				if err != nil {
					t.Fatalf("%s: precompile returned error %v (must never revert)", name, err)
				}
				if remaining.ExecutionGas != 0 {
					t.Fatalf("%s: %d gas left over", name, remaining.ExecutionGas)
				}
				if !bytes.Equal(out, want) {
					t.Fatalf("%s: output %x, want %x", name, out, want)
				}
			}
			check("valid", input, pqValid)

			flip := func(i int) []byte { c := bytes.Clone(input); c[i] ^= 1; return c }
			check("tampered public key", flip(5), pqInvalid)
			check("tampered signature", flip(c.params.PublicKeySize()+5), pqInvalid)
			check("tampered message", flip(len(input)-1), pqInvalid)
			check("extra message byte", append(bytes.Clone(input), 0), pqInvalid)
			check("empty input", nil, pqInvalid)
			check("one byte short", input[:fixed-1], pqInvalid)
			check("zero signature", slices.Concat(input[:c.params.PublicKeySize()], make([]byte, c.params.SignatureSize()), msg), pqInvalid)

			// The empty message is allowed by FIPS 204 and EIP-8355.
			empty, _ := pqInput(t, c.params, nil, "")
			if len(empty) != fixed {
				t.Fatal("unexpected empty-message input length")
			}
			check("valid, empty message", empty, pqValid)

			// A signature with a non-empty context (e.g. a transaction
			// signature, context "ksarovar/tx/v1") never verifies here.
			ctxSig, _ := sk.Sign(nil, msg, &mldsa.Options{Context: "ksarovar/tx/v1"})
			check("non-empty context", slices.Concat(sk.PublicKey().Bytes(), ctxSig, msg), pqInvalid)

			// Out of gas.
			if _, _, err := RunPrecompiledContract(nil, p, common.Address{}, input, NewGasBudget(p.RequiredGas(input)-1, 0), nil, params.Rules{}, nil); err != ErrOutOfGas {
				t.Fatalf("expected out of gas, got %v", err)
			}
		})
	}
}

func TestMLDSAPrecompileGas(t *testing.T) {
	for _, c := range mldsaCases {
		p := PrecompiledContractsKsarovarPQ[c.addr]
		fixed := c.params.PublicKeySize() + c.params.SignatureSize()
		for _, tc := range []struct {
			msgLen int
			want   uint64
		}{
			{-fixed, c.baseGas}, // empty input
			{-1, c.baseGas},     // short input: charged BASE, then fails
			{0, c.baseGas},
			{1, c.baseGas + 6},
			{32, c.baseGas + 6},
			{33, c.baseGas + 12},
			{1024, c.baseGas + 6*32},
		} {
			in := make([]byte, fixed+tc.msgLen)
			if got := p.RequiredGas(in); got != tc.want {
				t.Errorf("%s msg %d: gas %d, want %d", c.params, tc.msgLen, got, tc.want)
			}
		}
		// Never cheaper than the EIP-8355 draft.
		if draft := map[string]uint64{"ML-DSA-44": 6500, "ML-DSA-65": 9000, "ML-DSA-87": 13500}[c.params.String()]; c.baseGas < draft {
			t.Errorf("%s base gas %d below the EIP-8355 draft %d", c.params, c.baseGas, draft)
		}
	}
}

// TestMLDSAPrecompileFromEVM runs a contract that forwards its calldata to
// VERIFY_MLDSA44 with STATICCALL and returns the result word, as a Solidity
// verifier would, on a chain with and without the post-quantum fork.
func TestMLDSAPrecompileFromEVM(t *testing.T) {
	// CALLDATACOPY(0, 0, CALLDATASIZE)
	// STATICCALL(GAS, 0x12, 0, CALLDATASIZE, 0, 32); POP
	// MSTORE(32, RETURNDATASIZE)
	// RETURN(0, 64)  ->  result word ++ returndatasize
	code := common.FromHex("365f5f3760205f365f60125afa503d60205260405ff3")
	zero := uint64(0)
	pqConfig := *params.MergedTestChainConfig
	pqConfig.PostQuantumTime = &zero

	run := func(config *params.ChainConfig, input []byte) []byte {
		t.Helper()
		self := common.BytesToAddress([]byte("verifier"))
		statedb, _ := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
		statedb.CreateAccount(self)
		statedb.SetCode(self, code, tracing.CodeChangeUnspecified)
		ctx := BlockContext{
			CanTransfer: func(StateDB, common.Address, *uint256.Int) bool { return true },
			Transfer:    func(StateDB, common.Address, common.Address, *uint256.Int, *params.Rules) {},
			BlockNumber: big.NewInt(1),
			Time:        1,
			Random:      &common.Hash{},
		}
		evm := NewEVM(ctx, statedb, config, Config{})
		ret, _, err := evm.Call(common.Address{0xca}, self, input, NewGasBudget(1_000_000, 0), new(uint256.Int))
		if err != nil {
			t.Fatalf("call failed: %v", err)
		}
		return ret
	}
	msg := []byte("pay 10 KSR to alice")
	input, _ := pqInput(t, mldsa.MLDSA44(), msg, "")
	word32 := common.LeftPadBytes([]byte{32}, 32)

	out := run(&pqConfig, input)
	if !bytes.Equal(out[:32], pqValid) || !bytes.Equal(out[32:], word32) {
		t.Fatalf("valid signature: got %x", out)
	}
	bad := bytes.Clone(input)
	bad[len(bad)-1] ^= 1
	out = run(&pqConfig, bad)
	if !bytes.Equal(out[:32], pqInvalid) || !bytes.Equal(out[32:], word32) {
		t.Fatalf("tampered message: got %x", out)
	}
	// Without the fork 0x12 is an empty account: the call succeeds but
	// returns no data, so memory is not overwritten. A caller must check
	// RETURNDATASIZE == 32 to tell "precompile absent" from a result
	// (EIP-8355 rationale); here it is 0.
	out = run(params.MergedTestChainConfig, input)
	if !bytes.Equal(out[32:], make([]byte, 32)) || !bytes.Equal(out[:32], input[:32]) {
		t.Fatalf("no fork: got %x", out)
	}
}

func BenchmarkMLDSAPrecompile(b *testing.B) {
	for _, c := range mldsaCases {
		b.Run(c.params.String(), func(b *testing.B) {
			input, _ := pqInput(b, c.params, make([]byte, 32), "")
			p := PrecompiledContractsKsarovarPQ[c.addr]
			for b.Loop() {
				out, _ := p.Run(input)
				if out[31] != 1 {
					b.Fatal("verification failed")
				}
			}
		})
	}
}

func BenchmarkEcrecoverRun(b *testing.B) {
	input := common.FromHex("38d18acb67d25c8bb9942764b62f18e17054f66a817bd4295423adf9ed98873e000000000000000000000000000000000000000000000000000000000000001b38d18acb67d25c8bb9942764b62f18e17054f66a817bd4295423adf9ed98873e789d1dd423d25f0772d2748d60f7e4b81bb14d086eba8e8e8efb6dcff8a4ae02")
	p := &ecrecover{}
	for b.Loop() {
		p.Run(input)
	}
}
