// Command ksr-wallet signs and sends Ksarovar post-quantum transactions.
//
// Ksarovar accepts only ML-DSA-44 signed transactions (type 0x10). Ethereum
// wallets and tools (MetaMask, cast send, forge create, Hardhat) produce
// secp256k1 signatures and are rejected by the network; read-only calls
// (cast call, cast balance, eth_call, eth_getLogs, ...) keep working.
//
// Usage:
//
//	ksr-wallet address      KEY
//	ksr-wallet pubkey       KEY
//	ksr-wallet send         KEY --to ADDR [--value V] [--data HEX] [--gas N] [--json]
//	ksr-wallet deploy       KEY (--bytecode HEX | --artifact FOUNDRY.json) [--args HEX] [--value V]
//	ksr-wallet sign-tx      KEY [--to ADDR] ...      print the signed raw transaction, do not send
//	ksr-wallet send-blob    KEY --to ADDR (--text S | --file F | --random N) [--blob-fee-cap V]
//	                        post-quantum blob transaction (type 0x11, needs the pqBlobTime fork)
//	ksr-wallet sign-message KEY --msg HEX [--context S]
//	ksr-wallet new          --keystore FILE --password-file FILE
//
// KEY is one of:
//
//	--keystore FILE --password-file FILE   encrypted keystore (secrets/el-keystore/NAME.json)
//	--dev NAME [--keys-file FILE]          NAME_PQ_SEED from secrets/devnet-private-keys.env (devnet only)
//	(env) KSR_PQ_SEED=0x…                  a raw 32-byte seed
//
// Values: wei as an integer, or a decimal with the suffix "ether"/"ksr" or "gwei"
// (for example 1.5ether, 32ksr, 2gwei).
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
	"github.com/ethereum/go-ethereum/params"
	"ksarovar.local/tools/internal/pqkeystore"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "address", "pubkey":
		err = cmdShow(cmd, args)
	case "send", "deploy", "sign-tx":
		err = cmdTx(cmd, args)
	case "send-blob":
		err = cmdSendBlob(args)
	case "sign-message":
		err = cmdSignMessage(args)
	case "new":
		err = cmdNew(args)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ksr-wallet:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: ksr-wallet address|pubkey|send|deploy|sign-tx|send-blob|sign-message|new [flags]   (see the source header or -h of each command)")
	os.Exit(2)
}

// keyFlags selects the signing key.
type keyFlags struct {
	keystore, passwordFile, dev, keysFile *string
}

func addKeyFlags(fs *flag.FlagSet) keyFlags {
	return keyFlags{
		keystore:     fs.String("keystore", "", "encrypted ML-DSA-44 keystore file"),
		passwordFile: fs.String("password-file", "", "file holding the keystore password"),
		dev:          fs.String("dev", "", "devnet account name: use NAME_PQ_SEED from --keys-file"),
		keysFile:     fs.String("keys-file", "secrets/devnet-private-keys.env", "devnet key file for --dev"),
	}
}

func (k keyFlags) load() (*pqsig.PrivateKey, error) {
	switch {
	case *k.keystore != "":
		if *k.passwordFile == "" {
			return nil, errors.New("--keystore needs --password-file")
		}
		return pqkeystore.Load(*k.keystore, *k.passwordFile)
	case *k.dev != "":
		seed, err := devSeed(*k.keysFile, *k.dev)
		if err != nil {
			return nil, err
		}
		return pqsig.NewKeyFromSeed(seed)
	case os.Getenv("KSR_PQ_SEED") != "":
		seed, err := hexutil.Decode(strings.TrimSpace(os.Getenv("KSR_PQ_SEED")))
		if err != nil {
			return nil, fmt.Errorf("KSR_PQ_SEED: %v", err)
		}
		return pqsig.NewKeyFromSeed(seed)
	}
	return nil, errors.New("no key: use --keystore/--password-file, --dev NAME, or KSR_PQ_SEED")
}

