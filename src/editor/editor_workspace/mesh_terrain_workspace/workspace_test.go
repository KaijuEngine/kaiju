package mesh_terrain_workspace

import (
	"bytes"
	"html/template"
	"image"
	"image/png"
	"os"
	"path"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestTerrainControls(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("standalone", func(t *testing.T) { checkTerrainControls(t, nil) })
	for _, locale := range messages.Languages() {
		t.Run(locale.Tag, func(t *testing.T) {
			if err := messages.SetLocale(locale.Tag); err != nil {
				t.Fatal(err)
			}
			checkTerrainControls(t, messages)
		})
	}
}

func checkTerrainControls(t *testing.T, messages *localization.Messages) {
	tpl, err := template.New(path.Base(page)).Funcs(messages.TemplateFuncs()).ParseFiles("../../editor_embedded_content/editor_content/" + page)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err = tpl.Execute(&buf, layout(messages)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "editor.terrain.") {
		t.Fatal("unresolved terrain translation")
	}
	root, err := html.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	ids := make(map[string]map[string]string)
	w := Workspace{}
	callbacks := w.callbacks()
	for node := range root.Descendants() {
		attrs := map[string]string{}
		for _, a := range node.Attr {
			attrs[a.Key] = a.Val
			if strings.HasPrefix(a.Key, "on") && callbacks[a.Val] == nil {
				t.Errorf("unbound event %s=%s", a.Key, a.Val)
			}
		}
		if id := attrs["id"]; id != "" {
			if ids[id] != nil {
				t.Errorf("duplicate element %q", id)
			}
			ids[id] = attrs
		}
	}
	if messages.Locale() == "de" {
		// Row IDs and the underlying tool choices must survive localization.
		if help := ids["rowopSectionQuads"]["title"]; help == "" || help != messages.Text("editor.terrain.help.opSectionQuads") {
			t.Errorf("section resolution help not localized: %q", help)
		}
		scaleModes := choices("foliage", "plantScaling")
		if scaleModes[0] != "uniform" || terrainChoice(messages, scaleModes[0]) == scaleModes[0] {
			t.Errorf("expected localized caption and stable scale mode: %v", scaleModes)
		}
		if guidance := terrainInstruction(messages, instruction("drawSpline")); guidance == instruction("drawSpline") || strings.Contains(guidance, "editor.terrain.") {
			t.Errorf("untranslated spline instructions: %q", guidance)
		}
	}
	if ids["open"]["onclick"] != "open" || ids["sources"] != nil {
		t.Fatal("expected the Open Terrain button in place of the old source list")
	}
	for _, group := range groups {
		if ids["tab"+group]["onclick"] != "group" || ids["tab"+group]["data-group"] != group || ids["palette"+group] == nil {
			t.Errorf("missing palette %s", group)
		}
	}
	for _, tool := range terrain.Tools() {
		if ids["tool"+tool.ID]["data-tool"] != tool.ID {
			t.Errorf("no control for %s", tool.ID)
		}
		op := defaultOperation(tool.ID)
		if op.Tool != tool.ID || len(controls(op.Tool)) == 0 {
			t.Errorf("missing defaults %s", op.Tool)
		}
		for _, id := range controls(op.Tool) {
			if ids["row"+id] == nil && ids[id+"Panel"] == nil {
				t.Errorf("missing %s control %s", op.Tool, id)
			}
			if id == "opMode" && len(choices(op.Tool, id)) == 0 {
				t.Errorf("missing mode for %s", op.Tool)
			}
		}
	}
	for _, set := range []struct {
		model  any
		fields []field
	}{
		{&terrain.Document{}, documentFields}, {&terrain.Layer{}, layerFields},
		{&terrain.Operation{}, toolFields}, {&terrain.Foliage{}, speciesFields},
	} {
		for _, f := range set.fields {
			v := fieldValue(set.model, f.ID)
			if !v.IsValid() || !v.CanSet() {
				t.Fatalf("no writable property %q", f.ID)
			}
			if f.Help == "" {
				t.Errorf("missing field help %s", f.ID)
			}
			if f.Kind == "select" && v.Kind() != reflect.String {
				t.Errorf("expected options for %s", f.ID)
			}
			if f.Kind == "check" && v.Kind() != reflect.Bool {
				t.Errorf("expected checkbox for %s", f.ID)
			}
			for i := range max(1, len(f.Axes())) {
				id := f.ID
				if f.Axes() != nil {
					id += strconv.Itoa(i)
				}
				if ids[id]["data-field"] != f.ID || ids[id]["data-kind"] != f.Kind || ids[id]["onsubmit"] != "field" && ids[id]["onchange"] != "field" {
					t.Errorf("missing binding %s", id)
				}
			}
		}
	}
}

func TestTerrainCompactWindow(t *testing.T) {
	const width, height = 920, 560
	db, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h := engine.NewHost("Terrain", nil, db)
	*h.TextureCache() = rendering.NewTextureCache(nil, db)
	if _, err := h.TextureCache().InsertRawTexture("editor/ui/workspace/square.png", []byte{255, 255, 255, 255}, 1, 1, textures.TextureFilterLinear); err != nil {
		t.Fatal(err)
	}
	h.Window = windowing.NewHeadless(width, height)
	h.UIUpdater, h.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	h.UIThreads().Start()
	h.Threads().Start()
	t.Cleanup(h.UIThreads().Stop)
	t.Cleanup(h.Threads().Stop)
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.Close() })
	w := new(Workspace)
	if err := w.Initialize(&viewportTestEditor{host: h, files: &fs}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Shutdown)
	w.Open()
	w.apply()
	checkLayout := func(ids ...string) {
		t.Helper()
		for range 6 {
			h.Window.Cursor.Poll()
			h.UIUpdater.Update(1.0 / 60)
			h.UILateUpdater.Update(1.0 / 60)
			h.WorkGroup().Execute(matrix.TransformWorkGroup, h.Threads())
			h.WorkGroup().Execute(matrix.TransformResetWorkGroup, h.Threads())
			h.Window.Mouse.EndUpdate()
			w.Update(1.0 / 60)
		}
		for _, id := range ids {
			el := w.el(id)
			size := el.UI.Layout().PixelSize()
			pos := el.UI.Entity().Transform.WorldPosition()
			if !el.UI.IsActive() || size[0] <= 0 || size[1] <= 0 || matrix.Abs(pos[0])+size[0]/2 > width/2+1 || matrix.Abs(pos[1])+size[1]/2 > height/2+1 {
				t.Errorf("%s at %v with size %v out of compact bounds", id, pos, size)
			}
		}
	}
	checkLayout("title", "open", "tabCreate", "tabFoliage", "compile", "publish", "layers", "apply", "viewport", "layerOpacity")
	w.selectTool("foliage")
	w.el("tools").UI.ToPanel().SetScrollY(600)
	if err := w.PreviewTerrain(w.session.Clone()); err != nil {
		t.Fatal(err)
	}
	checkLayout("trialLabel", "acceptProposal", "cancel")
}

