#!/usr/bin/env bash
# Ksarovar build/run environment. Sourced by every script in scripts/.
# Keeps the Go toolchain, module cache, build cache and Go's config/telemetry
# files inside the project so nothing is written to the user's home directory.

KSR_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export KSR_ROOT

export KSR_TOOLCHAIN="$KSR_ROOT/.toolchain"
export GOROOT="$KSR_TOOLCHAIN/go"
export GOPATH="$KSR_TOOLCHAIN/gopath"
export GOMODCACHE="$KSR_TOOLCHAIN/gopath/pkg/mod"
export GOCACHE="$KSR_TOOLCHAIN/gocache"
export GOENV="$KSR_TOOLCHAIN/goenv"
export GOTOOLCHAIN=local          # never auto-download another Go version
export GOFLAGS=-modcacherw
export GOTELEMETRY=off
export PATH="$KSR_ROOT/bin:$GOROOT/bin:$PATH"

# Temporary files (go build work dirs, go test t.TempDir, key generation)
# stay inside the project instead of the system temp directory.
# Override with KSR_TMPDIR.
export TMPDIR="${KSR_TMPDIR:-$KSR_ROOT/.tmp}"
mkdir -p "$TMPDIR"

# Go writes telemetry/config under os.UserConfigDir() ($HOME/Library/...).
# Run Go commands with a project-local HOME so those files stay in the project.
ksr_go() { HOME="$KSR_TOOLCHAIN/home" go "$@"; }
mkdir -p "$KSR_TOOLCHAIN/home"

export KSR_GETH_SRC="$KSR_ROOT/execution/geth"
export KSR_NET_ENV="$KSR_ROOT/configs/network/values.env"
export KSR_GEN="$KSR_ROOT/configs/generated"
export KSR_NETDIR="$KSR_ROOT/network"