func devSeed(file, name string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	want := strings.ToUpper(name) + "_PQ_SEED="
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); strings.HasPrefix(line, want) {
			return hexutil.Decode(strings.TrimPrefix(line, want))
		}
	}
	return nil, fmt.Errorf("%s not found in %s", want[:len(want)-1], file)
}

func cmdShow(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	kf := addKeyFlags(fs)
	fs.Parse(args)
	key, err := kf.load()
	if err != nil {
		return err
	}
	if cmd == "address" {
		fmt.Println(key.Address().Hex())
	} else {
		fmt.Println(hexutil.Encode(key.PublicKey()))
	}
	return nil
}

func cmdNew(args []string) error {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	ks := fs.String("keystore", "", "keystore file to create (must not exist)")
	pw := fs.String("password-file", "", "file holding the password to encrypt with")
	fs.Parse(args)
	if *ks == "" || *pw == "" {
		return errors.New("new needs --keystore and --password-file")
	}
	if _, err := os.Stat(*ks); err == nil {
		return fmt.Errorf("%s exists; refusing to overwrite", *ks)
	}
	pass, err := os.ReadFile(*pw)
	if err != nil {
		return err
	}
	key, err := pqsig.GenerateKey()
	if err != nil {
		return err
	}
	enc, err := pqkeystore.Encrypt(key, strings.TrimSpace(string(pass)), pqkeystore.StandardScryptN, pqkeystore.StandardScryptP)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*ks), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(*ks, enc, 0o600); err != nil {
		return err
	}
	fmt.Println(key.Address().Hex())
	return nil
}

