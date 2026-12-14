package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestAppearanceEncoding(t *testing.T) {
	for i, shape := range []string{"glow", "flame", "smoke", "spark", "sigil", "orb", "sprite", "arc", "shard", "shockwave"} {
		for _, d := range []matrix.Float{0, 0.0001, .036, 1, 9.8, 1000} {
			e := fixture()
			a := &e.Layers[0].Appearance
			a.Shape, a.Texture, a.SoftDistance = shape, "atlas", d
			a.Blend = "additive"
			a.Flipbook = Flipbook{Columns: 31, Rows: 32}
			p := mustCompile(t, e)
			h, _ := p.NewPool(1).Acquire()
			h.Step(Tick, matrix.Vec3Zero())
			mode := int(h.Sprites(0)[0].Shape)
			if mode&15 != i || mode&16 == 0 || mode>>14&31 != 30 || mode>>19 != 31 || !p.Additive(0) || p.FullQuad(0) != (shape == "sprite" || shape == "spark" || shape == "arc") || p.Shard(0) != (shape == "shard") {
				t.Fatalf("incorrect rendering mode for %s: %x", shape, mode)
			}
			f := (mode >> 5) & 511
			if d == 0 {
				if f != 0 {
					t.Fatalf("unexpected soft particles for %s", shape)
				}
			} else if decoded := matrix.Pow(matrix.Float(2), matrix.Float(f-280)/20); matrix.Abs(1-decoded/d) > .018 {
				t.Fatalf("decoded %v for %v", decoded, d)
			}
		}
	}
}

func TestWeightedMaskFootprint(t *testing.T) {
	for _, shape := range []string{"glow", "flame", "smoke", "spark", "orb", "shockwave", "distortion"} {
		for _, blend := range []string{"", "weighted", "additive"} {
			a := Appearance{Shape: shape, Blend: blend, SoftDistance: 1}
			value, err := a.renderMode()
			if err != nil {
				t.Fatal(err)
			}
			mode := int(value)
			want := (shape == "glow" || shape == "flame" || shape == "smoke" || shape == "spark") && blend != "additive"
			if (mode&(1<<14) != 0) != want || mode&16 != 0 || mode>>5&511 != 280 {
				t.Fatalf("shape %s blend %q: unexpected mask flags or soft depth in %x", shape, blend, mode)
			}
			a.Texture = "sheet"
			if v, err := a.renderMode(); err != nil || int(v) != (mode&16383)|16 {
				t.Fatalf("shape %s blend %q: changed unanimated texture layout", shape, blend)
			}
		}
	}
}

func TestInvalidAppearance(t *testing.T) {
	for _, bad := range []func(*Appearance){
		func(a *Appearance) { a.Blend = "add" },
		func(a *Appearance) { a.SoftDistance = -1 },
		func(a *Appearance) { a.SoftDistance = matrix.NaN() },
		func(a *Appearance) { a.SoftDistance = 1001 },
		func(a *Appearance) { a.Shape = "sprite" },
		func(a *Appearance) { a.Flipbook = Flipbook{1, 1} },
		func(a *Appearance) { a.Texture = "atlas"; a.Flipbook = Flipbook{0, 3} },
		func(a *Appearance) { a.Texture = "atlas"; a.Flipbook = Flipbook{1, 33} },
	} {
		e := fixture()
		bad(&e.Layers[0].Appearance)
		if _, err := Compile(e); err == nil {
			t.Errorf("accepted %+v", e.Layers[0].Appearance)
		}
	}
}
