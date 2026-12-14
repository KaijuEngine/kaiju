package vfx_workspace

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestNativeTimeline(t *testing.T) {
	w := headlessWorkspace(t)
	bindPreview(t, &w.player, *w.model.Effect(), true)
	t.Cleanup(w.player.close)
	w.refreshTimeline()
	list := w.element("trackList")
	n := len(w.model.Effect().Layers)
	if len(list.Children) != n+1 {
		t.Fatalf("rows: %d", len(list.Children))
	}
	list.Children[2].Children[0].UI.ExecuteEvent(ui.EventTypeClick)
	if w.selected != 1 {
		t.Fatal("click on cloned track didn't select second layer")
	}
	list.Children[2].Children[1].UI.ExecuteEvent(ui.EventTypeClick)
	list.Children[1].Children[2].UI.ExecuteEvent(ui.EventTypeClick)
	if !w.player.muted(1) || !w.player.soloed(0) {
		t.Fatal("mute or solo toggled wrong layer")
	}
	w.element("duplicateLayer").UI.ExecuteEvent(ui.EventTypeClick)
	w.refreshTimeline()
	if w.selected != 2 || len(list.Children) != n+2 || w.inspectedLayer().Name != "Firelight copy" {
		t.Fatal("duplicate did not select new row")
	}
	w.moveLayer(1)
	if w.selected != 3 || w.inspectedLayer().Name != "Firelight copy" {
		t.Fatal("selection did not follow move")
	}
	w.element("deleteLayer").UI.ExecuteEvent(ui.EventTypeClick)
	w.refreshTimeline()
	if len(list.Children) != n+1 {
		t.Fatal("delete failed")
	}
	w.element("vfxRecipe").UI.ToSelect().PickOptionByLabelWithoutEvent("builtin/spiral")
	w.element("addLayer").UI.ExecuteEvent(ui.EventTypeClick)
	w.refreshTimeline()
	if w.model.Recipe(w.selected) != "builtin/spiral" || w.selected != n {
		t.Fatal("wrong added recipe")
	}
	w.element("scrub").UI.ToSlider().SetValue(.5)
	w.element("newMarker").UI.ToInput().SetTextWithoutEvent("charge")
	w.element("newMarker").UI.ExecuteEvent(ui.EventTypeSubmit)
	w.refreshTimeline()
	if got := w.model.Effect().Markers["charge"]; got != 2.5 {
		t.Fatalf("cue at %v", got)
	}
	marker := w.element("markers").Children[1]
	marker.Children[1].UI.ToInput().SetTextWithoutEvent("1.25")
	marker.Children[1].UI.ExecuteEvent(ui.EventTypeSubmit)
	marker.Children[0].UI.ExecuteEvent(ui.EventTypeClick)
	if w.player.seconds() != 1.25 {
		t.Fatalf("jump landed at %v", w.player.seconds())
	}
	marker.Children[3].UI.ExecuteEvent(ui.EventTypeClick)
	if len(w.model.Effect().Markers) != 0 {
		t.Fatal("marker removal")
	}
	w.Undo()
	if w.model.Effect().Markers["charge"] != 1.25 {
		t.Fatal("undo lost marker")
	}
}

func TestClipSpan(t *testing.T) {
	l := vfx.Shockwave("Echo")
	l.Lifetime = matrix.Vec2{.5, 1}
	l.Emission.At = "charge"
	l.Emission.Delay = .25
	l.Emission.Bursts = []vfx.Burst{{At: "pulse", Time: .25, Count: 1}, {Time: .25, Count: 2}}
	markers := map[string]matrix.Float{"charge": .5, "pulse": 1}
	if start, end := clipSpan(&l, markers, 5); start != 1 || end != 3 {
		t.Fatalf("timed span %v..%v", start, end)
	}
	l.Rate = 3
	if start, end := clipSpan(&l, markers, 5); start != .75 || end != 5 {
		t.Fatalf("continuous span %v..%v", start, end)
	}
}