func inspectorControls(t *testing.T) (w *Workspace, click func(string), submit func(string, string)) {
	t.Helper()
	w = viewportWorkspace(t)
	w.Open()
	click = func(id string) { t.Helper(); w.el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	submit = func(id, value string) {
		t.Helper()
		u := w.el(id).UI
		u.ToInput().SetTextWithoutEvent(value)
		u.ExecuteEvent(ui.EventTypeSubmit)
	}
	return
}

func TestTerrainInspectorWorkflow(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "8")
	submit("opSize0", "16")
	submit("opSize2", "16")
	click("preview")
	if w.preview == nil || len(w.preview.Mesh.Positions) != 81 || w.session.Dirty || len(w.session.Mesh.Positions) != 0 {
		t.Fatal("preview leaked into the editable document")
	}
	if w.Save() == nil {
		t.Fatal("unaccepted preview allowed saving")
	}
	submit("opSegments", "6")
	if w.preview == nil || len(w.preview.Mesh.Positions) != 49 {
		t.Fatal("preview failed to follow settings")
	}
	click("cancel")
	if w.preview != nil || w.session.Undo() {
		t.Fatal("discarded preview left history")
	}
	submit("opSegments", "8")
	click("preview")
	click("apply")
	if n := len(w.session.Mesh.Positions); n != 81 || len(w.session.Layers()) != 2 || w.session.Active != 1 {
		t.Fatalf("create yielded %d vertices, active %d", n, w.session.Active)
	}
	click("undo")
	if len(w.session.Mesh.Indices) != 0 || w.session.Dirty || len(w.session.Layers()) != 1 || w.session.Active != 0 {
		t.Fatal("one undo should remove the initial surface and its sculpt layer")
	}
	click("redo")
	if len(w.session.Mesh.Positions) != 81 || len(w.session.Layers()) != 2 || w.session.Active != 1 {
		t.Fatal("one redo should restore the initial surface and select its sculpt layer")
	}
	click("tabModifiers")
	click("toolnoise")
	submit("opStrength", "3.5")
	click("apply")
	if len(w.session.Layer(1).Operations) != 1 {
		t.Fatal("failed to add noise")
	}
	w.operationAction("load")
	submit("opStrength", "1.25")
	click("tryUpdate")
	if w.preview == nil || w.preview.Layer(1).Operations[0].Strength != 1.25 || w.session.Layer(1).Operations[0].Strength != 3.5 {
		t.Fatal("replacement preview was not isolated")
	}
	click("apply")
	if w.preview != nil || len(w.session.Layer(1).Operations) != 1 {
		t.Fatal("preview acceptance appended instead of replacing")
	}
	if w.session.Layer(1).Operations[0].Strength != 1.25 {
		t.Fatal("did not replace the selected operation")
	}
	w.operationAction("hide")
	for _, p := range w.session.Mesh.Positions {
		if p[1] != 0 {
			t.Fatal("hidden operation still displaced terrain")
		}
	}
	w.operationAction("hide")
	w.layerAction("group")
	if len(w.session.Layers()) != 3 {
		t.Fatal("failed to group noise")
	}
	w.layerAction("ungroup")
	if len(w.session.Layers()) != 2 {
		t.Fatal("failed to ungroup noise")
	}
	row := w.el("layers").Children[2]
	row.Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	row.Children[2].UI.ExecuteEvent(ui.EventTypeClick)
	submit("layerOpacity", "0.25")
	if !w.session.Layer(1).Locked || w.session.Layer(1).Opacity != 1 {
		t.Fatal("lock did not prevent opacity edit")
	}
	row.Children[2].UI.ExecuteEvent(ui.EventTypeClick)
	submit("layerOpacity", "0.25")
	click("save")
	if w.session.Path == "" || w.session.Dirty {
		t.Fatal("failed to save")
	}
	savedPath := w.session.Path
	click("new")
	w.OpenTerrainSource(savedPath)
	if len(w.session.Layers()) != 2 || w.session.Layer(1).Opacity != .25 || w.session.Layer(1).Operations[0].Strength != 1.25 {
		t.Fatal("failed to reopen terrain changes")
	}
	for _, group := range groups {
		click("tab" + group)
		if w.el("palette" + group).HasClass("hidden") {
			t.Fatalf("%s palette hidden", group)
		}
		for _, entry := range terrain.Tools() {
			if entry.Group == group {
				click("tool" + entry.ID)
				if w.op.Tool != entry.ID {
					t.Errorf("%s selected %s", entry.ID, w.op.Tool)
				}
			}
		}
	}
}

