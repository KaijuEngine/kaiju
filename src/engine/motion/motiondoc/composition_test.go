package motiondoc

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

const titleSource = `{
	"version":1,"width":128,"height":72,"duration":2,"fps":30,"name":"Victory",
	"parameters":{
		"title":{"type":"text","default":"AB CD"},
		"accent":{"type":"color","default":"#F00"},
		"goal":{"type":"number","min":0,"max":128,"default":64},
		"fade":0.25
	},
	"moments":[{"id":"land","name":"Impact","time":1}],
	"events":[{"id":"continue","at":"land","offset":0.5},{"id":"flash","at":"land"},{"id":"sound","time":1}],
	"shapes":[{"type":"group","id":"panel","name":"Title panel","children":[
		{"type":"text","id":"title","text":{"param":"title"},"size":12,"fill":{"param":"accent"}},
		{"type":"rect","id":"bar","width":{"param":"goal"},"height":5,"fill":{"linear":["#000",{"param":"accent"}]}}
	]}],
	"tracks":[
		{"id":"enter","target":"title","unit":"glyph","property":"y","endAt":"land","spread":0.375,
		 "duration":{"param":"fade"},"from":12,"to":0},
		{"id":"move","target":"panel","property":"position","startAt":"land","offset":-0.5,
		 "duration":1,"from":[0,0],"to":["$goal",{"param":"goal"}]},
		{"id":"color","target":"bar","property":"fill","endAt":"land","offset":0.5,
		 "keyframes":[{"time":0,"value":"#000"},{"time":0.5,"value":{"param":"accent"}}]}
	]
}`

