//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestWindowPacketCarry(t *testing.T) {
	w := packetWork{hi: matrix.Vec3One()}
	// All points quantize identically. Stable input order, never visibility,
	// must break the tie or a mixed batch can incorrectly look uniform.
	for i := range packetChunk + 3 {
		w.add(matrix.Vec3One(), matrix.Vec3Zero(), i%2 == 0)
	}
	w.flush()
	if w.count != packetChunk+3 || w.blocked != packetChunk/2+2 || w.angularMixed != w.count || w.spatialMixed != w.count {
		t.Fatalf("lost mixed packets: %+v", w)
	}
	w.report("test")
	for i := range 18 {
		w.add(matrix.Vec3One(), matrix.Vec3Zero(), i < 8)
	}
	w.flush()
	if w.count != 18 || w.blocked != 8 || w.angularMixed != 0 || w.spatialMixed != 0 {
		t.Fatalf("carry across groups: %+v", w)
	}
}

func TestWindowPacketCube(t *testing.T) {
	for k := range 6 {
		p := matrix.Vec3Zero()
		p[k/2] = 1
		if k%2 != 0 {
			p[k/2] = -1
		}
		if packetDirection(p)>>28 != uint32(k) || packetDirection(p) != packetDirection(p.Scale(3)) {
			t.Fatal(k, p)
		}
	}
}
