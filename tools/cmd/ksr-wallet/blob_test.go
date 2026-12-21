package main

import (
	"bytes"
	"testing"

	"github.com/ethereum/go-ethereum/core/types"
)

func TestPackBlobs(t *testing.T) {
	for _, n := range []int{0, 1, 31, 32, bytesPerBlob - 1, bytesPerBlob, bytesPerBlob + 1, 2*bytesPerBlob + 7} {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(i*7 + 3)
		}
		blobs := packBlobs(data)
		want := (n + bytesPerBlob - 1) / bytesPerBlob
		if want == 0 {
			want = 1
		}
		if len(blobs) != want {
			t.Fatalf("%d bytes: %d blobs, want %d", n, len(blobs), want)
		}
		var got []byte
		for i := range blobs {
			for e := 0; e < 4096; e++ {
				if blobs[i][e*32] != 0 {
					t.Fatalf("element %d of blob %d has a non-zero first byte", e, i)
				}
			}
			got = append(got, unpackBlob(&blobs[i])...)
		}
		if !bytes.Equal(got[:n], data) || bytes.Count(got[n:], []byte{0}) != len(got)-n {
			t.Fatalf("%d bytes: round trip differs", n)
		}
		// Every packed blob is a valid blob for a post-quantum sidecar.
		if _, err := types.NewPQBlobTxSidecar(blobs); err != nil {
			t.Fatalf("%d bytes: %v", n, err)
		}
	}
}
