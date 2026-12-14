package jungle

import (
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func traversalCamera() Camera {
	return Camera{
		Width: 1920, Height: 1080, Near: .1, Far: 1000, VerticalFOV: 22.895193,
		Path: []Pose{{
			Eye:     matrix.Vec3{572.5, 1.385, -766.5},
			Forward: matrix.Vec3{-.62588316, -.01134438, -.77983433},
			Up:      matrix.Vec3{-.00710072, .99993563, -.00884731},
		}},
	}
}

func TestTraversal(t *testing.T) {
	c := traversalCamera()
	opening := c.Path[0]
	route, legs := c.Traversal()
	if err := route.validate(); err != nil {
		t.Fatal(err)
	}
	if route.projection() != c.projection() || len(route.Path) != 144 || len(legs) != 5 {
		t.Fatalf("unexpected projection or route with %d poses, legs %+v", len(route.Path), legs)
	}
	replay, spans := c.Traversal()
	if !slices.Equal(route.Path, replay.Path) || !slices.Equal(legs, spans) {
		t.Fatal("non-deterministic camera track")
	}
	next := 0
	for i, name := range []string{"turn", "canopy", "foliage", "aerial", "return"} {
		leg := legs[i]
		if leg.Name != name || leg.Start != next || leg.End <= leg.Start || leg.End > len(route.Path) {
			t.Fatalf("bad leg %+v", leg)
		}
		next = leg.End
	}
	if next != len(route.Path) || route.Path[0] != opening || route.Path[next-1] != opening {
		t.Fatal("route must finish on the original frame")
	}
	if middle := route.Path[legs[0].End/2]; middle.Eye != opening.Eye || middle.Forward.Dot(opening.Forward) > -.98 {
		t.Fatal("turn should face behind the opening view")
	}
	canopy := legs[1]
	if route.Path[canopy.Start].Eye.X() <= 640 || route.Path[canopy.End-1].Eye.X() >= 640 {
		t.Fatal("canopy flight did not cross the cell boundary")
	}
	if eye := route.Path[legs[3].Start].Eye; eye.Subtract(opening.Eye).Length() < 200 {
		t.Fatal("aerial view is too close to the original eye")
	}
	route.Path[0] = Pose{}
	if c.Path[0] != opening {
		t.Fatal("traversal reused source poses")
	}
}

func TestTraversalCapturePoses(t *testing.T) {
	all := TraversalCapturePoses("all")
	if len(all) != 144 {
		t.Fatal("incomplete all-pose capture")
	}
	for i, pose := range all {
		if i != pose {
			t.Fatalf("pose %d replaced by %d", i, pose)
		}
	}
	if TraversalCapturePoses("") != nil || TraversalCapturePoses("0") != nil {
		t.Fatal("timing runs must not capture moving poses")
	}
	standard := TraversalCapturePoses("1")
	if !slices.Equal(standard, []int{1, 2, 6, 15, 39, 41, 52, 62, 79, 84, 137, 143}) {
		t.Fatalf("changed standard capture schedule %v", standard)
	}
	depth := TraversalCapturePoses("depth")
	if len(depth) != 44 || !slices.IsSorted(depth) {
		t.Fatalf("bad depth capture schedule %v", depth)
	}
	route, legs := traversalCamera().Traversal()
	for i, pose := range depth {
		if pose >= len(route.Path) || i > 0 && depth[i-1] == pose {
			t.Fatalf("invalid or repeated capture at pose %d", pose)
		}
	}
	for _, leg := range legs {
		if !slices.Contains(depth, leg.Start) {
			t.Fatalf("missed cut at start of %s", leg.Name)
		}
	}
	for _, pose := range append(standard, 37, 42, 47, 57, 67, 85, 111, 126) {
		if !slices.Contains(depth, pose) {
			t.Fatalf("missed motion or anchor change at pose %d", pose)
		}
	}
}

func TestWithTraversal(t *testing.T) {
	c := traversalCamera()
	var custom []Pose
	if err := json.Unmarshal([]byte(`[{"eye":[-2,1,4],"forward":[0,0,-1],"up":[0,1,0]}]`), &custom); err != nil {
		t.Fatal(err)
	}
	out, err := c.WithTraversal(custom)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(custom)
	if replay, err := c.ParseTraversal(data); err != nil || !slices.Equal(replay.Path, custom) {
		t.Fatalf("valid track failed to round trip: %v", err)
	}
	for _, invalid := range []string{
		`[{"Forward":[1,0,0],"Up":[0,1,0]}]`,
		`[{"Eye":[0,1,0],"Forward":[1],"Up":[0,1,0]}]`,
		`[{"Eye":[0,1,0],"Forward":[1,0,0],"Up":[0,1,0,0]}]`,
		`[{"Eye":[null,1,0],"Forward":[1,0,0],"Up":[0,1,0]}]`,
	} {
		if _, err := c.ParseTraversal([]byte(invalid)); err == nil {
			t.Fatalf("accepted malformed track %s", invalid)
		}
	}
	custom[0].Eye = matrix.Vec3Zero()
	if out.Path[0].Eye != (matrix.Vec3{-2, 1, 4}) {
		t.Fatal("custom route did not retain its own copy")
	}
	long := make([]Pose, 4097)
	for i := range long {
		long[i] = out.Path[0]
	}
	if _, err = c.WithTraversal(long[:4096]); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]Pose{
		nil, long,
		{{Forward: matrix.Vec3Up(), Up: matrix.Vec3Up()}},
		{{Forward: matrix.Vec3{2, 0, 0}, Up: matrix.Vec3Up()}},
		{{Eye: matrix.Vec3{matrix.Inf(1), 0, 0}, Forward: matrix.Vec3Forward(), Up: matrix.Vec3Up()}},
		{{Forward: matrix.Vec3{0, 0, matrix.NaN()}, Up: matrix.Vec3Up()}},
		{{Eye: matrix.Vec3{0, 0, 1e20}, Forward: matrix.Vec3Forward(), Up: matrix.Vec3Up()}},
	} {
		if _, err := c.WithTraversal(invalid); err == nil {
			t.Errorf("accepted invalid track with %d poses", len(invalid))
		}
	}
}
