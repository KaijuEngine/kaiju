// Copyright (c) 2015-present Brent Farris. MIT License.

package editor_stage_view

import (
	"testing"

	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/matrix"
)

func TestProbeMarkers(t *testing.T) {
	p := gibake.Plan{Spacing: 1,
		Positions: []matrix.Vec3{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}},
		Regions:   []gibake.RegionInfo{{Spacing: .5, Count: 1}, {Spacing: 1, Offset: 1, Count: 1}, {Spacing: 2, Offset: 2, Count: 1}}}
	groups, shown := probeMarkers(&p)
	if shown != 3 {
		t.Fatal(shown)
	}
	for group, index := range []int{1, 0, 2} {
		lines := groups[group]
		if len(lines) != 6 {
			t.Fatalf("missing probe cross in group %d", group)
		}
		for axis := range 3 {
			a, b := lines[axis*2], lines[axis*2+1]
			if a.Add(b).Scale(.5) != p.Positions[index] || a[axis] >= b[axis] {
				t.Fatalf("incorrect marker %v %v", a, b)
			}
		}
	}
	p.Positions = make([]matrix.Vec3, 4*maxProbeMarkers)
	p.Regions = []gibake.RegionInfo{{Spacing: .5}, {Spacing: 1, Count: len(p.Positions)}}
	groups, shown = probeMarkers(&p)
	if shown != maxProbeMarkers || len(groups[0]) != 6*shown {
		t.Fatal("overlay should respect the editor budget and skip excluded grids")
	}
}
