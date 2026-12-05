// Command ksr-p2pkeys generates persistent P2P identities for the Ksarovar
// nodes so that peer addresses are known in advance and survive restarts:
//
//   - execution layer: devp2p node key -> enode URL
//   - consensus layer: libp2p secp256k1 key -> peer ID / multiaddr
//
// Private keys go to <secrets>/p2p/nodeN/ (0600); the public peer table goes to
// configs/generated/p2p.json. Use -node nodeN to add one node to an existing
// table (a node joining later), or to change one node's address (-host).
package main

import (
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/p2p/enode"

	"ksarovar.local/tools/internal/netcfg"
)

// Peer is the public description of one node.
type Peer struct {
	Enode       string `json:"enode"`
	CLPeerID    string `json:"cl_peer_id"`
	CLMultiaddr string `json:"cl_multiaddr"`
}

func main() {
	var (
		envPath = flag.String("env", "configs/network/values.env", "network values file")
		secrets = flag.String("secrets", "secrets", "secrets directory")
		out     = flag.String("out", "configs/generated/p2p.json", "public peer table")
		host    = flag.String("host", "", "IP address peers use to reach the node(s) (default BIND_ADDRESS)")
		node    = flag.String("node", "", "add or update ONE node (e.g. node5) in an existing peer table instead of regenerating nodes 1..NODE_COUNT")
		index   = flag.Uint64("index", 0, "with -node: port index (ports = BASE + (index-1)*PORT_OFFSET); default: the number in the node name")
	)
	flag.Parse()
	if err := run(*envPath, *secrets, *out, *host, *node, *index); err != nil {
		fmt.Fprintln(os.Stderr, "ksr-p2pkeys:", err)
		os.Exit(1)
	}
}

func loadOrCreate(path string) (*ecdsa.PrivateKey, error) {
	if raw, err := os.ReadFile(path); err == nil {
		return crypto.HexToECDSA(string(trim(raw)))
	}
	key, err := crypto.GenerateKey()
	if err != nil {
		return nil, err
	}
	return key, os.WriteFile(path, []byte(hex.EncodeToString(crypto.FromECDSA(key))), 0o600)
}

func trim(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}

func run(envPath, secrets, out, host, node string, index uint64) error {
	env, err := netcfg.LoadEnv(envPath)
	if err != nil {
		return err
	}
	if host == "" {
		if host, err = env.Get("BIND_ADDRESS"); err != nil {
			return err
		}
	}
	if net.ParseIP(host) == nil {
		return fmt.Errorf("-host %q is not an IP address", host)
	}
	offset, _ := env.Uint("PORT_OFFSET")
	elBase, err := env.Uint("EL_P2P_PORT_BASE")
	if err != nil {
		return err
	}
	clBase, err := env.Uint("CL_P2P_TCP_PORT_BASE")
	if err != nil {
		return err
	}
	peers := map[string]Peer{}
	var todo []string
	idx := map[string]uint64{}
	if node == "" {
		n, err := env.Uint("NODE_COUNT")
		if err != nil {
			return err
		}
		for i := uint64(1); i <= n; i++ {
			name := fmt.Sprintf("node%d", i)
			todo, idx[name] = append(todo, name), i
		}
	} else {
		if index == 0 {
			if _, err := fmt.Sscanf(node, "node%d", &index); err != nil || index == 0 {
				return fmt.Errorf("-node %q: name must be nodeN (N >= 1) or -index must be given", node)
			}
		}
		// Keep every other node already in the table.
		if raw, err := os.ReadFile(out); err == nil {
			if err := json.Unmarshal(raw, &peers); err != nil {
				return fmt.Errorf("%s: %v", out, err)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		todo, idx[node] = []string{node}, index
	}
	for _, name := range todo {
		p, err := makePeer(filepath.Join(secrets, "p2p", name), host,
			int(elBase+(idx[name]-1)*offset), int(clBase+(idx[name]-1)*offset))
		if err != nil {
			return fmt.Errorf("%s: %v", name, err)
		}
		peers[name] = p
		fmt.Printf("%s  %s\n       %s\n", name, p.Enode, p.CLMultiaddr)
	}
	raw, _ := json.MarshalIndent(peers, "", "  ")
	return os.WriteFile(out, append(raw, '\n'), 0o644)
}

// makePeer loads (or creates on first use) the node's two P2P keys in dir and
// returns its public addresses. Existing keys are never replaced, so re-running
// with a new -host only changes the address, not the identity.
func makePeer(dir, host string, elPort, clPort int) (Peer, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Peer{}, err
	}
	elKey, err := loadOrCreate(filepath.Join(dir, "el-nodekey"))
	if err != nil {
		return Peer{}, err
	}
	clKey, err := loadOrCreate(filepath.Join(dir, "cl-p2p-key"))
	if err != nil {
		return Peer{}, err
	}
	en := enode.NewV4(&elKey.PublicKey, net.ParseIP(host), elPort, elPort)
	pid := LibP2PPeerID(&clKey.PublicKey)
	return Peer{
		Enode:       en.URLv4(),
		CLPeerID:    pid,
		CLMultiaddr: fmt.Sprintf("/ip4/%s/tcp/%d/p2p/%s", host, clPort, pid),
	}, nil
}

// LibP2PPeerID derives the libp2p peer ID of a secp256k1 public key:
// base58btc(identity-multihash(protobuf PublicKey{Type: Secp256k1, Data: compressed key})).
func LibP2PPeerID(pub *ecdsa.PublicKey) string {
	comp := crypto.CompressPubkey(pub) // 33 bytes
	pb := append([]byte{0x08, 0x02, 0x12, byte(len(comp))}, comp...)
	mh := append([]byte{0x00, byte(len(pb))}, pb...) // identity multihash (len <= 42)
	return base58(mh)
}

const b58alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func base58(b []byte) string {
	x := new(big.Int).SetBytes(b)
	base, mod := big.NewInt(58), new(big.Int)
	var out []byte
	for x.Sign() > 0 {
		x.DivMod(x, base, mod)
		out = append(out, b58alphabet[mod.Int64()])
	}
	for _, c := range b {
		if c != 0 {
			break
		}
		out = append(out, '1')
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}
