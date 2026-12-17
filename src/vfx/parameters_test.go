package vfx

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func parameterFixture() Effect {
	e := fixture()
	e.Parameters = []Parameter{
		{Name: "charge", Type: "float", Default: 1, Max: 2},
		{Name: "tint", Type: "color", Color: matrix.ColorWhite()},
		{Name: "origin", Type: "vector", Vector: matrix.Vec3{3}},
	}
	e.Layers[0].Bindings = []Binding{{"charge", "size"}, {"charge", "rate"}, {"charge", "opacity"}, {"charge", "emission"}, {"tint", "color"}, {"origin", "offset"}}
	return e
}

func TestLayerBindings(t *testing.T) {
	e := parameterFixture()
	p, err := Compile(e)
	if err != nil {
		t.Fatal(err)
	}
	bindings := p.LayerBindings(0)
	if !slices.Equal(bindings, e.Layers[0].Bindings) {
		t.Fatalf("wrong parameter targets %v", bindings)
	}
	bindings[0].Target = ""
	if !slices.Equal(p.LayerBindings(0), e.Layers[0].Bindings) {
		t.Fatal("inspection changed the compiled bindings")
	}
}

func TestParameterSource(t *testing.T) {
	e := parameterFixture()
	data, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	r, err := Validate(data)
	if err != nil || !slices.Equal(r.Parameters, e.Parameters) || r.Layers[0].Peak != 120 {
		t.Fatalf("bad report %+v %v", r, err)
	}
	e2, err := Decode(data)
	if err != nil || !reflect.DeepEqual(e, e2) {
		t.Fatal("parameter round trip", err, string(data))
	}
	a := e.Layers[0].Clone("B")
	a.Bindings[0].Target = "speed"
	if a.Bindings[0] == e.Layers[0].Bindings[0] {
		t.Fatal("shared bindings")
	}
	// Unused recipes must also resolve their parameter names, while an
	// explicit [] on an instance clears an inherited list of bindings.
	src := strings.Replace(twinPulse, `"recipes":{`, `"parameters":[{"type":"float","name":"k","max":1}],"recipes":{`, 1)
	src = strings.Replace(src, `"pair":{`, `"pair":{"bindings":[{"parameter":"k","target":"size"}],`, 1)
	src = strings.Replace(src, `"name":"Echo"`, `"name":"Echo","bindings":[]`, 1)
	got, err := Decode([]byte(src))
	if err != nil || len(got.Layers[0].Bindings) != 0 || len(got.Layers[1].Bindings) != 1 {
		t.Fatalf("recipe %+v %v", got, err)
	}
	src = strings.Replace(src, `"pair":{`, `"unused":{"capacity":1,"rate":1,"lifetime":[1,1],"appearance":{"shape":"spark","size":[1],"color":["#ffffff"]},"bindings":[{"parameter":"bad","target":"rate"}]},"pair":{`, 1)
	if _, err := Parse([]byte(src)); err == nil || !strings.Contains(err.Error(), "bad") {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		[]byte(`"color": [1,0,1]`), []byte(`"color":[1,0,1,null]`), []byte(`"color":[0,0,0,2]`),
		[]byte(`"color":[0,0,0,1],"extra":0`),
		[]byte(`"color":[0,0,0,1],"vector":[0,0,0]`),
		[]byte(`"color":[0,0,0,1],"min":0`),
	} {
		broken := bytes.Replace([]byte(`{"version":1,"name":"Test","parameters":[{"type":"color","name":"c",FIELD}],"layers":[{"name":"A","recipe":"builtin/smoke"}]}`), []byte("FIELD"), bad, 1)
		if _, err := Parse(broken); err == nil {
			t.Errorf("accepted %s", broken)
		}
	}
}

