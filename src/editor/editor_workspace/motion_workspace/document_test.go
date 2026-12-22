package motion_workspace

import (
	"fmt"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

func BenchmarkMotionGesture(b *testing.B) {
	w := &Workspace{ed: motionTestEditor{doc: &authoring.Document{}}}
	w.Host = engine.NewHost("Motion FX", nil, assets.NewMockDB(nil))
	objects := make([]string, 256)
	for i := range objects {
		objects[i] = fmt.Sprintf(`{"type":"rect","id":"r%d","x":%d,"width":8,"height":8}`, i, i)
	}
	if err := w.load(authoring.MotionSource{}, []byte(`{"version":1,"width":640,"height":360,"duration":2,"shapes":[`+strings.Join(objects, ",")+`]}`)); err != nil {
		b.Fatal(err)
	}
	defer w.comp.Canvas.Close()
	edits := []edit{{Op: "shape.update", ID: "r128", Values: fields{"x": 275.}}}
	b.Run("preview", func(b *testing.B) {
		for b.Loop() {
			c, err := w.previewComposition(edits)
			if err != nil {
				b.Fatal(err)
			}
			c.Canvas.Close()
		}
	})
	b.Run("prepareCommit", func(b *testing.B) {
		for b.Loop() {
			_, c, err := w.prepare(edits)
			if err != nil {
				b.Fatal(err)
			}
			c.Canvas.Close()
		}
	})
}

func TestObjectTransactions(t *testing.T) {
	w := &Workspace{ed: motionTestEditor{doc: &authoring.Document{}}}
	w.Host = engine.NewHost("Motion FX", nil, assets.NewMockDB(nil))
	err := w.load(authoring.MotionSource{}, []byte(`{
		"version":1,"width":200,"height":100,"duration":3,
		"parameters":{"ink":{"type":"color","default":"#abc"}},
		"shapes":[{"id":"a","type":"circle","x":25,"y":25,"radius":10,"fill":{"param":"ink"}},
			{"id":"b","type":"circle","x":65,"y":25,"radius":10},
			{"id":"c","type":"circle","x":25,"y":25,"radius":10,"order":3}],
		"tracks":[{"id":"move","target":"a","property":"x","from":25,"to":50,"duration":1}]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { w.comp.Canvas.Close() }()
	top := func(want string) {
		t.Helper()
		g, err := w.comp.Canvas.GeometryAt(nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := g.Hit(matrix.Vec2{25, 25}); got != want {
			t.Fatalf("hit %q, wanted %q", got, want)
		}
	}
	top("c")
	w.selectShapes("a")
	w.objectAction("front")
	top("a")
	w.Undo()
	w.selectShapes("a", "b")
	w.objectAction("group")
	if len(w.selection) != 1 || w.parents["a"] != w.selection[0] || w.parents["b"] != w.selection[0] {
		t.Fatal("invalid group", w.source)
	}
	group := w.selection[0]
	w.filter("solo", "a")
	top("a")
	w.filter("hide", group)
	top("")
	w.filter("hide", "")
	w.filter("solo", "")
	top("c")
	w.filter("lock", group)
	if w.apply(edit{Op: "track.update", ID: "move", Values: fields{"duration": 2}}) {
		t.Fatal("edited a locked child track")
	}
	w.filter("lock", "")
	w.objectAction("duplicate")
	tracks := list(w.source["tracks"])
	if len(tracks) != 2 || len(w.shapes) != 7 {
		t.Fatal("incomplete duplicate", w.source)
	}
	id := str(tracks[1].(fields)["target"])
	if id == "a" || w.parents[id] != w.selection[0] || fieldText(w.shape(id)["fill"]) != "$ink" {
		t.Fatal("broken copy", w.source)
	}
	duplicate := w.draft.Revision()
	w.objectAction("delete")
	if len(w.shapes) != 4 || len(list(w.source["tracks"])) != 1 {
		t.Fatal("incomplete delete")
	}
	w.Undo()
	if w.draft.Revision() != duplicate {
		t.Fatal("delete was not atomic")
	}
	d, err := w.draft.Apply(duplicate, []edit{{Op: "document.update", Values: fields{"duration": 1}}})
	if err != nil {
		t.Fatal(err)
	}
	w.seek(2)
	if err := w.Publish(w.asset, d.Data(), w.revision(), fields{"propose": true}, nil); err != nil {
		t.Fatal(err)
	}
	if w.time != 1 || w.player.Duration != 1 {
		t.Fatal("wrong review transport")
	}
	if err := w.review("discard"); err != nil || w.player.Duration != 3 || w.draft.Revision() != duplicate {
		t.Fatal("discard failed", err)
	}
}
