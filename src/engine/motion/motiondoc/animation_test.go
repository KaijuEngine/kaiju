package motiondoc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCompositionRoundTrip(t *testing.T) {
	raw := []byte(`{
        "width":100,"height":70,"background":"#123","duration":2,"loop":true,"pingPong":true,
        "shapes":[{"type":"group","id":"rig","children":[
            {"type":"circle","id":"marker","radius":5},
            {"type":"line","id":"trail","x":10,"y":20,"x2":80,"y2":20}
        ]}],
        "parameters":{"rise":10,"target":30},
        "tracks":[
            {"target":"rig","property":"position","from":[0,0],"to":[0,"$rise"],"duration":1},
            {"target":"marker","property":"follow","from":0,"to":1,"duration":1,
               "path":[["M",10,20],["L",80,20]],"orient":true},
            {"target":"marker","property":"fill","from":"#123","to":"#ffa","duration":1,"ease":"outExpo"},
            {"target":"trail","property":"trimEnd","keyframes":[{"time":0,"value":0},{"time":1,"value":1}]}
        ],
        "seed":123,
        "script":"return {{type='rect', x=width/2, y=height-20, width=parameters.target, height=6+time, fill=string.format('#%06x',math.random(0,16777215))}}"
    }`)
	d, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	c, err := d.Build()
	if err != nil {
		t.Fatal(err)
	}
	p := c.Player()
	if !p.Loop || !p.PingPong || p.Duration != 2 {
		t.Fatalf("playback defaults: %+v", p)
	}
	p.Play()
	for range 5 {
		p.Advance(.1)
	}
	at, err := c.AtTime(p.Time())
	if err != nil {
		t.Fatal(err)
	}
	snap := at.Snapshot()
	if snap["rig"].(args)["y"] != matrix.Float(5) || snap["marker"].(args)["x"] != matrix.Float(45) || snap["trail"].(args)["pathLength"] != matrix.Float(35) {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	img, err := at.Preview(t.Context(), 100, 70)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := loaded.Build()
	if err != nil {
		t.Fatal(err)
	}
	later, err := restored.PreviewAt(t.Context(), 100, 70, 1)
	if err != nil || bytes.Equal(img.Pix, later.Pix) {
		t.Fatalf("expected animation: %v", err)
	}
	for range 3 {
		paused, err := restored.PreviewAt(t.Context(), 100, 70, .5)
		if err != nil || !bytes.Equal(img.Pix, paused.Pix) {
			t.Fatalf("round-trip seek differs: %v", err)
		}
	}
	loaded["parameters"].(args)["rise"] = 20
	loaded["parameters"].(args)["target"] = 15
	tuned, err := loaded.Build()
	if err != nil {
		t.Fatal(err)
	}
	newFrame, err := tuned.PreviewAt(t.Context(), 100, 70, .5)
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(70, 54) == newFrame.RGBAAt(70, 54) || img.RGBAAt(44, 22) == newFrame.RGBAAt(44, 22) {
		t.Error("rebinding parameters didn't update procedural and tracked geometry")
	}
}

func TestInvalidComposition(t *testing.T) {
	for _, raw := range []string{"{", "null", "[]", string([]byte{0xff})} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Fatalf("accepted invalid JSON %q", raw)
		}
	}
	shape := args{"type": "circle", "radius": 2, "id": "A"}
	for _, fields := range []args{
		{"duration": -1}, {"loop": 1}, {"seed": 1}, {"parameters": args{"speed": "x"}},
		{"shapes": list{shape, shape}}, {"script": "return {}"}, {"tracks": make(list, maxTracks+1)},
		{"tracks": list{args{"target": "missing", "property": "x", "from": 0, "to": 10, "duration": 1}}},
		{"tracks": list{args{"target": "A", "property": "x", "from": 0, "to": "$missing", "duration": 1}}},
		{"tracks": list{args{"target": "A", "property": "x", "from": 0, "to": 10, "duration": 1, "unit": "glyph"}}},
		{"tracks": list{args{"target": "A", "property": "x", "from": 0, "to": 10, "duration": 1, "ease": "typo"}}},
		{"tracks": list{args{"target": "A", "property": "x", "from": 0, "to": 10, "duration": 1, "unexpected": true}}},
		{"tracks": list{args{"target": "A", "property": "x", "keyframes": make(list, maxKeys+1)}}},
		{"tracks": list{args{"target": "A", "property": "x", "keyframes": list{args{"time": 0, "value": 0}, args{"time": 0, "value": 10}}}}},
		{"tracks": list{args{"target": "A", "property": "follow", "path": list{}, "from": 0, "to": 1, "duration": 1}}},
	} {
		fields["width"], fields["height"] = 32, 32
		if fields["shapes"] == nil {
			fields["shapes"] = list{shape}
		}
		if c, err := Build(fields); err == nil || c != nil {
			t.Errorf("accepted invalid composition keys: %v", fields["duration"])
		}
	}
}

func TestScriptIsolationAndLimits(t *testing.T) {
	for _, script := range []string{
		"return nil", "return {{type='circle',id='x',radius=1},{type='circle',id='x',radius=1}}",
		"return {{type='unknown'}}", "return __call('write')", "return load('return {}')()",
		"math.randomseed() return {}", "return pairs({})", "tostring({}) return {}",
		"string.format('%p',{}) return {}", "while true do end",
		"local a={} for i=1,4096 do a[i]={type='circle',radius=1} end return a",
		"return {{type='text',text=string.rep('x',16385),size=10}}",
	} {
		c, err := Build(args{"width": 10, "height": 10, "duration": 1, "script": script, "shapes": list{args{"type": "circle", "radius": 2}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.AtTime(0); err == nil || !strings.Contains(err.Error(), "motion script") {
			t.Errorf("script %q: %v", script, err)
		}
	}
	c, err := Build(args{"width": 10, "height": 10, "duration": 1, "script": "return {{type='circle',id='dynamic',radius=2,x=time*width}}"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.AtTimeContext(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled frame: %v", err)
	}
	at, err := c.AtTime(.5)
	if err != nil || at.Snapshot()["dynamic"].(args)["x"] != matrix.Float(5) {
		t.Fatalf("missing script shape: %v", err)
	}
}
