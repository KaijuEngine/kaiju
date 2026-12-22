package motion_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func keyWorkspace(t *testing.T) *Workspace {
	t.Helper()
	w := &Workspace{ed: motionTestEditor{doc: &authoring.Document{}}}
	w.Host = engine.NewHost("Motion FX", nil, assets.NewMockDB(nil))
	if err := w.load(authoring.MotionSource{}, []byte(timingFixture)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.comp.Canvas.Close() })
	w.selectShapes("badge")
	w.canvas.scale = 1
	return w
}

func TestAutoKeyCanvasInspectorAndExit(t *testing.T) {
	w := keyWorkspace(t)
	if err := w.load(authoring.MotionSource{}, []byte(`{"version":1,"width":320,"height":240,"duration":4,
		"shapes":[{"id":"badge","type":"rect","width":32,"height":24}],
		"tracks":[{"id":"grow","target":"badge","property":"scaleY","start":2,"duration":1,"from":1,"to":2}]}`)); err != nil {
		t.Fatal(err)
	}
	w.selectShapes("badge")
	w.canvas.area = matrix.Vec2{320, 240}
	w.canvas.size = w.canvas.area
	w.setAutoKey(true)
	before := w.draft.Revision()
	drag := func(mode string, at float64, start, p matrix.Vec2) []edit {
		t.Helper()
		w.seek(at)
		if err := w.syncTiming(); err != nil {
			t.Fatal(err)
		}
		geom, err := w.comp.Canvas.GeometryAt(nil, at)
		if err != nil {
			t.Fatal(err)
		}
		d := &canvasDrag{mode: mode, start: start, before: geom, ids: w.selection, restore: at, playAt: at}
		ops, err := w.canvasEdits(d, p, &hid.Keyboard{})
		if err != nil {
			t.Fatal(err)
		}
		return ops
	}
	ops := drag("design", 1, matrix.Vec2{}, matrix.Vec2{100, 40})
	if err := w.commitKeys(ops, 1); err != nil {
		t.Fatal(err)
	}
	id := w.track
	w.seek(.5)
	pos, err := w.sampledValue("badge", "position")
	if err != nil || !reflect.DeepEqual(pos, []any{50., 20.}) {
		t.Fatal(pos, err)
	}
	w.Undo()
	if w.draft.Revision() != before {
		t.Fatal("both keys should undo in one edit")
	}
	w.Redo()
	if err := w.keyAt("badge", "x", 30.); err != nil {
		t.Fatal(err)
	}
	if err := w.syncTiming(); err != nil {
		t.Fatal(err)
	}
	tr := mtFind(w.source, "track", id)
	if w.track != id || !w.keyedHere(tr) || !reflect.DeepEqual(mtKeys(tr)[1].(fields)["value"], []any{30., 20.}) {
		t.Fatal(tr)
	}
	w.seek(1)
	if err := w.keyAt("badge", "y", 72.); err != nil {
		t.Fatal(err)
	}
	ops = drag("exit", 1.5, matrix.Vec2{}, matrix.Vec2{0, 20})
	if !reflect.DeepEqual(ops[0].Values["from"], []any{100., 72.}) || !reflect.DeepEqual(ops[0].Values["to"], []any{100., 92.}) {
		t.Fatal(ops)
	}
	w.seek(0)
	if err := w.keyAt("badge", "rotation", nil); err != nil {
		t.Fatal(err)
	}
	if keys := mtKeys(mtFind(w.source, "track", w.track)); len(keys) != 1 {
		t.Fatal(keys)
	}
	ops = drag("rotation", 1, matrix.Vec2{120, 72}, matrix.Vec2{100, 92})
	if err := w.commitKeys(ops, 1); err != nil {
		t.Fatal(err)
	}
	if v, err := w.sampledValue("badge", "rotation"); err != nil || v != 90. {
		t.Fatal(v, err)
	}
	ops = drag("scale", 1, matrix.Vec2{120, 72}, matrix.Vec2{140, 72})
	if len(ops) != 2 {
		t.Fatal("preserve existing scaleY", ops)
	}
	if err := w.commitKeys(ops, 1); err != nil {
		t.Fatal(err)
	}
	if v, err := w.sampledValue("badge", "scale"); err != nil || !reflect.DeepEqual(v, []any{2., 2.}) {
		t.Fatal(v, err)
	}
}

func TestKeyBeforeAfterAndBindings(t *testing.T) {
	w := keyWorkspace(t)
	w.seek(1)
	if err := w.keyTrackAt("arrival", 70.); err == nil {
		t.Fatal("overwrote a binding")
	}
	if err := w.unlinkKey("arrival", 0); err != nil {
		t.Fatal(err)
	}
	if got := mtKeys(mtFind(w.source, "track", "arrival"))[0].(fields)["value"]; got != 48. {
		t.Fatal(got)
	}
	w.Undo()
	w.seek(1.25)
	if err := w.keyTrackAt("arrival", nil); err != nil {
		t.Fatal(err)
	}
	tr := mtFind(w.source, "track", "arrival")
	keys := mtKeys(tr)
	if !keyBound(keys[0].(fields)["value"]) || keys[1].(fields)["value"] != 24. {
		t.Fatal(keys)
	}
	w.seek(2.5)
	if err := w.keyTrackAt("arrival", 0.); err != nil {
		t.Fatal(err)
	}
	w.seek(.5)
	if err := w.keyTrackAt("arrival", 42.); err != nil {
		t.Fatal(err)
	}
	if err := w.syncTiming(); err != nil {
		t.Fatal(err)
	}
	span := w.timing.times["arrival"]
	if span.End() != 3 || span.Start != .5 || !reflect.DeepEqual(span.Keys, []float64{0, .5, .75, 1, 2}) || mtFind(w.source, "track", "arrival")["endAt"] != "impact" {
		t.Fatal(span)
	}
	w.timing.showAll = true
	w.collapseTracks("title", true)
	w.timing.reveal = "pulse"
	w.gatherLanes(1)
	if len(w.timing.lanes) != 3 || w.timing.lanes[w.timing.scroll]["id"] != "pulse" {
		t.Fatal(w.timing.lanes)
	}
}

func TestKeyInsertPreservesEasingAndBoundTimes(t *testing.T) {
	w := keyWorkspace(t)
	w.seek(3)
	if err := w.keyTrackAt("pulse", nil); err != nil {
		t.Fatal(err)
	}
	pulse := mtFind(w.source, "track", "pulse")
	keys := mtKeys(pulse)
	if len(keys) != 4 || keys[1].(fields)["ease"] != "outExpo" || keys[2].(fields)["time"] != .5 || pulse["startAt"] != "impact" {
		t.Fatal(pulse)
	}
	if sample := keys[2].(fields)["value"].(float64); sample >= 1.5 || sample <= 1 {
		t.Fatal("expected eased sample", sample)
	}
	bound := fields{"param": "distance"}
	for prop, shape := range map[string]fields{
		"position": {"y": bound},
		"scale":    {"scale": []any{1., bound}},
		"blur":     {"glow": fields{"blur": bound}},
		"trimEnd":  {"trim": []any{0., bound}},
		"number":   {"text": bound},
	} {
		if channelSourceError(shape, prop) == nil {
			t.Fatal("masked bound", prop)
		}
	}
	if _, err := mtStretch(fields{"duration": "$duration"}, w.timing.times["pulse"], .5); err == nil {
		t.Fatal("overwrote duration input")
	}
}
