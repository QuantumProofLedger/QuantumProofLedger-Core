// Command ksr-check verifies that the Ksarovar execution-layer genesis, the
// consensus-layer config and the consensus-layer genesis state describe the
// same network. Any mismatch here would make the chain fail to start (or worse,
// start with inconsistent supply or validator data), so gen-genesis.sh refuses
// to finish unless every check passes.
package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/core"

	"ksarovar.local/tools/internal/netcfg"
)

const farFuture = "18446744073709551615"

// clGenesis is the subset of Prysm's JSON genesis state we verify.
type clGenesis struct {
	Version     int    `json:"version"`
	GenesisTime uint64 `json:"genesis_time"`
	GVRoot      []int  `json:"genesis_validators_root"` // encoded as a JSON array of byte values
	Fork        struct {
		Previous string `json:"previous_version"`
		Current  string `json:"current_version"`
	} `json:"fork"`
	Eth1Data struct {
		BlockHash string `json:"block_hash"`
	} `json:"eth_1_data"`
	Header struct {
		BlockHash string `json:"block_hash"`
		GasLimit  uint64 `json:"gas_limit"`
		Timestamp uint64 `json:"timestamp"`
	} `json:"latest_execution_payload_header_deneb"`
	Validators []struct {
		PublicKey             string `json:"public_key"`
		WithdrawalCredentials string `json:"withdrawal_credentials"`
		EffectiveBalance      uint64 `json:"effective_balance"`
	} `json:"validators"`
	Balances []uint64 `json:"balances"`
}

type checker struct{ failed, passed int }

func (c *checker) check(ok bool, name, format string, args ...any) {
	if ok {
		c.passed++
		fmt.Printf("  PASS  %s\n", name)
		return
	}
	c.failed++
	fmt.Printf("  FAIL  %s: %s\n", name, fmt.Sprintf(format, args...))
}

func main() {
	var (
		envPath = flag.String("env", "configs/network/values.env", "network values file")
		elPath  = flag.String("el-genesis", "configs/generated/el/genesis.json", "execution genesis")
		clCfg   = flag.String("cl-config", "configs/generated/cl/config.yaml", "consensus config")
		clGen   = flag.String("cl-genesis", "configs/generated/cl/genesis.json", "consensus genesis state (JSON)")
		depPath = flag.String("deposits", "configs/validators/deposit_data.json", "genesis deposit data")
		infoOut = flag.String("info-out", "", "write genesis facts as KEY=VALUE to this file")
	)
	flag.Parse()
	if err := run(*envPath, *elPath, *clCfg, *clGen, *depPath, *infoOut); err != nil {
		fmt.Fprintln(os.Stderr, "ksr-check:", err)
		os.Exit(1)
	}
}

func loadYAMLFlat(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), "'\"")
	}
	return out, sc.Err()
}

func b64hex(s string) string {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "invalid:" + s
	}
	return "0x" + hex.EncodeToString(b)
}

func normHex(s string) string { return "0x" + strings.TrimPrefix(strings.ToLower(s), "0x") }

