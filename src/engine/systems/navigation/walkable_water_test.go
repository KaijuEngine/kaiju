package navigation

import (
	"bytes"
	"context"
	"testing"

	"kaijuengine.com/engine/systems/worldstream"
)

func TestWalkableWaterAcrossTileBoundary(t *testing.T) {
	dry := walker
	dry.SwimSpeed = 0
	faces := floorRect(0, 0, 32, 6, 2)
	for i := range faces {
		faces[i].Area = Swim
		faces[i].Depth = [3]float32{2, 2, 2}
	}
	asset, err := (TerrainBaker{}).Bake(context.Background(), Source{Faces: append(floorRect(0, 0, 32, 6, 0), faces...)}, []Profile{dry}, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Open(asset, nil)
	if err != nil {
		t.Fatal(err)
	}
	start, goal := Position{12, 2, 3}, Position{20, 2, 3}
	route := func(w *WorldMesh) PathStatus {
		id, _ := w.Request(start, goal, dry.Name)
		defer w.Cancel(id)
		return settle(t, w, id).Status
	}
	if route(w) == Ready {
		t.Fatal("walker traversed open water")
	}
	var ice [][3]Position
	for _, f := range floorRect(11, 1, 21, 5, 2) {
		ice = append(ice, f.Points)
	}
	if err = w.SetWaterWalkway("bridge", ice); err != nil {
		t.Fatal(err)
	}
	if err = w.ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	if status := route(w); status != Ready {
		t.Fatalf("walker cannot cross ice: %s", status)
	}
	snapshot, err := w.Capture()
	if err != nil {
		t.Fatal(err)
	}
	other, err := w.Restored(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := other.Capture()
	if err != nil || !bytes.Equal(snapshot, actual) {
		t.Fatal("navigation restore changed ice")
	}
	if err = w.SetWaterWalkway("bridge", nil); err != nil {
		t.Fatal(err)
	}
	if err = w.ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	if route(w) == Ready {
		t.Fatal("walker could still use thawed bridge")
	}
}

func TestStreamWalkwayConnectsResidentSectors(t *testing.T) {
	dry := walker
	dry.SwimSpeed = 0
	faces := floorRect(0, 0, 32, 6, 2)
	for i := range faces {
		faces[i].Area = Swim
		faces[i].Depth = [3]float32{2, 2, 2}
	}
	asset, err := (TerrainBaker{}).Bake(context.Background(), Source{Faces: faces}, []Profile{dry}, nil)
	if err != nil {
		t.Fatal(err)
	}
	graph, err := CookRegionGraph(asset, TileSize)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := Open(asset, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := OpenStream(detail, graph, []worldstream.Coord{{}, {X: 1}})
	start, goal := Position{12, 2, 3}, Position{20, 2, 3}
	waiting, err := s.Request(start, goal, dry.Name)
	if err != nil || s.Result(waiting).Status != Unreachable {
		t.Fatal("open water should be unreachable", err)
	}
	var bridge [][3]Position
	for _, f := range floorRect(11, 1, 21, 5, 2) {
		bridge = append(bridge, f.Points)
	}
	if err := s.SetWaterWalkway("ice", bridge); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	fresh, err := s.Request(start, goal, dry.Name)
	if err != nil {
		t.Fatal(err)
	}
	s.Step(128)
	for _, id := range []RequestID{waiting, fresh} {
		if r := s.Result(id); r.Status != Ready {
			t.Errorf("stream route %d did not discover resident walkway: %+v", id, r)
		}
	}
	if err := s.SetWaterWalkway("ice", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	if r := s.Result(waiting); r.Status != Unreachable {
		t.Fatalf("route across thawed bridge: %+v", r)
	}
}
