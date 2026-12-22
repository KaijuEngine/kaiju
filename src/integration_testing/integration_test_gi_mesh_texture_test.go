//go:build debug && editor && !F64

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"encoding/binary"
	"testing"

	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
)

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
