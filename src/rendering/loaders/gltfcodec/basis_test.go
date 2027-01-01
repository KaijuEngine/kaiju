/******************************************************************************/
/* basis_test.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package gltfcodec

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"testing"
)

func TestBasis(t *testing.T) {
	for _, name := range []string{"etc1s", "uastc", "uastc_raw"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile("testdata/basis_" + name + ".ktx2")
			if err != nil {
				t.Fatal(err)
			}
			w, h, n, err := BasisInfo(data)
			if err != nil || w != 8 || h != 8 || n != 4 {
				t.Fatalf("KTX2 header %dx%d levels %d: %v", w, h, n, err)
			}
			b, err := DecodeBasis(data)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			r, _, blue, a := img.At(0, 0).RGBA()
			if r < 200*257 || blue > 50*257 || a < 240*257 {
				t.Fatalf("left color %v", img.At(0, 0))
			}
			r, _, blue, a = img.At(7, 0).RGBA()
			if blue <= r || a < 48*257 || a > 80*257 {
				t.Fatalf("right color %v", img.At(7, 0))
			}
			// Reference outputs from the upstream transcoder in Node WASI,
			// hashing the complete mip chain, from largest to smallest.
			for _, tc := range []struct {
				format       string
				decode       func([]byte) (int, int, [][]byte, error)
				etc1s, uastc string
			}{
				{"BC7", DecodeBasisBC7,
					"ca578aa138582ec085b7195feaadbad613fa778425eb353ba8b07b7f76274193",
					"4007100abf924b96ef38c6c06572dd424fe0599af08a7975e308d1c8584de0d7"},
				{"ASTC", DecodeBasisASTC,
					"89b8b25bb38fb5459129e896e69ef1b27a09047f474afb612136b840ea7a7ae1",
					"b700b72b8b2e88d22ebc6b8dfa474b1df29a280da973d385641e891f97b80ffd"},
			} {
				w, h, mips, err := tc.decode(data)
				if err != nil || w != 8 || h != 8 || len(mips) != 4 {
					t.Fatalf("block transcode %dx%d levels %d: %v", w, h, len(mips), err)
				}
				for i, mip := range mips {
					if len(mip) != []int{64, 16, 16, 16}[i] {
						t.Fatalf("invalid level %d: %x", i, mip)
					}
				}
				want := tc.uastc
				if name == "etc1s" {
					want = tc.etc1s
				}
				if got := fmt.Sprintf("%x", sha256.Sum256(bytes.Join(mips, nil))); got != want {
					t.Fatalf("%s differs from reference: %s", tc.format, got)
				}
			}
		})
	}
}

func TestBasisInvalid(t *testing.T) {
	data, err := os.ReadFile("testdata/basis_uastc.ktx2")
	if err != nil {
		t.Fatal(err)
	}
	for _, off := range []int{0, 12, 20, 24, 28, 32, 36, 40, 44, 48, 52, 80, 88, 96} {
		bad := bytes.Clone(data)
		binary.LittleEndian.PutUint32(bad[off:], 0xffffffff)
		if _, err := DecodeBasis(bad); err == nil {
			t.Fatalf("accepted corrupt KTX2 field at %d", off)
		}
	}
	for size := range len(data) {
		if _, _, _, err := BasisInfo(data[:size]); err == nil {
			t.Fatalf("accepted truncated texture of size %d", size)
		}
	}
	bad := bytes.Clone(data)
	clear(bad[binary.LittleEndian.Uint64(data[80:]):])
	if _, err := DecodeBasis(bad); err == nil {
		t.Fatal("accepted corrupt Zstd data")
	}
}
