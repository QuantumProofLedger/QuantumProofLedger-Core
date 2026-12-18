package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
)

// rpcClient is a minimal JSON-RPC 2.0 client over HTTP: just the methods a
// wallet needs, without geth's rpc package and its platform dependencies.
type rpcClient struct {
	url  string
	http *http.Client
	id   atomic.Int64
}

var errNotFound = errors.New("not found")

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("%s (code %d)", e.Message, e.Code) }

func dial(url string) *rpcClient { return &rpcClient{url: url, http: &http.Client{}} }

func (c *rpcClient) call(ctx context.Context, result any, method string, params ...any) error {
	if params == nil {
		params = []any{}
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.id.Add(1), "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *rpcError       `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return fmt.Errorf("%s: HTTP %d: %v", method, resp.StatusCode, err)
	}
	if out.Error != nil {
		return out.Error
	}
	if len(out.Result) == 0 || string(out.Result) == "null" {
		return errNotFound
	}
	return json.Unmarshal(out.Result, result)
}

func (c *rpcClient) bigCall(ctx context.Context, method string, params ...any) (*big.Int, error) {
	var v hexutil.Big
	if err := c.call(ctx, &v, method, params...); err != nil {
		return nil, err
	}
	return (*big.Int)(&v), nil
}

func (c *rpcClient) ChainID(ctx context.Context) (*big.Int, error) {
	return c.bigCall(ctx, "eth_chainId")
}

func (c *rpcClient) PendingNonceAt(ctx context.Context, a common.Address) (uint64, error) {
	var v hexutil.Uint64
	err := c.call(ctx, &v, "eth_getTransactionCount", a, "pending")
	return uint64(v), err
}

func (c *rpcClient) SuggestGasTipCap(ctx context.Context) (*big.Int, error) {
	return c.bigCall(ctx, "eth_maxPriorityFeePerGas")
}

func (c *rpcClient) BaseFee(ctx context.Context) (*big.Int, error) {
	var head struct {
		BaseFee *hexutil.Big `json:"baseFeePerGas"`
	}
	if err := c.call(ctx, &head, "eth_getBlockByNumber", "latest", false); err != nil {
		return nil, err
	}
	if head.BaseFee == nil {
		return nil, errors.New("latest block has no base fee")
	}
	return (*big.Int)(head.BaseFee), nil
}

type callMsg struct {
	From  common.Address  `json:"from"`
	To    *common.Address `json:"to,omitempty"`
	Value *hexutil.Big    `json:"value,omitempty"`
	Data  hexutil.Bytes   `json:"input,omitempty"`
}

func (c *rpcClient) EstimateGas(ctx context.Context, msg callMsg) (uint64, error) {
	var v hexutil.Uint64
	err := c.call(ctx, &v, "eth_estimateGas", msg)
	return uint64(v), err
}

func (c *rpcClient) SendTransaction(ctx context.Context, tx *types.Transaction) error {
	raw, err := tx.MarshalBinary()
	if err != nil {
		return err
	}
	var h common.Hash
	if err := c.call(ctx, &h, "eth_sendRawTransaction", hexutil.Bytes(raw)); err != nil {
		return err
	}
	if h != tx.Hash() {
		return fmt.Errorf("node returned hash %s, expected %s", h.Hex(), tx.Hash().Hex())
	}
	return nil
}

func (c *rpcClient) TransactionReceipt(ctx context.Context, h common.Hash) (*types.Receipt, error) {
	var r types.Receipt
	if err := c.call(ctx, &r, "eth_getTransactionReceipt", h); err != nil {
		return nil, err
	}
	return &r, nil
}
