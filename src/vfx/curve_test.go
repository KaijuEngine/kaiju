package vfx

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCurveEasing(t *testing.T) {
	for ease, expected := range map[string]matrix.Float{
		"": .25, "linear": .25, "smooth": .15625, "step": 0, "in": .0625, "out": .4375,
	} {
		// A quarter of the way through the second segment.
		keys := []CurveKey{{}, {Time: .25, Ease: ease}, {Time: .75}}
		lo, hi, f := CurveSegment(keys, 3, .375)
		if lo != 1 || hi != 2 || f != expected {
			t.Errorf("%q at .375: %d, %d, %g", ease, lo, hi, f)
		}
	}
	keys := []CurveKey{{Time: .125, Ease: "bezier", Handles: matrix.Vec4{0, 1, 0, 1}}, {Time: .625}}
	// X = u^3. Normalized segment time 1/8 corresponds to u=1/2,
	// at which Y = 1-(1-u)^3 is 7/8.
	for age, want := range map[matrix.Float]matrix.Float{0: 0, .125: 0, .1875: .875, .625: 1, 1: 1} {
		if got := scalar([]matrix.Float{0, 1}, keys, age); matrix.Abs(got-want) > 1e-5 {
			t.Errorf("age %v: got %v, want %v", age, got, want)
		}
	}
}

func TestCurveSourceAndBaking(t *testing.T) {
	e := fixture()
	a := &e.Layers[0].Appearance
	a.SizeKeys = []CurveKey{{Ease: "step"}, {Time: .4}}
	a.ColorKeys = []CurveKey{{Time: .2, Ease: "in"}, {Time: .6}}
	a.OpacityKeys = []CurveKey{{Time: .1, Ease: "bezier", Handles: matrix.Vec4{0, 1, 0, 1}}, {Time: .9}}
	data, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, p, err := DecodePlan(data)
	if err != nil {
		t.Fatal(err)
	}
	copy := decoded.Layers[0].Clone("New")
	copy.Appearance.ColorKeys[0].Time = .3
	copy.Appearance.SizeKeys[0].Ease = "out"
	copy.Appearance.OpacityKeys[0].Handles[2] = .25
	other := decoded.Layers[0].Appearance
	if !slices.Equal(other.SizeKeys, a.SizeKeys) || !slices.Equal(other.ColorKeys, a.ColorKeys) || !slices.Equal(other.OpacityKeys, a.OpacityKeys) {
		t.Fatal("timing failed to round-trip or clone independently")
	}
	g, _ := p.NewGPUPool(1, 1).Acquire()
	if !g.Valid() || g.GPUStream(0) == nil {
		t.Fatal("authored timing must stay GPU eligible")
	}
	curve := g.GPUStream(0).Plan.Curve
	if curve[101].Width != 1 || curve[102].Width != 2 || matrix.Abs(curve[102].Color[0]-.75) > 1e-5 || matrix.Abs(curve[51].Color[3]-.125) > 1e-5 {
		t.Fatal(curve[101], curve[102], curve[51])
	}
	for i, c := range p.layers[0].curve {
		if c.width != curve[i].Width || c.height != curve[i].Height || c.color != curve[i].Color {
			t.Fatalf("different CPU/GPU sample %d", i)
		}
	}
	for _, replacement := range []string{"", "\"bad\": 1,", "\"time\": null,"} {
		bad := bytes.Replace(data, []byte(`"time": 0,`), []byte(replacement), 1)
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted invalid curve key %s", bad)
		}
	}
}

func TestCurveRejectInvalid(t *testing.T) {
	for _, change := range []func(*Appearance){
		func(a *Appearance) { a.ColorKeys = []CurveKey{{}} },
		func(a *Appearance) { a.SizeKeys = []CurveKey{{Time: .5}, {Time: .5}} },
		func(a *Appearance) { a.SizeKeys = []CurveKey{{Time: .5}, {Time: .4}} },
		func(a *Appearance) { a.SizeKeys = []CurveKey{{Time: matrix.NaN()}, {Time: .6}} },
		func(a *Appearance) { a.OpacityKeys = []CurveKey{{}, {Time: 1.01}} },
		func(a *Appearance) { a.OpacityKeys = []CurveKey{{Ease: "typo"}, {Time: 1}} },
		func(a *Appearance) { a.OpacityKeys = []CurveKey{{}, {Time: 1, Ease: "in"}} },
		func(a *Appearance) {
			a.SizeKeys = []CurveKey{{Ease: "bezier", Handles: matrix.Vec4{0, 1, 0, -.1}}, {Time: 1}}
		},
		func(a *Appearance) { a.SizeKeys = []CurveKey{{Handles: matrix.Vec4{0, 1, 0, 1}}, {Time: 1}} },
		func(a *Appearance) { a.SizeRange = matrix.Vec2{.5, .4} },
		func(a *Appearance) { a.OpacityRange = matrix.Vec2{0, 1.1} },
	} {
		e := fixture()
		change(&e.Layers[0].Appearance)
		if _, err := Compile(e); err == nil {
			t.Error("accepted", e.Layers[0].Appearance)
		}
	}
}

func TestCurveSeededScales(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Rate = 0
	l.Emission.Bursts = []Burst{{Count: 60}}
	a := &l.Appearance
	a.Size = []matrix.Float{1}
	a.Opacity = []matrix.Float{1}
	a.Aspect = 2
	a.SizeRange = matrix.Vec2{.2, .6}
	a.OpacityRange = matrix.Vec2{.7, .9}
	e.Parameters = []Parameter{{Name: "growth", Type: "float", Default: 1, Max: 2}}
	l.Bindings = []Binding{{Parameter: "growth", Target: "size"}}
	pool := mustCompile(t, e).NewGPUPool(1, 1)
	h, _ := pool.Acquire()
	if h.GPUStream(0) != nil {
		t.Fatal("randomized multipliers require CPU")
	}
	step := func() { h.Step(Tick, matrix.Vec3{}) }
	step()
	first := slices.Clone(h.Sprites(0))
	if len(first) != 60 || first[0].Width == first[1].Width || first[0].Color[3] == first[1].Color[3] {
		t.Fatal("missing per-birth variation")
	}
	if !h.SetFloat("growth", 2) {
		t.Fatal("binding")
	}
	step()
	for i, b := range h.Sprites(0) {
		x := first[i]
		if x.Width < .2 || x.Width > .6 || x.Color[3] < .7 || x.Color[3] > .9 || x.Height != 2*x.Width ||
			b.Width != 2*x.Width || b.Color[3] != x.Color[3] {
			t.Fatal("variation drift", i, x, b)
		}
	}
	h.ResetParameters()
	if n := testing.AllocsPerRun(20, func() { h.Restart(); step(); step() }); n != 0 {
		t.Fatal("playback allocations", n)
	}
	h.Restart()
	step()
	if !slices.Equal(h.Sprites(0), first) {
		t.Fatal("restart changed seeded style")
	}
	h.Release()
	h, _ = pool.AcquireSeeded(127)
	step()
	if first[0].Width == h.Sprites(0)[0].Width {
		t.Fatal("instance seed ignored")
	}
}
