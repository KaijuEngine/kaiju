package agents

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"kaijuengine.com/box3d"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/worldstream"
)

// A gameplay signal can move a parent vertically before the planner has
// any budget to rebuild a layer. The local blocker must reflect it now.
func TestSignalDoorUpdatesNavigationInDeliveryTick(t *testing.T) {
	w := corridor(t, Options{})
	setOwner(t, w, "npc", nav.Position{5, 0, 2}, true)
	bind(t, w, "blocker", "npc", nav.Box{Center: nav.Position{5, .5, 2}, Half: nav.Position{.1, .5, 2}}, true)
	for _, open := range []bool{false, true, false} {
		y := float32(0)
		if open {
			y = 2
		}
		setOwner(t, w, "npc", nav.Position{5, y, 2}, true)
		clear := w.Runtime().SegmentClear(testProfile().Name, nav.Position{4, 0, 2}, nav.Position{6, 0, 2})
		if clear != open {
			t.Fatalf("open=%t clear=%t", open, clear)
		}
	}
}

func TestBoundSilhouetteRotationScaleAndRestore(t *testing.T) {
	w := corridor(t, Options{})
	setOwner(t, w, "entry", nav.Position{4, 0, 1}, true)
	bind(t, w, "blocker", "entry", nav.Box{Center: nav.Position{4, .5, 2}, Half: nav.Position{.1, .5, .8}}, true)
	if err := w.SetOwner("entry", Pose{Position: nav.Position{8, 0, 1}, Rotation: nav.Position{0, 90, 0}, Scale: nav.Position{1, 1, 2}}, true); err != nil {
		t.Fatal(err)
	}
	check := func(x float32) bool {
		return w.Runtime().SegmentClear(testProfile().Name, nav.Position{x, 0, 0}, nav.Position{x, 0, 2})
	}
	if !check(4) || check(11) {
		t.Fatal("scaled offset or rotation lost")
	}
	snap := capture(t, w)
	w.RemoveSilhouette("blocker")
	var err error
	w, err = w.Restored(snap)
	if err != nil {
		t.Fatal(err)
	}
	if check(11) || !w.SetSilhouette("entry", false) || !check(11) {
		t.Fatal("lost binding on rollback")
	}
}

func TestBox3DSlidesAlongWall(t *testing.T) {
	def := box3d.DefaultWorldDef()
	c := &Box3D{World: box3d.CreateWorld(&def), Filter: box3d.DefaultQueryFilter()}
	defer box3d.DestroyWorld(c.World)
	addBox(c.World, box3d.Pos{X: 2, Y: .5}, .01, .5, 6)
	p, hit := c.Walk(nav.Position{}, nav.Position{4, 0, 3}, .2, 1, .1)
	if !hit || p[0] < 1.7 || p[0] > 1.81 || p[2] < 2.99 {
		t.Fatalf("wall slide %v, hit=%v", p, hit)
	}
}

func TestArchValeWaterAndNavigationUnderDeck(t *testing.T) {
	// Mirror the layered source supplied by Adventure's landscape importer.
	faces := floor(0, 0, 16, 6, -3, -3)
	swim := floor(0, 0, 16, 6, -1, -1)
	roof := floor(0, 0, 16, 6, 5, 5)
	for i := range swim {
		swim[i].Area, swim[i].Depth = nav.Swim, [3]float32{2, 2, 2}
		roof[i].Area = nav.Solid
	}
	faces = append(faces, swim...)
	faces = append(faces, roof...)
	faces = append(faces, floor(0, 0, 16, 6, 8, 8)...)
	w := testWorld(t, nav.Source{Faces: faces}, Options{Water: func(x, z float32) (Water, bool) { return Water{Surface: -1, Bed: -3}, true }})
	for _, y := range []float32{-1.74, 8} {
		move(t, w, nav.Position{1, y, 2}, nav.Position{14, y, 2})
		if a := step(t, w, 600); a.Status != nav.Arrived || a.Position[1] < y-.1 || a.Position[1] > y+.1 {
			t.Fatalf("layer %g: %+v", y, a)
		}
	}
}

func TestOutdoorRouteDetailRollbackAtStationaryWindow(t *testing.T) {
	asset := bake(t, nav.Source{Faces: floor(-192, 0, 0, 16, 0, 0)})
	graph, err := nav.CookRegionGraph(asset, 64)
	if err != nil {
		t.Fatal(err)
	}
	open := func(keys []worldstream.Coord) nav.Runtime {
		m, err := nav.Open(asset.Detail(graph, keys), nil)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	keys := []worldstream.Coord{{X: -1}}
	stream := nav.OpenStream(open(keys), graph, keys)
	w, err := New(stream, Options{})
	if err != nil {
		t.Fatal(err)
	}
	move(t, w, nav.Position{-56, 0, 8}, nav.Position{-150, 0, 8})
	requested := stream.NearbyDetail(func(k worldstream.Coord) bool { return slices.Contains(keys, k) })
	if !slices.Equal(requested, []worldstream.Coord{{X: -2}}) {
		t.Fatal("incorrect route detail", requested)
	}
	before := capture(t, w)
	window := append(keys, requested...)
	run := func() *World {
		next, err := w.WithDetail(open(window), window)
		if err != nil {
			t.Fatal(err)
		}
		step(t, next, 1)
		return next
	}
	next := run()
	after := capture(t, next)
	if !bytes.Equal(before, capture(t, w)) {
		t.Fatal("staging mutated the prior planner")
	}
	w, err = w.Restored(before)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, capture(t, run())) {
		t.Fatal("sector replay diverged")
	}
	peer, err := next.Restored(after)
	if err != nil || !bytes.Equal(after, capture(t, peer)) {
		t.Fatal("late join lost navigation detail", err)
	}
	if _, err := next.Restored(before); err == nil {
		t.Fatal("restored incompatible sector window")
	}
}

type unavailable struct{ nav.Runtime }

func (unavailable) ApplyChanges() error { return errors.New("navigation sector unavailable") }

func TestOutdoorReadinessStagesNavigationBeforeAcknowledging(t *testing.T) {
	mesh := bake(t, nav.Source{Faces: floor(0, 0, 128, 4, 0, 0)})
	graph, err := nav.CookRegionGraph(mesh, 64)
	if err != nil {
		t.Fatal(err)
	}
	keys := []worldstream.Coord{{}}
	local, err := nav.Open(mesh.Detail(graph, keys), nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := New(nav.OpenStream(local, graph, keys), Options{})
	if err != nil {
		t.Fatal(err)
	}
	move(t, w, nav.Position{1, 0, 2}, nav.Position{110, 0, 2})
	before := capture(t, w)
	detail, err := nav.Open(mesh, nil)
	if err != nil {
		t.Fatal(err)
	}
	keys = append(keys, worldstream.Coord{X: 1})
	if _, err = w.WithDetail(unavailable{detail}, keys); err == nil {
		t.Fatal("accepted unavailable navigation backend")
	}
	if !bytes.Equal(before, capture(t, w)) {
		t.Fatal("failed preparation changed installed world")
	}
	next, err := w.WithDetail(detail, keys)
	if err != nil {
		t.Fatal(err)
	}
	if a := step(t, next, 60); a.Position[0] <= 1 {
		t.Fatal("valid retry did not advance")
	}
}
