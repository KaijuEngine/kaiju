package agents

import (
	"bytes"
	"context"
	"testing"

	"kaijuengine.com/box3d"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/worldstream"
)

func testProfile() nav.Profile {
	return nav.Profile{Name: "humanoid", Radius: .2, Height: 1, Step: .11, Grade: 1.1, Speed: 4. / 1.75, SwimSpeed: 3. / 1.75}
}
func addBox(scene box3d.WorldId, pos box3d.Pos, x, y, z float32) {
	body := box3d.DefaultBodyDef()
	body.Position = pos
	b := box3d.CreateBody(scene, &body)
	shape := box3d.DefaultShapeDef()
	hull := box3d.MakeBoxHull(x, y, z)
	box3d.CreateHullShape(b, &shape, &hull.Base)
}

func floor(x0, z0, x1, z1, y0, y1 float32) []nav.Face {
	a, b, c, d := nav.Position{x0, y0, z0}, nav.Position{x1, y0, z0}, nav.Position{x1, y1, z1}, nav.Position{x0, y1, z1}
	return []nav.Face{{Points: [3]nav.Position{a, c, b}, Area: nav.Walk}, {Points: [3]nav.Position{a, d, c}, Area: nav.Walk}}
}
func bake(t *testing.T, geo nav.Source) *nav.Mesh {
	t.Helper()
	m, err := (nav.TerrainBaker{}).Bake(context.Background(), geo, []nav.Profile{testProfile()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func testWorld(t *testing.T, geo nav.Source, o Options) *World {
	t.Helper()
	var currents nav.CurrentSampler
	if o.Water != nil {
		currents = func(x, z float32) nav.Vec2 { s, _ := o.Water(x, z); return s.Current }
	}
	mesh, err := nav.Open(bake(t, geo), currents)
	if err != nil {
		t.Fatal(err)
	}
	w, err := New(mesh, o)
	if err != nil {
		t.Fatal(err)
	}
	return w
}
func corridor(t *testing.T, o Options) *World {
	return testWorld(t, nav.Source{Faces: floor(-2, -2, 26, 4, 0, 0)}, o)
}
func step(t *testing.T, w *World, n int) Agent {
	t.Helper()
	for range n {
		if err := w.Step(1./60, 128); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := w.Agent("npc")
	return a
}
func capture(t *testing.T, w *World) []byte {
	t.Helper()
	data, err := w.Capture()
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func move(t *testing.T, w *World, from, to nav.Position) {
	t.Helper()
	if err := w.MoveTo("npc", from, to, testProfile().Name); err != nil {
		t.Fatal(err)
	}
}
func bind(t *testing.T, w *World, id, owner string, box nav.Box, enabled bool) {
	t.Helper()
	if err := w.BindSilhouette(id, owner, box, enabled); err != nil {
		t.Fatal(err)
	}
}
func setOwner(t *testing.T, w *World, id string, at nav.Position, active bool) {
	t.Helper()
	if err := w.SetOwner(id, Pose{Position: at, Scale: nav.Position{1, 1, 1}}, active); err != nil {
		t.Fatal(err)
	}
}

func TestNPCWaitsResumesAndRestores(t *testing.T) {
	w := testWorld(t, nav.Source{Faces: floor(-2, -1, 26, 2, 0, 0)}, Options{})
	bind(t, w, "door", "", nav.Box{Center: nav.Position{8, .5, 0}, Half: nav.Position{.05, .75, 2.5}}, true)
	if err := w.Runtime().ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	move(t, w, nav.Position{0, 0, .5}, nav.Position{22, 0, .5})
	if a := step(t, w, 420); a.Position[0] >= 8 || a.Status != nav.Blocked {
		t.Fatalf("closed door %+v", a)
	}
	if !w.SetSilhouette("door", false) {
		t.Fatal("unknown door")
	}
	step(t, w, 50)
	snapshot := capture(t, w)
	step(t, w, 40)
	want := capture(t, w)
	w, err := w.Restored(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	step(t, w, 40)
	if !bytes.Equal(capture(t, w), want) {
		t.Fatal("rollback diverged")
	}
	if a := step(t, w, 660); a.Position[0] < 21.85 || a.Status != nav.Arrived {
		t.Fatalf("opened door %+v", a)
	}
}

// A continuous shelving shore replaces the map editor's WaterDemo asset.
func TestNPCShoreline(t *testing.T) {
	swim := floor(-5, -6, 5, 1, 0, 0)
	for i := range swim {
		swim[i].Area = nav.Swim
		swim[i].Depth = [3]float32{2, 0, 2}
	}
	swim[1].Depth = [3]float32{2, 0, 0}
	ground := append(floor(-5, 1, 5, 6, 0, 0), floor(-5, -6, 5, 1, -2, 0)...)
	for _, mode := range []string{"full", "distance"} {
		t.Run(mode, func(t *testing.T) {
			w := testWorld(t, nav.Source{Faces: append(ground, swim...)}, Options{Water: func(_, z float32) (Water, bool) {
				return Water{Bed: (z - 1) * 2 / 7, Surface: 0, Current: nav.Vec2{.15, 0}}, z < 1
			}})
			if mode == "distance" {
				w.SetObservers([]nav.Position{{80, 0, 0}})
			}
			start := nav.Position{0, 0, 4.5}
			from := start
			for _, target := range []nav.Position{{0, -.74, -3}, start} {
				move(t, w, from, target)
				a := step(t, w, 720)
				if a.Status != nav.Arrived || a.Position.Subtract(target).Length() > .25 {
					t.Fatalf("shoreline target %v ended at %+v route %+v", target, a, w.Runtime().Result(a.Request))
				}
				from = a.Position
			}
		})
	}
}

func TestBoundDoorPoseAndLifetime(t *testing.T) {
	w := corridor(t, Options{})
	setOwner(t, w, "door", nav.Position{5, 0, 2}, true)
	bind(t, w, "door/box", "door", nav.Box{Center: nav.Position{5, .5, 2}, Half: nav.Position{.1, .5, 2}}, true)
	clear := func(x float32) bool {
		return w.Runtime().SegmentClear(testProfile().Name, nav.Position{x - 1, 0, 2}, nav.Position{x + 1, 0, 2})
	}
	if clear(5) {
		t.Fatal("rest pose open")
	}
	setOwner(t, w, "door", nav.Position{12, 0, 2}, true)
	step(t, w, 1)
	if !clear(5) || clear(12) {
		t.Fatal("silhouette did not follow")
	}
	if !w.SetSilhouette("door", false) || !clear(12) {
		t.Fatal("owner failed to open")
	}
	w.SetSilhouette("door/box", true)
	setOwner(t, w, "door", nav.Position{12, 0, 2}, false)
	if !clear(12) {
		t.Fatal("inactive owner retained its cut")
	}
	setOwner(t, w, "door", nav.Position{12, 0, 2}, true)
	if clear(12) {
		t.Fatal("reactivated owner lost cut")
	}
	if w.ForgetOwner("door") {
		t.Fatal("forgot an owner with an active binding")
	}
	w.RemoveSilhouette("door/box")
	if !clear(12) {
		t.Fatal("removed box retained cut")
	}
	if !w.ForgetOwner("door") {
		t.Fatal("failed to unregister destroyed owner")
	}
	if _, _, ok := w.Owner("door"); ok || len(w.attached) != 0 {
		t.Fatal("retained destroyed owner state")
	}
}

func TestSilhouettePrefabBinding(t *testing.T) {
	w := corridor(t, Options{})
	for id, x := range map[string]float32{"a/entry": 5, "b/entry": 12} {
		setOwner(t, w, id+"/slab", nav.Position{x, 0, 2}, true)
		bind(t, w, id+"/box", id+"/slab", nav.Box{Center: nav.Position{x, .5, 2}, Half: nav.Position{.1, .5, 2}}, true)
	}
	w.SetSilhouette("a/entry/slab", false)
	clear := func(x float32) bool {
		return w.Runtime().SegmentClear(testProfile().Name, nav.Position{x - 1, 0, 2}, nav.Position{x + 1, 0, 2})
	}
	if !clear(5) || clear(12) {
		t.Fatal("owner crossed prefab instances")
	}
}

func TestRouteDetailUsesDormantDoor(t *testing.T) {
	mesh := bake(t, nav.Source{Faces: floor(0, 0, 192, 6, 0, 0)})
	graph, err := nav.CookRegionGraph(mesh, 64)
	if err != nil {
		t.Fatal(err)
	}
	local := func(keys []worldstream.Coord) nav.Runtime {
		r, err := nav.Open(mesh.Detail(graph, keys), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	initial := []worldstream.Coord{{}}
	w, err := New(nav.OpenStream(local(initial), graph, initial), Options{})
	if err != nil {
		t.Fatal(err)
	}
	setOwner(t, w, "owner", nav.Position{145, 0, 3}, true)
	bind(t, w, "gate", "owner", nav.Box{Center: nav.Position{145, .6, 3}, Half: nav.Position{.15, 1, 3}}, true)
	clearAt := func(x float32) bool {
		keys := []worldstream.Coord{{}, {X: 2}}
		next, err := w.WithDetail(local(keys), keys)
		if err != nil {
			t.Fatal(err)
		}
		return next.Runtime().SegmentClear(testProfile().Name, nav.Position{x - 1, 0, 3}, nav.Position{x + 1, 0, 3})
	}
	if clearAt(145) {
		t.Fatal("authored cold door did not block")
	}
	setOwner(t, w, "owner", nav.Position{151, 0, 3}, true)
	if !clearAt(145) || clearAt(151) {
		t.Fatal("dormant door lost moved pose")
	}
	w.SetSilhouette("gate", false)
	if !clearAt(151) {
		t.Fatal("dormant door still blocks after opening")
	}
}
