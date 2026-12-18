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
# Network state. By default the repository's own: configs/network/values.env,
# configs/generated, configs/validators, secrets/ and network/. KSR_PROFILE=DIR
# runs another network from DIR instead, with the same layout under one folder
# (DIR/values.env, DIR/server.env, DIR/generated, DIR/validators, DIR/secrets,
# DIR/network), e.g. the Phase 3b devnet in devnets/phase3b on its own ports.
if [[ -n "${KSR_PROFILE:-}" ]]; then
  KSR_PROFILE="$(cd "$KSR_PROFILE" && pwd)"
  [[ -f "$KSR_PROFILE/values.env" ]] || { echo "KSR_PROFILE=$KSR_PROFILE has no values.env" >&2; return 1 2>/dev/null || exit 1; }
  export KSR_PROFILE
  export KSR_NET_ENV="$KSR_PROFILE/values.env"
  export KSR_SERVER_ENV="$KSR_PROFILE/server.env"
  export KSR_GEN="$KSR_PROFILE/generated"
  export KSR_VALIDATORS="$KSR_PROFILE/validators"
  export KSR_SECRETS="$KSR_PROFILE/secrets"
  export KSR_NETDIR="$KSR_PROFILE/network"
else
  export KSR_NET_ENV="$KSR_ROOT/configs/network/values.env"
  export KSR_SERVER_ENV="$KSR_ROOT/configs/network/server.env"
  export KSR_GEN="$KSR_ROOT/configs/generated"
  export KSR_VALIDATORS="$KSR_ROOT/configs/validators"
  export KSR_SECRETS="$KSR_ROOT/secrets"
  export KSR_NETDIR="$KSR_ROOT/network"
fi
