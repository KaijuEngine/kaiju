package vfx_workspace

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestInspectorNumberRoundTrip(t *testing.T) {
	for id, value := range map[string]matrix.Float{
		"CurveTime": 0.5 + matrix.FloatEpsilon,
		"Rate":      (1 + matrix.FloatEpsilon) * (1 << 20),
	} {
		text := inspectorText(id, &value)
		if got, err := inspectorNumber(text); err != nil || got != value {
			t.Fatalf("%s = %g formatted as %q and parsed as %g: %v", id, value, text, got, err)
		}
	}
}

func TestInspectorCurveControls(t *testing.T) {
	w := headlessWorkspace(t)
	w.selected = len(w.model.Effect().Layers) - 1
	w.refreshInspector()
	submit := func(id, value string) {
		field := w.fx(id).UI
		field.ToInput().SetTextWithoutEvent(value)
		field.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	press := func(i int) {
		w.fx("KeyCount").Parent.Value().Children[i].UI.ExecuteEvent(ui.EventTypeClick)
		w.refreshInspector()
	}
	a := func() vfx.Appearance { return w.inspectedLayer().Appearance }
	if len(a().SizeKeys) != 0 || w.model.Dirty() {
		t.Fatal("preview should preserve implicit keys")
	}
	w.fx("CurveEase").UI.ToSelect().PickOptionByLabel("bezier")
	w.refreshInspector()
	submit("CurveX1", ".21")
	submit("CurveY2", ".79")
	submit("CurveMin", ".6")
	if k := a().SizeKeys[0]; k.Handles != (matrix.Vec4{.21, 0, .58, .79}) || k.Ease != "bezier" || a().SizeRange != (matrix.Vec2{.6, 1}) {
		t.Fatal("failed to author a segment", k, a().SizeRange)
	}
	press(2)
	submit("CurveTime", ".28")
	submit("CurveTime", "0")
	if a().SizeKeys[1].Time != .28 || w.fx("CurveTime").UI.ToInput().Text() != "0.28" {
		t.Fatal("out-of-order keys should be rejected")
	}
	press(0)
	press(3)
	if a().SizeKeys[1].Time != .14 || a().SizeKeys[2].Time != .28 || len(a().SizeKeys) != len(a().Size) {
		t.Fatal("insert", a().SizeKeys)
	}
	press(4)
	if a().SizeKeys[1].Time != .28 {
		t.Fatal("delete", a().SizeKeys)
	}
	w.fx("Channel").UI.ToSelect().PickOptionByLabel("color")
	w.fx("CurveEase").UI.ToSelect().PickOptionByLabel("step")
	w.refreshInspector()
	press(3)
	if a().Color[0] != a().Color[1] || a().ColorKeys[0].Ease != "step" {
		t.Fatal("gradient should hold its left color")
	}
	w.fx("Channel").UI.ToSelect().PickOptionByLabel("opacity")
	submit("CurveMin", ".35")
	submit("CurveMax", ".8")
	w.Undo()
	if a().OpacityRange != (matrix.Vec2{.35, 1}) {
		t.Fatal("undo", a().OpacityRange)
	}
	w.Redo()
	if a().OpacityRange != (matrix.Vec2{.35, .8}) || w.model.Recipe(w.selected) != "builtin/sparks" {
		t.Fatal("redo or recipe lost")
	}
}

func TestInspectorCurveResizeEdges(t *testing.T) {
	l := vfx.Sparks("Flare")
	l.Appearance.Size = []matrix.Float{1, 2}
	l.Appearance.SizeKeys = []vfx.CurveKey{{Ease: "in"}, {Time: 1}}
	s := inspectorState{channel: "size", key: 1}
	s.resizeCurve(&l, true)
	if l.Appearance.SizeKeys[1].Time != .5 || l.Appearance.Size[1] != 1.25 || s.key != 1 {
		t.Fatal("split last segment", l.Appearance)
	}
	s.resizeCurve(&l, false)
	s.resizeCurve(&l, false)
	if len(l.Appearance.SizeKeys) != 1 || l.Appearance.SizeKeys[0].Ease != "" {
		t.Fatal("removed segment retained ease")
	}
	if _, err := vfx.Compile(vfx.NewEffect("Flare", l)); err != nil {
		t.Fatal(err)
	}
}
