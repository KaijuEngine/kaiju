package vfx_workspace

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestInspectorParameters(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	click := func(id string) {
		w.fx(id).UI.ExecuteEvent(ui.EventTypeClick)
		w.refreshInspector()
	}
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
	add := func(kind, name, property string) {
		pick("ParamType", kind)
		click("ParamAdd")
		submit("ParamName", name)
		pick("BindTarget", property)
		pick("BindSource", name)
	}
	add("float", "heat", "size")
	submit("ParamMax", "2")
	submit("DefaultFloat", "1.25")
	pick("BindTarget", "emission")
	pick("BindSource", "heat")
	add("color", "tone", "color")
	submit("DefaultColor", "#ff0000")
	submit("DefaultColor", "#xxxxxx")
	add("vector", "wind", "velocity")
	submit("DefaultY", "2")
	submit("DefaultX", "1")
	params := w.model.Effect().Parameters
	if len(params) != 3 || params[0].Default != 1.25 || params[0].Max != 2 ||
		params[1].Color != matrix.ColorRed() || params[2].Vector != (matrix.Vec3{1, 2, 0}) {
		t.Fatalf("parameter defaults: %+v", params)
	}
	if len(w.inspectedLayer().Bindings) != 4 {
		t.Fatal("incorrect bindings", w.inspectedLayer().Bindings)
	}
	click("ParamRemove")
	if len(w.model.Effect().Parameters) != 3 {
		t.Fatal("deleted a referenced parameter")
	}
	pick("BindSource", "")
	click("ParamRemove")
	if len(w.model.Effect().Parameters) != 2 || len(w.inspectedLayer().Bindings) != 3 {
		t.Fatal("could not unbind and delete")
	}
	w.Undo()
	w.Undo()
	w.refreshInspector()
	b := bindPreview(t, &w.player, *w.model.Effect(), true)
	w.model.MarkSaved()
	raw := bytes.Clone(w.model.Data())
	w.player.seek(1)
	settle(t, &w.player)
	before := slices.Clone(b.Sprites(0))
	pick("ParamPick", "heat")
	w.fx("ParamSlider").UI.ToSlider().SetValue(.25)
	settle(t, &w.player)
	if w.player.frame != 60 || !w.player.paused || len(b.Sprites(0)) == 0 || slices.Equal(before, b.Sprites(0)) {
		t.Fatal("slider failed to update the paused appearance")
	}
	submit("PreviewFloat", "8")
	pick("ParamPick", "tone")
	submit("PreviewColor", "#00ff00")
	pick("ParamPick", "wind")
	submit("PreviewZ", "-4")
	settle(t, &w.player)
	v := w.player.parameters
	if v.Value(params[0]).Default != .5 || v.Value(params[1]).Color != matrix.ColorGreen() ||
		v.Value(params[2]).Vector != (matrix.Vec3{1, 2, -4}) {
		t.Fatal("incorrect preview overrides", v)
	}
	click("ParamResetSelected")
	settle(t, &w.player)
	v = w.player.parameters
	if len(v) != 2 || v.Value(params[0]).Default != .5 || v.Value(params[1]).Color != matrix.ColorGreen() || v.Value(params[2]).Vector != params[2].Vector {
		t.Fatal("reset selected did not preserve other preview overrides", v)
	}
	click("ParamReset")
	settle(t, &w.player)
	if w.model.Dirty() || !bytes.Equal(raw, w.model.Data()) || len(w.player.parameters) != 0 || !slices.Equal(before, b.Sprites(0)) {
		t.Fatal("preview reset disturbed the asset or changed the simulation")
	}
}

func TestParameterMotionIdentity(t *testing.T) {
	w := headlessWorkspace(t)
	if !w.edit(func(f *vfx.Effect) {
		l := &f.Layers[w.selected]
		l.Motion = nil
		for i, name := range []string{"drag", "vortex", "turbulence"} {
			f.Parameters = append(f.Parameters, vfx.Parameter{Name: name, Type: "float", Default: 1, Max: 2})
			l.Motion = append(l.Motion, defaultMotion(name))
			l.Bindings = append(l.Bindings, vfx.Binding{Target: motionTarget(i), Parameter: name})
		}
	}) {
		t.Fatal(w.model.Err())
	}
	check := func() {
		t.Helper()
		w.refreshInspector()
		l := w.inspectedLayer()
		if len(l.Motion) != len(l.Bindings) {
			t.Fatal("lost or dangling bindings", l.Bindings)
		}
		for i, m := range l.Motion {
			if k := bindingIndex(l, motionTarget(i)); k < 0 || l.Bindings[k].Parameter != m.Type {
				t.Fatalf("binding for %s lost at %d: %+v", m.Type, i, l.Bindings)
			}
		}
	}
	check()
	w.fx("BindTarget").UI.ToSelect().PickOptionByLabel(motionTarget(0))
	rows := w.fx("MotionFields").Children
	rows[len(rows)-1].Children[2].UI.ExecuteEvent(ui.EventTypeClick) // Later
	check()
	if w.inspectedLayer().Motion[1].Type != "drag" || w.fx("BindSource").UI.ToSelect().Value() != "drag" {
		t.Fatal("binding selection did not follow drag")
	}
	pager := w.fx("MotionCount").Parent.Value()
	pager.Children[0].UI.ExecuteEvent(ui.EventTypeClick) // Previous
	w.refreshInspector()
	pager.Children[4].UI.ExecuteEvent(ui.EventTypeClick) // Remove vortex
	check()
	if len(w.inspectedLayer().Motion) != 2 || w.fx("BindSource").UI.ToSelect().Value() != "drag" {
		t.Fatal("removing the motion before drag lost its selection")
	}
	w.Undo()
	check()
	w.Redo()
	check()
}

func TestParameterTransport(t *testing.T) {
	e := vfx.NewEffect("Test", vfx.Smoke("Plume"))
	e.Parameters = []vfx.Parameter{{Name: "power", Type: "float", Default: 1, Max: 2}}
	e.Layers[0].Bindings = []vfx.Binding{{Parameter: "power", Target: "rate"}}
	var tr transport
	b := bindPreview(t, &tr, e, true)
	tr.seek(1)
	settle(t, &tr)
	if len(b.Sprites(0)) == 0 {
		t.Fatal("no smoke")
	}
	tr.paused = false
	if err := tr.applyParameters(vfx.ParameterValues{"power": 0}, false); err != nil || tr.seeking() || tr.frame != 60 {
		t.Fatal("live change restarted simulation", err)
	}
	tr.seek(1.5)
	settle(t, &tr)
	if len(b.Sprites(0)) != 0 {
		t.Fatal("seek failed to replay using the new value")
	}
	if err := tr.setParameters(vfx.ParameterValues{"power": 3}); err == nil || tr.seeking() {
		t.Fatal("accepted invalid overrides")
	}
	b = bindPreview(t, &tr, e, false)
	settle(t, &tr)
	if len(b.Sprites(0)) != 0 || len(tr.parameters) != 1 {
		t.Fatal("valid override lost on reload")
	}
	e.Parameters[0].Min = .5
	b = bindPreview(t, &tr, e, false)
	settle(t, &tr)
	if len(tr.parameters) != 0 || len(b.Sprites(0)) == 0 {
		t.Fatal("obsolete override survived new range")
	}
}
