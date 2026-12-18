// Copyright 2026 The Ksarovar Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package pqnode

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto/pqsig"
)

func TestKeyFile(t *testing.T) {
	key, err := pqsig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "key")
	if err := SaveKey(file, key); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadKey(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(loaded.Seed(), key.Seed()) || KeyID(loaded) != KeyID(key) {
		t.Fatal("loaded key differs")
	}
	if st, err := os.Stat(file); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatalf("key file mode %v, want 0600", st.Mode().Perm())
	}
	if err := SaveKey(file, key); err == nil {
		t.Fatal("SaveKey replaced an existing key")
	}
	for name, content := range map[string]string{
		"empty": "", "short": strings.Repeat("ab", 31), "long": strings.Repeat("ab", 33),
		"odd": strings.Repeat("a", 63), "not hex": strings.Repeat("zz", 32),
	} {
		bad := filepath.Join(t.TempDir(), "bad")
		os.WriteFile(bad, []byte(content), 0600)
		if _, err := LoadKey(bad); err == nil {
			t.Errorf("%s key file accepted", name)
		}
	}
}

// The ID is part of the network's public interface (enode URLs, node records).
// This vector pins its derivation: the all-zero seed.
func TestIDVector(t *testing.T) {
	key, err := pqsig.NewKeyFromSeed(make([]byte, pqsig.SeedLength))
	if err != nil {
		t.Fatal(err)
	}
	id := KeyID(key)
	if want := "2395f867ecfb318683b8ec5c61da70f3e6cc2f8f5e3bf071cef1f271f750c1e1"; id.String() != want {
		t.Fatalf("ID = %v, want %v", id, want)
	}
	if bytes.HasSuffix(id[:], key.Address().Bytes()) {
		t.Fatal("node ID and account address must be separated")
	}
	parsed, err := ParseID(id.String())
	if err != nil || parsed != id {
		t.Fatalf("ParseID: %v %v", parsed, err)
	}
	for _, bad := range []string{"", "00", id.String()[:62], id.String() + "00", "0x" + id.String(), common.Bytes2Hex(nil)} {
		if _, err := ParseID(bad); err == nil {
			t.Errorf("ParseID accepted %q", bad)
		}
	}
}
