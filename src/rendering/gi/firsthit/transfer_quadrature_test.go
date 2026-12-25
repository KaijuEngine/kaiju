// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestQuadraturePacking(t *testing.T) {
	for j := range 4096 {
		for _, m := range []int{1, 16, 17, 255, 256, 4096, 4096 - j} {
			face := uint16(65535 - 13*j)
			f, r, w := packQuad(face, uint16(j), m).unpack()
			if f != face || r != j || w != m {
				t.Fatal(face, j, m, f, r, w)
			}
		}
	}
}

func TestQuadraturePartition(t *testing.T) {
	faces, materials, _ := transferRoom()
	q := []Query{{Face: 0, U: .24, V: .5}, {Face: 0, U: .26, V: .5}}
	lamp := incident.Source{Position: matrix.Vec3{1, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
	for _, sealed := range []bool{false, true} {
		if sealed {
			faces = append(faces, incident.Triangle{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 0}, {0, 32, 1}}}, incident.Triangle{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 1}, {0, -32, 1}}})
			materials = append(materials, materials[0], materials[0])
		}
		x, err := NewQuadratureTransfer(faces, materials, q, 32)
		if err != nil {
			t.Fatal(err)
		}
		if x.EdgeCount() == 0 || x.EdgeCount() > 96 || x.Donors() != x.EdgeCount() {
			t.Fatal(x.EdgeCount())
		}
		for i, n := range x.quad.widths {
			sum := 0
			for _, record := range x.quad.records[i*x.quad.limit:][:n] {
				_, _, w := record.unpack()
				sum += w
			}
			if sum <= 0 || sum > 4096 {
				t.Fatal("invalid mass", sum)
			}
		}
		apply := func(wantChange bool, lights ...incident.Source) [2]matrix.Vec3 {
			v, changed, err := x.Update(lights)
			if err != nil || changed != wantChange {
				t.Fatal(changed, err)
			}
			return [2]matrix.Vec3(v)
		}
		v := apply(true, lamp)
		if v[1][0] <= 0 || sealed && v[0] != (matrix.Vec3{}) || !sealed && v[0][0] <= 0 {
			t.Fatal(sealed, v)
		}
		if apply(false, lamp) != v || apply(true) != ([2]matrix.Vec3{}) || apply(true, lamp) != v {
			t.Fatal("idle, blackout or restoration")
		}
		if _, _, err = x.Update(make([]incident.Source, 33)); err == nil {
			t.Fatal("accepted too many lights")
		}
	}
}
