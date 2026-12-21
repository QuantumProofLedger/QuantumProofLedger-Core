package main

// ksr-wallet send-blob: post-quantum blob transactions (type 0x11, Phase 4a).

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto/kzg4844"
	"github.com/ethereum/go-ethereum/crypto/pqblob"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// bytesPerBlob is the payload one blob carries with packBlobs: 4096 field
// elements of 31 data bytes each (the first byte of every 32-byte element is
// zero, so every element is below the BLS12-381 scalar field modulus).
const bytesPerBlob = 4096 * 31

// packBlobs puts data into as few blobs as needed, 31 bytes per field element.
func packBlobs(data []byte) []kzg4844.Blob {
	n := (len(data) + bytesPerBlob - 1) / bytesPerBlob
	if n == 0 {
		n = 1
	}
	blobs := make([]kzg4844.Blob, n)
	for i := range data {
		b, off := i/bytesPerBlob, i%bytesPerBlob
		elem, pos := off/31, off%31
		blobs[b][elem*32+1+pos] = data[i]
	}
	return blobs
}

// unpackBlob is the inverse of packBlobs for one blob (all 126,976 bytes).
func unpackBlob(b *kzg4844.Blob) []byte {
	out := make([]byte, 0, bytesPerBlob)
	for e := 0; e < 4096; e++ {
		out = append(out, b[e*32+1:(e+1)*32]...)
	}
	return out
}

func cmdSendBlob(args []string) error {
	fs := flag.NewFlagSet("send-blob", flag.ExitOnError)
	kf := addKeyFlags(fs)
	var (
		rpcURL     = fs.String("rpc", "http://127.0.0.1:8545", "execution JSON-RPC endpoint")
		chainID    = fs.Uint64("chain-id", params.KsarovarChainConfig.ChainID.Uint64(), "expected chain ID")
		to         = fs.String("to", "", "recipient (blob transactions cannot create contracts)")
		text       = fs.String("text", "", "blob payload: this text")
		file       = fs.String("file", "", "blob payload: the bytes of this file")
		randomN    = fs.Int("random", 0, "blob payload: N blobs of random bytes")
		gas        = fs.Uint64("gas", params.TxGas+params.PQTxAuthGas, "gas limit")
		tipS       = fs.String("tip", "", "max priority fee per gas (default: the node's suggestion)")
		feeCapS    = fs.String("fee-cap", "", "max fee per gas (default: 2 x base fee + tip)")
		blobFeeCap = fs.String("blob-fee-cap", "", "max fee per blob gas (default: 2 x blob base fee, at least 1 gwei)")
		nonceFlag  = fs.Int64("nonce", -1, "nonce (-1 = pending nonce from the node)")
		signOnly   = fs.Bool("sign-only", false, "print the signed network-form transaction, do not send")
		wait       = fs.Bool("wait", true, "wait for the receipt")
		timeout    = fs.Duration("timeout", 3*time.Minute, "how long to wait for the receipt")
		asJSON     = fs.Bool("json", false, "print the result as JSON")
		corrupt    = fs.Int("dev-corrupt-cell", -1, "devnet test only: commit to the extension with this cell (64..127) changed, an invalid commitment that only a node with "+pqblob.DevCorruptEnv+" admits (Phase 4b fraud proof tests)")
	)
	fs.Parse(args)

	key, err := kf.load()
	if err != nil {
		return err
	}
	if !common.IsHexAddress(*to) {
		return fmt.Errorf("--to: invalid or missing address %q", *to)
	}
	toAddr := common.HexToAddress(*to)

	var blobs []kzg4844.Blob
	switch {
	case *text != "":
		blobs = packBlobs([]byte(*text))
	case *file != "":
		raw, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		blobs = packBlobs(raw)
	case *randomN > 0:
		raw := make([]byte, *randomN*bytesPerBlob)
		if _, err := rand.Read(raw); err != nil {
			return err
		}
		blobs = packBlobs(raw)
	default:
		return errors.New("send-blob needs --text, --file or --random N")
	}
	if len(blobs) > params.BlobTxMaxBlobs {
		return fmt.Errorf("payload needs %d blobs, a transaction carries at most %d", len(blobs), params.BlobTxMaxBlobs)
	}
	sidecar, err := types.NewPQBlobTxSidecar(blobs)
	if err != nil {
		return err
	}
	if *corrupt >= 0 {
		for i := range sidecar.Blobs {
			if sidecar.Commitments[i], _, err = pqblob.CommitAndProveCorrupt(&sidecar.Blobs[i], *corrupt); err != nil {
				return err
			}
		}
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
		tip = big.NewInt(1)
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
	blobCap, err := optValue(*blobFeeCap, func() (*big.Int, error) {
		v, err := client.bigCall(ctx, "eth_blobBaseFee")
		if err != nil {
			return nil, err
		}
		v.Mul(v, big.NewInt(2))
		if min := big.NewInt(params.GWei); v.Cmp(min) < 0 {
			v = min
		}
		return v, nil
	})
	if err != nil {
		return fmt.Errorf("blob fee cap: %v", err)
	}

	signer := types.NewPostQuantumBlobSigner(cid)
	tx, err := types.SignPQBlobTx(types.NewTx(&types.PQBlobTx{
		ChainID:    uint256.MustFromBig(cid),
		Nonce:      nonce,
		GasTipCap:  uint256.MustFromBig(tip),
		GasFeeCap:  uint256.MustFromBig(feeCap),
		Gas:        *gas,
		To:         toAddr,
		Value:      new(uint256.Int),
		BlobFeeCap: uint256.MustFromBig(blobCap),
		BlobHashes: sidecar.BlobHashes(),
		Sidecar:    sidecar,
	}), signer, key)
	if err != nil {
		return err
	}
	if got, err := types.Sender(signer, tx); err != nil || got != from {
		return fmt.Errorf("signature self-check failed: %v", err)
	}
	if *signOnly {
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
	hashes := make([]string, len(tx.BlobHashes()))
	for i, h := range tx.BlobHashes() {
		hashes[i] = h.Hex()
	}
	if !*wait {
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"transactionHash": tx.Hash().Hex(), "blobVersionedHashes": hashes})
		}
		fmt.Println(tx.Hash().Hex())
		return nil
	}
	rcpt, err := waitReceipt(ctx, client, tx.Hash(), *timeout)
	if err != nil {
		return err
	}
	res := map[string]any{
		"transactionHash":     tx.Hash().Hex(),
		"type":                hexutil.Uint64(tx.Type()).String(),
		"from":                from.Hex(),
		"status":              hexutil.Uint64(rcpt.Status).String(),
		"blockNumber":         rcpt.BlockNumber.Uint64(),
		"blockHash":           rcpt.BlockHash.Hex(),
		"gasUsed":             rcpt.GasUsed,
		"blobGasUsed":         rcpt.BlobGasUsed,
		"blobCount":           len(blobs),
		"blobVersionedHashes": hashes,
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
			return err
		}
	} else {
		fmt.Printf("tx %s  block %d  status %d  blobs %d  blob gas %d\n", tx.Hash().Hex(), rcpt.BlockNumber, rcpt.Status, len(blobs), rcpt.BlobGasUsed)
	}
	if rcpt.Status != types.ReceiptStatusSuccessful {
		return fmt.Errorf("transaction %s failed (status 0)", tx.Hash().Hex())
	}
	return nil
}
