// Package netcfg loads the Ksarovar network definition (configs/network) and
// derives the genesis allocation from it.
package netcfg

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

// Wei per KSR and per gwei.
var (
	WeiPerKSR  = new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	WeiPerGwei = big.NewInt(1_000_000_000)
)

// Env is a parsed values.env file.
type Env map[string]string

// LoadEnv parses a KEY=VALUE file. Blank lines and '#' comments (also trailing
// comments) are ignored. Values may not contain '#'.
func LoadEnv(path string) (Env, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	env := Env{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected KEY=VALUE", path, n)
		}
		env[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return env, sc.Err()
}

// Get returns a required value.
func (e Env) Get(key string) (string, error) {
	v, ok := e[key]
	if !ok || v == "" {
		return "", fmt.Errorf("values.env: %s is not set", key)
	}
	return v, nil
}

// PQBlobTime reads the optional PQ_BLOB_TIME (Phase 4a): when post-quantum
// blob transactions (type 0x11, hash-based commitments) start. It is "genesis"
// or "genesis+<seconds>"; unset or empty leaves pqBlobTime out of the config,
// and the network then has no blobs at all.
func (e Env) PQBlobTime(genesis uint64) (*uint64, error) {
	v := strings.TrimSpace(e["PQ_BLOB_TIME"])
	if v == "" {
		return nil, nil
	}
	rest, ok := strings.CutPrefix(v, "genesis")
	if !ok {
		return nil, fmt.Errorf("values.env PQ_BLOB_TIME=%q: want genesis or genesis+<seconds>", v)
	}
	t := genesis
	if rest != "" {
		off, ok := strings.CutPrefix(rest, "+")
		n, err := strconv.ParseUint(off, 10, 32)
		if !ok || err != nil {
			return nil, fmt.Errorf("values.env PQ_BLOB_TIME=%q: want genesis or genesis+<seconds>", v)
		}
		t += n
	}
	return &t, nil
}

// Uint returns a required unsigned integer value.
func (e Env) Uint(key string) (uint64, error) {
	v, err := e.Get(key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("values.env: %s=%q is not an unsigned integer", key, v)
	}
	return n, nil
}

// Big returns a required decimal big integer value.
func (e Env) Big(key string) (*big.Int, error) {
	v, err := e.Get(key)
	if err != nil {
		return nil, err
	}
	n, ok := new(big.Int).SetString(v, 10)
	if !ok || n.Sign() < 0 {
		return nil, fmt.Errorf("values.env: %s=%q is not a non-negative integer", key, v)
	}
	return n, nil
}

// Accounts maps an account name to its address (secrets/accounts.json).
type Accounts map[string]common.Address

// LoadAccounts reads the name->address map written by ksr-keygen.
func LoadAccounts(path string) (Accounts, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	acc := Accounts{}
	for name, a := range m {
		if !common.IsHexAddress(a) {
			return nil, fmt.Errorf("%s: account %q has invalid address %q", path, name, a)
		}
		acc[name] = common.HexToAddress(a)
	}
	return acc, nil
}

// Allocation is one entry of allocations.json.
type Allocation struct {
	Account string `json:"account"`
	KSR     string `json:"ksr"`
	Purpose string `json:"purpose"`
}

// AllocationFile is the structure of allocations.json.
type AllocationFile struct {
	Allocations []Allocation `json:"allocations"`
}

// LoadAllocations reads allocations.json.
func LoadAllocations(path string) ([]Allocation, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f AllocationFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f.Allocations, nil
}

// Deposit is one deposit_data entry (staking-deposit-cli / eth2-val-tools format).
type Deposit struct {
	Pubkey                string `json:"pubkey"`
	WithdrawalCredentials string `json:"withdrawal_credentials"`
	Amount                uint64 `json:"amount"` // gwei
	Signature             string `json:"signature"`
	DepositDataRoot       string `json:"deposit_data_root"`
}

// Validator key types, by public key length.
const (
	BLSPubkeyLength   = 48   // BLS12-381 (before post-quantum Phase 3b)
	MLDSAPubkeyLength = 1312 // ML-DSA-44 (Phase 3b)
)

// PubkeyLength returns the length in bytes of every deposit's public key, or
// an error if the deposits mix key types or a key has another length.
func PubkeyLength(deps []Deposit) (int, error) {
	n := -1
	for i, d := range deps {
		l := len(strings.TrimPrefix(d.Pubkey, "0x")) / 2
		if l != BLSPubkeyLength && l != MLDSAPubkeyLength {
			return 0, fmt.Errorf("deposit %d: %d-byte public key is neither BLS (48) nor ML-DSA-44 (1312)", i, l)
		}
		if n != -1 && l != n {
			return 0, fmt.Errorf("deposit %d: %d-byte public key, deposit 0 has %d: BLS and ML-DSA-44 validators cannot share a network", i, l, n)
		}
		n = l
	}
	return n, nil
}

// LoadDeposits reads a deposit_data JSON list.
func LoadDeposits(path string) ([]Deposit, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d []Deposit
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return d, nil
}

// StakeWei returns the total genesis stake of the deposits in wei.
func StakeWei(deps []Deposit) *big.Int {
	total := new(big.Int)
	for _, d := range deps {
		total.Add(total, new(big.Int).Mul(new(big.Int).SetUint64(d.Amount), WeiPerGwei))
	}
	return total
}

// ResolvedAllocation is an allocation with its address and exact wei amount.
type ResolvedAllocation struct {
	Name    string
	Address common.Address
	Wei     *big.Int
	Purpose string
}

// ResolveAllocations turns the named allocations into exact balances such that
//
//	sum(balances) + stakeWei == totalWei
//
// The single "REMAINDER" entry absorbs the difference. Every account must be
// known, appear once, and receive a positive balance.
func ResolveAllocations(allocs []Allocation, accounts Accounts, totalWei, stakeWei *big.Int) ([]ResolvedAllocation, error) {
	var (
		out       []ResolvedAllocation
		sum       = new(big.Int)
		remainder = -1
		seen      = map[string]bool{}
		seenAddr  = map[common.Address]bool{}
	)
	for _, a := range allocs {
		addr, ok := accounts[a.Account]
		if !ok {
			return nil, fmt.Errorf("allocation for unknown account %q (not in accounts.json)", a.Account)
		}
		if seen[a.Account] || seenAddr[addr] {
			return nil, fmt.Errorf("account %q allocated twice", a.Account)
		}
		seen[a.Account], seenAddr[addr] = true, true
		r := ResolvedAllocation{Name: a.Account, Address: addr, Purpose: a.Purpose}
		if a.KSR == "REMAINDER" {
			if remainder >= 0 {
				return nil, errors.New("only one allocation may use REMAINDER")
			}
			remainder = len(out)
		} else {
			ksr, ok := new(big.Int).SetString(a.KSR, 10)
			if !ok || ksr.Sign() <= 0 {
				return nil, fmt.Errorf("allocation for %q: %q is not a positive whole KSR amount", a.Account, a.KSR)
			}
			r.Wei = new(big.Int).Mul(ksr, WeiPerKSR)
			sum.Add(sum, r.Wei)
		}
		out = append(out, r)
	}
	rest := new(big.Int).Sub(totalWei, sum)
	rest.Sub(rest, stakeWei)
	if remainder < 0 {
		if rest.Sign() != 0 {
			return nil, fmt.Errorf("allocations + stake differ from total supply by %v wei and no REMAINDER entry exists", rest)
		}
	} else {
		if rest.Sign() <= 0 {
			return nil, fmt.Errorf("allocations + stake exceed total supply (REMAINDER would be %v wei)", rest)
		}
		out[remainder].Wei = rest
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// FormatKSR renders a wei amount as KSR with up to 18 decimals.
func FormatKSR(wei *big.Int) string {
	q, r := new(big.Int).QuoRem(wei, WeiPerKSR, new(big.Int))
	if r.Sign() == 0 {
		return q.String()
	}
	frac := fmt.Sprintf("%018s", r.String())
	return q.String() + "." + strings.TrimRight(frac, "0")
}
