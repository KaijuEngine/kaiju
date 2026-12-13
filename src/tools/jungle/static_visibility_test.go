package jungle

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestStaticBenchmark(t *testing.T) {
	s := &Scene{Meshes: []Mesh{{Triangles: 7}, {Triangles: 11}, {}}, Camera: Camera{
		Width: 1920, Height: 1080, Near: .1, Far: 15, VerticalFOV: 60,
	}}
	idx := &Index{}
	for i := range 200 {
		idx.objects = append(idx.objects, object{
			center: matrix.Vec3{matrix.Float(i%20) - 10, 0, -matrix.Float(i / 20)},
			extent: matrix.Vec3{.2, .4, .7}, mesh: uint32(i % 3), placement: uint32(i),
		})
	}
	idx.cells = []cell{{end: len(idx.objects)}}
	var expected []Visibility
	for i := range 8 {
		s.Camera.Path = append(s.Camera.Path, Pose{Eye: matrix.Vec3{matrix.Float(i) - 4, 0, 0}, Forward: matrix.Vec3{0, 0, -1}, Up: matrix.Vec3Up()})
		expected = append(expected, idx.Cull(s, s.Camera.Frustum(i), false))
	}
	for _, verifyAll := range []bool{false, true} {
		report, err := idx.BenchmarkStatic(s, expected, 2, verifyAll)
		if err != nil {
			t.Fatal(err)
		}
		poses := 4
		if verifyAll {
			poses = 8
		}
		if report.VerifiedPoses != poses || report.First.Visible != expected[0].Visible || report.First.Batches != 2 || report.Idle.Frames != 16 || report.Dolly.Frames != 16 {
			t.Fatalf("bad report %+v", report)
		}
	}
	index, err := idx.StaticIndex(s)
	if err != nil {
		t.Fatal(err)
	}
	f := s.Camera.Frustum(0)
	r := index.NewView().Cull(f)
	ids := append([]uint32(nil), index.PlacementIDs()...)
	// Counts still match, but two placement IDs belong to each other's batch.
	a, b := r.Ranges[r.Batches[0].FirstRange].First, r.Ranges[r.Batches[1].FirstRange].First
	ids[a], ids[b] = ids[b], ids[a]
	if err = idx.verifyIDs(s, f, ids, r, make([]uint64, (len(idx.objects)+63)/64)); err == nil {
		t.Fatal("accepted misgrouped IDs")
	}
}
