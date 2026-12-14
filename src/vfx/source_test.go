package vfx

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

const twinPulse = `{
	"$schema":"effect.schema.json", "version":1,"name":"Pulse","seed":18446744073709551615,
	"markers":{"hit":0.1},
	"layers":[
		{"recipe":"pair","name":"Echo","radius":0,"motion":[],
		 "emission":{"loop":false,"bursts":[{"at":"hit","count":1}]},
		 "appearance":{"texture":"echo","color":["#3355ab"]}},
		{"recipe":"pair","name":"Pulse"}
	],
	"recipes":{
		"pair":{"capacity":8,"lifetime":[1,1],"radius":1,
		 "motion":[{"type":"drag","strength":1}],
		 "emission":{"duration":2,"loop":true,"bursts":[{"count":2},{"time":0.5,"count":3}]},
		 "appearance":{"shape":"sprite","texture":"pulse","flipbook":{"columns":4,"rows":2},
		 "size":[2,1],"color":["#ffffff","#000000"]}}
	}
}`

func TestRecipeExpansion(t *testing.T) {
	e, err := Decode([]byte(twinPulse))
	if err != nil {
		t.Fatal(err)
	}
	a, b := e.Layers[0], e.Layers[1]
	if e.Seed != ^uint64(0) || a.Name != "Echo" || a.Radius != 0 || len(a.Motion) != 0 ||
		a.Emission.Loop || a.Emission.Duration != 2 || len(a.Emission.Bursts) != 1 ||
		a.Emission.Bursts[0].Time != 0 || len(a.Appearance.Color) != 1 || a.Appearance.Flipbook.Rows != 2 {
		t.Fatalf("override failed: %+v", a)
	}
	a.Appearance.Size[0] = 5
	if b.Radius != 1 || !b.Emission.Loop || len(b.Motion) != 1 || len(b.Emission.Bursts) != 2 ||
		b.Appearance.Size[0] != 2 || len(b.Appearance.Color) != 2 || b.Appearance.Color[0] != "#ffffff" {
		t.Fatalf("recipe mutations leaked: %+v", b)
	}
	data, err := e.Encode()
	if err != nil || bytes.Contains(data, []byte("recipe")) {
		t.Fatal("expected standalone source", err)
	}
	p, err := Parse(data)
	if err != nil || !reflect.DeepEqual(p, mustCompile(t, e)) {
		t.Fatal("expanded plan changed", err)
	}
	h, _ := p.NewPool(1).Acquire()
	for range 6 {
		h.Step(Tick, matrix.Vec3Zero())
	}
	if len(h.Sprites(0)) != 0 || len(h.Sprites(1)) != 2 {
		t.Fatal("wrong births before marker")
	}
	h.Step(Tick, matrix.Vec3Zero())
	if len(h.Sprites(0)) != 1 || h.Sprites(0)[0].Width != 5 {
		t.Fatal("marker or edited curve lost")
	}
}

func TestSourceDiagnostics(t *testing.T) {
	for _, tc := range []struct{ before, after, want string }{
		{`"name":"Pulse"`, `"name":"Pulse","name":"Again"`, "duplicate"},
		{`"version":1`, `"Version":1`, "Version"},
		{`"version":1`, `"version":1,"wind":[1,2]`, "wind"},
		{`"lifetime":[1,1]`, `"lifetime":[1,1,2]`, "lifetime"},
		{`"radius":0`, `"radius":null`, "null"},
		{`"radius":0`, `"radius":0,"velocity":[0,null,0]`, "null"},
		{`"size":[2,1]`, `"size":[null,1]`, "null"},
		{`"texture":"echo"`, `"texture":"echo","flipbook":{"rows":1}`, "flipbook"},
		{`"texture":"echo"`, `"texure":"echo"`, "texure"},
		{`"recipe":"pair"`, `"recipe":"missing"`, "missing"},
		{`"recipe":"pair"`, `"recipe":null`, "null"},
		{`"pair":{`, `"pair":{"name":null,`, "null"},
		{`"recipe":"pair"`, `"recipe":"builtin/unknown"`, "builtin/unknown"},
		{`"pair":{`, `"builtin/test":{`, "reserved"},
		{`"pair":{`, `"pair":{"name":"X",`, "name"},
		{`"pair":{`, `"pair":{"recipe":"pair",`, "recipe"},
		{`"pair":{`, `"unused":{},"pair":{`, "unused"},
		{`"at":"hit"`, `"at":"typo"`, "typo"},
		{`"radius":0`, `"radius":-1`, "Echo"},
	} {
		data := []byte(strings.Replace(twinPulse, tc.before, tc.after, 1))
		_, err := Parse(data)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want error containing %q, got %v", tc.after, tc.want, err)
		}
	}
}

func TestValidateSource(t *testing.T) {
	data := strings.Replace(twinPulse, `"name":"Pulse"}`, `"name":"Pulse","appearance":{"texture":"echo"}}`, 1)
	r, err := Validate([]byte(data))
	if err != nil || !slices.Equal(r.Textures, []string{"echo", "pulse"}) ||
		r.Capacity != 16 || r.Layers[0].Peak != 1 || r.Layers[1].Peak != 5 {
		t.Fatal(r, err)
	}
}

func TestPeakAcrossLoopSeam(t *testing.T) {
	for _, life := range []matrix.Float{0.05, 0.5, 1, 1.5, 5.5} {
		e := fixture()
		l := &e.Layers[0]
		l.Lifetime = matrix.Vec2{life, life}
		l.Capacity = 1000
		l.Emission = Emission{Duration: 1, Loop: true, Bursts: []Burst{{Count: 5}, {Time: .95, Count: 7}}}
		p := mustCompile(t, e)
		h, _ := p.NewPool(1).Acquire()
		var peak int
		for range 480 {
			h.Step(Tick, matrix.Vec3Zero())
			peak = max(peak, len(h.Sprites(0)))
		}
		if got := p.layers[0].peak(); got != uint64(peak) {
			t.Fatalf("lifetime %v: got %d, actual %d", life, got, peak)
		}
	}
}
