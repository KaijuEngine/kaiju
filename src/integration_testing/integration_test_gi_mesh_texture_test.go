//go:build debug && editor && !F64

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
)

func TestGITextureDifferential(t *testing.T) {
	// E24–26 propagate signed changes internally. The renderer always
	// receives the resulting nonnegative incident field for each layer.
	energy := newMeshTable(meshgi.Config{Pages: 1, Spacing: .2, Energy: true})
	diff := newMeshTable(meshgi.Config{Pages: 1, Spacing: .2, Differential: true})
	selective := newMeshTable(meshgi.Config{Pages: 1, Spacing: .2, Selective: true})
	indexed := newMeshTable(meshgi.Config{Pages: 1, Spacing: .2, Indexed: true})
	samples := []meshgi.Sample{
		{Normal: matrix.Vec3{0, 1, 0}, Indirect: matrix.Vec3{.01, .03, .002}},
		{Normal: matrix.Vec3{0, 1, 0}, Indirect: matrix.Vec3{12, 4, 2}},
	}
	for _, table := range []*meshTable{&energy, &diff, &selective, &indexed} {
		if dropped, clipped := table.packLayers(samples, 1, .32); dropped+clipped != 0 {
			t.Fatal("lost incident light", dropped, clipped)
		}
		if !bytes.Equal(energy.pixels, table.pixels) {
			t.Fatal("different encodings for the same incident field")
		}
	}
}

func TestGITextureEnergy(t *testing.T) {
	for _, value := range []matrix.Float{0, .00001, .001, .05, .25, 4, 10, 32, 33} {
		light := matrix.Vec3{value, value * .5, value * .25}
		for axis := range 3 {
			var n matrix.Vec3
			n[axis] = -1
			n[(axis+1)%3] = .5
			n[(axis+2)%3] = -.75
			n = n.Normal()
			var raw [16]byte
			clips := meshEnergy(raw[:], axis, n, light)
			wantClips := 0
			if value > 32 {
				wantClips = 1
			}
			if clips != wantClips {
				t.Fatalf("wrong clipping count %d at %g", clips, value)
			}
			e := uint32(raw[11]>>6) | uint32(raw[15]>>6)<<2
			scale := math.Float32frombits((117 + e) << 23)
			for i, c := range light {
				if matrix.Abs(matrix.Float(raw[12+i])*scale/255-min(c, 32)) > scale*.501/255 {
					t.Fatalf("shared exponent error at %v", light)
				}
			}
			var normal matrix.Vec3
			normal[axis] = -31
			normal[(axis+1)%3] = matrix.Float(raw[11]&63) - 31
			normal[(axis+2)%3] = matrix.Float(raw[15]&63) - 31
			if normal.Normal().Dot(n) < .9997 {
				t.Fatalf("wrong slopes for %v", n)
			}
		}
	}
	// The normal distance test can skip the first surface. Ensure all
	// occupants survive upload under one identical cell and instance key.
	table := newMeshTable(meshgi.Config{Pages: 1, Spacing: 1, Energy: true})
	var patches [3]meshgi.Sample
	for i, z := range []matrix.Float{-.35, 0, .35} {
		patches[i] = meshgi.Sample{Normal: matrix.Vec3{0, 0, 1}, Position: matrix.Vec3{.5, .5, z}, Indirect: matrix.Vec3{0, .0001, 0}}
	}
	if d, c := table.packLayers(patches[:], len(patches), .5); d+c != 0 {
		t.Fatal("lost duplicate occupancy", d, c)
	}
	slotFor := func(tag uint32) uint32 {
		h := tag * 2654435761
		return (h ^ (h >> 16)) & 127
	}
	for i := range patches {
		slot := (slotFor(5) + uint32(i)) & 127
		raw := table.pixels[slot*16 : slot*16+16]
		if binary.LittleEndian.Uint16(raw[6:]) != 5 || raw[13] == 0 {
			t.Fatal("missing packed candidate", i)
		}
	}
	// Masking the hash directly discards the layer bit even in a
	// full-size 32K-slot table. Both layers should start independently.
	if d, c := table.packLayers([]meshgi.Sample{patches[1], patches[1]}, 1, .75); d+c != 0 {
		t.Fatal("failed to encode both layers", d, c)
	}
	for _, tag := range []uint32{5, 5 | 32768} {
		offset := slotFor(tag) * 16
		if uint32(binary.LittleEndian.Uint16(table.pixels[offset+6:])) != tag {
			t.Fatal("wrong layer hash", tag)
		}
	}
}

