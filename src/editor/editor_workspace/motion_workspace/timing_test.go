package motion_workspace

import (
	"reflect"
	"slices"
	"testing"

	author "kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/engine/motion/motiondoc"
)

const timingFixture = `{
 "version":1, "duration":5, "width":960, "height":540,
 "parameters":{"distance":48,"title":{"type":"text","default":"A B C"}},
 "shapes":[
    {"id":"title","type":"text","text":{"param":"title"},"size":48,"x":480,"y":80},
    {"id":"badge","type":"circle","radius":24}
 ],
 "moments":[{"id":"impact","time":2}],
 "events":[{"id":"notify","at":"impact","offset":0.25}],
 "tracks":[
    {"id":"arrival","target":"title","property":"y","from":{"param":"distance"},"to":0,
     "duration":0.5,"endAt":"impact","unit":"glyph","stagger":0.25},
    {"id":"fade","target":"title","property":"opacity","from":0,"to":1,"start":1.25,"duration":0.25},
    {"id":"pulse","target":"badge","property":"scaleY","startAt":"impact","offset":0.5,
     "keyframes":[{"time":0,"value":1},{"time":0.25,"value":2,"ease":"outExpo"},{"time":1,"value":1}]}
 ]
}`

func timingDoc(t *testing.T) (*author.Draft, motiondoc.Document, map[string]motiondoc.TrackTiming) {
	t.Helper()
	d, err := author.New([]byte(timingFixture))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := d.Source()
	if err != nil {
		t.Fatal(err)
	}
	spans, err := doc.TrackTimings(nil)
	if err != nil {
		t.Fatal(err)
	}
	return d, doc, spans
}

func timingCommit(t *testing.T, d *author.Draft, ops ...edit) (*author.Draft, motiondoc.Document, map[string]motiondoc.TrackTiming) {
	t.Helper()
	before, _ := d.Source()
	preview, err := mtPreviewTimes(before, ops, nil)
	if err != nil {
		t.Fatal(err)
	}
	next, err := d.Apply(d.Revision(), ops)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := next.Source()
	actual, err := doc.TrackTimings(nil)
	if err != nil || !reflect.DeepEqual(preview, actual) {
		t.Fatalf("preview differs from commit %v %v %v", preview, actual, err)
	}
	undo, err := next.Undo()
	if err != nil || undo.Revision() != d.Revision() {
		t.Fatalf("drag must undo as one edit %v", err)
	}
	return next, doc, actual
}

func TestTimingMomentsAndBindings(t *testing.T) {
	d, doc, spans := timingDoc(t)
	if a := spans["arrival"]; a.Start != 1 || a.Spread != .5 || a.End() != 2 {
		t.Fatal(a)
	}
	short, err := doc.TrackTimings(fields{"title": "AB"})
	if err != nil || short["arrival"].Start != 1.25 {
		t.Fatal(short, err)
	}
	ops, err := mtMove("moment", mtFind(doc, "moment", "impact"), 3, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, doc, spans = timingCommit(t, d, ops)
	if spans["arrival"].Start != 2 || spans["pulse"].Start != 3.5 || spans["fade"].Start != 1.25 {
		t.Fatal(spans)
	}
	c, err := doc.Compile(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Canvas.Close()
	if c.Events[0].Time != 3.25 {
		t.Fatal(c.Events)
	}
	tr := mtFind(doc, "track", "arrival")
	spread, err := mtUnit(tr, mtFind(doc, "shape", "title"), "word", .75)
	if err != nil {
		t.Fatal(err)
	}
	d, doc, spans = timingCommit(t, d, spread)
	if spans["arrival"].Start != 1.75 {
		t.Fatal(spans)
	}
	tr = mtFind(doc, "track", "arrival")
	if tr["stagger"] != nil || tr["from"].(fields)["param"] != "distance" {
		t.Fatal(tr)
	}
	if _, err := mtUnit(tr, mtFind(doc, "shape", "title"), "whole", 0); err == nil {
		t.Fatal("cannot rewrite a bound coordinate")
	}
	_, _, spans = timingCommit(t, d, mtLink("track", tr, "Free", 1.75))
	if spans["arrival"].Start != 1.75 {
		t.Fatal(spans)
	}
}

func TestTimingSpreadRetainsIntervals(t *testing.T) {
	d, doc, spans := timingDoc(t)
	edits, err := mtDistribute(list(doc["tracks"]), []string{"badge", "title"}, spans, map[string]float64{"impact": 2}, .5)
	if err != nil {
		t.Fatal(err)
	}
	_, doc, spans = timingCommit(t, d, edits...)
	if spans["arrival"].Start != 1.5 || spans["fade"].Start != 1.75 || spans["pulse"].Start != 1 {
		t.Fatal(spans)
	}
	if tr := mtFind(doc, "track", "pulse"); tr["startAt"] != "impact" || tr["offset"] != -1.0 {
		t.Fatal(tr)
	}
}

func TestTimingStretchAndEditKeys(t *testing.T) {
	d, doc, spans := timingDoc(t)
	pulse := mtFind(doc, "track", "pulse")
	op, err := mtStretch(pulse, spans["pulse"], 2)
	if err != nil {
		t.Fatal(err)
	}
	d, doc, spans = timingCommit(t, d, op)
	if !slices.Equal(spans["pulse"].Keys, []float64{0, .5, 2}) {
		t.Fatal(spans)
	}
	tr := mtFind(doc, "track", "pulse")
	_, doc, _ = timingCommit(t, d, mtKeyEdit(tr, 1, "value", 1.25))
	k := mtKeys(mtFind(doc, "track", "pulse"))[1].(fields)
	if k["ease"] != "outExpo" || k["value"] != 1.25 || k["time"] != .5 {
		t.Fatal(k)
	}
	if mtKeys(pulse)[1].(fields)["time"] != .25 {
		t.Fatal("source changed")
	}
}

func TestTimingTextOffsetConversion(t *testing.T) {
	tr := fields{"id": "rise", "property": "position", "from": []any{490., 128.}, "to": []any{480., 80.}, "duration": .5}
	title := fields{"type": "text", "x": 480., "y": 80.}
	op, err := mtUnit(tr, title, "glyph", .2)
	if err != nil || !reflect.DeepEqual(op.Values["from"], []any{10., 48.}) || !reflect.DeepEqual(op.Values["to"], []any{0., 0.}) {
		t.Fatal(op, err)
	}
}

func TestTimingReverseUnitRoundTrip(t *testing.T) {
	d, doc, spans := timingDoc(t)
	tr := mtFind(doc, "track", "arrival")
	op, err := mtUnit(tr, mtFind(doc, "shape", "title"), "glyph-reverse", .5)
	if err != nil {
		t.Fatal(err)
	}
	d, doc, got := timingCommit(t, d, op)
	tr = mtFind(doc, "track", "arrival")
	if mtUnitOption(tr) != "glyph-reverse" || !reflect.DeepEqual(got, spans) {
		t.Fatal(got, tr)
	}
	op, err = mtUnit(tr, mtFind(doc, "shape", "title"), "word", .5)
	if err != nil {
		t.Fatal(err)
	}
	_, doc, _ = timingCommit(t, d, op)
	if mtFind(doc, "track", "arrival")["reverse"] != nil {
		t.Fatal("direction not restored")
	}
}
