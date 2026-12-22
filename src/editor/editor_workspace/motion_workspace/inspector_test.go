package motion_workspace

import (
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

func inspectorFixture(t *testing.T) *Workspace {
	t.Helper()
	w := &Workspace{ed: motionTestEditor{doc: &authoring.Document{}}}
	w.Host = engine.NewHost("Motion FX", nil, assets.NewMockDB(nil))
	err := w.load(authoring.MotionSource{}, []byte(`{
		"version":1,"width":320,"height":180,"duration":3,
		"parameters":{"ink":{"type":"color","default":"#abc"},"r":8},
		"shapes":[
			{"type":"rect","id":"a","x":30,"y":40,"width":20,"height":12,"fill":{"linear":[{"param":"ink"},"#fff"]},"glow":{"blur":{"param":"r"},"color":"#333"}},
			{"type":"group","id":"g","x":20,"y":10,"children":[
				{"type":"path","id":"p","x":50,"y":35,"rotation":90,"scale":[2,1],"strokeWidth":3,"commands":[["M",0,0],["Q",10,20,35,0]]}
			]},
			{"type":"text","id":"t","text":"AB","size":18,"glyphs":[{"index":0,"scale":[1,2]}]}
		]}`))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.comp.Canvas.Close() })
	return w
}

func TestInspectorPresets(t *testing.T) {
	w := inspectorFixture(t)
	for _, name := range []string{"move", "slideIn", "slideOut", "fade", "scale", "pop", "rotate"} {
		w.selectShapes("a")
		w.seek(.25)
		if err := w.animationPreset(name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		tr := mtFind(w.source, "track", w.track)
		if tr["start"] != .25 || tr["target"] != "a" || tr["ease"] == nil {
			t.Fatal(tr)
		}
		if err := w.animationPreset(name); err == nil {
			t.Fatal("overwrote an existing channel")
		}
		w.Undo()
		if len(list(w.source["tracks"])) != 0 {
			t.Fatal("preset undo left a track")
		}
	}
}

func TestInspectorHierarchy(t *testing.T) {
	w := inspectorFixture(t)
	if err := w.reparent("g", "g"); err == nil {
		t.Fatal("accepted cyclic move")
	}
	if err := w.reparent("a", "g"); err != nil {
		t.Fatal(err)
	}
	if w.parents["a"] != "g" {
		t.Fatal(w.parents)
	}
	if err := w.animationPreset("move"); err != nil {
		t.Fatal(err)
	}
	track := w.track
	w.selectShapes("g")
	if err := w.ungroup(); err != nil {
		t.Fatal(err)
	}
	if w.shape("g") != nil || w.parents["a"] != "" || w.shape("a")["x"] != 50.0 || fieldText(mtFind(w.source, "track", track)["from"]) != "[50,50]" {
		t.Fatal(w.source)
	}
	w.Undo()
	if w.parents["a"] != "g" || w.shape("a")["x"] != 30.0 {
		t.Fatal(w.source)
	}
}

func TestInspectorNestedEdits(t *testing.T) {
	w := inspectorFixture(t)
	w.selectShapes("a")
	w.inspector.detail = "fill"
	w.setDetail(1, "#123456")
	if got := fieldText(w.shape("a")["fill"]); got != `{"linear":[{"param":"ink"},"#123456"]}` {
		t.Fatal(got)
	}
	w.inspector.detail = "glow"
	w.inspector.rows = []detailRow{{name: "Color"}}
	w.setDetail(0, "#999")
	if got := fieldText(w.shape("a")["glow"]); got != `{"blur":{"param":"r"},"color":"#999"}` {
		t.Fatal(got)
	}
	w.selectShapes("t")
	w.inspector.detail = "glyphs"
	w.inspector.rows = []detailRow{{}, {}, {}, {value: 1.0}, {value: 2.0}}
	w.setDetail(3, 1.25)
	if got := fieldText(w.shape("t")["glyphs"]); got != `[{"index":0,"scale":[1.25,2]}]` {
		t.Fatal(got)
	}
}

func TestInspectorPaths(t *testing.T) {
	w := inspectorFixture(t)
	// No font atlas in the mock database for CPU geometry.
	if !w.apply(edit{Op: "shape.remove", ID: "t"}) {
		t.Fatal("remove text")
	}
	w.selectShapes("p")
	if err := w.showDetail("commands", 2); err != nil {
		t.Fatal(err)
	}
	if err := w.showDetail("commands", 3); err == nil {
		t.Fatal("invalid command index accepted")
	}
	g, err := w.comp.Canvas.GeometryAt(nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := g.PathPoint("p", matrix.Vec2{10, 20}, false)
	if !ok || p.Distance(matrix.Vec2{50, 65}) > .001 {
		t.Fatal(p, ok)
	}
	delta, ok := g.PathDelta("p", matrix.Vec2{-6, 4}, false)
	if !ok || delta.Distance(matrix.Vec2{2, 6}) > .001 {
		t.Fatal(delta, ok)
	}
	w.setDetail(1, 22.0)
	if got := fieldText(w.shape("p")["commands"]); got != `[["M",0,0],["Q",10,22,35,0]]` {
		t.Fatal(got)
	}
	follow := mtNewTrack(w.shape("p"), "follow", 0)
	if !w.apply(edit{Op: "track.add", ID: "route", Values: follow}) {
		t.Fatal("add follow")
	}
	if err := w.showDetail("path", 2); err != nil {
		t.Fatal(err)
	}
	w.setDetail(0, 60.0)
	next := w.insertCommand(list(w.detailSource()), 2, "C")
	if !w.apply(w.detailEdit(next)) {
		t.Fatal("add cubic")
	}
	if guide := w.pathGuide(list(w.detailSource())); guide == nil || guide.Length() < 60 {
		t.Fatal("missing guide")
	}
	if got := fieldText(list(w.detailSource())[1]); got != `["L",60,35]` {
		t.Fatal(got)
	}
}
