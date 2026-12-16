package visibility

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestSliceXZ(t *testing.T) {
	tris := []Triangle{
		{A: matrix.Vec3{0, -1, 2}, B: matrix.Vec3{2, 1, 2}, C: matrix.Vec3{-2, 1, 2}, Mask: 4},
		{A: matrix.Vec3{0, 0, 1}, B: matrix.Vec3{0, 0, 2}, C: matrix.Vec3{1, 0, 3}},
		{A: matrix.Vec3{0, 0, 1}, B: matrix.Vec3{0, 1, 2}, C: matrix.Vec3{1, 1, 3}},
		{A: matrix.Vec3{0, 0, 3}, B: matrix.Vec3{1, 0, 3}, C: matrix.Vec3{0, 1, 2}},
	}
	boxes := []Box3D{
		{Min: matrix.Vec3{-1, -1, 4}, Max: matrix.Vec3{1, 1, 6}, Mask: 2},
		{Min: matrix.Vec3{-1, 2, 3}, Max: matrix.Vec3{1, 4, 6}},
	}
	var dst [6]Segment
	if n := SliceXZ(0, tris, boxes, dst[:]); n != 6 || dst[0].A != (matrix.Vec2{-1, 2}) || dst[0].B != (matrix.Vec2{1, 2}) || dst[0].Mask != 4 || dst[2].Mask != 2 {
		t.Fatal(n, dst)
	}
	if SliceXZ(0, tris, boxes, dst[:5]) != -1 {
		t.Fatal("short buffer")
	}
	var planar Scene2D
	planar.Build(dst[:])
	if hit := planar.Cast(matrix.Vec2{}, matrix.Vec2{0, 1}, 10, 4); hit != 2 {
		t.Fatal(hit)
	}
	if got := testing.AllocsPerRun(100, func() { SliceXZ(0, tris, boxes, dst[:]); planar.Refit(dst[:]) }); got != 0 {
		t.Fatal(got)
	}
}

func TestBoundsSamples(t *testing.T) {
	view := View3D{Direction: matrix.Vec3{0, 0, 1}, Up: matrix.Vec3Up(), HorizontalFOV: 90, VerticalFOV: 90, Range: 10}
	target := Box3D{Min: matrix.Vec3{-1, -1, 5}, Max: matrix.Vec3{1, 1, 6}}
	var s Scene3D
	walls := []Box3D{{Min: matrix.Vec3{-2, -2, 2}, Max: matrix.Vec3{2, 2, 3}}}
	s.Build(nil, walls)
	if TestBounds3D(&s, view, target) {
		t.Fatal("hidden")
	}
	walls[0].Max[1] = .1
	s.Refit(nil, walls)
	if Test3D(&s, view, matrix.Vec3{0, 0, 5}) || !TestBounds3D(&s, view, target) {
		t.Fatal("top visible")
	}
	if got := testing.AllocsPerRun(1000, func() { TestBounds3D(&s, view, target) }); got != 0 {
		t.Fatal(got)
	}
}

func TestClosedVolume(t *testing.T) {
	var indices [66]uint32
	if ClosedVolumeIndices3D(4, 3, false, indices[:65]) != -1 || ClosedVolumeIndices3D(4, 3, false, indices[:]) != 66 {
		t.Fatal("incorrect index count")
	}
	edges := map[[2]uint32]int{}
	for i := 0; i < len(indices); i += 3 {
		for k := range 3 {
			a, b := indices[i+k], indices[i+(k+1)%3]
			if a > 12 || a == b {
				t.Fatal(a, b)
			}
			edges[[2]uint32{a, b}]++
		}
	}
	for e, count := range edges {
		if count != 1 || edges[[2]uint32{e[1], e[0]}] != 1 {
			t.Fatal("winding or open edge", e)
		}
	}
	if ClosedVolumeIndices3D(4, 3, true, indices[:]) != 54 {
		t.Fatal("wrap")
	}
	if got := testing.AllocsPerRun(100, func() { ClosedVolumeIndices3D(4, 3, false, indices[:]) }); got != 0 {
		t.Fatal(got)
	}
}
