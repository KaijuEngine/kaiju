package vfx_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestInspectorEvents(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	pick := func(id, value string) {
		w.fx(id).UI.ToSelect().PickOptionByLabel(value)
		w.refreshInspector()
	}
	submit := func(id, value string) {
		c := w.fx(id).UI
		c.ToInput().SetTextWithoutEvent(value)
		c.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	pick("Collider", "depth")
	if c := w.inspectedLayer().Collision; c.Shape != "depth" || c.Response != "bounce" || c.Restitution != .5 ||
		!w.fx("DepthHint").UI.IsActive() || w.fx("CenterRow").UI.IsActive() {
		t.Fatal(c)
	}
	pick("Collider", "sphere")
	submit("SphereRadius", "3")
	submit("CenterY", "2")
	pick("Response", "bounce")
	submit("Bounce", "0.7")
	submit("Friction", "0.4")
	submit("Friction", "4") // Invalid. Preserve the last valid material.
	if c := w.inspectedLayer().Collision; c.Radius != 3 || c.Center[1] != 2 || c.Restitution != .7 || c.Friction != .4 {
		t.Fatal(c)
	}
	pick("Collider", "box")
	submit("ExtentZ", "0.8")
	if c := w.inspectedLayer().Collision; c.Radius != 0 || c.HalfExtents != (matrix.Vec3{1, 1, .8}) || c.Center[1] != 2 {
		t.Fatal(c)
	}
	pick("Collider", "scene")
	if c := w.inspectedLayer().Collision; c.Center != (matrix.Vec3{}) || c.HalfExtents != (matrix.Vec3{}) || !w.fx("SceneHint").UI.IsActive() {
		t.Fatal(c)
	}
	pick("Collider", "plane")
	submit("NormalX", ".2")
	pick("Response", "slide")
	if c := w.inspectedLayer().Collision; c.Normal != (matrix.Vec3{.2, 1, 0}) || c.Response != "slide" || w.fx("BounceRow").UI.IsActive() {
		t.Fatal(c)
	}
	w.selected = 1
	w.refreshInspector()
	click := func(i int) {
		w.fx("EventCount").Parent.Value().Children[i].UI.ExecuteEvent(ui.EventTypeClick)
		w.refreshInspector()
	}
	click(3)
	submit("TriggerName", "ignite")
	click(3)
	pick("EventOn", "threshold")
	submit("Threshold", "0.25")
	pick("EventSource", "Sparks")
	if r := w.inspectedLayer().Events[1]; r.Source != "Sparks" || r.On != "threshold" || r.Threshold != .25 || r.Name != "" {
		t.Fatal(r)
	}
	pick("EventOn", "distance")
	if w.inspectedLayer().Events[1].Threshold != 1 {
		t.Fatal("missing default distance")
	}
	pick("EventOn", "collision")
	submit("EventBirths", "3")
	submit("EventVelocity", ".3")
	submit("EventBudget", "10")
	if r := w.inspectedLayer().Events[1]; r.Source != "Smoke" || r.Threshold != 0 || r.On != "collision" || r.Count != 3 ||
		r.InheritVelocity != .3 || w.inspectedLayer().EventBudget != 10 {
		t.Fatal(r)
	}
	w.selected = 0
	w.refreshInspector()
	submit("Name", "Ash")
	if w.model.Effect().Layers[1].Events[1].Source != "Ash" {
		t.Fatal("rename left a dangling event")
	}
	w.Undo()
	if w.model.Effect().Layers[1].Events[1].Source != "Smoke" {
		t.Fatal("undo of rename lost the event")
	}
	w.selected = 1
	w.refreshInspector()
	click(2)
	click(4)
	if len(w.inspectedLayer().Events) != 1 || w.inspectedLayer().Events[0].Name != "ignite" || w.inspector.event != 0 {
		t.Fatal("removed the wrong event")
	}
	click(4)
	if w.inspectedLayer().EventBudget != 0 || len(w.inspectedLayer().Events) != 0 {
		t.Fatal("last event left an orphaned budget")
	}
	w.selected = 0
	w.refreshInspector()
	pick("Collider", "")
	if w.inspectedLayer().Collision != (vfx.Collision{}) || w.fx("ColliderFields").UI.IsActive() {
		t.Fatal("disabling collision retained collider properties")
	}
}

func TestEventSourcePickerSkipsDescendants(t *testing.T) {
	w := headlessWorkspace(t)
	if err := w.model.Edit(func(f *vfx.Effect) {
		f.Layers[0].Attach = "layer:Firelight"
		f.Layers[1].Events = []vfx.Event{{On: "birth", Source: "Flame tongues", Count: 1}}
	}); err != nil {
		t.Fatal(err)
	}
	w.selected = 2
	if names := w.eventSources("birth"); !slices.Equal(names, []string{"Hot core", "Sparks"}) {
		t.Fatalf("picker included cyclic sources %v", names)
	}
}

func TestTriggerPreviewAndCapture(t *testing.T) {
	w := headlessWorkspace(t)
	if err := w.model.Edit(func(e *vfx.Effect) {
		drop := vfx.Sparks("Drop")
		drop.Rate, drop.Emission, drop.Lifetime = 0, vfx.Emission{}, matrix.Vec2{1, 1}
		drop.Events = []vfx.Event{{On: "trigger", Name: "release", Count: 3}}
		echo := vfx.Shockwave("Echo")
		echo.Emission, echo.Lifetime = vfx.Emission{}, matrix.Vec2{2, 2}
		echo.Events = []vfx.Event{{On: "death", Source: "Drop", Count: 1}}
		e.Layers = []vfx.Layer{echo, drop}
	}); err != nil {
		t.Fatal(err)
	}
	p := bindPreview(t, &w.player, *w.model.Effect(), true)
	settle(t, &w.player)
	w.refreshTimeline()
	if w.player.duration != 3 || len(p.Sprites(1)) != 0 || !w.element("previewTriggerRow").UI.IsActive() {
		t.Fatal("missing trigger controls or tail")
	}
	if start, end := clipSpan(w.inspectedLayer(), nil, 3); start != 0 || end != 3 {
		t.Fatal("event clip must include the listening interval")
	}
	w.element("previewTrigger").UI.ToSelect().PickOptionByLabel("release")
	settle(t, &w.player)
	want := slices.Clone(p.Sprites(1))
	if len(want) != 3 {
		t.Fatal("trigger failed to fire at tick zero")
	}
	w.player.seek(.8)
	settle(t, &w.player)
	w.player.seek(0)
	settle(t, &w.player)
	if !slices.Equal(want, p.Sprites(1)) {
		t.Fatal("scrub changed trigger playback")
	}
	state, err := w.AutomationState(false)
	if err != nil || state["trigger"] != "release" {
		t.Fatal(state, err)
	}
	plan := w.model.Plan()
	player, _ := plan.NewPool(1).Acquire()
	c := w.beginCapture(&testPreview{player, make([]bool, 2)}, plan, w.player.duration, nil)
	settle(t, &c.player)
	if sample, err := c.Sample(nil); err != nil || sample["trigger"] != "release" || sample["visible"] != 3 {
		t.Fatal(sample, err)
	}
	if c.SetTrigger("unknown") == nil || c.SetTrigger("") != nil {
		t.Fatal("bad trigger validation")
	}
	settle(t, &c.player)
	if sample, err := c.Sample(nil); err != nil || sample["visible"] != 0 {
		t.Fatal(sample, err)
	}
	c.Close()
	if w.player.trigger != "release" || w.Publish(&authoring.VFXDraft{}, PreviewOptions{Trigger: new("unknown")}, nil) == nil {
		t.Fatal("capture leaked state or invalid trigger accepted")
	}
	if err := w.Publish(&authoring.VFXDraft{}, PreviewOptions{Trigger: new("")}, nil); err != nil {
		t.Fatal(err)
	}
	settle(t, &w.player)
	if w.player.trigger != "" || len(p.Sprites(1)) != 0 {
		t.Fatal("trigger not disabled")
	}
}
