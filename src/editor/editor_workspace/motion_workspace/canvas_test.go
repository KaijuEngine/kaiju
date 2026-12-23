package motion_workspace

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/matrix"
)

func TestPullMoveAndEditKey(t *testing.T) {
	d, err := motiondoc.New([]byte(`{"version":1,"width":320,"height":240,"duration":2,"shapes":[{"id":"line","type":"line","x":20,"y":20,"x2":50,"y2":40}]}`))
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := d.Source()
	s := list(doc["shapes"])[0].(fields)
	e, err := canvasPull(s, nil, "rise", "enter", matrix.Vec2{0, 60}, 0, .5)
	if err != nil {
		t.Fatal(err)
	}
	d, err = d.Apply(d.Revision(), []edit{e})
	if err != nil {
		t.Fatal(err)
	}
	doc, _ = d.Source()
	move, err := canvasTranslate(s, list(doc["tracks"]), matrix.Vec2{30, 5})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := d.Apply(d.Revision(), move)
	if err != nil {
		t.Fatal(err)
	}
	next, _ := moved.Source()
	line := list(next["shapes"])[0].(fields)
	rise := list(next["tracks"])[0].(fields)
	if !reflect.DeepEqual(rise["from"], []any{50., 85.}) || !reflect.DeepEqual(rise["to"], []any{50., 25.}) || line["x2"] != 80. || line["y2"] != 45. {
		t.Fatal(next)
	}
	key, err := canvasMoveTrack(rise, matrix.Vec2{0, 10}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := key.Values["from"]; ok || !reflect.DeepEqual(key.Values["to"], []any{50., 35.}) {
		t.Fatal(key)
	}
	restored, err := moved.Undo()
	if err != nil || restored.Revision() != d.Revision() {
		t.Fatal("expected one undo step")
	}
}

func TestCanvasRespectsBindings(t *testing.T) {
	s := fields{"id": "label", "x": 100.}
	t1 := fields{"id": "slide", "target": "label", "property": "position", "keyframes": []any{
		fields{"value": []any{20., 40.}}, fields{"value": []any{fields{"param": "x"}, 50.}},
	}}
	if _, err := canvasTranslate(s, []any{t1}, matrix.Vec2{10, 2}); err == nil {
		t.Fatal("bound channel overwritten")
	}
	if _, err := canvasMoveTrack(t1, matrix.Vec2{10, 2}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := canvasTranslate(s, []any{t1}, matrix.Vec2{0, 2}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(t1["keyframes"].([]any)[0].(fields)["value"], []any{20., 40.}) {
		t.Fatal("source mutated")
	}
}

func TestCanvasViewZoom(t *testing.T) {
	c := canvasState{area: matrix.Vec2{920, 540}, size: matrix.Vec2{1920, 1080}, scale: .45, dpi: 1.5}
	p := matrix.Vec2{431, 100}
	q := c.point(p)
	c.zoom(p, 1.25)
	if c.pixel(q).Distance(p) > .001 {
		t.Fatal("zoom lost cursor anchor")
	}
}