func run(envPath, elPath, clCfgPath, clGenPath, depPath, infoOut string) error {
	env, err := netcfg.LoadEnv(envPath)
	if err != nil {
		return err
	}
	rawEL, err := os.ReadFile(elPath)
	if err != nil {
		return err
	}
	var el core.Genesis
	if err := json.Unmarshal(rawEL, &el); err != nil {
		return fmt.Errorf("%s: %w", elPath, err)
	}
	cfg, err := loadYAMLFlat(clCfgPath)
	if err != nil {
		return err
	}
	rawCL, err := os.ReadFile(clGenPath)
	if err != nil {
		return err
	}
	var cl clGenesis
	if err := json.Unmarshal(rawCL, &cl); err != nil {
		return fmt.Errorf("%s: %w", clGenPath, err)
	}
	deps, err := netcfg.LoadDeposits(depPath)
	if err != nil {
		return err
	}
	c := &checker{}
	elHash := el.ToBlock().Hash()

	fmt.Println("Execution layer")
	err = core.ValidateKsarovarGenesis(&el)
	c.check(err == nil, "EL genesis satisfies Ksarovar chain rules", "%v", err)
	chainID, _ := env.Uint("CHAIN_ID")
	c.check(el.Config.ChainID.Uint64() == chainID, "EL chain ID matches values.env", "EL %v, values.env %d", el.Config.ChainID, chainID)
	c.check(el.Config.AmsterdamTime == nil, "Amsterdam not scheduled on EL", "amsterdamTime=%v", el.Config.AmsterdamTime)

	fmt.Println("Execution <-> consensus correspondence")
	c.check(b64hex(cl.Eth1Data.BlockHash) == elHash.Hex() || strings.EqualFold(b64hex(cl.Eth1Data.BlockHash), elHash.Hex()),
		"CL eth1_data.block_hash == EL genesis hash", "CL %s, EL %s", b64hex(cl.Eth1Data.BlockHash), elHash.Hex())
	c.check(strings.EqualFold(b64hex(cl.Header.BlockHash), elHash.Hex()),
		"CL latest_execution_payload_header.block_hash == EL genesis hash", "CL %s, EL %s", b64hex(cl.Header.BlockHash), elHash.Hex())
	c.check(cl.GenesisTime == el.Timestamp, "CL genesis_time == EL timestamp", "CL %d, EL %d", cl.GenesisTime, el.Timestamp)
	c.check(cl.Header.Timestamp == el.Timestamp, "CL payload header timestamp == EL timestamp", "CL %d, EL %d", cl.Header.Timestamp, el.Timestamp)
	c.check(cl.Header.GasLimit == el.GasLimit, "CL payload header gas_limit == EL gasLimit", "CL %d, EL %d", cl.Header.GasLimit, el.GasLimit)
	c.check(cfg["MIN_GENESIS_TIME"] == strconv.FormatUint(el.Timestamp, 10) && cfg["GENESIS_DELAY"] == "0",
		"CL MIN_GENESIS_TIME/GENESIS_DELAY give the EL timestamp", "MIN_GENESIS_TIME=%s GENESIS_DELAY=%s", cfg["MIN_GENESIS_TIME"], cfg["GENESIS_DELAY"])
	idStr := el.Config.ChainID.String()
	c.check(cfg["DEPOSIT_CHAIN_ID"] == idStr && cfg["DEPOSIT_NETWORK_ID"] == idStr,
		"CL DEPOSIT_CHAIN_ID/NETWORK_ID == EL chain ID", "%s/%s vs %s", cfg["DEPOSIT_CHAIN_ID"], cfg["DEPOSIT_NETWORK_ID"], idStr)
	c.check(strings.EqualFold(cfg["DEPOSIT_CONTRACT_ADDRESS"], el.Config.DepositContractAddress.Hex()),
		"CL DEPOSIT_CONTRACT_ADDRESS == EL depositContractAddress", "%s vs %s", cfg["DEPOSIT_CONTRACT_ADDRESS"], el.Config.DepositContractAddress.Hex())
	c.check(cfg["TERMINAL_TOTAL_DIFFICULTY"] == "0" && el.Config.TerminalTotalDifficulty.Sign() == 0, "Both layers are PoS from genesis (TTD 0)", "CL TTD=%s", cfg["TERMINAL_TOTAL_DIFFICULTY"])
	// Forks: EL forks through Osaka active at genesis <-> CL forks through Fulu at epoch 0.
	elActive := true
	for _, t := range []*uint64{el.Config.ShanghaiTime, el.Config.CancunTime, el.Config.PragueTime, el.Config.OsakaTime} {
		if t == nil || *t > el.Timestamp {
			elActive = false
		}
	}
	clActive := true
	for _, f := range []string{"ALTAIR", "BELLATRIX", "CAPELLA", "DENEB", "ELECTRA", "FULU"} {
		if cfg[f+"_FORK_EPOCH"] != "0" {
			clActive = false
		}
	}
	c.check(elActive && clActive, "Shanghai..Osaka (EL) and Capella..Fulu (CL) all active at genesis", "EL active=%v CL active=%v", elActive, clActive)
	c.check(cfg["GLOAS_FORK_EPOCH"] == farFuture && cfg["HEZE_FORK_EPOCH"] == farFuture && el.Config.AmsterdamTime == nil,
		"Gloas/Heze (CL) and Amsterdam (EL) are unscheduled on both layers", "GLOAS=%s HEZE=%s", cfg["GLOAS_FORK_EPOCH"], cfg["HEZE_FORK_EPOCH"])
	maxBlobs := ""
	if bs := el.Config.BlobScheduleConfig; bs != nil && bs.Prague != nil {
		maxBlobs = strconv.Itoa(bs.Prague.Max)
	}
	bpo := el.Config.BPO1Time != nil || el.Config.BPO2Time != nil || el.Config.BPO3Time != nil || el.Config.BPO4Time != nil || el.Config.BPO5Time != nil
	c.check(cfg["MAX_BLOBS_PER_BLOCK_ELECTRA"] == maxBlobs && cfg["BLOB_SCHEDULE"] == "[]" && !bpo,
		"Blob limits agree (CL MAX_BLOBS_PER_BLOCK_ELECTRA == EL prague max, no BPO forks)", "CL %s/%s, EL %s bpo=%v", cfg["MAX_BLOBS_PER_BLOCK_ELECTRA"], cfg["BLOB_SCHEDULE"], maxBlobs, bpo)

	wantPQBlob, err := env.PQBlobTime(el.Timestamp)
	c.check(err == nil && ((wantPQBlob == nil && el.Config.PQBlobTime == nil) ||
		(wantPQBlob != nil && el.Config.PQBlobTime != nil && *wantPQBlob == *el.Config.PQBlobTime)),
		"EL pqBlobTime (post-quantum blobs, Phase 4a) matches values.env PQ_BLOB_TIME", "EL %v, values.env %q (%v)",
		fmtTime(el.Config.PQBlobTime), env["PQ_BLOB_TIME"], err)

	fmt.Println("Consensus identity")
	c.check(cl.Version == 6, "CL genesis state uses the Fulu schema", "version=%d", cl.Version)
	c.check(strings.EqualFold(b64hex(cl.Fork.Current), normHex(cfg["FULU_FORK_VERSION"])) && strings.EqualFold(b64hex(cl.Fork.Previous), normHex(cfg["ELECTRA_FORK_VERSION"])),
		"CL genesis fork == (Electra -> Fulu) Ksarovar versions", "current=%s previous=%s", b64hex(cl.Fork.Current), b64hex(cl.Fork.Previous))
	versions := map[string]string{}
	unique, suffixOK := true, true
	suffix := fmt.Sprintf("%04x", el.Config.ChainID.Uint64()&0xffff)
	for _, f := range []string{"GENESIS", "ALTAIR", "BELLATRIX", "CAPELLA", "DENEB", "ELECTRA", "FULU", "GLOAS", "HEZE"} {
		key := f + "_FORK_VERSION"
		if f == "GENESIS" {
			key = "GENESIS_FORK_VERSION"
		}
		v := strings.ToLower(normHex(cfg[key]))
		if _, dup := versions[v]; dup || len(v) != 10 {
			unique = false
		}
		versions[v] = f
		if !strings.HasSuffix(v, suffix) {
			suffixOK = false
		}
	}
	c.check(unique, "All CL fork versions are distinct", "%v", versions)
	c.check(suffixOK, "All CL fork versions carry the chain ID ("+suffix+"), so none equals an Ethereum network's", "%v", versions)

	fmt.Println("Validators")
	nodes, _ := env.Uint("NODE_COUNT")
	perNode, _ := env.Uint("VALIDATORS_PER_NODE")
	want := int(nodes * perNode)
	c.check(len(cl.Validators) == want && len(deps) == want && len(cl.Balances) == want,
		fmt.Sprintf("Validator count == NODE_COUNT x VALIDATORS_PER_NODE (%d)", want), "CL %d, deposits %d, balances %d", len(cl.Validators), len(deps), len(cl.Balances))
	match := len(cl.Validators) == len(deps)
	for i := 0; match && i < len(deps); i++ {
		v := cl.Validators[i]
		if !strings.EqualFold(b64hex(v.PublicKey), normHex(deps[i].Pubkey)) ||
			!strings.EqualFold(b64hex(v.WithdrawalCredentials), normHex(deps[i].WithdrawalCredentials)) ||
			cl.Balances[i] != deps[i].Amount {
			match = false
			c.check(false, "CL validators == deposit_data (pubkey, withdrawal credentials, balance)", "mismatch at index %d", i)
		}
	}
	if match {
		c.check(true, "CL validators == deposit_data (pubkey, withdrawal credentials, balance)", "")
	}

	fmt.Println("Supply accounting")
	clWei := new(big.Int)
	for _, b := range cl.Balances {
		clWei.Add(clWei, new(big.Int).Mul(new(big.Int).SetUint64(b), netcfg.WeiPerGwei))
	}
	// Phase 3b: the deposit contract must take the validators' key type.
	if keyLen, err := netcfg.PubkeyLength(deps); err != nil {
		c.check(false, "Deposit contract matches the validators' key type", "%v", err)
	} else {
		want, kind := core.KsarovarDepositContractCode, "BLS"
		if keyLen == netcfg.MLDSAPubkeyLength {
			want, kind = core.KsarovarPQDepositContractCode, "ML-DSA-44"
		}
		got := el.Alloc[el.Config.DepositContractAddress].Code
		c.check(bytes.Equal(got, want), "Deposit contract matches the validators' key type", "%s validators", kind)
	}
	elWei := new(big.Int)
	var depBal *big.Int
	for addr, acc := range el.Alloc {
		if acc.Balance == nil {
			continue
		}
		if addr == el.Config.DepositContractAddress {
			depBal = acc.Balance
			continue
		}
		elWei.Add(elWei, acc.Balance)
	}
	totalKSR, _ := env.Big("TOTAL_GENESIS_SUPPLY_KSR")
	totalWei := new(big.Int).Mul(totalKSR, netcfg.WeiPerKSR)
	sum := new(big.Int).Add(elWei, clWei)
	c.check(sum.Cmp(totalWei) == 0, "EL balances (excl. deposit contract) + CL balances == TOTAL_GENESIS_SUPPLY_KSR",
		"%s + %s = %s KSR, want %s", netcfg.FormatKSR(elWei), netcfg.FormatKSR(clWei), netcfg.FormatKSR(sum), totalKSR)
	c.check(depBal != nil && depBal.Cmp(clWei) == 0, "Deposit contract balance == total genesis stake", "deposit contract %v, stake %v", depBal, clWei)

	fmt.Printf("\n%d passed, %d failed\n", c.passed, c.failed)
	if infoOut != "" && c.failed == 0 {
		var buf bytes.Buffer
		fmt.Fprintf(&buf, "GENESIS_TIME=%d\n", el.Timestamp)
		fmt.Fprintf(&buf, "EL_GENESIS_HASH=%s\n", elHash.Hex())
		root := make([]byte, len(cl.GVRoot))
		for i, b := range cl.GVRoot {
			root[i] = byte(b)
		}
		fmt.Fprintf(&buf, "GENESIS_VALIDATORS_ROOT=0x%x\n", root)
		fmt.Fprintf(&buf, "CHAIN_ID=%v\n", el.Config.ChainID)
		fmt.Fprintf(&buf, "VALIDATORS=%d\n", len(cl.Validators))
		if t := el.Config.PQBlobTime; t != nil {
			fmt.Fprintf(&buf, "PQ_BLOB_TIME=%d\n", *t)
		}
		fmt.Fprintf(&buf, "GENESIS_STAKE_KSR=%s\n", netcfg.FormatKSR(clWei))
		fmt.Fprintf(&buf, "EL_SUPPLY_KSR=%s\n", netcfg.FormatKSR(elWei))
		if err := os.WriteFile(infoOut, buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	if c.failed > 0 {
		return fmt.Errorf("%d consistency check(s) failed", c.failed)
	}
	return nil
}

func fmtTime(t *uint64) string {
	if t == nil {
		return "unset"
	}
	return strconv.FormatUint(*t, 10)
}
