// Command ksr-keygen generates the execution-layer accounts of a Ksarovar
// deployment (treasury, node operators, developer account).
//
// Ksarovar accounts are post-quantum: every account is an ML-DSA-44 (FIPS 204)
// key pair and its address is keccak256(publicKey)[12:]. Ethereum secp256k1
// keys cannot send transactions on Ksarovar.
//
// For every account it writes an encrypted keystore (tools/internal/pqkeystore:
// scrypt + AES-256-GCM) and a random password file. Plaintext key seeds are
// exported ONLY for the accounts listed in -export-plain (default: node
// operators and the dev account) into a single 0600 file for local tooling
// (ksr-wallet --dev NAME). The treasury key is never exported in plaintext.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"ksarovar.local/tools/internal/pqkeystore"
)

func main() {
	var (
		out         = flag.String("out", "secrets", "output directory (created with mode 0700)")
		names       = flag.String("names", "treasury,node1,node2,node3,node4,dev", "comma separated account names")
		exportPlain = flag.String("export-plain", "node1,node2,node3,node4,dev", "accounts whose key seeds are also exported in plaintext (devnet tooling only)")
		force       = flag.Bool("force", false, "overwrite existing keys")
		scryptN     = flag.Int("scrypt-n", pqkeystore.StandardScryptN, "scrypt cost parameter N for the keystores")
	)
	flag.Parse()
	if err := run(*out, split(*names), split(*exportPlain), *force, *scryptN); err != nil {
		fmt.Fprintln(os.Stderr, "ksr-keygen:", err)
		os.Exit(1)
	}
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func run(out string, names, plain []string, force bool, scryptN int) error {
	accountsFile := filepath.Join(out, "accounts.json")
	if _, err := os.Stat(accountsFile); err == nil && !force {
		return fmt.Errorf("%s already exists; refusing to overwrite keys (use -force to regenerate)", accountsFile)
	}
	ksDir := filepath.Join(out, "el-keystore")
	pwDir := filepath.Join(out, "el-passwords")
	for _, d := range []string{out, ksDir, pwDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(d, 0o700); err != nil {
			return err
		}
	}
	plainSet := map[string]bool{}
	for _, p := range plain {
		plainSet[p] = true
	}
	accounts := map[string]string{}
	var plainLines []string
	for _, name := range names {
		key, err := pqsig.GenerateKey()
		if err != nil {
			return err
		}
		pwBytes := make([]byte, 32)
		if _, err := rand.Read(pwBytes); err != nil {
			return err
		}
		password := hex.EncodeToString(pwBytes)
		enc, err := pqkeystore.Encrypt(key, password, scryptN, pqkeystore.StandardScryptP)
		if err != nil {
			return err
		}
		// Check the file decrypts to the same key before anything relies on it.
		if back, err := pqkeystore.Decrypt(enc, password); err != nil || back.Address() != key.Address() {
			return fmt.Errorf("%s: keystore self-check failed: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(ksDir, name+".json"), enc, 0o600); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(pwDir, name+".txt"), []byte(password+"\n"), 0o600); err != nil {
			return err
		}
		addr := key.Address()
		accounts[name] = addr.Hex()
		if plainSet[name] {
			plainLines = append(plainLines, fmt.Sprintf("%s_ADDRESS=%s\n%s_PQ_SEED=0x%x",
				strings.ToUpper(name), addr.Hex(), strings.ToUpper(name), key.Seed()))
		}
		fmt.Printf("%-10s %s\n", name, addr.Hex())
	}
	raw, _ := json.MarshalIndent(accounts, "", "  ")
	if err := os.WriteFile(accountsFile, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	sort.Strings(plainLines)
	body := "# DEVNET ONLY. Plaintext ML-DSA-44 key seeds for local tooling (ksr-wallet --dev NAME).\n" +
		"# A seed is the whole private key. Never use these accounts on a public network.\n" +
		"# Never copy this file off this machine.\n" +
		strings.Join(plainLines, "\n") + "\n"
	return os.WriteFile(filepath.Join(out, "devnet-private-keys.env"), []byte(body), 0o600)
}
