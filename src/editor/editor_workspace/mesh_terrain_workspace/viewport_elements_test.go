package mesh_terrain_workspace

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestTerrainElementView(t *testing.T) {
	w := terrainCameraFixture(t)
	w.selectTool("inspect")
	s := w.session
	call := func(args map[string]any) {
		t.Helper()
		if _, err := w.SetTerrainView(map[string]any{"selection": args}); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	for _, mode := range elementModes[1:] {
		call(map[string]any{"mode": mode, "action": "all", "drag": "path", "frame": "geometry", "gizmo": "move", "snap": .25})
		n := len(w.view.elements.IDs)
		if n < 2 {
			t.Fatalf("%s has %d elements", mode, n)
		}
		pick, err := w.PickTerrain(map[string]any{"origin": []int{1, 6, 0}, "direction": []int{0, -1, 0}})
		if err != nil || pick["hit"] != true || pick["elementID"].(int) == 0 {
			t.Fatalf("%s pick %v %v", mode, pick, err)
		}
		id := pick["elementID"].(int)
		call(map[string]any{"ids": []int{id}})
		call(map[string]any{"action": "invertConnected"})
		if len(w.view.elements.IDs) != n-1 {
			t.Fatal(mode, "invertConnected")
		}
		call(map[string]any{"action": "connected"})
		if len(w.view.elements.IDs) != n {
			t.Fatal(mode, "connected")
		}
		call(map[string]any{"action": "clear"})
	}
	call(map[string]any{"mode": "face", "ids": []int{1}})
	rev := s.Revision
	for _, bad := range []map[string]any{{"mode": "bogus"}, {"action": "bad"}, {"snap": -2}, {"ids": []int{1000}}, {"locked": true, "ids": []int{2}}} {
		if _, err := w.SetTerrainView(map[string]any{"selection": bad, "mode": "Mask"}); err == nil || w.view.mode != shaded || !slices.Equal(w.view.elements.IDs, []int{1}) {
			t.Fatal("not atomic", bad)
		}
	}
	call(map[string]any{"action": "expand"})
	if len(w.view.elements.IDs) != 2 {
		t.Fatal("missing other triangle")
	}
	call(map[string]any{"action": "toggle", "ids": []int{2}})
	w.view.chooseEdit("extrude", .25)
	if w.preview == nil || w.op.Selection == nil || len(w.preview.Mesh.Indices) != 24 || s.Revision != rev {
		t.Fatal("missing extrusion preview")
	}
	if err := w.acceptToolPreview(); err != nil || !s.Undo() || len(s.Mesh.Indices) != 6 {
		t.Fatal("apply or undo", err)
	}
}

func TestTerrainElementToolMCP(t *testing.T) {
	w := terrainCameraFixture(t)
	set := func(ids []int) error {
		return w.SetTerrainTool(automation.TerrainToolInput{Revision: w.inspectorState()["revision"].(string), Tool: "transform", Settings: automation.Args{"selection": automation.Args{"vertices": ids, "action": "transform"}, "delta": []any{0, 1, 0}}})
	}
	if err := set([]int{9}); err == nil {
		t.Fatal("accepted bad ID")
	}
	if err := set([]int{2}); err != nil {
		t.Fatal(err)
	}
	if w.el("editVertices").UI.ToInput().Text() != "2" {
		t.Fatal("stored ID field did not sync")
	}
	if err := w.apply(); err != nil {
		t.Fatal(err)
	}
	first := 1
	if err := w.SetTerrainTool(automation.TerrainToolInput{Revision: w.inspectorState()["revision"].(string), Operation: &first}); err != nil {
		t.Fatal(err)
	}
	if !w.loaded || w.op.Selection == nil || !slices.Equal(w.op.Selection.Vertices, []int{2}) || w.session.Mesh.Positions[1][1] != 1 {
		t.Fatal("loaded element state")
	}
	if err := w.SetTerrainTool(automation.TerrainToolInput{Revision: w.inspectorState()["revision"].(string), Settings: automation.Args{"clear": []any{"selection"}}}); err != nil || w.op.Selection != nil {
		t.Fatal("clear", err)
	}
}

func TestTerrainElementGizmo(t *testing.T) {
	w := terrainCameraFixture(t)
	w.selectTool("transform")
	v := &w.view
	v.elements.Gizmo = "move"
	v.elements.Snap = .25
	p := v.gizmoPose()
	if p.target != "delta" {
		t.Fatalf("no transform handle %v", p)
	}
	ray := func(x matrix.Float) geometry.Ray {
		return geometry.Ray{Origin: p.center.Add(matrix.Vec3{x, 3, 3}), Direction: matrix.Vec3{0, -1, -1}.Normal()}
	}
	start := p.length * .7
	if !v.gizmoInput(ray(start), true) || !v.gizmoInput(ray(start+.47), false) || w.op.Delta[0] != .5 {
		t.Fatalf("axis move %v", w.op)
	}
	v.finishGizmo(true)
	if w.op.Delta != (matrix.Vec3{}) || w.preview != nil {
		t.Fatal("gizmo cancellation")
	}
}

func TestTerrainElementDiagnostics(t *testing.T) {
	w := terrainCameraFixture(t)
	w.selectTool("inspect")
	mesh := w.session.Mesh.Clone()
	for _, kind := range inspectorMaterials {
		_, err := w.SetTerrainView(map[string]any{"diagnostics": map[string]any{"material": kind, "override": "custom", "indices": "edge", "normalVectors": true, "tangentVectors": true, "polygonBorders": true, "uvSeams": true, "normalSeams": true, "tangentSeams": true, "tint": []float64{1, 0, .5}}})
		if err != nil || w.el("diagmaterial").UI.ToSelect().Value() != kind {
			t.Fatalf("diagnostic %s: %v", kind, err)
		}
		o := w.view.diagnostics
		verts, indices := previewGeometry(&w.session.Mesh, shaded, "")
		_, out, _ := o.surface(&w.session.Mesh, verts, indices, "mat")
		if kind == "transparent" && len(out) != 12 {
			t.Fatal("transparent back faces")
		}
	}
	before := w.view.diagnostics
	for _, bad := range []map[string]any{{"opacity": 1.5}, {"tint": []int{1, 2}}, {"indices": "bogus"}, {"normalLength": -1}, {"bogus": true}} {
		if _, err := w.SetTerrainView(map[string]any{"diagnostics": bad}); err == nil || w.view.diagnostics != before {
			t.Fatalf("bad diagnostics accepted %v", bad)
		}
	}
	l := before.scan(&mesh)
	if len(l.labels) != 5 || len(l.groups[diagWire].indices) != 10 || len(l.groups[diagBoundary].indices) != 8 || len(l.groups[diagBorder].indices) != 2 || len(l.groups[diagNormalVec].indices) != 8 || len(l.groups[diagTangentVec].indices) != 8 {
		t.Fatal("incorrect diagnostic counts")
	}
	if !reflect.DeepEqual(w.session.Mesh, mesh) {
		t.Fatal("inspection changed surface")
	}
	// Split one corner and perturb its UV and normal.
	mesh.Positions = append(mesh.Positions, mesh.Positions[0])
	mesh.Normals = append(mesh.Normals, matrix.Vec3Right())
	mesh.UVs = append(mesh.UVs, matrix.Vec2{.2, .5})
	mesh.Indices[3] = 4
	l = before.scan(&mesh)
	if len(l.groups[diagUV].indices) != 2 || len(l.groups[diagNormal].indices) != 2 || len(l.groups[diagBoundary].indices) != 8 {
		t.Fatal("seam not detected")
	}
}