func TestTerrainBooleanTunnel(t *testing.T) {
	w, click, submit := inspectorControls(t)
	click("tabShapes")
	click("toolbox")
	w.el("opShapePivot").UI.ToSelect().PickOptionByLabel("center")
	submit("opSize0", "12")
	submit("opSize1", "8")
	submit("opSize2", "12")
	click("apply")
	if len(w.session.Mesh.Indices) != 36 {
		t.Fatal("expected a solid box")
	}
	click("tabModifiers")
	click("toolboolean")
	if w.el("rowopCutter").HasClass("hidden") || !w.el("rowopDelta").HasClass("hidden") || !w.el("rowopSegments").HasClass("hidden") {
		t.Fatal("unexpected built-in box controls")
	}
	w.el("opMode").UI.ToSelect().PickOptionByLabel("subtract")
	submit("opCenter0", "0.8")
	submit("opCenter1", "-0.5")
	submit("opSize0", "3")
	submit("opSize1", "24")
	submit("opSize2", "3")
	submit("opRotation0", "90")
	origin := matrix.Vec3{.8, -.5, 0}
	checkTunnel := func() {
		t.Helper()
		for _, dir := range []matrix.Vec3{matrix.Vec3Forward(), matrix.Vec3Backward()} {
			if h, ok := w.view.picker.pick(geometry.Ray{Origin: origin, Direction: dir}, 20); ok {
				t.Fatalf("tunnel blocked at %v", h.point)
			}
		}
		for _, dir := range []matrix.Vec3{matrix.Vec3Up(), matrix.Vec3Down()} {
			h, ok := w.view.picker.pick(geometry.Ray{Origin: origin, Direction: dir}, 20)
			if !ok || matrix.Abs(h.point.Distance(origin)-1.5) > .01 || h.normal.Dot(dir) > -.9 {
				t.Fatalf("tunnel missing inward-facing wall in direction %v, hit %+v", dir, h)
			}
		}
		h, ok := w.view.picker.pick(geometry.Ray{Origin: origin.Add(matrix.Vec3Up().Scale(10)), Direction: matrix.Vec3Down()}, 20)
		if !ok || matrix.Abs(h.point.Y()-4) > .01 {
			t.Fatal("tunnel lost its roof")
		}
	}
	click("preview")
	if w.preview == nil || len(w.session.Mesh.Indices) != 36 {
		t.Fatal("box preview failed or modified the source")
	}
	checkTunnel()
	w.el("opCutter").UI.ToSelect().PickOptionByLabel("cylinder")
	if w.el("rowopSegments").HasClass("hidden") {
		t.Fatal("curved cutter lacks segment control")
	}
	submit("opSegments", "12")
	if w.preview == nil || len(w.preview.Mesh.Indices) <= 36 {
		t.Fatalf("cylinder failed: %s", w.el("status").InnerLabel().Text())
	}
	checkTunnel()
	click("apply")
	if w.preview != nil || w.session.Layer(1).Operations[0].Cutter != "cylinder" {
		t.Fatal("cylinder was not committed to its layer")
	}
	checkTunnel()
	click("undo")
	if len(w.session.Mesh.Indices) != 36 {
		t.Fatal("undo did not restore the solid box")
	}
	click("redo")
	checkTunnel()
	click("undo")

	// Model a mesh snapshot returned by Content with a nonzero pivot.
	cutter, err := terrain.New("Cutter", terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	if err = cutter.Apply(terrain.Operation{Tool: "box", Center: matrix.Vec3Right(), Size: matrix.Vec3One()}); err != nil {
		t.Fatal(err)
	}
	cutter.Mesh.Pivot = matrix.Vec3Right()
	w.op.Source = &cutter.Mesh
	w.showTool()
	if !w.el("rowopCutter").HasClass("hidden") || !w.el("rowopSize").HasClass("hidden") || !w.el("rowopRadius").HasClass("hidden") || w.el("rowopScale").HasClass("hidden") || w.el("rowopDelta").HasClass("hidden") {
		t.Fatal("unexpected source cutter controls")
	}
	w.place(origin, matrix.Vec3Up())
	submit("opScale0", "3")
	submit("opScale1", "24")
	submit("opScale2", "3")
	if w.op.Delta != origin.Subtract(cutter.Mesh.Pivot) {
		t.Fatal("click did not move the cutter pivot")
	}
	click("preview")
	if w.preview == nil {
		t.Fatal("failed to preview source mesh")
	}
	checkTunnel()
	w.asset("source", true)
	if w.el("rowopCutter").HasClass("hidden") || w.op.Source != nil {
		t.Fatal("clearing source did not restore built-in controls")
	}
}

func TestTerrainCaveGuide(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSize0", "20")
	submit("opSize1", "1")
	submit("opSize2", "20")
	submit("opSegments", "32")
	click("apply")
	click("toolheightSculpt")
	submit("opRadius", "7")
	submit("opStrength", "6")
	submit("opFalloff", "1")
	click("apply")
	w.layerAction("add")
	submit("layerName", "Cave")
	click("tabModifiers")
	click("toolboolean")
	w.el("opMode").UI.ToSelect().PickOptionByLabel("subtract")
	w.el("opCutter").UI.ToSelect().PickOptionByLabel("cylinder")
	submit("opCenter1", "2.5")
	submit("opCenter2", "-3")
	submit("opSize0", "3")
	submit("opSize1", "10")
	submit("opSize2", "3")
	submit("opRotation0", "90")
	submit("opSegments", "16")
	click("preview")
	if w.preview == nil {
		t.Fatal(w.el("status").InnerLabel().Text())
	}
	// Look along the cave axis from beyond the entrance.
	ray := geometry.Ray{Origin: matrix.Vec3{.1, 2.6, -10}, Direction: matrix.Vec3Backward()}
	if h, ok := w.view.picker.pick(ray, 20); !ok || matrix.Abs(h.point.Z()-2) > .01 {
		t.Fatalf("missing back wall of the cave, hit %+v", h)
	}
	click("apply")
	w.operationAction("load")
	submit("opSize1", "16")
	submit("opCenter2", "0")
	w.operationAction("update")
	if h, ok := w.view.picker.pick(ray, 20); ok {
		t.Fatalf("tunnel still blocked after extending the cutter, hit %+v", h)
	}
	// Subdivide the downward-facing ceiling without touching the floor.
	ray = geometry.Ray{Origin: matrix.Vec3{.1, 2.6, -1.5}, Direction: matrix.Vec3Up()}
	h, ok := w.view.picker.pick(ray, 2)
	if !ok || h.normal.Y() >= 0 {
		t.Fatal("missing tunnel ceiling")
	}
	click("toolremesh")
	w.el("opMode").UI.ToSelect().PickOptionByLabel("tessellate")
	for _, axis := range []string{"opSize0", "opSize1", "opSize2"} {
		submit(axis, "0")
	}
	submit("opRadius", "1.2")
	w.place(h.point, h.normal)
	submit("opFrequency", "0.25")
	submit("opIterations", "2")
	before := len(w.session.Mesh.Positions)
	click("preview")
	if w.preview == nil || len(w.preview.Mesh.Positions) <= before {
		t.Fatal("ceiling subdivision failed")
	}
	for _, p := range w.preview.Mesh.Positions[before:] {
		if p.Distance(h.point) > 1.201 {
			t.Fatalf("ceiling refinement leaked into other geometry at %v", p)
		}
	}
}

func TestTerrainSparseSubdivision(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSize0", "16")
	submit("opSize2", "16")
	submit("opSegments", "16")
	click("apply")
	base := len(w.session.Mesh.Positions)
	click("tabModifiers")
	click("toolremesh")
	if w.el("opMode").UI.ToSelect().Value() != "remesh" {
		t.Fatal("expected adaptive remeshing by default")
	}
	w.el("opMode").UI.ToSelect().PickOptionByLabel("tessellate")
	for _, axis := range []string{"opSize0", "opSize1", "opSize2"} {
		submit(axis, "0")
	}
	if w.el("opMode").UI.ToSelect().Value() != "tessellate" || w.el("labelopFrequency").InnerLabel().Text() != "Target edge" {
		t.Fatal("missing subdivision controls")
	}
	submit("opRadius", "2.3")
	submit("opCenter0", "2")
	submit("opCenter2", "-1")
	submit("opFrequency", "0.6")
	submit("opIterations", "2")
	click("preview")
	if w.preview == nil || len(w.preview.Mesh.Positions) <= base || len(w.session.Mesh.Positions) != base {
		t.Fatal("expected local subdivision in preview only")
	}
	for _, p := range w.preview.Mesh.Positions[base:] {
		if p.Distance(matrix.Vec3{2, 0, -1}) > 2.3 {
			t.Fatalf("unexpected extra vertex %v outside the local brush", p)
		}
	}
	submit("opFrequency", "2")
	if w.preview == nil || len(w.preview.Mesh.Positions) != base {
		t.Fatal("target edge length should stop refinement above the longest edge")
	}
	submit("opFrequency", "0.35")
	click("apply")
	if len(w.session.Mesh.Positions) <= base {
		t.Fatal("subdivision lost on apply")
	}
	click("undo")
	if len(w.session.Mesh.Positions) != base {
		t.Fatal("undo did not restore the original grid")
	}
}

func TestFieldEditing(t *testing.T) {
	op := defaultOperation("offset")
	for id, text := range map[string]string{"opStrength": "-0.25", "opCenter": "2, 3, 4", "brushSphereCenter": "0 0 0", "brushConnected": "true", "opIterations": "2", "brushSlope": "34.2", "opChannel": "grass"} {
		v := fieldValue(&op, id)
		if err := setValue(v, text); err != nil {
			t.Fatal(id, err)
		}
		if err := setValue(v, fieldText(v)); err != nil {
			t.Fatal(id, err)
		}
	}
	if op.Strength != -.25 || op.Center != (matrix.Vec3{2, 3, 4}) || op.Brush.SphereCenter == nil || !op.Brush.Connected || op.Iterations != 2 || *op.Brush.Slope != 34.2 || op.Channel != "grass" {
		t.Fatal(op)
	}
	for id, text := range map[string]string{"opCenter": "1 2 NaN", "opStrength": "-Inf", "opIterations": "2.5"} {
		if setValue(fieldValue(&op, id), text) == nil {
			t.Errorf("accepted invalid %s for %s", text, id)
		}
	}
	if op.Center != (matrix.Vec3{2, 3, 4}) || op.Strength != -.25 || op.Iterations != 2 {
		t.Error("invalid field partially changed the tool")
	}
	if err := setValue(fieldValue(&op, "brushSphereCenter"), ""); err != nil || op.Brush.SphereCenter != nil {
		t.Error("could not clear locked center")
	}
}

func TestEditAttributesScope(t *testing.T) {
	w := viewportWorkspace(t)
	w.Open()
	// Two right-angle seams with split vertices. Each seam belongs to a
	// different section so a scoped preview must preserve the other one.
	m := terrain.Mesh{
		Positions: []matrix.Vec3{
			{}, {0, 0, 1}, {1, 0, 0}, {}, {1, 0, 0}, {0, 1, 0},
			{3, 0, 0}, {3, 0, 1}, {4, 0, 0}, {3, 0, 0}, {4, 0, 0}, {3, 1, 0},
		},
		Indices:  []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11},
		Sections: []int{7, 7, 8, 8},
	}
	s, err := terrain.New("Seams", m)
	if err != nil {
		t.Fatal(err)
	}
	w.replace(s)
	click := func(id string) { w.el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	click("tabEdit")
	click("tooleditAttributes")
	if w.el("opMode").UI.ToSelect().Value() != "all" || !w.el("rowopSection").HasClass("hidden") {
		t.Fatal("expected global smoothing by default")
	}
	click("preview")
	if w.preview == nil || w.preview.Mesh.Normals[0] != w.preview.Mesh.Normals[3] || w.preview.Mesh.Normals[6] != w.preview.Mesh.Normals[9] {
		t.Fatal("global preview left hard seams")
	}
	click("cancel")
	w.el("opMode").UI.ToSelect().PickOptionByLabel("section")
	if w.el("rowopSection").HasClass("hidden") {
		t.Fatal("section picker missing")
	}
	field := w.el("opSection").UI
	field.ToInput().SetTextWithoutEvent("8")
	field.ExecuteEvent(ui.EventTypeSubmit)
	click("apply")
	if s.Mesh.Normals[0] == s.Mesh.Normals[3] || s.Mesh.Normals[6] != s.Mesh.Normals[9] {
		t.Fatal("failed to limit smoothing to the selected section")
	}
	w.Undo()
	if s.Mesh.Normals[6] == s.Mesh.Normals[9] {
		t.Fatal("undo left the smoothed seam")
	}
	grid, err := terrain.Grid(8, 8, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	grid.Sections = []int{5, 5}
	s, err = terrain.New("Grid", grid)
	if err != nil {
		t.Fatal(err)
	}
	w.replace(s)
	click("tabEdit")
	click("tooleditAttributes")
	w.view.update(0)
	mouse := &w.Host.Window.Mouse
	mouse.SetPosition(740, 360, 1280, 720)
	mouse.SetDown(hid.MouseButtonLeft)
	w.view.update(0)
	if w.op.Mode != "section" || w.op.Section != 5 || w.el("opSection").UI.ToInput().Text() != "5" {
		t.Fatalf("click did not pick the section under the pointer: %s", w.view.readout)
	}
}

func TestWorkspaceDraftChanges(t *testing.T) {
	w := viewportWorkspace(t)
	w.Open()
	if len(w.UnsavedChanges()) != 0 {
		t.Fatal("fresh workspace should be clean")
	}
	if err := w.session.Apply(defaultOperation("rectangle")); err != nil {
		t.Fatal(err)
	}
	if len(w.UnsavedChanges()) != 1 {
		t.Fatal("missing pending terrain source")
	}
	w.Undo()
	if len(w.UnsavedChanges()) != 0 {
		t.Fatal("undo left the blank source dirty")
	}
	w.Redo()
	if len(w.UnsavedChanges()) != 1 {
		t.Fatal("redo lost pending source")
	}
}

func TestArtistTextureInput(t *testing.T) {
	w, click, _ := inspectorControls(t)
	click("toolheightmap")
	files := w.ed.ProjectFileSystem()
	if err := files.MkdirAll("Content", 0755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 2, 2))
	img.Pix[1] = 255
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	cc := content_database.CachedContent{Path: "Content/Hill.png", Config: content_database.ContentConfig{ID: "hill", Type: "Texture"}}
	if err := files.WriteFile(cc.Path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	w.ed.Cache().IndexCachedContent(cc)
	if w.el("rasterPanel").HasClass("hidden") || w.el("pickTexture").Attribute("data-asset") != "texture" {
		t.Fatal("project texture picker unavailable")
	}
	// Simulate the Content picker returning the project's texture ID.
	w.loadTexture(cc.Id())
	if w.op.Raster == nil || w.op.Raster.Values[1] != 1 {
		t.Fatal(w.el("status").InnerLabel().Text())
	}
	cc.Missing = true
	w.ed.Cache().IndexCachedContent(cc)
	w.loadTexture(cc.Id())
	if w.op.Raster == nil || !strings.Contains(w.el("status").InnerLabel().Text(), "project texture") {
		t.Fatal("missing texture did not report an error and preserve the snapshot")
	}
	click("apply")
	if len(w.session.Mesh.Indices) == 0 || w.session.Layer(0).Operations[0].Raster.Values[1] != 1 {
		t.Fatal("texture snapshot did not reach the terrain layer")
	}
}

func TestArtistConditionalOperationControls(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "6")
	submit("opSectionsX", "2")
	click("apply")
	check := func(op terrain.Operation, field, value string) {
		t.Helper()
		draft, err := w.TerrainSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		if err = draft.Apply(op); err != nil {
			t.Fatal(err)
		}
		if err = w.ApplyTerrain(draft); err != nil {
			t.Fatal(err)
		}
		click("loadOperation")
		if w.el("row" + field).HasClass("hidden") {
			t.Fatalf("%s lacks %s in mode %q", op.Tool, field, op.Mode)
		}
		id := field
		if field == "opNormal" || field == "opDelta" || field == "opScale" {
			id += "0"
		}
		submit(id, value)
		click("updateOperation")
		readback, err := w.TerrainSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		got := readback.Layer(readback.Active).Operations[w.operation]
		property := fieldValue(&got, field)
		if property.Kind() == reflect.Array {
			property = property.Index(0)
		}
		if fieldText(property) != value {
			t.Fatalf("%s.%s edit lost, got %s, status %s", op.Tool, field, fieldText(property), w.el("status").InnerLabel().Text())
		}
		click("undo")
		click("undo")
	}
	for _, name := range []string{"paint", "vertexPaint"} {
		op := terrain.DefaultOperation(name)
		op.Mode = "lasso"
		op.Points = []matrix.Vec3{{-5, 0, -5}, {6, 0, 1}, {-5, 0, 6}}
		check(op, "opNormal", "0.375")
	}
	check(terrain.Operation{Tool: "editAttributes", Mode: "section", Section: 0}, "opSection", "1")
	cutter, err := terrain.New("Cutter", terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	if err = cutter.Apply(terrain.Operation{Tool: "box", Size: matrix.Vec3{4, 4, 4}}); err != nil {
		t.Fatal(err)
	}
	op := terrain.DefaultOperation("boolean")
	op.Mode, op.Cutter = "subtract", "cylinder"
	check(op, "opSegments", "12")
	op.Source = &cutter.Mesh
	check(op, "opDelta", "0.375")
	check(op, "opScale", "0.75")
}

func TestArtistProposalControls(t *testing.T) {
	w, click, submit := inspectorControls(t)
	draft, err := w.TerrainSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err = draft.ApplyBase(terrain.Operation{Tool: "rectangle", Size: matrix.Vec3{10, 1, 10}, Segments: 8}); err != nil {
		t.Fatal(err)
	}
	submit("opSegments", "6")
	click("preview")
	artist := w.preview
	if artist == nil || w.PreviewTerrain(draft) == nil || w.ApplyTerrain(draft) == nil || w.ShowTerrain("", "New") == nil {
		t.Fatal("automation replaced an artist preview")
	}
	if w.preview != artist || w.proposal != nil || len(w.preview.Mesh.Positions) != 49 || w.session.Dirty {
		t.Fatal("automation modified the document or the artist preview")
	}
	click("cancel")
	click("tabFoliage")
	if err = w.PreviewTerrain(draft); err != nil {
		t.Fatal(err)
	}
	if w.el("trialPanel").HasClass("hidden") || w.el("acceptProposal").HasClass("hidden") || !w.el("applyPanel").HasClass("hidden") {
		t.Fatal("missing proposal controls in the foliage palette")
	}
	click("tabCreate")
	submit("opSegments", "2")
	click("preview")
	click("apply")
	if w.preview != draft || w.proposal != draft || w.session.Dirty || len(w.session.Mesh.Positions) != 0 {
		t.Fatal("tool actions replaced or accepted the proposal")
	}
	click("cancel")
	if w.proposal != nil || w.preview != nil || w.session.Undo() {
		t.Fatal("discarding a proposal left history")
	}
	if err = w.PreviewTerrain(draft); err != nil {
		t.Fatal(err)
	}
	click("acceptProposal")
	if w.proposal != nil || w.preview != nil || len(w.session.Mesh.Positions) != 81 || !w.session.Dirty || w.session.Active != 1 {
		t.Fatal("proposal acceptance failed")
	}
	click("undo")
	if w.session.Dirty || len(w.session.Mesh.Positions) != 0 {
		t.Fatal("acceptance should be undoable as one edit")
	}
}

func TestArtistTerrainHandoff(t *testing.T) {
	w, click, submit := inspectorControls(t)
	draft, err := w.TerrainSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(draft.ApplyBase(terrain.Operation{Tool: "rectangle", Size: matrix.Vec3{16, 1, 16}, Segments: 16}))
	must(draft.Apply(terrain.Operation{Tool: "attribute", Channel: "Pine", Value: .75}))
	must(draft.AddLayer("Watershed"))
	must(draft.Apply(terrain.Operation{
		Tool: "spline", Label: "River", Radius: 3, Strength: 1,
		Points: []matrix.Vec3{{-5, 0, 0}, {0, 1, 0}, {5, 0, 0}},
	}))
	must(w.ApplyTerrain(draft))
	click("loadOperation")
	if w.el("opLabel").UI.ToInput().Text() != "River" || w.el("pointsPanel").HasClass("hidden") {
		t.Fatal("could not load named spline")
	}
	submit("pointIndex", "2")
	if w.el("point1").UI.ToInput().Text() != "1" {
		t.Fatal("did not load selected point")
	}
	submit("opLabel", "North fork")
	submit("point1", "2.5")
	click("pointInsert")
	click("pointEarlier")
	click("pointRemove")
	click("tryUpdate")
	if w.preview == nil || w.preview.Layer(2).Operations[0].Points[1].Y() != 2.5 || w.session.Layer(2).Operations[0].Points[1].Y() != 1 {
		t.Fatal("spline draft was lost or leaked into live terrain")
	}
	click("updateOperation")
	click("channelView")
	if w.view.mode != mask || w.view.channel != "Pine" {
		t.Fatal("missing named channel inspection")
	}
	click("channelMask")
	if w.op.Mask != "Pine" {
		t.Fatal("active tool mask not set")
	}
	click("channelLayer")
	click("toollattice")
	click("pointAdd")
	if len(w.op.Points) != 125 || w.op.Points[20] != matrix.Vec3Up() || !w.el("pointOrder").HasClass("hidden") {
		t.Fatal("incorrect lattice initialization")
	}
	submit("pointIndex", "7")
	submit("point0", "-0.875")
	click("apply")
	click("save")
	if w.session.Path == "" || w.session.Dirty {
		t.Fatal(w.el("status").InnerLabel().Text())
	}
	savedPath := w.session.Path
	click("new")
	w.OpenTerrainSource(savedPath)
	readback, err := w.TerrainSnapshot()
	must(err)
	if readback.Active != 2 || readback.Layer(2).Mask != "Pine" || len(readback.Layer(2).Operations) != 2 {
		t.Fatal("layer settings did not survive save and reopen")
	}
	ops := readback.Layer(2).Operations
	if ops[0].Label != "North fork" || ops[0].Points[1].Y() != 2.5 || len(ops[0].Points) != 3 || ops[1].Points[6].X() != -.875 {
		t.Fatal("saved artist edits not visible in automation readback")
	}
	click("loadOperation")
	submit("point0", "1.25")
	readback.Layer(2).Operations[1].Label = "New lattice"
	must(w.ApplyTerrain(readback))
	click("toollattice")
	click("updateOperation")
	if w.session.Layer(2).Operations[1].Label != "New lattice" {
		t.Fatal("stale selection replaced an updated operation")
	}
}

func TestArtistPinHandoff(t *testing.T) {
	w, click, submit := inspectorControls(t)
	draft, err := w.TerrainSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err = draft.ApplyBase(terrain.Operation{Tool: "rectangle", Size: matrix.Vec3{16, 1, 16}, Segments: 8}); err != nil {
		t.Fatal(err)
	}
	if err = draft.Apply(terrain.Operation{Tool: "attribute", Channel: "Pine", Value: 1}); err != nil {
		t.Fatal(err)
	}
	if err = draft.Edit(func(d *terrain.Document) error {
		d.Foliage = []terrain.Foliage{{Name: "Spruce", Mesh: "test-mesh"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = draft.EditFoliage(0, terrain.FoliageEdit{Action: "single", Center: matrix.Vec3Right()}); err != nil {
		t.Fatal(err)
	}
	if err = w.ApplyTerrain(draft); err != nil {
		t.Fatal(err)
	}
	click("tabFoliage")
	click("channelPlant")
	submit("plantName", "Cedar")
	click("pinSelect")
	if !w.plants.selected[w.session.Placements[0].Candidate] || w.el("pinPanel").HasClass("hidden") {
		t.Fatal("pin was not selectable")
	}
	w.el("pin0").UI.ToInput().SetTextWithoutEvent("-3.25")
	click("pinMove")
	readback, err := w.TerrainSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	f := readback.Doc.Foliage[0]
	if f.Name != "Cedar" || f.Mask != "Pine" || len(f.Pins) != 1 || readback.Placements[0].Position.X() != -3.25 {
		t.Fatal("species and pin edits missing in automation readback")
	}
	click("pinReset")
	if len(w.session.Placements) != 0 {
		t.Fatal("manual pin not removed")
	}
	click("undo")
	if len(w.session.Placements) != 1 {
		t.Fatal("pin removal not undoable")
	}
}

type pickerEditor struct {
	*viewportTestEditor
	blurCount int
}

func (ed *pickerEditor) BlurInterface()                                       { ed.blurCount++ }
func (ed *pickerEditor) FocusInterface()                                      { ed.blurCount-- }
func (ed *pickerEditor) ContentPreviewer() *content_previews.ContentPreviewer { return nil }

func TestTerrainPickerCancel(t *testing.T) {
	w, click, _ := inspectorControls(t)
	ed := &pickerEditor{viewportTestEditor: w.ed.(*viewportTestEditor)}
	w.ed = ed
	db := w.Host.AssetDatabase().(*assets.MockDatabase)
	for _, name := range []string{"content_selector_overlay.go.html", "modal.css", "picker.css"} {
		path := "editor/ui/overlay/" + name
		data, err := os.ReadFile("../../editor_embedded_content/editor_content/" + path)
		if err != nil {
			t.Fatal(err)
		}
		db.AddFile(path, data)
	}
	click("apply")
	click("save")
	click("apply")
	current := w.session
	click("open")
	if ed.blurCount != 1 {
		t.Fatalf("picker did not take focus: %s", w.el("status").Attribute("title"))
	}
	w.Host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
	if ed.blurCount != 0 || w.session != current || !w.session.Dirty {
		t.Fatal("canceling the picker should restore focus and preserve the dirty terrain")
	}
}

func TestArtistOpenTerrainSource(t *testing.T) {
	w, click, submit := inspectorControls(t)
	// Another author saved a new terrain after the workspace was opened.
	draft, err := terrain.New("Plateau", terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	if err = draft.ApplyBase(terrain.Operation{Tool: "heightmap", Label: "Survey", Size: matrix.Vec3{2, 1, 2}, Segments: 2,
		Raster: &terrain.Raster{Width: 2, Height: 2, Values: []matrix.Float{0, 1, 1, 0}},
	}); err != nil {
		t.Fatal(err)
	}
	draft.Active = 0
	if err = draft.Save(w.ed.ProjectFileSystem().Root, ""); err != nil {
		t.Fatal(err)
	}
	w.OpenTerrainSource(draft.Path)
	if w.el("title").InnerLabel().Text() != "Plateau" || w.el("title").Attribute("title") != draft.Path {
		t.Fatal("the active terrain name and source path should be visible")
	}
	click("loadOperation")
	if w.session.Path != draft.Path || w.op.Raster == nil || w.el("raster").InnerLabel().Text() != "2 × 2" {
		t.Fatal("missing source or raster metadata")
	}
	submit("opSize1", "8")
	click("updateOperation")
	current := w.session
	w.OpenTerrainSource(draft.Path)
	if current != w.session || !w.session.Dirty || w.el("title").InnerLabel().Text() != "* Plateau" {
		t.Fatal("reopening the same source discarded unsaved edits")
	}
	click("save")
	if w.el("title").InnerLabel().Text() != "Plateau" {
		t.Fatal("save did not clear the dirty mark")
	}
	saved, err := terrain.Open(w.ed.ProjectFileSystem().Root, draft.Path)
	if err != nil {
		t.Fatal(err)
	}
	op := saved.Layer(0).Operations[0]
	if op.Size.Y() != 8 || !reflect.DeepEqual(op.Raster, draft.Layer(0).Operations[0].Raster) {
		t.Fatal("round trip lost the height source or artist edits")
	}
}

func TestArtistOpenKeepsCurrentTerrainOnErrorOrPreview(t *testing.T) {
	w, click, _ := inspectorControls(t)
	original := w.session
	w.OpenTerrainSource("Content/Plateau.rvt")
	if w.session != original || !strings.Contains(w.el("status").Attribute("title"), "Could not open") {
		t.Fatal("an invalid source must leave the terrain intact and report the error")
	}
	draft, err := terrain.New("Plateau", terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Save(w.ed.ProjectFileSystem().Root, ""); err != nil {
		t.Fatal(err)
	}
	click("preview")
	preview := w.preview
	click("open")
	w.OpenTerrainSource(draft.Path)
	if preview == nil || w.preview != preview || w.session != original || !strings.Contains(w.el("status").Attribute("title"), "preview") {
		t.Fatal("opening a source should protect the active tool preview")
	}
	click("cancel")
	w.OpenTerrainSource(draft.Path)
	if w.session.Path != draft.Path {
		t.Fatal("source did not open after discarding the preview")
	}
}
