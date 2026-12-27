package mesh_terrain_workspace

import (
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestInspectorRasterPixels(t *testing.T) {
	w, click, submit := inspectorControls(t)
	click("toolheightmap")
	click("rasterToggle")
	if w.el("rasterBlank").HasClass("hidden") || w.rasterSelection() != 0 {
		t.Fatal("blank raster controls missing")
	}
	submit("rasterWidth", "999999999")
	submit("rasterHeight", "999999999")
	click("rasterCreate")
	if w.op.Raster != nil {
		t.Fatal("oversized blank input accepted")
	}
	submit("rasterWidth", "3")
	submit("rasterHeight", "2")
	click("rasterCreate")
	if w.rasterSelection() != 1 || w.op.Raster == nil || len(w.op.Raster.Values) != 6 || w.el("rasterEditor").HasClass("hidden") {
		t.Fatal("missing blank raster or sample selection")
	}
	submit("rasterX", "2")
	submit("rasterY", "2")
	submit("rasterSample", "-0.625")
	if w.rasterSelection() != 5 || w.op.Raster.Values[4] != -.625 {
		t.Fatal("wrong row-major coordinates")
	}
	click("rasterNext")
	if w.el("rasterX").UI.ToInput().Text() != "3" || w.el("rasterSample").UI.ToInput().Text() != "0" {
		t.Fatal("next sample failed")
	}
	submit("rasterIndex", "5")
	submit("rasterSample", "1e999")
	submit("rasterX", "0")
	if w.rasterSelection() != 5 || w.el("rasterSample").UI.ToInput().Text() != "-0.625" || w.el("rasterX").UI.ToInput().Text() != "2" {
		t.Fatal("invalid edit corrupted the raster selection")
	}
	click("rasterToggle")
	if w.rasterSelection() != 0 || !w.el("rasterEditor").HasClass("hidden") {
		t.Fatal("pixel editor stayed open")
	}
	submit("opSegments", "2")
	click("preview")
	click("apply")
	if w.session.Layer(0).Operations[0].Raster.Values[4] != -.625 {
		t.Fatal("applying heightmap lost the edited sample")
	}
}

func TestInspectorRasterIsolation(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local doc=t.current()
local image={width=2,height=2,values={0,.25,.5,1}}
local d=t.patch{revision=doc.revision,edits={
 {op="tool",tool="heightmap",label="Ground",size={4,1,4},segments=2,raster=image},
 {op="tool",tool="texture",label="Detail",radius=4,strength=.5,raster=image}
}}
t.apply{revision=d.revision}`)
	ops := w.session.Layer(0).Operations
	if len(ops) != 2 || ops[0].Raster != ops[1].Raster {
		t.Fatal("fixture did not share snapshots")
	}
	click("loadOperation")
	inspectorRun(t, h, `t.set_tool{revision=t.inspector().revision,sample=3}`)
	if w.el("rasterSample").UI.ToInput().Text() != "0.5" {
		t.Fatal("incorrect sample displayed")
	}
	click("tryUpdate")
	submit("rasterSample", "1.25")
	if w.preview == nil || w.preview.Layer(0).Operations[1].Raster.Values[2] != 1.25 || w.session.Layer(0).Operations[1].Raster.Values[2] != .5 {
		t.Fatal("sample edit leaked into source or failed to update preview")
	}
	inspectorRun(t, h, `local i=t.inspector{detail="raster",offset=2,limit=1}
assert(i.sample==3 and i.detail.values[1]==1.25)
assert(t.current{detail="raster",index=2}.detail.values[3]==.5)`)
	click("cancel")
	click("loadOperation")
	if w.op.Raster.Values[2] != .5 {
		t.Fatal("discarded preview changed shared data")
	}
	w.selectRaster(3)
	submit("rasterSample", "0.875")
	click("updateOperation")
	check := func(s *terrain.Session, want matrix.Float) {
		t.Helper()
		ops := s.Layer(0).Operations
		if ops[0].Raster.Values[2] != .5 || ops[1].Raster.Values[2] != want {
			t.Fatal("edited the wrong snapshot")
		}
	}
	check(w.session, .875)
	click("undo")
	check(w.session, .5)
	click("redo")
	check(w.session, .875)
	click("save")
	s, err := terrain.Open(w.ed.ProjectFileSystem().Root, w.session.Path)
	if err != nil {
		t.Fatal(err)
	}
	check(s, .875)
	inspectorRun(t, h, `local d=t.current()
assert(t.inspect{detail="raster",index=1}.detail.values[3]==.5)
assert(t.inspect{detail="raster",index=2}.detail.values[3]==.875)`)
}