func TestParameterDiagnostics(t *testing.T) {
	for _, bad := range []func(*Effect){
		func(e *Effect) { e.Parameters[0].Name = " " },
		func(e *Effect) { e.Parameters[1].Name = "charge" },
		func(e *Effect) { e.Parameters[0].Type = "number" },
		func(e *Effect) { e.Parameters[0].Max = 0 },
		func(e *Effect) { e.Parameters[0].Default = 3 },
		func(e *Effect) { e.Parameters[0].Min = -1 },
		func(e *Effect) { e.Parameters[0].Max = matrix.Inf(1) },
		func(e *Effect) { e.Parameters[0].Color = matrix.ColorRed() },
		func(e *Effect) { e.Parameters[1].Color[1] = 2 },
		func(e *Effect) { e.Parameters[2].Vector[0] = matrix.NaN() },
		func(e *Effect) { e.Layers[0].Bindings[0].Parameter = "missing" },
		func(e *Effect) { e.Layers[0].Bindings[0].Target = "rate" },
		func(e *Effect) { e.Layers[0].Bindings[0].Target = "color" },
		func(e *Effect) { e.Layers[0].Bindings[0].Target = "motion.0.strength" },
		func(e *Effect) {
			e.Layers[0].Bindings[0].Target = "motion.00.strength"
			e.Layers[0].Motion = []Motion{{Type: "drag"}}
		},
		func(e *Effect) {
			e.Layers[0].Bindings[0].Target = "motion.0.strength"
			e.Layers[0].Motion = []Motion{{Type: "vortex", Strength: 100, Axis: matrix.Vec3Up()}}
		},
		func(e *Effect) { e.Layers[0].Bindings[5].Target = "target" },
		func(e *Effect) { e.Layers[0].Rate = MaxParticles },
		func(e *Effect) { e.Layers[0].Bindings = make([]Binding, MaxBindings+1) },
		func(e *Effect) { e.Parameters = make([]Parameter, MaxParameters+1) },
	} {
		e := parameterFixture()
		bad(&e)
		if _, err := Compile(e); err == nil {
			t.Errorf("accepted invalid effect %+v", e)
		}
	}
}

func TestParameterLeases(t *testing.T) {
	e := parameterFixture()
	e.Add(e.Layers[0].Clone("Echo"))
	plan := mustCompile(t, e)
	e.Parameters[0].Default = 0
	e.Layers[0].Bindings[0].Parameter = "missing"
	plan.Parameters()[0].Max = 0
	pool := plan.NewPool(2)
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	if !a.SetFloat("charge", 0) {
		t.Fatal("valid zero rejected")
	}
	a.Step(Tick, matrix.Vec3{})
	if a.Live(0) != 0 || a.Finished() {
		t.Fatal("zero multiplier stopped playback")
	}
	tint := matrix.Color{.25, .5, .75, .25}
	if !a.SetFloat("charge", 2) || !a.SetColor("tint", tint) || !a.SetVector("origin", matrix.Vec3{5}) {
		t.Fatal("valid input rejected")
	}
	if a.SetFloat("charge", 3) || a.SetFloat("tint", 1) || a.SetFloat("charge", matrix.NaN()) || a.SetColor("tint", matrix.Color{2}) || a.SetVector("origin", matrix.Vec3{matrix.NaN()}) || a.SetColor("?", tint) {
		t.Fatal("bad setter succeeded")
	}
	for range 2 {
		a.Step(Tick, matrix.Vec3{})
		for i := range plan.Layers() {
			if a.Live(i) != 2 {
				t.Fatalf("did not resume layer %d", i)
			}
			if v := a.Sprites(i)[0]; v.Width != 2 || v.Height != 2 || v.Position[0] != 5 || v.Color != (matrix.Color{.5, 1, 1.5, .5}) {
				t.Fatalf("bad override %+v", v)
			}
		}
		a.Restart()
	}
	a.ResetParameters()
	a.Step(Tick, matrix.Vec3{})
	b.Step(Tick, matrix.Vec3{})
	if b.Live(0) != 1 || b.Sprites(0)[0].Width != 1 || b.Sprites(0)[0].Position[0] != 3 || !slices.Equal(a.Sprites(0), b.Sprites(0)) {
		t.Fatal("defaults changed")
	}
	a.SetFloat("charge", 0)
	a.Step(Tick, matrix.Vec3{})
	if a.Live(0) != 1 || a.Sprites(0)[0].Width != 0 || a.Sprites(0)[0].Color != (matrix.Color{}) {
		t.Fatal("live sprites didn't update")
	}
	a.Release()
	fresh, _ := pool.Acquire()
	if a.SetFloat("charge", 0) || a.SetColor("tint", matrix.Color{}) || a.SetVector("origin", matrix.Vec3{}) {
		t.Fatal("accepted stale setter")
	}
	fresh.Step(Tick, matrix.Vec3{})
	if !slices.Equal(fresh.Sprites(0), b.Sprites(0)) {
		t.Fatal("lease retained prior overrides")
	}
}

