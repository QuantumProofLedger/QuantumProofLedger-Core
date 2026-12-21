// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package params

import (
	"errors"
	"fmt"
	"math/big"
)

// Ksarovar network identity.
//
// The execution-layer chain rules of the Ksarovar network are embedded in the
// binary (chainspecs/ksarovar.json). The genesis block itself (timestamp and
// allocations) is generated per network launch and supplied with `ksarovar init`,
// because it must match the consensus-layer genesis state byte for byte.
var (
	// KsarovarChainConfig contains the chain parameters of the Ksarovar network.
	KsarovarChainConfig = readChainSpec("chainspecs/ksarovar.json")

	// KsarovarBootnodes are the enode URLs of the Ksarovar execution-layer
	// bootstrap nodes (discv4). Empty until a public network is launched; local
	// and private deployments pass --bootnodes explicitly.
	KsarovarBootnodes = []string{}

	// KsarovarV5Bootnodes are the Ksarovar discv5 bootstrap nodes. They replace
	// upstream's V5Bootnodes, which point at the Ethereum mainnet DHT.
	KsarovarV5Bootnodes = []string{}
)

const (
	// KsarovarClientName is the client identifier advertised over devp2p and
	// returned by web3_clientVersion.
	KsarovarClientName = "ksarovar"

	// KsarovarNetworkName is the user-friendly network name.
	KsarovarNetworkName = "ksarovar"
)

func init() {
	NetworkNames[KsarovarChainConfig.ChainID.String()] = KsarovarNetworkName
}

// IsKsarovar reports whether the given chain config claims the Ksarovar chain ID.
func IsKsarovar(c *ChainConfig) bool {
	return c != nil && c.ChainID != nil && c.ChainID.Cmp(KsarovarChainConfig.ChainID) == 0
}

// ValidateKsarovarChainConfig checks that a chain config which claims the
// Ksarovar chain ID uses exactly the consensus-relevant rules built into this
// binary. It prevents a node from being initialised with a genesis file whose
// fork schedule, deposit contract or blob schedule silently diverges from the
// rest of the network.
func ValidateKsarovarChainConfig(c *ChainConfig) error {
	if c == nil {
		return errors.New("ksarovar: missing chain config")
	}
	want := KsarovarChainConfig
	if !IsKsarovar(c) {
		return fmt.Errorf("ksarovar: chain ID %v does not match Ksarovar chain ID %v", c.ChainID, want.ChainID)
	}
	if c.Clique != nil || c.Ethash != nil {
		return errors.New("ksarovar: legacy consensus engines (clique/ethash) must not be configured; Ksarovar is proof-of-stake from genesis")
	}
	if c.TerminalTotalDifficulty == nil || c.TerminalTotalDifficulty.Sign() != 0 {
		return errors.New("ksarovar: terminalTotalDifficulty must be 0 (proof-of-stake from genesis)")
	}
	if c.DepositContractAddress != want.DepositContractAddress {
		return fmt.Errorf("ksarovar: depositContractAddress %v, want %v", c.DepositContractAddress, want.DepositContractAddress)
	}
	blocks := []struct {
		name      string
		got, want *big.Int
	}{
		{"homesteadBlock", c.HomesteadBlock, want.HomesteadBlock},
		{"eip150Block", c.EIP150Block, want.EIP150Block},
		{"eip155Block", c.EIP155Block, want.EIP155Block},
		{"eip158Block", c.EIP158Block, want.EIP158Block},
		{"byzantiumBlock", c.ByzantiumBlock, want.ByzantiumBlock},
		{"constantinopleBlock", c.ConstantinopleBlock, want.ConstantinopleBlock},
		{"petersburgBlock", c.PetersburgBlock, want.PetersburgBlock},
		{"istanbulBlock", c.IstanbulBlock, want.IstanbulBlock},
		{"berlinBlock", c.BerlinBlock, want.BerlinBlock},
		{"londonBlock", c.LondonBlock, want.LondonBlock},
		{"mergeNetsplitBlock", c.MergeNetsplitBlock, want.MergeNetsplitBlock},
	}
	for _, b := range blocks {
		if !bigEqual(b.got, b.want) {
			return fmt.Errorf("ksarovar: %s is %v, want %v", b.name, b.got, b.want)
		}
	}
	times := []struct {
		name      string
		got, want *uint64
	}{
		{"shanghaiTime", c.ShanghaiTime, want.ShanghaiTime},
		{"cancunTime", c.CancunTime, want.CancunTime},
		{"pragueTime", c.PragueTime, want.PragueTime},
		{"osakaTime", c.OsakaTime, want.OsakaTime},
		{"bpo1Time", c.BPO1Time, want.BPO1Time},
		{"bpo2Time", c.BPO2Time, want.BPO2Time},
		{"bpo3Time", c.BPO3Time, want.BPO3Time},
		{"bpo4Time", c.BPO4Time, want.BPO4Time},
		{"bpo5Time", c.BPO5Time, want.BPO5Time},
		{"amsterdamTime", c.AmsterdamTime, want.AmsterdamTime},
		{"bogotaTime", c.BogotaTime, want.BogotaTime},
		{"binaryTrieTime", c.PBTTime, want.PBTTime},
		{"postQuantumTime", c.PostQuantumTime, want.PostQuantumTime},
	}
	for _, t := range times {
		if !uint64PtrEqual(t.got, t.want) {
			return fmt.Errorf("ksarovar: %s is %s, want %s", t.name, fmtUint64Ptr(t.got), fmtUint64Ptr(t.want))
		}
	}
	if err := blobScheduleEqual(c.BlobScheduleConfig, want.BlobScheduleConfig); err != nil {
		return fmt.Errorf("ksarovar: blobSchedule mismatch: %w", err)
	}
	if err := validatePQBlobTime(c, want); err != nil {
		return err
	}
	return nil
}

