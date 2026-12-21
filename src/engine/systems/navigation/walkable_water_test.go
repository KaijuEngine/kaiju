package navigation

import (
	"bytes"
	"context"
	"testing"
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
