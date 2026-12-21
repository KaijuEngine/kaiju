package tinybvh

import (
	"encoding/binary"
	"hash/crc32"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func roundTrip(t *testing.T, src *BVH) *BVH {
	t.Helper()
	data, err := src.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var dst BVH
	if err = dst.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(src.nodes, dst.nodes) || !slices.Equal(src.prim, dst.prim) || src.kind != dst.kind {
		t.Fatal("tree changed on load")
	}
	return &dst
}

func TestSerialization(t *testing.T) {
	verts, rays := referenceScene()
	for builder := SAH; builder < builderCount; builder++ {
		b, err := New(verts, nil, Options{Builder: builder, Layout: Wide8})
		if err != nil {
			t.Fatal(err)
		}
		b.Optimize(1)
		b.Compact()
		dst := roundTrip(t, b)
		if dst.Options() != b.Options() || dst.IsRefittable() != b.IsRefittable() {
			t.Fatal("lost options")
		}
		for _, r := range rays {
			a, ok := b.Intersect(r)
			c, got := dst.Intersect(r)
			if got != ok || a != c {
				t.Fatal("load mismatch", a, c)
			}
		}
		if b.spatial && dst.Refit() == nil {
			t.Fatal("refitting clipped bounds")
		}
	}
	b, _ := testQuad(t, Binary)
	data, err := b.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	for i := range data {
		if b.UnmarshalBinary(data[:i]) == nil {
			t.Fatal("accepted truncated snapshot", i)
		}
	}
	data[13] ^= 1
	if b.UnmarshalBinary(data) == nil {
		t.Fatal("accepted bit flip")
	}
	// Encode a valid checksum over deliberately incorrect topology.
	b.nodes[0].LeftFirst = 0
	data, err = b.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(data, nil); err == nil {
		t.Fatal("accepted cycle")
	}
}

func FuzzSnapshot(f *testing.F) {
	tree, _ := testQuad(f, Wide4)
	seed, _ := tree.MarshalBinary()
	f.Add(seed)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) >= 16 {
			// Reach structural checks even when the fuzzer mutates the payload.
			data = slices.Clone(data)
			binary.LittleEndian.PutUint32(data[len(data)-4:], crc32.ChecksumIEEE(data[:len(data)-4]))
		}
		b, err := Decode(data, nil)
		if err != nil {
			return
		}
		b.Intersect(Ray{Direction: matrix.Vec3{1, 2, 3}, Limit: 1})
		if _, err = b.MarshalBinary(); err != nil {
			t.Fatal(err)
		}
	})
}
