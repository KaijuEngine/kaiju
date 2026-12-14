package vfx_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestInspectorProcedural(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	pick := func(id, value string) {
		w.fx(id).UI.ToSelect().PickOptionByLabel(value)
		w.refreshInspector()
	}
	submit := func(id, text string) {
		u := w.fx(id).UI
		u.ToInput().SetTextWithoutEvent(text)
		u.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	click := func(list string, i int) {
		w.fx(list + "Count").Parent.Value().Children[i].UI.ExecuteEvent(ui.EventTypeClick)
		w.refreshInspector()
	}
	motion := func() vfx.Motion { return w.inspectedLayer().Motion[0] }
	for _, kind := range []string{"attract", "repel", "curl", "oscillate", "flock", "morph", "spline", "field"} {
		pick("Type", kind)
		if m := motion(); !reflect.DeepEqual(m, defaultMotion(kind)) {
			t.Fatalf("%s retained incompatible settings: %+v", kind, m)
		}
	}
	submit("FieldSide", "3")
	if len(motion().Points) != 27 || motion().Points[13] != (matrix.Vec3{0, 1, 0}) {
		t.Fatal("expected interpolated field center")
	}
	submit("NodeIndex", "14")
	submit("NodeY", "3.5")
	submit("FieldSide", "0")
	if motion().Points[13][1] != 3.5 || w.fx("NodeLabel").InnerLabel().Text() != "[1, 1, 1]" {
		t.Fatal("failed to preserve the selected field node")
	}
	pick("Type", "spline")
	click("Node", 3)
	submit("NodeZ", ".7")
	if got := motion().Points; len(got) != 5 || got[1] != (matrix.Vec3{.375, .25, .7}) {
		t.Fatal(got)
	}
	click("Node", 4)
	if !reflect.DeepEqual(motion(), defaultMotion("spline")) {
		t.Fatal("remove did not undo segment split")
	}
	pick("Type", "morph")
	for range 3 {
		click("Node", 4)
	}
	click("Node", 3)
	if len(motion().Points) != 2 {
		t.Fatal("single-point expansion")
	}
	pick("Spawn", "surface")
	submit("NormalSpeed", "-2.5")
	click("Face", 3)
	submit("FaceIndex", "1")
	submit("FaceAY", "1")
	if e := w.inspectedLayer().Emission; len(e.Triangles) != 6 || e.Triangles[0][1] != 1 || e.NormalSpeed != -2.5 {
		t.Fatal(e)
	}
	pick("Spawn", "box")
	if l := w.inspectedLayer(); l.Radius <= 0 || len(l.Emission.Triangles) != 0 || l.Emission.NormalSpeed != -2.5 {
		t.Fatal(l)
	}
	pick("Spawn", "disk")
	if w.inspectedLayer().Emission.NormalSpeed != 0 {
		t.Fatal("stale normal launch")
	}
	w.Undo()
	w.Undo()
	w.refreshInspector()
	data, err := vfx.Decode(w.model.Data())
	if err != nil || len(data.Layers[0].Emission.Triangles) != 6 || data.Layers[0].Emission.NormalSpeed != -2.5 || w.model.Recipe(0) != "builtin/smoke" {
		t.Fatalf("undo did not restore the surface and its recipe: %v", err)
	}
}
