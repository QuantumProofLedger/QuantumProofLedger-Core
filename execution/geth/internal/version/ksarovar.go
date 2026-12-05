// Copyright 2026 The Ksarovar Authors
// This file is part of the Ksarovar fork of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

package version

import "github.com/ethereum/go-ethereum/version"

// KsarovarWithMeta is the upstream version with the Ksarovar suffix,
// e.g. "1.17.11-stable-ksr0.1.0".
var KsarovarWithMeta = WithMeta + "-ksr" + version.KsarovarVersion

// KsarovarWithCommit returns the client version advertised by Ksarovar nodes
// (devp2p hello, web3_clientVersion): upstream base, Ksarovar version, and the
// VCS commit when the build has one.
func KsarovarWithCommit(gitCommit, gitDate string) string {
	vsn := KsarovarWithMeta
	if len(gitCommit) >= 8 {
		vsn += "-" + gitCommit[:8]
	}
	if (version.Meta != "stable") && (gitDate != "") {
		vsn += "-" + gitDate
	}
	return vsn
}
