// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image/png"
	"log"
	"math"
	"os"
)

var measure func(fixture, series, float64) bool

func wall(name, mat string, center, size vec) box {
	return box{Name: name, Finish: mat, Center: center, Size: size}
}

func enclosed(rho float64) *scene {
	return &scene{Materials: map[string]finish{"black": {}, "grey": {Tint: vec{rho, rho, rho}.Shrink(.96)}}}
}

func cavity() fixture {
	s := enclosed(.80)
	for k := range 3 {
		for _, sign := range []float64{-1, 1} {
			center, size := vec{}, vec{2, 2, 2}
			center[k], size[k] = 1.05*sign, .1
			s.Parts = append(s.Parts, wall(fmt.Sprint(k, sign), "grey", center, size))
		}
	}
	s.prepare(false)
	return fixture{scene: s, p: probe{name: "Cavity", id: 1, point: vec{1, 0, 0}, face: -1}, light: lamp{vec{}, 12, 1, .05, .45}}
}

// A black receiver looking +X sees only the east reflector. No point on
// that reflector can see the lamp through the lower half of the divider.
// The upper gap admits light reflected first from the west reflector.
func hidden(closed bool) fixture {
	s := enclosed(.7)
	s.Parts = []box{
		wall("Receiver", "black", vec{-.05, -.5, 0}, vec{.1, .4, .4}),
		wall("West", "grey", vec{-1.05, 0, 0}, vec{.1, 2, 2}),
		wall("East", "grey", vec{1.05, 0, 0}, vec{.1, 2, 2}),
		wall("Screen", "black", vec{-.5, -.5, 0}, vec{.1, 1, 2}),
	}
	name := "Hidden-open"
	if closed {
		s.Parts = append(s.Parts, wall("Plug", "black", vec{-.5, .5, 0}, vec{.1, 1, 2}))
		name = "Hidden-sealed"
	}
	s.prepare(false)
	return fixture{scene: s, p: probe{name: name, id: 0, point: vec{0, -.5, 0}, face: 1, sealed: closed}, light: lamp{vec{-.75, -.8, 0}, 12, 1, .05, .45}, hidden: true}
}

func portal(closed bool) fixture {
	s := enclosed(.70)
	s.Parts = []box{
		wall("Receiver", "grey", vec{2.05, 0, 0}, vec{.1, 2, 2}),
		wall("Reflector", "grey", vec{-2.05, 0, 0}, vec{.1, 2, 2}),
		wall("Top", "black", vec{0, .56, 0}, vec{.1, .88, 2}),
		wall("Bottom", "black", vec{0, -.56, 0}, vec{.1, .88, 2}),
		wall("Front", "black", vec{0, 0, .56}, vec{.1, .24, .88}),
		wall("Back", "black", vec{0, 0, -.56}, vec{.1, .24, .88}),
	}
	name := "Aperture-open"
	if closed {
		s.Parts = append(s.Parts, wall("Plug", "black", vec{}, vec{.1, .24, .24}))
		name = "Aperture-sealed"
	}
	s.prepare(false)
	return fixture{scene: s, p: probe{name: name, id: 0, point: vec{2, 0, 0}, face: -1, sealed: closed}, light: lamp{vec{-1, .70, 0}, 12, 1, .05, .45}, aperture: true}
}

// A second, deterministic integral over the visible patch of the far
// reflector. The far jamb at x=-.05 clips the projected patch to ±h.
func patch() float64 {
	const n = 256
	h := .12 * 4 / 2.05
	var sum float64
	for j := range n {
		for k := range n {
			y, z := h*((2*float64(j)+1)/n-1), h*((2*float64(k)+1)/n-1)
			r2 := 16 + y*y + z*z
			l2 := 1 + (.70-y)*(.70-y) + z*z
			l := math.Sqrt(l2)
			sum += 16 / (math.Pi * r2 * r2) * .70 * 12 / (math.Pi * l * (1 + .05*l + .45*l2))
		}
	}
	return sum * (2 * h / n) * (2 * h / n)
}

func analytic() {
	c := cavity()
	c.uniform = true
	paths := c.run(8, depth)
	for i := 1; i <= depth; i++ {
		actual, _ := paths.stats(i)
		if math.Abs(Y(actual)-4*(1-math.Pow(.8, float64(i)))) > 1e-12 {
			log.Fatal("uniform furnace failed at ", i)
		}
	}
	c.uniform = false
	c.light.power = 0
	dark, _ := c.run(8, depth).stats(depth)
	if dark != (vec{}) {
		log.Fatal("source removal failed")
	}
	b := portal(false)
	if b.visible(b.p.point, b.light.p, b.p.id) {
		log.Fatal("aperture lamp is visible")
	}
	a, _ := b.run(64, 1).stats(1)
	exact := patch()
	if math.Abs(Y(a)-exact) > .01*exact {
		log.Fatal("portal quadrature mismatch ", Y(a), " vs ", exact)
	}
	b.Parts[1].rho = vec{}
	black, _ := b.run(16, depth).stats(depth)
	if black != (vec{}) {
		log.Fatal("black reflector leaked")
	}
	fmt.Printf("Uniform 80%% cavity, source removal, black wall, hidden lamp, aperture Y=%.9g vs area integral %.9g passed\n", Y(a), exact)
}

func main() {
	log.SetFlags(0)
	n := flag.Int("n", 96, "strata per batch axis")
	cell := flag.Float64("cell", .35, "sharing radius")
	flag.Parse()
	if *n < 16 || *n > 512 || *n%2 != 0 {
		log.Fatal("n must be even in [16,512]")
	}
	var input struct {
		Gallery scene
		Probes  []struct {
			Name, Object string
			Frame, Face  int
			Point        vec
			Vault, Open  bool
		}
	}
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		log.Fatal(err)
	}
	s := &input.Gallery
	im, err := png.Decode(bytes.NewReader(s.Stone))
	if err != nil || im.Bounds().Dx() != 128 || im.Bounds().Dy() != 128 {
		log.Fatal("invalid limestone")
	}
	for i := range s.texels {
		r, g, b, a := im.At(i%128, i/128).RGBA()
		if r != g || r != b || a != 65535 {
			log.Fatal("expected grey texture")
		}
		s.texels[i] = float64(r) / 65535
	}
	_, _, err = s.inputs(true)
	if err != nil {
		log.Fatal(err)
	}
	fine := *n
	fmt.Printf("Linear incident irradiance/pi. %d batches. %d paths at depth 32 and %d independent paths at depth 64.\n", batches, batches*(fine/2)*(fine/2), batches*fine*fine)
	analytic()
	tests := []fixture{portal(true), portal(false), cavity(), hidden(true), hidden(false)}
	for _, a := range input.Probes {
		g := *s
		g.Parts = append([]box(nil), s.Parts...)
		g.prepare(a.Open)
		p := probe{name: a.Name, object: a.Object, frame: a.Frame, face: a.Face, point: a.Point, vault: a.Vault, sealed: a.Vault && !a.Open}
		g.validate(&p)
		tests = append(tests, fixture{scene: &g, p: p, light: p.lamp()})
	}
	failed, uncertain := false, false
	for _, f := range tests {
		reference, resolved := f.referenceRun(*n)
		uncertain = uncertain || !resolved
		if measure != nil && !measure(f, reference, *cell) {
			failed = true
		}
	}
	if uncertain {
		log.Fatal("reference uncertainty exceeds the diagnostic tolerance")
	}
	if failed {
		log.Fatal("one or more production controls failed")
	}
}