// validatePQBlobTime checks the post-quantum blob fork (Phase 4a). Unlike the
// other fork times it is not fixed by the binary while the embedded chain spec
// leaves it unset: a network schedules it in its genesis file, the same file
// every node is initialised with (and the consensus layer must run the Phase 4a
// beacon node from then on). Once the chain spec sets it, it must match.
func validatePQBlobTime(c, want *ChainConfig) error {
	if want.PQBlobTime != nil {
		if !uint64PtrEqual(c.PQBlobTime, want.PQBlobTime) {
			return fmt.Errorf("ksarovar: pqBlobTime is %s, want %s", fmtUint64Ptr(c.PQBlobTime), fmtUint64Ptr(want.PQBlobTime))
		}
		return nil
	}
	if c.PQBlobTime == nil {
		return nil
	}
	if c.PostQuantumTime == nil || *c.PQBlobTime < *c.PostQuantumTime {
		return fmt.Errorf("ksarovar: pqBlobTime %d is before postQuantumTime %s", *c.PQBlobTime, fmtUint64Ptr(c.PostQuantumTime))
	}
	if c.OsakaTime == nil || *c.PQBlobTime < *c.OsakaTime {
		return fmt.Errorf("ksarovar: pqBlobTime %d is before osakaTime %s", *c.PQBlobTime, fmtUint64Ptr(c.OsakaTime))
	}
	return nil
}

func bigEqual(a, b *big.Int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Cmp(b) == 0
}

func uint64PtrEqual(a, b *uint64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func fmtUint64Ptr(v *uint64) string {
	if v == nil {
		return "unset"
	}
	return fmt.Sprintf("%d", *v)
}

func blobScheduleEqual(a, b *BlobScheduleConfig) error {
	if a == nil || b == nil {
		if a == nil && b == nil {
			return nil
		}
		return errors.New("one side has no blobSchedule")
	}
	pairs := []struct {
		name string
		x, y *BlobConfig
	}{
		{"cancun", a.Cancun, b.Cancun}, {"prague", a.Prague, b.Prague},
		{"bpo1", a.BPO1, b.BPO1}, {"bpo2", a.BPO2, b.BPO2}, {"bpo3", a.BPO3, b.BPO3},
		{"bpo4", a.BPO4, b.BPO4}, {"bpo5", a.BPO5, b.BPO5},
	}
	for _, p := range pairs {
		if p.x == nil || p.y == nil {
			if p.x != p.y {
				return fmt.Errorf("%s entry present on only one side", p.name)
			}
			continue
		}
		if *p.x != *p.y {
			return fmt.Errorf("%s: got %+v, want %+v", p.name, *p.x, *p.y)
		}
	}
	return nil
}
