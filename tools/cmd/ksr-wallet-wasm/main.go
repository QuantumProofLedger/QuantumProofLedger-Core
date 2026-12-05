//go:build js && wasm

// Command ksr-wallet-wasm is the WebAssembly module of the Ksarovar browser
// wallet (wallet/extension). It exposes tools/internal/walletcore to
// JavaScript as globalThis.ksrCore. Every function takes strings and returns
// a JSON string: {"ok":true,"result":...} or {"ok":false,"error":"..."}.
//
// Build: scripts/build-wallet.sh
package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"syscall/js"

	"ksarovar.local/tools/internal/walletcore"
)

const version = "ksr-wallet-wasm/1"

func reply(result any, err error) any {
	var b []byte
	if err != nil {
		b, _ = json.Marshal(map[string]any{"ok": false, "error": err.Error()})
	} else {
		b, _ = json.Marshal(map[string]any{"ok": true, "result": result})
	}
	return string(b)
}

// fn wraps f so that a wrong argument count or a panic becomes an error reply
// instead of crashing the Go runtime (which would kill the module).
func fn(nargs int, f func(args []string) (any, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) (out any) {
		defer func() {
			if r := recover(); r != nil {
				out = reply(nil, fmt.Errorf("internal error: %v", r))
			}
		}()
		if len(args) != nargs {
			return reply(nil, fmt.Errorf("expected %d arguments, got %d", nargs, len(args)))
		}
		s := make([]string, nargs)
		for i, a := range args {
			if a.Type() != js.TypeString {
				return reply(nil, fmt.Errorf("argument %d must be a string", i))
			}
			s[i] = a.String()
		}
		return reply(f(s))
	})
}

func main() {
	api := map[string]any{
		"version": version,
		"generateSeed": fn(0, func([]string) (any, error) {
			return walletcore.GenerateSeed()
		}),
		"account": fn(1, func(a []string) (any, error) {
			return walletcore.AccountOf(a[0])
		}),
		// encryptSeed(seed, password, scryptN as decimal string; "0" = standard)
		"encryptSeed": fn(3, func(a []string) (any, error) {
			n, err := strconv.Atoi(a[2])
			if err != nil || n < 0 {
				return nil, fmt.Errorf("bad scrypt N %q", a[2])
			}
			return walletcore.EncryptSeed(a[0], a[1], n)
		}),
		"decryptKeystore": fn(2, func(a []string) (any, error) {
			seed, acct, err := walletcore.DecryptKeystore(a[0], a[1])
			if err != nil {
				return nil, err
			}
			return map[string]any{"seed": seed, "address": acct.Address, "publicKey": acct.PublicKey}, nil
		}),
		"keystoreAddress": fn(1, func(a []string) (any, error) {
			return walletcore.KeystoreAddress(a[0])
		}),
		// signTx(seed, txRequestJSON)
		"signTx": fn(2, func(a []string) (any, error) {
			var req walletcore.TxRequest
			if err := json.Unmarshal([]byte(a[1]), &req); err != nil {
				return nil, fmt.Errorf("transaction JSON: %v", err)
			}
			return walletcore.SignTx(a[0], req)
		}),
		// signPersonalMessage(seed, messageHex)
		"signPersonalMessage": fn(2, func(a []string) (any, error) {
			return walletcore.SignPersonalMessage(a[0], a[1])
		}),
		// verifyPersonalMessage(address, messageHex, publicKeyHex, signatureHex)
		"verifyPersonalMessage": fn(4, func(a []string) (any, error) {
			return walletcore.VerifyPersonalMessage(a[0], a[1], a[2], a[3])
		}),
	}
	js.Global().Set("ksrCore", js.ValueOf(api))
	// Tell the loader the API is ready.
	if cb := js.Global().Get("__ksrCoreReady"); cb.Type() == js.TypeFunction {
		cb.Invoke()
	}
	select {} // keep the exported functions alive
}
