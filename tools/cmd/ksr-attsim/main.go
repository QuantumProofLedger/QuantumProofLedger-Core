// Command ksr-attsim estimates what replacing BLS12-381 validator signatures
// with ML-DSA-44 costs (post-quantum Phase 3): bytes on the gossip network and
// in blocks, signature verifications and CPU time per slot, and the size of the
// validator public keys in the state, for any number of validators.
//
// It is a model, not a network simulation. It uses the mainnet preset and the
// Electra/Fulu message formats (SSZ sizes) and assumes full participation.
// BLS signatures aggregate into one 96-byte signature; ML-DSA signatures do not,
// so an ML-DSA "aggregate" carries one 2,420-byte signature per signer.
// Gossip numbers are the bytes of the messages published in one slot; every
// node subscribed to a topic receives each message at least once, and gossipsub
// forwarding multiplies that (use -amplification). The ML-DSA verification time
// is measured on this machine unless -verify-us is given.
//
//	ksr-attsim                                   # 64 … 1,000,000 validators
//	ksr-attsim -validators 64,10000 -json
//	ksr-attsim -sync-size 32 -cores 16
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"ksarovar.local/tools/internal/hbsig"
	"math"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"ksarovar.local/tools/internal/pqvalidator"
)

// Mainnet preset (consensus specs, Electra/Fulu).
const (
	slotsPerEpoch              = 32
	maxCommitteesPerSlot       = 64
	targetCommitteeSize        = 128
	targetAggregatorsPerComm   = 16
	attestationDataSize        = 128 // slot, index, block root, source, target
	slotSeconds                = 12
	blsPubkeySize, blsSigSize  = 48, 96
	pqPubkeySize, pqSigSize    = pqvalidator.PublicKeyLength, pqvalidator.EntryLength // Phase 3b: validator ID || ML-DSA-44 signature
	sszOffset                  = 4
	committeeBitsSize          = maxCommitteesPerSlot / 8
	defaultSyncCommitteeSize   = 512
	syncCommitteeMessageFixed  = 8 + 32 + 8 // slot, block root, validator index
	defaultValidatorListString = "64,1000,10000,100000,1000000"
)

// Scheme is a signature scheme's sizes.
type Scheme struct {
	Name       string
	PubkeySize int
	SigSize    int
	Aggregates bool // true: an aggregate is one signature of SigSize
	// ProofBytes > 0: aggregates are a succinct proof of this size that all
	// signatures verify (the Phase 3c direction: hash-based signatures and a
	// SNARK/STARK over them). An ASSUMPTION given with -proof-bytes.
	ProofBytes int
}

var (
	bls   = Scheme{"BLS12-381", blsPubkeySize, blsSigSize, true, 0}
	mldsa = Scheme{"ML-DSA-44", pqPubkeySize, pqSigSize, false, 0}
	// hbsProof is the Phase 3c model: internal/hbsig signatures (H = 20, one
	// key per 2^20 slots) aggregated by a proof of -proof-bytes.
	hbsProof = Scheme{"HBS+proof (3c model)", 2 * hbsig.N, hbsig.SignatureSize(20), true, 0}
)

// Result is the model's output for one scheme and validator count.
type Result struct {
	Scheme     string `json:"scheme"`
	Validators int    `json:"validators"`

	CommitteesPerSlot int `json:"committees_per_slot"`
	CommitteeSize     int `json:"committee_size"`
	AttestersPerSlot  int `json:"attesters_per_slot"`
	SyncSignersUnique int `json:"sync_signers_unique"`

	// Bytes published per slot on gossip topics.
	SingleAttestationBytes int `json:"single_attestation_bytes"` // one message
	GossipAttestationBytes int `json:"gossip_attestation_bytes"` // all singles, all subnets
	GossipAggregateBytes   int `json:"gossip_aggregate_bytes"`   // beacon_aggregate_and_proof
	GossipSyncBytes        int `json:"gossip_sync_bytes"`        // sync committee messages

	// Bytes in one block.
	BlockSignatureBytes   int `json:"block_signature_bytes"` // proposer signature + RANDAO reveal
	BlockAttestationBytes int `json:"block_attestation_bytes"`
	BlockSyncBytes        int `json:"block_sync_bytes"`

	// Distinct signature verifications per slot for a node that sees every
	// topic and caches verified signatures, and the CPU time they take.
	VerificationsPerSlot int     `json:"verifications_per_slot"`
	VerifyCPUms          float64 `json:"verify_cpu_ms_per_slot,omitempty"` // ML-DSA only, all cores
	VerifyWallMs         float64 `json:"verify_wall_ms_per_slot,omitempty"`

	StatePubkeyBytes int64   `json:"state_pubkey_bytes"`
	GossipMBps       float64 `json:"gossip_mb_per_s"` // published bytes/s × amplification
}

