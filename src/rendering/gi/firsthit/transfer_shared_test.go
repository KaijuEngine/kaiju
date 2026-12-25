// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestSharedPartitionAndMaterial(t *testing.T) {
	walls, materials, _ := transferRoom()
	divider := []incident.Triangle{
		{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 0}, {0, 32, 1}}},
		{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 1}, {0, -32, 1}}},
	}
	points := []Query{{Face: 0, U: .24, V: .5}, {Face: 0, U: .26, V: .5}}
	lamp := incident.Source{Position: matrix.Vec3{1, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
	for _, sealed := range []bool{false, true} {
		f, m := walls, materials
		if sealed {
			f = append(f, divider...)
			m = append(m, materials[0], materials[0])
		}
		for _, build := range []func([]incident.Triangle, []MaterialFace, []Query, int) (*Transfer, error){NewSharedTransfer, NewPatchTransfer} {
			normal, err := build(f, m, points, 32)
			if err != nil {
				t.Fatal(err)
			}
			black := slices.Clone(m)
			black[1] = materials[0]
			dark, err := build(f, black, points, 32)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(normal.shared, dark.shared) || normal.Donors() != dark.Donors() {
				t.Fatal("material altered transfer")
			}
			if normal.quad != nil && (!slices.Equal(normal.quad.widths, dark.quad.widths) || !slices.Equal(normal.quad.records, dark.quad.records)) {
				t.Fatal("material altered hits")
			}
			if normal.quad == nil {
				for i := range points {
					mass := 0
					for _, record := range normal.shared[i*normal.samples:][:normal.samples] {
						mass += int(record >> 17)
						if int(record&0x1ffff) >= len(normal.radiance) {
							t.Fatal("shared record overflow")
						}
					}
					if mass == 0 || mass > quadDirections {
						t.Fatal("invalid angular mass", mass)
					}
				}
			}
			apply := func(field *Transfer, changed bool, lights ...incident.Source) [2]matrix.Vec3 {
				v, dirty, err := field.Update(lights)
				if err != nil || dirty != changed {
					t.Fatal(err, dirty)
				}
				return [2]matrix.Vec3(v)
			}
			lit := apply(normal, true, lamp)
			zero := [2]matrix.Vec3{}
			if lit[1][0] <= 0 || lit[1][0] > .5/math.Pi || sealed && lit[0] != zero[0] || !sealed && lit[0][0] <= 0 {
				t.Fatal(sealed, lit)
			}
			if apply(dark, true, lamp) != zero || apply(normal, false, lamp) != lit || apply(normal, true) != zero || apply(normal, true, lamp) != lit {
				t.Fatal("black, idle, outage or restoration")
			}
		}
	}
}

func TestSharedTailMass(t *testing.T) {
	// More distinct faces than selected samples with a full 4096-hit row.
	points := make([]transferPoint, 4096)
	ids := make([]uint16, len(points))
	for i := range points {
		points[i].query.Face = uint32(i)
		ids[i] = uint16(i + 1)
	}
	var links, weights [17]uint16
	b := transferBuilder{points: points}
	b.stratify(ids, nil, links[:], weights[:], nil)
	sum := 0
	for i, id := range links {
		if id == 0 {
			t.Fatal("zero selection")
		}
		sum += int(weights[i])
	}
	if sum != len(points) {
		t.Fatal(sum)
	}
}
