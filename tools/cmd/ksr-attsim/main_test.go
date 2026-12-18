package main

import (
	"testing"

	"ksarovar.local/tools/internal/hbsig"
)

func TestCommittees(t *testing.T) {
	for n, want := range map[int]int{64: 1, 4095: 1, 8192: 2, 100_000: 24, 1_000_000: 64, 10_000_000: 64} {
		if got := committees(n); got != want {
			t.Errorf("committees(%d) = %d, want %d", n, got, want)
		}
	}
}

func TestUniqueSyncSigners(t *testing.T) {
	// 64 validators fill 512 seats: almost every validator is in the committee.
	if got := uniqueSyncSigners(64, 512); got != 64 {
		t.Errorf("64 validators: %d", got)
	}
	// With many validators almost every seat is a different validator.
	if got := uniqueSyncSigners(1_000_000, 512); got < 511 || got > 512 {
		t.Errorf("1M validators: %d", got)
	}
}

func TestSizes(t *testing.T) {
	m := Model{SyncSize: 512, SyncDedupe: true, Amplification: 1, VerifyMicros: 100, Cores: 4, PQAggregators: false}
	b := m.run(bls, 64)
	q := m.run(mldsa, 64)
	if b.SingleAttestationBytes != 240 || q.SingleAttestationBytes != 2596 {
		t.Fatalf("SingleAttestation %d / %d, want 240 / 2596", b.SingleAttestationBytes, q.SingleAttestationBytes)
	}
	if b.AttestersPerSlot != 2 || q.AttestersPerSlot != 2 {
		t.Fatalf("attesters per slot %d", b.AttestersPerSlot)
	}
	// Block signatures: BLS has one aggregate signature per field; ML-DSA one per signer.
	if b.BlockSignatureBytes != 192 || q.BlockSignatureBytes != 2*2452 {
		t.Fatalf("block signatures %d / %d", b.BlockSignatureBytes, q.BlockSignatureBytes)
	}
	if want := 4 + 1 + 128 + 4 + 2*2452 + 8; q.BlockAttestationBytes != want {
		t.Fatalf("ML-DSA block attestation %d, want %d", q.BlockAttestationBytes, want)
	}
	if want := 64 + 4 + 64*2452; q.BlockSyncBytes != want {
		t.Fatalf("ML-DSA sync aggregate %d, want %d", q.BlockSyncBytes, want)
	}
	if b.StatePubkeyBytes != 64*48 || q.StatePubkeyBytes != 64*1312 {
		t.Fatal("state public key bytes")
	}
	// Verification: 2 attestations + 64 sync members + block + RANDAO.
	if q.VerificationsPerSlot != 68 || q.VerifyWallMs != 68*0.1/4 {
		t.Fatalf("verifications %d, wall %.3f ms", q.VerificationsPerSlot, q.VerifyWallMs)
	}
	// Without dedupe every one of the 512 seats carries a signature.
	m.SyncDedupe = false
	if got := m.run(mldsa, 64).BlockSyncBytes; got != 64+4+512*2452 {
		t.Fatalf("sync aggregate without dedupe: %d", got)
	}
}

func TestAggregatorsScale(t *testing.T) {
	m := Model{SyncSize: 512, SyncDedupe: true, Amplification: 1, VerifyMicros: 100, Cores: 1, PQAggregators: true}
	with := m.run(mldsa, 100_000)
	m.PQAggregators = false
	without := m.run(mldsa, 100_000)
	if with.GossipAggregateBytes <= with.GossipAttestationBytes || without.GossipAggregateBytes != 0 {
		t.Fatalf("aggregates: with %d (singles %d), without %d", with.GossipAggregateBytes, with.GossipAttestationBytes, without.GossipAggregateBytes)
	}
}

func TestParseValidators(t *testing.T) {
	v, err := parseValidators(" 64, 10_000 ,")
	if err != nil || len(v) != 2 || v[1] != 10000 {
		t.Fatalf("%v %v", v, err)
	}
	for _, bad := range []string{"", "0", "-5", "x"} {
		if _, err := parseValidators(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The Phase 3c model carries one proof per aggregate instead of a list.
func TestHBSProofModel(t *testing.T) {
	m := Model{SyncSize: 512, SyncDedupe: true, Amplification: 1, VerifyMicros: 70, Cores: 8, PQAggregators: true, HBSVerifyMicros: 50, ProofVerifyMs: 10}
	s := hbsProof
	s.ProofBytes = 1000
	r := m.run(s, 100_000)
	if r.BlockSyncBytes != 512/8+4+1000 {
		t.Fatalf("sync aggregate %d bytes", r.BlockSyncBytes)
	}
	if r.BlockSignatureBytes != 2*hbsig.SignatureSize(20) {
		t.Fatalf("block signatures %d bytes", r.BlockSignatureBytes)
	}
	if q := m.run(mldsa, 100_000); r.BlockAttestationBytes >= q.BlockAttestationBytes {
		t.Fatal("a proof should be smaller than 3,125 ML-DSA entries")
	}
}
