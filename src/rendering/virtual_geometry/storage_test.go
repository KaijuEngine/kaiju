package virtual_geometry_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math"
	"testing"

	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func TestHierarchyBlobRoundTrip(t *testing.T) {
	verts, indices := fixture.Arch(64, 0)
	h, err := vg.Build(verts, indices, nil)
	if err != nil {
		t.Fatal(err)
	}
	blob := h.Encode()
	got, err := vg.Decode(blob, len(verts))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(blob, got.Encode()) {
		t.Fatal("cooked hierarchy changed during round trip")
	}
	if got.Root(0) || !got.Root(len(got.Groups)-1) {
		t.Fatal("parent links missing after decode")
	}
	if _, err := vg.Decode(blob, len(verts)-1); err == nil {
		t.Fatal("accepted out-of-range vertex index")
	}
	for _, size := range []int{0, 15, 16, len(blob) - 1} {
		if _, err := vg.Decode(blob[:size], len(verts)); err == nil {
			t.Fatalf("accepted truncated blob of %d bytes", size)
		}
	}
	blob[len(blob)-1] ^= 1
	if _, err := vg.Decode(blob, len(verts)); err == nil {
		t.Fatal("accepted corrupted index data")
	}
	binary.LittleEndian.PutUint32(blob[40:], math.MaxUint32)
	binary.LittleEndian.PutUint32(blob[12:], crc32.ChecksumIEEE(blob[16:]))
	if _, err := vg.Decode(blob, len(verts)); err == nil {
		t.Fatal("accepted invalid cluster count")
	}
	binary.LittleEndian.PutUint32(blob[0:], math.MaxUint32)
	if _, err := vg.Decode(blob, len(verts)); err == nil {
		t.Fatal("accepted invalid group count")
	}
}
