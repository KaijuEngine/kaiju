package mesh_terrain_workspace

import (
	"reflect"
	"runtime"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestTerrainRegionWorkspace(t *testing.T) {
	w, click, submit := inspectorControls(t)
	m, err := mt.Grid(8, 8, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = make([]int, len(m.Indices)/3)
	for i := len(m.Sections) / 2; i < len(m.Sections); i++ {
		m.Sections[i] = 73
	}
	w.session, err = mt.New("Region", m)
	if err != nil {
		t.Fatal(err)
	}
	w.selectTool("heightSculpt")
	pick := func(x matrix.Float) map[string]any {
		t.Helper()
		h, err := w.PickTerrain(map[string]any{"origin": matrix.Vec3{x, 3, 2.3}, "direction": []int{0, -1, 0}})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	before := pick(2.1)
	box := map[string]any{"min": []int{1, -2, 1}, "max": []int{3, 2, 3}}
	info, err := w.SetTerrainView(map[string]any{"region": box, "frame": true})
	if err != nil || info["previewTriangles"] != 32 || info["previewVertices"] != 25 || info["triangles"] != 128 || info["target"].(matrix.Vec3).Distance(matrix.Vec3{2, 0, 2}) > 2 {
		t.Fatalf("region: %v %+v", err, info)
	}
	after := pick(2.1)
	if before["hit"] != true || after["section"] != 73 || !reflect.DeepEqual(before, after) || pick(-3)["hit"] != false {
		t.Fatalf("incorrect face remap: %+v -> %+v", before, after)
	}
	v := &w.view
	op := w.op
	op.Brush.AdaptiveSize = .25
	if v.brushRadius(op) != 2 {
		t.Fatal("region changed adaptive brush size")
	}
	op.Brush.Column = true
	if _, ok := v.pickBrush(geometry.Ray{Origin: matrix.Vec3{-3, 5, 2}, Direction: matrix.Vec3{0, -1, 0}}, op); ok {
		t.Fatal("column brush picked through hidden terrain")
	}
	for _, opts := range []map[string]any{
		{"section": 88}, {"section": 1.5}, {"min": []int{2, 0, 0}, "max": []int{1, 1, 1}},
		{"min": []int{10, 10, 10}, "max": []int{11, 11, 11}}, {"clear": true, "section": 0},
	} {
		if _, err := w.SetTerrainView(map[string]any{"region": opts, "frame": true}); err == nil {
			t.Fatal("accepted invalid region", opts)
		}
		current, _ := w.TerrainView()
		if !reflect.DeepEqual(info, current) {
			t.Fatal("invalid region mutated preview", opts)
		}
	}
	w.selectTool("inspect")
	if len(v.picker.indices) != len(m.Indices) || v.region.source != nil {
		t.Fatal("inspect sees false boundaries")
	}
	w.selectTool("heightSculpt")
	if pick(-3)["hit"] != false {
		t.Fatal("region did not resume")
	}
	control, err := mt.New("Control", m)
	if err != nil {
		t.Fatal(err)
	}
	op = mt.Operation{Tool: "heightSculpt", Center: matrix.Vec3{.25, 0, 2}, Radius: 2, Strength: 1}
	for _, s := range []*mt.Session{control, w.session} {
		if err := s.Apply(op); err != nil {
			t.Fatal(err)
		}
	}
	v.refresh()
	if !reflect.DeepEqual(control.Mesh, w.session.Mesh) || w.session.Mesh.Positions[6*9+3][1] <= 0 || v.region.revision != w.session.Revision {
		t.Fatal("preview changed edit reach, lost hidden neighbors or was stale")
	}
	if !w.session.Undo() {
		t.Fatal("undo")
	}
	v.refresh()
	if pick(2.1)["hitFace"] != before["hitFace"] {
		t.Fatal("undo changed source face")
	}
	submit("regionSection", "73")
	click("regionByID")
	if len(v.picker.indices) != 64*3 || pick(-3)["hit"] != true {
		t.Fatal("section control")
	}
	click("regionClear")
	if v.region != nil || len(v.picker.indices) != 128*3 {
		t.Fatal("show all")
	}
	if _, err := w.SetTerrainView(map[string]any{"target": []int{1, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	submit("regionRadius", "1")
	click("regionNear")
	if v.activeRegion() == nil || len(v.picker.indices) >= 128*3 {
		t.Fatal("near target control")
	}
	h := inspectorMCP(w)
	inspectorRun(t, h, `t.set_view{region={section=0}}`)
	inspectorRun(t, h, `local a=t.view()
		assert(a.previewTriangles == 64 and a.region.active and a.region.section==0)`)
	inspectorRun(t, h, `t.set_view{region={clear=true}}`)
	inspectorRun(t, h, `assert(t.view().previewTriangles==128)`)
}

func BenchmarkTerrainRegion(b *testing.B) {
	m, err := mt.Grid(16000, 16000, 256, 256)
	if err != nil {
		b.Fatal(err)
	}
	box := matrix.Vec3MinMax{Min: matrix.Vec3{-500, -500, -500}, Max: matrix.Vec3{500, 500, 500}}
	for _, name := range []string{"Full", "Box"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				source := m
				var p terrainPicker
				if name == "Box" {
					source, _ = mt.RegionPreview(&m, &box, nil)
				}
				if err := p.sync(&source); err != nil {
					b.Fatal(err)
				}
				verts, indices := previewGeometry(&source, shaded, "")
				runtime.KeepAlive(verts)
				runtime.KeepAlive(indices)
			}
		})
	}
}