func TestGITextureWallIsolation(t *testing.T) {
	// Same coordinates, opposite wall sides, then another overlapping
	// instance. A fourth entry collides in the low seven bits of the hash.
	table := newMeshTable(meshgi.Config{Pages: 1, Spacing: 1})
	samples := []meshgi.Sample{
		{Position: matrix.Vec3{-.25, 1, -.125}, Normal: matrix.Vec3{0, 0, 1}, Indirect: matrix.Vec3{1, 0, 0}},
		{Position: matrix.Vec3{-.25, 1, -.125}, Normal: matrix.Vec3{0, 0, -1}, Indirect: matrix.Vec3{0, 1, 0}},
		{Position: matrix.Vec3{-.25, 1, -.125}, Normal: matrix.Vec3{0, 0, 1}, Indirect: matrix.Vec3{0, 0, 1}, Instance: 1},
		{Position: matrix.Vec3{-.25, 1, -.125}, Normal: matrix.Vec3{0, 0, 1}, Indirect: matrix.Vec3{1, 1, 1}, Instance: 16},
	}
	if d, c := table.pack(samples); d != 0 || c != 0 {
		t.Fatalf("drops %d clips %d", d, c)
	}
	for i, tag := range []uint32{5, 6, 13, 133} {
		hash := uint32(65535)
		hash = hash*73856093 ^ 19349663 ^ tag*2654435761
		found := false
		for probe := range uint32(32) {
			at := ((hash + probe) & 127) * 16
			raw := table.pixels[at : at+16]
			if binary.LittleEndian.Uint16(raw[6:]) == 0 {
				break
			}
			if binary.LittleEndian.Uint16(raw[6:]) != uint16(tag) {
				continue
			}
			if binary.LittleEndian.Uint16(raw) != 65535 || binary.LittleEndian.Uint16(raw[2:]) != 1 || binary.LittleEndian.Uint16(raw[4:]) != 0 {
				t.Fatalf("wrong signed cell %v", raw)
			}
			for j, c := range samples[i].Indirect {
				if raw[12+j] != byte(128*c) {
					t.Fatalf("wrong light on wall side %d at %d: %v", i, j, raw)
				}
			}
			found = true
			break
		}
		if !found {
			t.Fatalf("wall sample %d missing", i)
		}
	}
	if d, c := table.pack([]meshgi.Sample{{Instance: 8192}, {Position: matrix.Vec3{32768, 0, 0}}}); d != 2 || c != 0 {
		t.Fatalf("out-of-range keys wrapped: drops %d clips %d", d, c)
	}
	for _, v := range table.pixels {
		if v != 0 {
			t.Fatal("stale radiance survived table refresh")
		}
	}
}

func TestGITextureCoarseFallback(t *testing.T) {
	table := newMeshTable(meshgi.Config{Pages: 1, Spacing: 1})
	// A dark fine sample and a bright fallback occupy identical integer
	// cells in their respective grids. Both keys must survive the collision.
	fine := meshgi.Sample{Position: matrix.Vec3{1.25, -.25, 0}, Normal: matrix.Vec3{0, 0, 1}}
	coarse := fine
	coarse.Position = coarse.Position.Scale(2)
	coarse.Indirect = matrix.Vec3{1, 0, 0}
	invalid := fine
	invalid.Instance = 4096
	if d, c := table.packLayers([]meshgi.Sample{fine, invalid, coarse, invalid}, 2, 2); d != 2 || c != 0 {
		t.Fatalf("drops %d clips %d", d, c)
	}
	found := 0
	for i := 0; i < len(table.pixels); i += 16 {
		raw := table.pixels[i : i+16]
		tag := binary.LittleEndian.Uint16(raw[6:])
		if tag == 0 {
			continue
		}
		if binary.LittleEndian.Uint16(raw) != 1 || binary.LittleEndian.Uint16(raw[2:]) != 65535 {
			t.Fatalf("wrong signed cell %v", raw)
		}
		switch tag {
		case 5:
			if raw[12] != 0 {
				t.Fatal("fine cell contaminated by parent")
			}
			found |= 1
		case 32768 + 5:
			if raw[12] != 128 {
				t.Fatal("missing parent light")
			}
			found |= 2
		default:
			t.Fatalf("unexpected tag %d", tag)
		}
	}
	if found != 3 {
		t.Fatal("missing layer")
	}
}