func TestParameterMotionAndStrips(t *testing.T) {
	e := parameterFixture()
	l := &e.Layers[0]
	l.Motion = []Motion{{Type: "vortex", Strength: 1, Axis: matrix.Vec3Up()}, {Type: "drag", Strength: .1}, {Type: "turbulence", Strength: .2, Frequency: 1}}
	l.Bindings = []Binding{{"charge", "speed"}, {"origin", "velocity"}, {"charge", "motion.0.strength"}, {"charge", "motion.1.strength"}, {"charge", "motion.2.strength"}}
	l.Radius = .2
	beam := Beam("Beam")
	beam.Bindings = []Binding{{"origin", "target"}}
	end := Light("Tip")
	end.Attach = "end:Beam"
	end.Space = "local"
	end.Offset = matrix.Vec3{}
	e.Add(beam, end)
	player, _ := mustCompile(t, e).NewGPUPool(1, 1).Acquire()
	if player.GPUStream(0) != nil {
		t.Fatal("GPU has no per-tick speed history")
	}
	player.SetVector("origin", matrix.Vec3{4})
	player.SetFloat("charge", 2)
	want := l.Clone("Ash")
	want.Bindings = nil
	want.Velocity = matrix.Vec3{8}
	for i := range want.Motion {
		want.Motion[i].Strength *= 2
	}
	reference, _ := mustCompile(t, Effect{Version: 1, Name: "test", Seed: e.Seed, Layers: []Layer{want}}).NewPool(1).Acquire()
	player.Step(.1, matrix.Vec3{1})
	reference.Step(.1, matrix.Vec3{1})
	if !slices.Equal(reference.Sprites(0), player.Sprites(0)) {
		t.Fatal("motion differed from baked values")
	}
	if got := player.Sprites(2); len(got) != 1 || got[0].Position != (matrix.Vec3{5}) {
		t.Fatalf("tip missed target %+v", got)
	}
	player.SetVector("origin", matrix.Vec3{0, 3})
	player.Step(Tick, matrix.Vec3{1})
	if got := player.Sprites(2)[0].Position; got != (matrix.Vec3{1, 3}) {
		t.Fatal("moving tip", got)
	}
}

func TestParameterZeroAllocs(t *testing.T) {
	e := parameterFixture()
	e.Add(Sparks("Sparks"))
	e.Layers[1].Bindings = []Binding{{"charge", "motion.0.strength"}}
	plan := mustCompile(t, e)
	for _, pool := range []*Pool{plan.NewPool(1), plan.NewGPUPool(1, 1)} {
		if n := testing.AllocsPerRun(100, func() {
			h, _ := pool.Acquire()
			h.SetFloat("charge", .5)
			h.SetColor("tint", matrix.ColorBlue())
			h.SetVector("origin", matrix.Vec3{2})
			h.Step(Tick, matrix.Vec3{})
			h.Restart()
			h.SetFloat("charge", 2)
			h.Step(Tick, matrix.Vec3{})
			h.ResetParameters()
			h.Step(Tick, matrix.Vec3{})
			h.Release()
		}); n != 0 {
			t.Fatalf("allocated %g times", n)
		}
	}
}
