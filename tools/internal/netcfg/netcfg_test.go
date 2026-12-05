package netcfg

import (
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func ksr(n int64) *big.Int { return new(big.Int).Mul(big.NewInt(n), WeiPerKSR) }

func testAccounts() Accounts {
	return Accounts{
		"treasury": common.HexToAddress("0x01"),
		"node1":    common.HexToAddress("0x02"),
		"dev":      common.HexToAddress("0x03"),
	}
}

func TestResolveAllocationsExactSupply(t *testing.T) {
	allocs := []Allocation{{Account: "treasury", KSR: "REMAINDER"}, {Account: "node1", KSR: "1000"}, {Account: "dev", KSR: "10000"}}
	total, stake := ksr(100_000_000), ksr(2048)
	res, err := ResolveAllocations(allocs, testAccounts(), total, stake)
	if err != nil {
		t.Fatal(err)
	}
	sum := new(big.Int).Set(stake)
	for _, r := range res {
		sum.Add(sum, r.Wei)
		if r.Name == "treasury" && r.Wei.Cmp(ksr(100_000_000-2048-11000)) != 0 {
			t.Fatalf("treasury got %v", FormatKSR(r.Wei))
		}
	}
	if sum.Cmp(total) != 0 {
		t.Fatalf("allocations + stake = %v, want %v", sum, total)
	}
}

func TestResolveAllocationsErrors(t *testing.T) {
	acc := testAccounts()
	total, stake := ksr(100), ksr(32)
	cases := map[string][]Allocation{
		"unknown account": {{Account: "nobody", KSR: "1"}},
		"duplicate":       {{Account: "dev", KSR: "1"}, {Account: "dev", KSR: "2"}},
		"two remainders":  {{Account: "dev", KSR: "REMAINDER"}, {Account: "node1", KSR: "REMAINDER"}},
		"exceeds supply":  {{Account: "dev", KSR: "REMAINDER"}, {Account: "node1", KSR: "68"}},
		"not exact":       {{Account: "dev", KSR: "1"}},
		"negative":        {{Account: "dev", KSR: "-5"}, {Account: "node1", KSR: "REMAINDER"}},
		"fractional":      {{Account: "dev", KSR: "1.5"}, {Account: "node1", KSR: "REMAINDER"}},
	}
	for name, allocs := range cases {
		if _, err := ResolveAllocations(allocs, acc, total, stake); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestStakeWei(t *testing.T) {
	deps := make([]Deposit, 64)
	for i := range deps {
		deps[i].Amount = 32_000_000_000
	}
	if got := StakeWei(deps); got.Cmp(ksr(2048)) != 0 {
		t.Fatalf("stake %v, want 2048 KSR", FormatKSR(got))
	}
}

func TestFormatKSR(t *testing.T) {
	cases := map[string]*big.Int{
		"100000000":            ksr(100_000_000),
		"0.5":                  new(big.Int).Div(WeiPerKSR, big.NewInt(2)),
		"1.000000000000000001": new(big.Int).Add(WeiPerKSR, big.NewInt(1)),
		"0":                    new(big.Int),
	}
	for want, wei := range cases {
		if got := FormatKSR(wei); got != want {
			t.Errorf("FormatKSR(%v) = %q, want %q", wei, got, want)
		}
	}
}

func TestLoadEnv(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v.env")
	body := "# comment\nCHAIN_ID=8897   # trailing comment\n\nNAME = ksarovar\nEMPTY=\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := LoadEnv(p)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := env.Uint("CHAIN_ID"); err != nil || id != 8897 {
		t.Fatalf("CHAIN_ID = %d, %v", id, err)
	}
	if v, _ := env.Get("NAME"); v != "ksarovar" {
		t.Fatalf("NAME = %q", v)
	}
	if _, err := env.Get("EMPTY"); err == nil || !strings.Contains(err.Error(), "not set") {
		t.Fatalf("EMPTY should be reported as unset, got %v", err)
	}
	if err := os.WriteFile(p, []byte("BROKEN LINE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEnv(p); err == nil {
		t.Fatal("expected parse error")
	}
}
