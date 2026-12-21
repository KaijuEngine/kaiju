package navigation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"reflect"
	"testing"
)

func TestFrontierAndPendingDoorCheckpoint(t *testing.T) {
	a, w := testWorld(t, Source{Faces: floorRect(-4, 0, 148, 7, 0)})
	id, _ := w.Request(Position{0, 0, 2}, Position{145, 0, 3}, walker.Name)
	w.Step(1)
	if r := w.Result(id); r.Status != Partial {
		t.Fatalf("expected partial route: %+v", r)
	}
	replay := func() {
		t.Helper()
		data, err := w.Capture()
		if err != nil {
			t.Fatal(err)
		}
		other, err := Open(a, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err = other.Restore(data); err != nil {
			t.Fatal(err)
		}
		for range 25 {
			w.Step(2)
			other.Step(2)
			a, b := w.Result(id), other.Result(id)
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("replayed route %+v, want %+v", b, a)
			}
		}
		want, _ := w.Capture()
		got, _ := other.Capture()
		if !bytes.Equal(want, got) {
			t.Fatal("search checkpoints diverged")
		}
	}
	replay()
	door := Box{Center: Position{32, .5, 3}, Rotation: Position{0, 15, 0}, Half: Position{.2, 1, 6}}
	for _, k := range []string{"a", "b"} {
		if err := w.SetSilhouette(k, door, true); err != nil {
			t.Fatal(err)
		}
	}
	w.Step(1)
	if len(w.pending) == 0 {
		t.Fatal("expected outstanding tile work")
	}
	replay()
	w.RemoveSilhouette("a")
	if got := settle(t, w, id).Status; got != Blocked {
		t.Fatalf("remaining door: %s", got)
	}
	w.RemoveSilhouette("b")
	if got := settle(t, w, id).Status; got != Ready {
		t.Fatalf("open door: %s", got)
	}
}

func TestSectorDetourAfterCarving(t *testing.T) {
	_, w := testWorld(t, Source{Faces: floorRect(0, 0, 100, 55, 0)})
	// The direct sector corridor uses z < 32. The only open passage is north of it.
	if err := w.SetSilhouette("gate", Box{Center: Position{49, .5, 16.5}, Half: Position{.5, 1, 18}}, true); err != nil {
		t.Fatal(err)
	}
	if err := w.ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	id, _ := w.Request(Position{3, 0, 5}, Position{98, 0, 5}, walker.Name)
	if w.requests[id].job.filter.AcceptTile == nil {
		t.Fatal("expected a regional corridor")
	}
	got := settle(t, w, id)
	if got.Status != Ready {
		t.Fatalf("detour: %+v", got)
	}
	for _, p := range got.Points {
		if p[2] > 34 {
			return
		}
	}
	t.Fatalf("route crossed the closed gate: %v", got.Points)
}

func TestStepClearanceAndDirectedWater(t *testing.T) {
	for _, tc := range []struct {
		rise float32
		want PathStatus
	}{{.08, Ready}, {.16, Unreachable}} {
		_, w := testWorld(t, Source{Faces: append(floorRect(0, 0, 5, 4, 0), floorRect(5, 0, 10, 4, tc.rise)...)})
		id, _ := w.Request(Position{1, 0, 2}, Position{9, tc.rise, 2}, walker.Name)
		if got := settle(t, w, id).Status; got != tc.want {
			t.Errorf("step %.2f: %s, want %s", tc.rise, got, tc.want)
		}
	}
	swim := floorRect(0, 0, 32, 6, 2)
	for i := range swim {
		swim[i].Area = Swim
		swim[i].Depth = [3]float32{2, 2, 2}
	}
	dry := walker
	dry.Name = "land"
	dry.SwimSpeed = 0
	a, err := (TerrainBaker{}).Bake(context.Background(), Source{Faces: append(floorRect(0, 0, 32, 6, 0), swim...)}, []Profile{walker, dry}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Groups) != 1 {
		t.Fatal("identical clearance should share the bake")
	}
	w, err := Open(a, func(_, _ float32) Vec2 { return Vec2{2, 0} })
	if err != nil {
		t.Fatal(err)
	}
	left, right := Position{2, 1.27, 3}, Position{30, 1.27, 3}
	for _, tc := range []struct {
		p    string
		a, b Position
		want PathStatus
	}{{walker.Name, left, right, Ready}, {walker.Name, right, left, Unreachable}, {dry.Name, left, right, Unreachable}, {walker.Name, Position{-2, 0, 0}, right, Unreachable}} {
		id, _ := w.Request(tc.a, tc.b, tc.p)
		if got := settle(t, w, id).Status; got != tc.want {
			t.Errorf("%s %v -> %v: %s, want %s", tc.p, tc.a, tc.b, got, tc.want)
		}
	}
}

func TestIncrementalBakeAndCorruptLayer(t *testing.T) {
	src := Source{Faces: floorRect(0, 0, 85, 8, 0)}
	first, _ := testWorld(t, src)
	src.Cuts = []Box{{Center: Position{4, .5, 2}, Half: Position{.5, 1, 1}}}
	second, err := (TerrainBaker{}).Bake(context.Background(), src, []Profile{walker}, first)
	if err != nil {
		t.Fatal(err)
	}
	var changed, reused bool
	for i, tile := range second.Groups[0].Tiles {
		old := first.Groups[0].Tiles[i]
		if tile.Fingerprint != old.Fingerprint {
			changed = true
		} else if &tile.Layers[0].Data[0] == &old.Layers[0].Data[0] {
			reused = true
		}
	}
	if !changed || !reused {
		t.Fatal("expected both invalidated and reused tiles")
	}
	second.Groups[0].Tiles[0].Layers[0].Data[0] ^= 1
	if _, err = Open(second, nil); err == nil {
		t.Fatal("accepted corrupt compressed layer")
	}
}

func TestForecastLayerSizeAndLegacyBake(t *testing.T) {
	a, _ := testWorld(t, Source{Faces: floorRect(0, 0, 85, 8, 0)})
	resident, scratch, err := a.ContentCost()
	if err != nil {
		t.Fatal(err)
	}
	layer := &a.Groups[0].Tiles[0].Layers[0]
	original := *layer
	layer.DecodedBytes++
	if _, _, err := a.ContentCost(); err == nil {
		t.Fatal("forecast accepted a changed decoded size")
	}
	layer.Digest = layer.checksum()
	if _, err := Open(a, nil); err == nil {
		t.Fatal("install accepted a size different from the payload")
	}
	*layer = original
	for _, group := range a.Groups {
		for _, tile := range group.Tiles {
			for i := range tile.Layers {
				l := &tile.Layers[i]
				l.DecodedBytes = 0
				l.Digest = sha256.Sum256(l.Data)
			}
		}
	}
	r, s, err := a.ContentCost()
	if err != nil || r != resident || s != scratch {
		t.Fatalf("legacy forecast %d/%d, want %d/%d: %v", r, s, resident, scratch, err)
	}
	if _, err := Open(a, nil); err != nil {
		t.Fatal(err)
	}
}
