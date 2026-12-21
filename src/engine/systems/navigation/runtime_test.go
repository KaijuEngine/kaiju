package navigation

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/engine/systems/worldstream"
	"kaijuengine.com/recastnavigation/detour"
	tc "kaijuengine.com/recastnavigation/detour_tile_cache"
)

func TestCheckpointRequiresMatchingTopology(t *testing.T) {
	asset, full := testWorld(t, Source{Faces: floorRect(0, 0, 32, 4, 0)})
	graph, err := CookRegionGraph(asset, TileSize)
	if err != nil {
		t.Fatal(err)
	}
	window := func(x int) *WorldMesh {
		m, err := Open(asset.Detail(graph, []worldstream.Coord{{X: x}}), nil)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	left, right := window(0), window(1)
	id, err := left.Request(Position{1, 0, 2}, Position{12, 0, 2}, walker.Name)
	if err != nil {
		t.Fatal(err)
	}
	left.Step(128)
	checkpoint, err := left.Capture()
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range []*WorldMesh{right, full} {
		if err := other.Restore(checkpoint); err == nil {
			t.Fatal("accepted references from unrelated layers")
		}
	}
	restored, err := window(0).Restored(checkpoint)
	if err != nil || restored.Result(id).Status != Ready {
		t.Fatal("identical layer set should restore", err)
	}
}

func TestPrepareTilePolygonsRemapsDegenerates(t *testing.T) {
	const none = detour.MeshNullIdx
	const portal = 0x8001
	m := tc.TileCachePolyMesh{
		Nvp: 3, NPolys: 3, NVerts: 4,
		Polys: []uint16{
			0, 1, 2, 2, 1, portal,
			2, 3, none, none, none, none,
			1, 0, 3, 0, none, none,
		},
		Areas: []uint8{Walk, Solid, Swim},
		Flags: make([]uint16, 3),
	}
	prepareTilePolygons(&m)
	want := []uint16{0, 1, 2, 1, none, portal, 1, 0, 3, 0, none, none}
	if m.NPolys != 2 || !slices.Equal(m.Polys[:12], want) ||
		m.Areas[1] != Swim || m.Flags[0] != 1<<Walk || m.Flags[1] != 1<<Swim {
		t.Fatalf("invalid tile after removal: %+v", m)
	}
}

func TestProjectAndStreamDormantCuts(t *testing.T) {
	asset, _ := testWorld(t, Source{Faces: floorRect(-16, 0, 16, 4, 0)})
	graph, err := CookRegionGraph(asset, TileSize)
	if err != nil {
		t.Fatal(err)
	}
	detail := func(keys []worldstream.Coord) *WorldMesh {
		t.Helper()
		w, err := Open(asset.Detail(graph, keys), nil)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	keys := []worldstream.Coord{{X: -1}}
	s := OpenStream(detail(keys), graph, keys)
	gate := Box{Center: Position{8, .5, 2}, Half: Position{.25, 1, 3}}
	if err := s.SetSilhouette("gate", gate, true); err != nil || s.PendingLayers() != 0 {
		t.Fatal("dormant sector had local work", err)
	}
	if _, ok := s.Project(walker.Name, Position{-8, .25, 2}); !ok {
		t.Fatal("expected a local surface in negative sector")
	}
	for _, p := range []Position{{8, 0, 2}, {-8, 3, 2}, {float32(math.NaN()), 0, 2}} {
		if _, ok := s.Project(walker.Name, p); ok {
			t.Fatal("projected an unavailable or invalid point", p)
		}
	}
	keys = []worldstream.Coord{{X: 0}}
	next, err := s.WithDetail(detail(keys), keys)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := next.Project(walker.Name, gate.Center); ok {
		t.Fatal("forgot obstacle at sector boundary")
	}
	next.RemoveSilhouette("gate")
	if next.PendingLayers() != 1 || s.PendingLayers() != 0 {
		t.Fatal("dirty layers leaked across detail runtimes")
	}
	next.Step(1)
	p, ok := next.Project(walker.Name, gate.Center)
	if !ok || p[1] > cellHeight || p[1] < 0 || next.Error() != nil {
		t.Fatal("failed to project after gate opened", p, next.Error())
	}
}

func TestRestorePendingWaterWalkway(t *testing.T) {
	faces := floorRect(0, 0, 32, 6, 2)
	for i := range faces {
		faces[i].Area = Swim
		faces[i].Depth = [3]float32{2, 2, 2}
	}
	_, w := testWorld(t, Source{Faces: faces})
	var bridge [][3]Position
	for _, f := range floorRect(8, 1, 24, 5, 2) {
		bridge = append(bridge, f.Points)
	}
	for _, edit := range [][][3]Position{bridge, nil} {
		if err := w.SetWaterWalkway("bridge", edit); err != nil {
			t.Fatal(err)
		}
		w.Step(1)
		snapshot, err := w.Capture()
		if err != nil {
			t.Fatal(err)
		}
		other, err := w.restored(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			for _, x := range []float32{12, 20} {
				point := Position{x, 1.65, 3}
				got, ok := other.Project(walker.Name, point)
				want, valid := w.Project(walker.Name, point)
				if !valid || !ok || got != want {
					t.Fatalf("incorrect height after replay: %v, want %v", got, want)
				}
			}
			got, err := other.Capture()
			if err != nil || !bytes.Equal(snapshot, got) {
				t.Fatal("walkway checkpoint diverged", err)
			}
			w.Step(1)
			other.Step(1)
			snapshot, err = w.Capture()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
