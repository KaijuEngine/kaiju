// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestIntervalDemandExposure(t *testing.T) {
	f, m, q := transferRoom()
	// Every receiver reads a donor on the opposite face. Keep a nonzero
	// emissive term so the no-lamp path must actually populate every row.
	m[1] = ConstantFace(matrix.Vec3{.5, .25, 0}, matrix.Vec3{0, 0, .25})
	basis := []Query{{Face: 1, U: .5, V: .25}}
	receivers := slices.Repeat(q, 259)
	offsets := make([]uint32, len(receivers)+1)
	for i := range offsets {
		offsets[i] = uint32(i)
	}
	words := slices.Repeat([]uint32{30 << 27}, len(receivers))
	pages := [][]uint32{words[:256:256], words[256:]}
	d, err := NewIntervalDemand(f, m, receivers, basis, offsets, pages)
	if err != nil {
		t.Fatal(err)
	}
	all, err := NewIntervalPages(f, m, receivers, basis, slices.Clone(offsets), [][]uint32{slices.Clone(pages[0]), slices.Clone(pages[1])})
	if err != nil || d.Bytes() <= d.field.Bytes() {
		t.Fatal(err)
	}
	lamp := []incident.Source{{Kind: incident.PointSource, Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}}
	need := make([]bool, len(receivers))
	check := func(lights []incident.Source, mask []bool, changed bool) {
		t.Helper()
		want, _, err := all.Update(lights)
		if err != nil {
			t.Fatal(err)
		}
		got, updated, err := d.Update(lights, mask)
		if err != nil || updated != changed {
			t.Fatal(updated, changed, err)
		}
		for i, x := range got {
			if mask == nil || mask[i] || len(lights) == 0 || d.current[i] {
				if x != want[i] || x[2] == 0 {
					t.Fatal("missing donor", i, x, want[i])
				}
			} else if x != (matrix.Vec3{}) {
				t.Fatal("stale hidden row", i, x)
			}
		}
	}
	need[0], need[255] = true, true
	check(lamp, need, true)
	if d.current[256] || d.field.values[0][0] == 0 {
		t.Fatal("wrong initial coverage")
	}
	need[0], need[255], need[256] = false, false, true
	check(lamp, need, true)
	need[0] = true
	check(lamp, need, false)
	lamp[0].Radiance[0] = 2
	check(lamp, need, true)
	if d.current[255] {
		t.Fatal("failed to invalidate hidden row")
	}
	check(lamp, nil, true)
	check(lamp, need, false)
	check(nil, need, true)
	need[258] = true
	check(nil, need, false)
	lamp[0].Radiance = matrix.Vec3{}
	check(lamp, need, false)
	lamp[0].Radiance = matrix.Vec3One()
	check(lamp, need, true)
	if _, _, err := d.Update(lamp, need[:258]); err == nil {
		t.Fatal("short mask")
	}
}
