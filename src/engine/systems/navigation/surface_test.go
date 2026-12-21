package navigation

import (
	"context"
	"testing"
)

func floorRect(x, z, x1, z1, y float32) []Face {
	a, b, c, d := Position{x, y, z}, Position{x1, y, z}, Position{x1, y, z1}, Position{x, y, z1}
	return []Face{{Points: [3]Position{a, c, b}, Area: Walk}, {Points: [3]Position{a, d, c}, Area: Walk}}
}

var walker = Profile{Name: "human", Radius: .2, Height: 1, Step: .11, Grade: 1.1, Speed: 2, SwimSpeed: 1.4}

func testWorld(t testing.TB, geo Source) (*Mesh, *WorldMesh) {
	t.Helper()
	asset, err := (TerrainBaker{}).Bake(context.Background(), geo, []Profile{walker}, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Open(asset, nil)
	if err != nil {
		t.Fatal(err)
	}
	return asset, w
}
func settle(t testing.TB, w *WorldMesh, id RequestID) Route {
	t.Helper()
	for range 10000 {
		w.Step(16)
		r := w.Result(id)
		if r.Status != Pending && r.Status != Partial {
			return r
		}
	}
	t.Fatal("route never settled")
	return Route{}
}
func TestTiledDoor(t *testing.T) {
	_, w := testWorld(t, Source{Faces: floorRect(-5, -1, 87, 1, 0)})
	a, b := Position{-4, 0, 0}, Position{85, 0, 0}
	id, err := w.Request(a, b, walker.Name)
	if err != nil {
		t.Fatal(err)
	}
	w.Step(1)
	if r := w.Result(id); r.Status != Partial || len(r.Points) == 0 {
		t.Fatalf("expected connected prefix, got %+v", r)
	}
	id2, _ := w.Request(a, b, walker.Name)
	if w.requests[id].job != w.requests[id2].job {
		t.Fatal("duplicate search")
	}
	if r := settle(t, w, id); r.Status != Ready || len(r.Points) < 2 || r.Points[len(r.Points)-1][0] != b[0] {
		t.Fatalf("cross tile route: %+v", r)
	}
	door := Box{Center: Position{16, .5, 0}, Half: Position{.08, .6, 2}}
	if err = w.SetSilhouette("door", door, true); err != nil {
		t.Fatal(err)
	}
	if w.SegmentClear("human", Position{15, 0, 0}, Position{17, 0, 0}) {
		t.Fatal("closing door allows traversal")
	}
	if r := settle(t, w, id); r.Status != Blocked {
		t.Fatalf("closed door: %+v", r)
	}
	w.RemoveSilhouette("door")
	if r := settle(t, w, id); r.Status != Ready {
		t.Fatalf("opened door: %+v", r)
	}
}
func TestStaticAndLayered(t *testing.T) {
	fs := append(floorRect(0, 0, 12, 6, 0), floorRect(0, 0, 12, 6, 4)...)
	_, w := testWorld(t, Source{Faces: fs, Cuts: []Box{{Center: Position{6, .5, 3}, Half: Position{.5, 1, 4}}}})
	if w.ConstrainStep("human", Position{1, 0, 3}, Position{2, 4, 3}) || !w.ConstrainStep("human", Position{1, 4, 3}, Position{2, 4, 3}) {
		t.Fatal("local movement must stay on the connected floor")
	}
	for _, tc := range []struct {
		y      float32
		status PathStatus
	}{{0, Unreachable}, {4, Ready}} {
		id, _ := w.Request(Position{1, tc.y, 3}, Position{11, tc.y, 3}, "human")
		if r := settle(t, w, id); r.Status != tc.status {
			t.Fatalf("floor %g: %+v", tc.y, r)
		}
	}
}