func TestVersionedMotionComposition(t *testing.T) {
	d, err := Decode([]byte(titleSource))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(d)
	params := args{"title": "$12", "goal": 96, "accent": "#00FF00"}
	c, err := d.Compile(params, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.FrameTime(30) != 1 || c.FrameTime(90) != 3 || c.Moments["land"] != 1 ||
		!slices.Equal(c.Events, []Event{{"flash", 1}, {"sound", 1}, {"continue", 1.5}}) {
		t.Fatalf("unexpected timing %+v", c)
	}
	at, err := c.Canvas.AtTime(c.FrameTime(30))
	if err != nil {
		t.Fatal(err)
	}
	snap := at.Snapshot()
	if snap["panel"].(args)["x"] != matrix.Float(48) || snap["bar"].(args)["width"] != matrix.Float(96) ||
		snap["title"].(args)["text"] != "$12" {
		t.Fatalf("unexpected sampled properties: %v", snap)
	}
	at, err = c.Canvas.AtTime(c.FrameTime(45))
	if err != nil {
		t.Fatal(err)
	}
	snap = at.Snapshot()
	if snap["bar"].(args)["fill"] != matrix.ColorGreen().Hex() {
		t.Fatalf("anchored keyframe did not reach override: %v", snap)
	}
	base, err := d.Build()
	if err != nil {
		t.Fatal(err)
	}
	if base.Snapshot()["title"].(args)["text"] != "AB CD" {
		t.Fatal("instance leaked into defaults")
	}
	after, _ := json.Marshal(d)
	if !bytes.Equal(before, after) {
		t.Fatal("compilation rewrote authored source")
	}
}

func TestTextSpreadResolution(t *testing.T) {
	d, err := Decode([]byte(titleSource))
	if err != nil {
		t.Fatal(err)
	}
	enter := d["tracks"].(list)[0].(args)
	for _, tc := range []struct {
		text, unit     string
		stagger, start float64
	}{
		{"AB CD", "glyph", .125, .375},
		{"XYZ\n", "glyph", .1875, .375},
		{"ABC   DEF", "word", .375, .375},
		{"ABC", "word", 0, .75},
		{"Z", "glyph", 0, .75},
	} {
		enter["unit"] = tc.unit
		resolved, _, err := d.resolve(args{"title": tc.text})
		if err != nil {
			t.Fatal(err)
		}
		track := resolved["tracks"].(list)[0].(args)
		stagger, _ := track["stagger"].(float64)
		if stagger != tc.stagger || track["start"] != tc.start {
			t.Errorf("%s %q: %v", tc.unit, tc.text, track)
		}
	}
}

func TestVersionedProceduralRoundTrip(t *testing.T) {
	d, err := Decode([]byte(`{
		"version":1,"width":64,"height":36,"duration":1,"seed":42,
		"parameters":{"ink":{"type":"color","default":"#123"},"extent":16},
		"script":"return {{type='rect',width=parameters.extent,height=10,x=time*32,fill=parameters.ink}}"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	a, err := d.Compile(args{"ink": "#f00"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.Parameters["ink"] = "#0f0"
	raw, _ := json.Marshal(d)
	reopened, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	b, err := reopened.Compile(args{"ink": "#f00"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := a.Canvas.PreviewAt(t.Context(), 64, 36, .5)
	if err != nil {
		t.Fatal(err)
	}
	if want.RGBAAt(20, 4).R != 255 {
		t.Fatalf("wrong procedural color: %v", want.RGBAAt(20, 4))
	}
	for _, frame := range []int{30, 8, 30} {
		img, err := b.Canvas.PreviewAt(t.Context(), 64, 36, b.FrameTime(frame))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(img.Pix, want.Pix) != (frame == 30) {
			t.Errorf("unexpected frame %d", frame)
		}
	}
}

func TestInvalidVersionedMotion(t *testing.T) {
	if _, err := Decode([]byte(`{"version":1,"version":2}`)); err == nil {
		t.Error("accepted duplicate JSON key")
	}
	for _, tc := range []struct {
		name   string
		change func(Document)
	}{
		{"version", func(d Document) { d["version"] = 2 }},
		{"fps", func(d Document) { d["fps"] = 0 }},
		{"track list", func(d Document) { d["tracks"] = true }},
		{"shape list", func(d Document) { d["shapes"] = args{"bogus": 1} }},
		{"shape type", func(d Document) { d["shapes"] = list{1} }},
		{"shape id", func(d Document) { delete(d["shapes"].(list)[0].(args), "id") }},
		{"track id", func(d Document) { delete(d["tracks"].(list)[0].(args), "id") }},
		{"duplicate track", func(d Document) { d["tracks"].(list)[0].(args)["id"] = "move" }},
		{"duplicate moment", func(d Document) { d["moments"] = append(d["moments"].(list), args{"id": "land", "time": 0}) }},
		{"duplicate event", func(d Document) { d["events"].(list)[2].(args)["id"] = "flash" }},
		{"unknown event anchor", func(d Document) { d["events"].(list)[0].(args)["at"] = "absent" }},
		{"event beyond duration", func(d Document) { d["duration"] = 1 }},
		{"unknown track anchor", func(d Document) { d["tracks"].(list)[0].(args)["endAt"] = "absent" }},
		{"multiple start fields", func(d Document) { d["tracks"].(list)[0].(args)["start"] = 0 }},
		{"negative start", func(d Document) { d["tracks"].(list)[0].(args)["duration"] = 1 }},
		{"spread without unit", func(d Document) { delete(d["tracks"].(list)[0].(args), "unit") }},
		{"spread and stagger", func(d Document) { d["tracks"].(list)[0].(args)["stagger"] = 0.1 }},
		{"unknown parameter", func(d Document) { d["background"] = args{"param": "missing"} }},
		{"text used as color", func(d Document) {
			d["parameters"].(args)["title"].(args)["default"] = "#123"
			d["background"] = args{"param": "title"}
		}},
		{"bad range", func(d Document) { d["parameters"].(args)["goal"].(args)["max"] = -2 }},
		{"extra field", func(d Document) { d["parameters"].(args)["title"].(args)["max"] = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := Decode([]byte(titleSource))
			if err != nil {
				t.Fatal(err)
			}
			tc.change(d)
			if c, err := d.Build(); err == nil || c != nil {
				t.Fatal("accepted invalid composition")
			}
		})
	}
	d, err := Decode([]byte(titleSource))
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range []args{{"missing": true}, {"title": 3}, {"accent": "aabbcc"}, {"goal": -1}, {"goal": 129}} {
		if c, err := d.Compile(values, nil); err == nil || c != nil {
			t.Errorf("accepted invalid override %v", values)
		}
	}
}
