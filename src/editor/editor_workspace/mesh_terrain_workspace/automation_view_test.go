package mesh_terrain_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
)

func terrainCameraFixture(t *testing.T) *Workspace {
	t.Helper()
	w := viewportWorkspace(t)
	m, err := mesh_terrain.Grid(4, 4, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"grass": {0, 1, 0, 1}, "rock": {1, 0, 1, 0}}
	m.Sections = []int{0, 1}
	w.session, err = mesh_terrain.New("View", m)
	if err != nil {
		t.Fatal(err)
	}
	w.Open()
	return w
}

func TestTerrainAutomationView(t *testing.T) {
	w := terrainCameraFixture(t)
	s, err := w.TerrainView()
	if err != nil || s["width"] != 500 || s["height"] != 300 || s["triangles"] != 2 || s["mode"] != "Shaded" {
		t.Fatalf("unexpected preview %+v: %v", s, err)
	}
	before, revision := w.op, w.session.Revision
	for _, mode := range displayNames {
		s, err = w.SetTerrainView(map[string]any{"mode": mode})
		if err != nil || s["mode"] != mode {
			t.Fatalf("cannot select %s: %v", mode, err)
		}
	}
	s, err = w.SetTerrainView(map[string]any{"mode": "mask", "channel": "rock", "eye": []any{0, 4, 3}, "target": []float64{0, 0, 0}})
	if err != nil || s["channel"] != "rock" || s["mode"] != "Mask" || s["zoom"] != matrix.Float(5) {
		t.Fatalf("setting view %+v: %v", s, err)
	}
	s, err = w.SetTerrainView(map[string]any{"yaw": 0, "pitch": -45, "zoom": 5, "pan": []int{1, 0}})
	if err != nil || !matrix.Vec3Approx(s["target"].(matrix.Vec3), matrix.Vec3Right()) {
		t.Fatalf("pan %+v: %v", s, err)
	}
	s, err = w.SetTerrainView(map[string]any{"orbit": matrix.Vec2{15, -12}})
	if err != nil || matrix.Abs(s["yaw"].(matrix.Float)-15) > .001 || matrix.Abs(s["pitch"].(matrix.Float)+57) > .001 || !matrix.Vec3Approx(s["target"].(matrix.Vec3), matrix.Vec3Right()) {
		t.Fatalf("orbit %+v: %v", s, err)
	}
	s, err = w.SetTerrainView(map[string]any{"frame": true, "mode": "Normals"})
	if err != nil || s["zoom"] == matrix.Float(5) || s["mode"] != "Normals" {
		t.Fatalf("frame %+v: %v", s, err)
	}
	if !reflect.DeepEqual(before, w.op) || w.session.Revision != revision {
		t.Fatal("view edits changed tool draft or session")
	}
}

func TestTerrainAutomationPicking(t *testing.T) {
	w := terrainCameraFixture(t)
	if _, err := w.SetTerrainView(map[string]any{"eye": []int{0, 4, 3}, "target": []int{0, 0, 0}}); err != nil {
		t.Fatal(err)
	}
	center, err := w.PickTerrain(nil)
	if err != nil || center["hit"] != true || center["point"].(matrix.Vec3).Length() > .0001 {
		t.Fatalf("center %+v: %v", center, err)
	}
	top, err := w.PickTerrain(map[string]any{"screen": []int{250, 125}})
	if err != nil || top["hit"] != true || top["point"].(matrix.Vec3)[2] >= 0 {
		t.Fatalf("screen pick did not use top-left pixels: %+v %v", top, err)
	}
	args := map[string]any{"origin": []int{1, 4, 0}, "direction": []int{0, -2, 0}, "channel": "grass"}
	pick, err := w.PickTerrain(args)
	if err != nil || pick["hit"] != true || pick["normal"] != matrix.Vec3Up() || pick["weight"] != matrix.Float(.75) ||
		pick["face"] != 1 || pick["hitFace"] != 2 || pick["section"] != 1 || pick["distance"] != matrix.Float(4) {
		t.Fatalf("world pick %+v: %v", pick, err)
	}
	args["limit"] = 3
	if miss, err := w.PickTerrain(args); err != nil || miss["hit"] != false {
		t.Fatalf("limit %+v: %v", miss, err)
	}
}

func TestTerrainAutomationViewGuards(t *testing.T) {
	w := terrainCameraFixture(t)
	before, _ := w.TerrainView()
	for _, bad := range []map[string]any{
		{"yaw": 44, "mode": "Invalid"}, {"mode": "Mask", "channel": "lost"}, {"target": []int{1, 2}}, {"eye": []int{0, 1, 0}},
		{"eye": []int{1, 2, 3}, "target": []int{1, 2, 3}}, {"zoom": 0}, {"frame": true, "zoom": 3}, {"pan": []any{nil, 2}}, {"unknown": true},
	} {
		if _, err := w.SetTerrainView(bad); err == nil {
			t.Errorf("accepted invalid view %v", bad)
		}
	}
	for _, bad := range []map[string]any{
		{"origin": []int{0, 1, 0}}, {"origin": []int{0, 1, 0}, "direction": []int{0, 0, 0}}, {"screen": []int{-1, 0}},
		{"screen": []int{500, 100}}, {"screen": []int{0, 0}, "origin": []int{0, 1, 0}}, {"limit": 0}, {"channel": "lost"},
	} {
		if _, err := w.PickTerrain(bad); err == nil {
			t.Errorf("accepted invalid pick %v", bad)
		}
	}
	after, _ := w.TerrainView()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("invalid inputs changed the camera")
	}
	w.session.BeginStroke()
	if _, err := w.SetTerrainView(map[string]any{"mode": "Wireframe"}); err == nil || !w.session.Stroking() {
		t.Fatal("view command interfered with an active stroke")
	}
	w.session.CancelStroke()
	w.preview = w.session.Clone()
	w.view.surface.data = shader_data_registry.Create("basic")
	defer func() { w.view.surface.data = nil }()
	a, err := w.TerrainCaptureFrame()
	if err != nil || !a.Trial {
		t.Fatalf("expected an active trial: %v", err)
	}
	w.preview = w.session.Clone()
	b, err := w.TerrainCaptureFrame()
	if err != nil || a == b {
		t.Fatal("same-revision replacement trial indistinguishable during capture")
	}
	if _, err := w.SetTerrainView(map[string]any{"orbit": []int{5, 1}}); err != nil {
		t.Fatal(err)
	}
	c, err := w.TerrainCaptureFrame()
	if err != nil || b == c || !c.Trial {
		t.Fatal("trial camera movement lost during capture")
	}
}