func cmdSignMessage(args []string) error {
	fs := flag.NewFlagSet("sign-message", flag.ExitOnError)
	kf := addKeyFlags(fs)
	msgHex := fs.String("msg", "", "message to sign, hex")
	ctx := fs.String("context", "", "FIPS 204 context string (empty = what the VERIFY_MLDSA44 precompile uses)")
	fs.Parse(args)
	key, err := kf.load()
	if err != nil {
		return err
	}
	msg, err := hexutil.Decode(orEmptyHex(*msgHex))
	if err != nil {
		return fmt.Errorf("--msg: %v", err)
	}
	if *ctx == pqsig.TxContext {
		return errors.New("refusing to sign with the transaction context string")
	}
	sig, err := key.Sign(msg, *ctx)
	if err != nil {
		return err
	}
	out := map[string]string{
		"address":   key.Address().Hex(),
		"publicKey": hexutil.Encode(key.PublicKey()),
		"signature": hexutil.Encode(sig),
		// Ready-made input for the VERIFY_MLDSA44 precompile at 0x12 (EIP-8355 layout).
		"precompileInput": hexutil.Encode(append(append(key.PublicKey(), sig...), msg...)),
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func orEmptyHex(s string) string {
	if s == "" {
		return "0x"
	}
	if !strings.HasPrefix(s, "0x") {
		return "0x" + s
	}
	return s
}

func cmdTx(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	kf := addKeyFlags(fs)
	var (
		rpcURL    = fs.String("rpc", "http://127.0.0.1:8545", "execution JSON-RPC endpoint")
		chainID   = fs.Uint64("chain-id", params.KsarovarChainConfig.ChainID.Uint64(), "expected chain ID (the command stops if the RPC reports another one)")
		to        = fs.String("to", "", "recipient (empty for contract creation)")
		valueS    = fs.String("value", "0", "value: wei, or e.g. 1.5ether / 32ksr / 2gwei")
		dataS     = fs.String("data", "", "call data, hex")
		dataFile  = fs.String("data-file", "", "file containing hex call data")
		bytecode  = fs.String("bytecode", "", "deploy: contract creation code, hex")
		artifact  = fs.String("artifact", "", "deploy: Foundry artifact JSON (out/X.sol/X.json); uses bytecode.object")
		ctorArgs  = fs.String("args", "", "deploy: ABI-encoded constructor arguments, hex (cast abi-encode)")
		gas       = fs.Uint64("gas", 0, "gas limit (0 = eth_estimateGas)")
		tipS      = fs.String("tip", "", "max priority fee per gas (default: the node's suggestion)")
		feeCapS   = fs.String("fee-cap", "", "max fee per gas (default: 2 x base fee + tip)")
		nonceFlag = fs.Int64("nonce", -1, "nonce (-1 = pending nonce from the node)")
		wait      = fs.Bool("wait", true, "send: wait for the receipt")
		timeout   = fs.Duration("timeout", 3*time.Minute, "send: how long to wait for the receipt")
		asJSON    = fs.Bool("json", false, "print the result as JSON")
	)
	fs.Parse(args)

	key, err := kf.load()
	if err != nil {
		return err
	}
	value, err := parseValue(*valueS)
	if err != nil {
		return fmt.Errorf("--value: %v", err)
	}
	data, err := callData(cmd, *dataS, *dataFile, *bytecode, *artifact, *ctorArgs)
	if err != nil {
		return err
	}
	var toAddr *common.Address
	if cmd != "deploy" && *to != "" {
		if !common.IsHexAddress(*to) {
			return fmt.Errorf("--to: invalid address %q", *to)
		}
		a := common.HexToAddress(*to)
		toAddr = &a
	}
	if cmd == "send" && toAddr == nil {
		return errors.New("send needs --to (use deploy to create a contract)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout+30*time.Second)
	defer cancel()
	client := dial(*rpcURL)

	cid, err := client.ChainID(ctx)
	if err != nil {
		return fmt.Errorf("eth_chainId: %v", err)
	}
	if cid.Uint64() != *chainID {
		return fmt.Errorf("RPC %s is chain %v, expected %d; stopping", *rpcURL, cid, *chainID)
	}
	from := key.Address()
	nonce := uint64(*nonceFlag)
	if *nonceFlag < 0 {
		if nonce, err = client.PendingNonceAt(ctx, from); err != nil {
			return fmt.Errorf("nonce: %v", err)
		}
	}
	tip, err := optValue(*tipS, func() (*big.Int, error) { return client.SuggestGasTipCap(ctx) })
	if err != nil {
		return fmt.Errorf("tip: %v", err)
	}
	if tip.Sign() == 0 {
		tip = big.NewInt(1) // the Ksarovar nodes require at least 1 wei (--miner.gasprice 1)
	}
	feeCap, err := optValue(*feeCapS, func() (*big.Int, error) {
		baseFee, err := client.BaseFee(ctx)
		if err != nil {
			return nil, err
		}
		return new(big.Int).Add(new(big.Int).Mul(baseFee, big.NewInt(2)), tip), nil
	})
	if err != nil {
		return fmt.Errorf("fee cap: %v", err)
	}
	gasLimit := *gas
	if gasLimit == 0 {
		gasLimit, err = client.EstimateGas(ctx, callMsg{From: from, To: toAddr, Value: (*hexutil.Big)(value), Data: data})
		if err != nil {
			return fmt.Errorf("eth_estimateGas: %v", err)
		}
	}
	signer := types.NewPostQuantumSigner(cid)
	tx, err := types.SignNewPQTx(key, signer, &types.PQTx{
		ChainID: cid, Nonce: nonce, GasTipCap: tip, GasFeeCap: feeCap, Gas: gasLimit,
		To: toAddr, Value: value, Data: data,
	})
	if err != nil {
		return err
	}
	// Self-check before anything leaves this machine.
	if got, err := types.Sender(signer, tx); err != nil || got != from {
		return fmt.Errorf("signature self-check failed: %v", err)
	}
	if cmd == "sign-tx" {
		raw, err := tx.MarshalBinary()
		if err != nil {
			return err
		}
		fmt.Println(hexutil.Encode(raw))
		return nil
	}
	if err := client.SendTransaction(ctx, tx); err != nil {
		return fmt.Errorf("eth_sendRawTransaction: %v", err)
	}
	if !*wait {
		fmt.Println(tx.Hash().Hex())
		return nil
	}
	rcpt, err := waitReceipt(ctx, client, tx.Hash(), *timeout)
	if err != nil {
		return err
	}
	res := map[string]any{
		"transactionHash":   tx.Hash().Hex(),
		"from":              from.Hex(),
		"nonce":             nonce,
		"status":            hexutil.Uint64(rcpt.Status).String(),
		"blockNumber":       rcpt.BlockNumber.Uint64(),
		"blockHash":         rcpt.BlockHash.Hex(),
		"gasUsed":           rcpt.GasUsed,
		"effectiveGasPrice": rcpt.EffectiveGasPrice.String(),
		"logs":              len(rcpt.Logs),
		"size":              tx.Size(),
	}
	if rcpt.ContractAddress != (common.Address{}) {
		res["contractAddress"] = rcpt.ContractAddress.Hex()
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
			return err
		}
	} else {
		fmt.Printf("tx %s  block %d  status %d  gas %d", tx.Hash().Hex(), rcpt.BlockNumber, rcpt.Status, rcpt.GasUsed)
		if a, ok := res["contractAddress"]; ok {
			fmt.Printf("  contract %s", a)
		}
		fmt.Println()
	}
	if rcpt.Status != types.ReceiptStatusSuccessful {
		return fmt.Errorf("transaction %s failed (status 0)", tx.Hash().Hex())
	}
	return nil
}

func callData(cmd, dataS, dataFile, bytecode, artifact, ctorArgs string) ([]byte, error) {
	if cmd == "deploy" {
		code := bytecode
		if artifact != "" {
			raw, err := os.ReadFile(artifact)
			if err != nil {
				return nil, err
			}
			var a struct {
				Bytecode struct {
					Object string `json:"object"`
				} `json:"bytecode"`
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, fmt.Errorf("--artifact: %v", err)
			}
			code = a.Bytecode.Object
		}
		if code == "" {
			return nil, errors.New("deploy needs --bytecode or --artifact")
		}
		b, err := hexutil.Decode(orEmptyHex(code))
		if err != nil {
			return nil, fmt.Errorf("bytecode: %v", err)
		}
		args, err := hexutil.Decode(orEmptyHex(ctorArgs))
		if err != nil {
			return nil, fmt.Errorf("--args: %v", err)
		}
		return append(b, args...), nil
	}
	if dataFile != "" {
		raw, err := os.ReadFile(dataFile)
		if err != nil {
			return nil, err
		}
		dataS = strings.TrimSpace(string(raw))
	}
	return hexutil.Decode(orEmptyHex(dataS))
}

func optValue(s string, def func() (*big.Int, error)) (*big.Int, error) {
	if s == "" {
		return def()
	}
	return parseValue(s)
}

// parseValue accepts wei ("1000"), or a decimal amount with a unit suffix.
func parseValue(s string) (*big.Int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	units := []struct {
		suffix string
		exp    int
	}{{"ether", 18}, {"ksr", 18}, {"gwei", 9}, {"wei", 0}}
	for _, u := range units {
		if !strings.HasSuffix(s, u.suffix) {
			continue
		}
		num := strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
		r, ok := new(big.Rat).SetString(num)
		if !ok || r.Sign() < 0 {
			return nil, fmt.Errorf("invalid amount %q", s)
		}
		r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(u.exp)), nil)))
		if !r.IsInt() {
			return nil, fmt.Errorf("amount %q has more decimals than wei", s)
		}
		return r.Num(), nil
	}
	v, ok := new(big.Int).SetString(s, 0)
	if !ok || v.Sign() < 0 {
		return nil, fmt.Errorf("invalid amount %q", s)
	}
	return v, nil
}

func waitReceipt(ctx context.Context, client *rpcClient, hash common.Hash, timeout time.Duration) (*types.Receipt, error) {
	deadline := time.Now().Add(timeout)
	for {
		rcpt, err := client.TransactionReceipt(ctx, hash)
		if err == nil {
			return rcpt, nil
		}
		if !errors.Is(err, errNotFound) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("no receipt for %s after %v (still pending?)", hash.Hex(), timeout)
		}
		time.Sleep(500 * time.Millisecond)
	}
}