// Model holds the inputs that do not depend on the scheme.
type Model struct {
	SyncSize      int
	SyncDedupe    bool
	Amplification float64
	VerifyMicros  float64
	Cores         int
	PQAggregators bool
	// Phase 3c model (-hbs-proof).
	HBSVerifyMicros float64
	ProofVerifyMs   float64
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

func bitlistBytes(bits int) int { return bits/8 + 1 } // SSZ bitlist with its length bit

// committees follows get_committee_count_per_slot.
func committees(validators int) int {
	return max(1, min(maxCommitteesPerSlot, validators/slotsPerEpoch/targetCommitteeSize))
}

// uniqueSyncSigners is the expected number of distinct validators in a sync
// committee of size k drawn with replacement from n validators.
func uniqueSyncSigners(n, k int) int {
	if n <= 0 {
		return 0
	}
	return int(math.Round(float64(n) * (1 - math.Pow(1-1/float64(n), float64(k)))))
}

func (m Model) run(s Scheme, n int) Result {
	r := Result{Scheme: s.Name, Validators: n}
	r.AttestersPerSlot = ceilDiv(n, slotsPerEpoch)
	r.CommitteesPerSlot = committees(n)
	r.CommitteeSize = ceilDiv(r.AttestersPerSlot, r.CommitteesPerSlot)
	r.SyncSignersUnique = uniqueSyncSigners(n, m.SyncSize)

	// aggSig is the size of an aggregate signature of k signers.
	aggSig := func(k int) int {
		if s.ProofBytes > 0 {
			return sszOffset + s.ProofBytes
		}
		if s.Aggregates {
			return s.SigSize
		}
		return sszOffset + k*s.SigSize // SSZ list of signatures
	}

	// SingleAttestation: committee index, attester index, data, signature.
	r.SingleAttestationBytes = 8 + 8 + attestationDataSize + s.SigSize
	r.GossipAttestationBytes = r.AttestersPerSlot * r.SingleAttestationBytes

	// SignedAggregateAndProof per aggregator: aggregator index, offset,
	// Attestation(bits, data, aggregate signature, committee bits), selection
	// proof, outer signature. With ML-DSA the aggregate repeats every signature.
	aggregators := min(targetAggregatorsPerComm, r.CommitteeSize)
	if !s.Aggregates && !m.PQAggregators {
		aggregators = 0 // proposals: no aggregation duty, proposers collect single attestations
	}
	attestation := sszOffset + bitlistBytes(r.CommitteeSize) + attestationDataSize + aggSig(r.CommitteeSize) + committeeBitsSize
	r.GossipAggregateBytes = r.CommitteesPerSlot * aggregators * (8 + sszOffset + attestation + s.SigSize + sszOffset + s.SigSize)

	// Sync committee: every member signs the head each slot.
	syncSigners := m.SyncSize
	if !s.Aggregates && m.SyncDedupe {
		syncSigners = r.SyncSignersUnique
	}
	r.GossipSyncBytes = syncSigners * (syncCommitteeMessageFixed + s.SigSize)

	// Block: the slot's attesters in one on-chain attestation (Electra lets one
	// attestation span all committees), the sync aggregate, proposer signature
	// and RANDAO reveal.
	r.BlockSignatureBytes = 2 * s.SigSize
	r.BlockAttestationBytes = sszOffset + bitlistBytes(r.AttestersPerSlot) + attestationDataSize + aggSig(r.AttestersPerSlot) + committeeBitsSize
	r.BlockSyncBytes = m.SyncSize/8 + aggSig(syncSigners)

	// Distinct signatures: attestations, sync messages, block + RANDAO, and
	// for the aggregation duty the selection proof and outer signature of each
	// aggregate (the signatures inside an aggregate were already seen).
	r.VerificationsPerSlot = r.AttestersPerSlot + syncSigners + 2 + 2*r.CommitteesPerSlot*aggregators
	if !s.Aggregates {
		r.VerifyCPUms = float64(r.VerificationsPerSlot) * m.VerifyMicros / 1000
		r.VerifyWallMs = r.VerifyCPUms / float64(m.Cores)
	}
	if s.ProofBytes > 0 {
		// Single signatures one by one, plus one proof per aggregate on gossip
		// and the two in the block (attestations, sync aggregate).
		proofs := r.CommitteesPerSlot*aggregators + 2
		r.VerifyCPUms = float64(r.VerificationsPerSlot)*m.HBSVerifyMicros/1000 + float64(proofs)*m.ProofVerifyMs
		r.VerifyWallMs = r.VerifyCPUms / float64(m.Cores)
	}

	r.StatePubkeyBytes = int64(n) * int64(s.PubkeySize)
	perSlot := r.GossipAttestationBytes + r.GossipAggregateBytes + r.GossipSyncBytes +
		r.BlockSignatureBytes + r.BlockAttestationBytes + r.BlockSyncBytes
	r.GossipMBps = float64(perSlot) / slotSeconds / 1e6 * m.Amplification
	return r
}

// measureVerify returns the median single-core ML-DSA-44 verification time in µs.
func measureVerify() (float64, error) {
	seed, err := pqvalidator.BIP39Seed(strings.Repeat("abandon ", 23) + "art")
	if err != nil {
		return 0, err
	}
	key, err := pqvalidator.DeriveKey(seed, 0)
	if err != nil {
		return 0, err
	}
	root := sha256.Sum256([]byte("ksr-attsim"))
	sig, err := pqvalidator.Sign(key, root)
	if err != nil {
		return 0, err
	}
	pub := key.PublicKey()
	const rounds, per = 7, 200
	samples := make([]float64, rounds)
	for i := range samples {
		start := time.Now()
		for range per {
			if err := pqvalidator.Verify(pub, root, sig); err != nil {
				return 0, err
			}
		}
		samples[i] = float64(time.Since(start).Microseconds()) / per
	}
	// insertion sort, then the median
	for i := 1; i < len(samples); i++ {
		for j := i; j > 0 && samples[j] < samples[j-1]; j-- {
			samples[j], samples[j-1] = samples[j-1], samples[j]
		}
	}
	return samples[len(samples)/2], nil
}

// measureHBSVerify returns the median single-core verification time in µs of
// an internal/hbsig signature (H = 10 key; H = 20 adds ten hashes).
func measureHBSVerify() (float64, error) {
	seed := make([]byte, hbsig.N)
	k, err := hbsig.GenerateKey(seed, 10)
	if err != nil {
		return 0, err
	}
	msg := make([]byte, 32)
	sig, err := k.Sign(3, msg)
	if err != nil {
		return 0, err
	}
	var runs []float64
	for r := 0; r < 7; r++ {
		start := time.Now()
		for i := 0; i < 200; i++ {
			if err := hbsig.Verify(k.Public(), 3, msg, sig); err != nil {
				return 0, err
			}
		}
		runs = append(runs, float64(time.Since(start).Microseconds())/200)
	}
	sort.Float64s(runs)
	return runs[len(runs)/2], nil
}

func parseValidators(s string) ([]int, error) {
	var out []int
	for _, f := range strings.Split(s, ",") {
		f = strings.ReplaceAll(strings.TrimSpace(f), "_", "")
		if f == "" {
			continue
		}
		v, err := strconv.Atoi(f)
		if err != nil || v < 1 {
			return nil, fmt.Errorf("bad validator count %q", f)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no validator counts")
	}
	return out, nil
}

func human(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GiB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.2f MiB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

func main() {
	var (
		vals     = flag.String("validators", defaultValidatorListString, "comma-separated validator counts")
		syncSize = flag.Int("sync-size", defaultSyncCommitteeSize, "sync committee size (mainnet 512)")
		dedupe   = flag.Bool("sync-dedupe", true, "ML-DSA: one signature per distinct sync committee member, not per seat")
		aggr     = flag.Bool("pq-aggregators", true, "ML-DSA: keep the aggregation duty (aggregates as signature lists); false models proposers collecting single attestations")
		amp      = flag.Float64("amplification", 1, "gossip duplication factor for the MB/s column (gossipsub mesh degree ~8 in practice)")
		verifyUs = flag.Float64("verify-us", 0, "ML-DSA-44 verification time in µs (0: measure here)")
		cores    = flag.Int("cores", runtime.NumCPU(), "cores used for verification")
		asJSON   = flag.Bool("json", false, "print JSON")
		hbs      = flag.Bool("hbs-proof", false, "also model Phase 3c: hash-based signatures (internal/hbsig, measured) aggregated by a succinct proof (assumed size and time)")
		proofB   = flag.Int("proof-bytes", 256<<10, "-hbs-proof: ASSUMED size of one aggregation proof in bytes")
		proofMs  = flag.Float64("proof-verify-ms", 10, "-hbs-proof: ASSUMED time to verify one aggregation proof, ms, one core")
	)
	flag.Parse()
	counts, err := parseValidators(*vals)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ksr-attsim:", err)
		os.Exit(2)
	}
	if *syncSize < 1 || *cores < 1 || *amp <= 0 {
		fmt.Fprintln(os.Stderr, "ksr-attsim: -sync-size, -cores and -amplification must be positive")
		os.Exit(2)
	}
	m := Model{SyncSize: *syncSize, SyncDedupe: *dedupe, Amplification: *amp, VerifyMicros: *verifyUs, Cores: *cores, PQAggregators: *aggr}
	measured := false
	if m.VerifyMicros <= 0 {
		if m.VerifyMicros, err = measureVerify(); err != nil {
			fmt.Fprintln(os.Stderr, "ksr-attsim:", err)
			os.Exit(1)
		}
		measured = true
	}

	if *hbs {
		if *proofB <= 0 || *proofMs <= 0 {
			fmt.Fprintln(os.Stderr, "ksr-attsim: -proof-bytes and -proof-verify-ms must be positive")
			os.Exit(2)
		}
		hbsProof.ProofBytes = *proofB
		m.ProofVerifyMs = *proofMs
		if m.HBSVerifyMicros, err = measureHBSVerify(); err != nil {
			fmt.Fprintln(os.Stderr, "ksr-attsim:", err)
			os.Exit(1)
		}
	}
	var results []Result
	for _, n := range counts {
		results = append(results, m.run(bls, n), m.run(mldsa, n))
		if *hbs {
			results = append(results, m.run(hbsProof, n))
		}
	}
	if *asJSON {
		out, _ := json.MarshalIndent(map[string]any{"model": m, "results": results}, "", "  ")
		fmt.Println(string(out))
		return
	}

	src := "given"
	if measured {
		src = "measured here, 1 core"
	}
	fmt.Printf("ML-DSA-44 verify: %.1f µs (%s); %d cores; sync committee %d (dedupe %v); ML-DSA aggregators %v; amplification %.0fx\n",
		m.VerifyMicros, src, m.Cores, m.SyncSize, m.SyncDedupe, m.PQAggregators, m.Amplification)
	if *hbs {
		fmt.Printf("3c model: hash-based signature %d B, verify %.1f µs (measured here, H=10 key); proof %s and %.1f ms per aggregate (ASSUMED, -proof-bytes, -proof-verify-ms)\n",
			hbsProof.SigSize, m.HBSVerifyMicros, human(int64(hbsProof.ProofBytes)), m.ProofVerifyMs)
	}
	fmt.Println()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "validators\tscheme\tattesters/slot\tgossip/slot\tblock sigs\tverif./slot\tverify (all cores)\tstate pubkeys\tMB/s\t")
	for _, r := range results {
		gossip := int64(r.GossipAttestationBytes + r.GossipAggregateBytes + r.GossipSyncBytes)
		block := int64(r.BlockSignatureBytes + r.BlockAttestationBytes + r.BlockSyncBytes)
		verify := "not modelled"
		if r.VerifyWallMs > 0 {
			verify = fmt.Sprintf("%.1f ms", r.VerifyWallMs)
		}
		fmt.Fprintf(w, "%d\t%s\t%d\t%s\t%s\t%d\t%s\t%s\t%.2f\t\n",
			r.Validators, r.Scheme, r.AttestersPerSlot, human(gossip), human(block),
			r.VerificationsPerSlot, verify, human(r.StatePubkeyBytes), r.GossipMBps)
	}
	w.Flush()
	fmt.Println("\ngossip/slot: attestations + aggregates + sync messages published in one slot; block sigs: signature bytes in one block")
	fmt.Println("(attestations, sync aggregate, proposer + RANDAO). The slot is 12 s; a block over a few MiB does not propagate in time.")
}
