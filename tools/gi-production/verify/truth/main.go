// Copyright (c) 2015-present Brent Farris. MIT License.

// Command truth compares selected world points on visible Afterlight surfaces.
// Input comes from truth.py. No game, editor, Vulkan device or image capture.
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

const batches = 8

var labels = [...]string{"6/live", "6/shared", "13/live", "13/shared", "adaptive/live", "adaptive/shared", "area168/live", "area168/shared"}

type probe struct {
	name, object    string
	frame, face, id int
	point           vec
	vault, sealed   bool
	candidate       [len(labels)]vec
	filtered        [len(labels)]vec
	mismatch        [len(labels)]int
}

func (p probe) lamp() lamp {
	// Captured frame N is tour tick N-1. All probes predate the blackout.
	z := 2.10 + 1.25*math.Sin(4*math.Pi*float64(p.frame-1)/360)
	return lamp{vec{-3, 2.35, z}, 12, 1, .05, .45}
}

func (s *scene) prepare(open bool) {
	for i := range s.Parts {
		b := &s.Parts[i]
		if open && b.Name == "Partition" {
			b.Center[1] += 10
		}
		b.lo = b.Center.Subtract(b.Size.Scale(.5))
		b.hi = b.Center.Add(b.Size.Scale(.5))
		m := s.Materials[b.Finish]
		b.rho = m.Tint.Scale(.96 * (1 - m.Metal))
	}
}

func (s *scene) validate(p *probe) {
	p.id = -1
	for i, b := range s.Parts {
		if b.Name == p.object {
			p.id = i
		}
	}
	if p.id < 0 || p.frame < 1 || p.frame > 123 {
		log.Fatal("missing object or unsupported camera pose ", p.name)
	}
	k, u, v, side := axes(p.face)
	b := &s.Parts[p.id]
	if math.Abs(p.point[k]-b.Center[k]-side*b.Size[k]/2) > 1e-9 || p.point[u] <= b.lo[u] || p.point[v] <= b.lo[v] ||
		p.point[u] >= b.hi[u] || p.point[v] >= b.hi[v] {
		log.Fatal("point outside receiver ", p.name)
	}
	a := float64(p.frame-1) * math.Pi / 180
	eye := vec{.8 * math.Sin(a), 1.55, 3.5 - .8*(1-math.Cos(a))}
	if p.vault {
		eye = vec{5.7, 1.55, 2.6}
	}
	d := p.point.Subtract(eye)
	sin, cos := math.Sincos(-8 * math.Pi / 180)
	depth := sin*d[1] - cos*d[2]
	half := math.Tan(math.Pi/6) * depth
	if depth < .05 || depth > 40 || math.Abs(d[0]) >= half*16/9 || math.Abs(cos*d[1]+sin*d[2]) >= half ||
		side*d[k] >= 0 || !s.visible(eye, p.point, p.id) {
		log.Fatal("probe outside visible surface ", p.name)
	}
}

type samples [batches]estimate

func (r samples) stats() (mean estimate, stderr float64) {
	for _, v := range r {
		mean.rgb.AddAssign(v.rgb.Shrink(batches))
		mean.panel += v.panel / batches
	}
	var variance float64
	for _, v := range r {
		d := Y(v.rgb) - Y(mean.rgb)
		variance += d * d
	}
	return mean, math.Sqrt(variance / (batches * (batches - 1)))
}

func (s *scene) reference(p probe, n int) samples {
	var out samples
	for i := range out {
		out[i] = s.integrate(p.point, p.face, p.id, p.lamp(), n, i)
	}
	return out
}

func rgb(v vec) string { return fmt.Sprintf("%.7f %.7f %.7f", v[0], v[1], v[2]) }

func (s *scene) report(probes []probe, authored, area, compact bool) {
	for i := range probes {
		s.validate(&probes[i])
	}
	if err := s.compare(probes, authored, area, compact); err != nil {
		log.Fatal(err)
	}
	arms := len(labels)
	if !area && !compact {
		arms -= 2
	}
	var prev samples
	var before probe
	for _, p := range probes {
		low := s.reference(p, 128)
		high := s.reference(p, 512)
		a, ase := low.stats()
		b, se := high.stats()
		y := Y(b.rgb)
		status := "resolved"
		if p.sealed {
			if a.rgb != (vec{}) || b.rgb != (vec{}) {
				log.Fatal("reference leak ", p.name)
			}
			status = "sealed"
		} else if y <= 0 {
			log.Fatal("no visible donor ", p.name)
		} else if math.Abs(y-Y(a.rgb)) > .005*y || 2*se > .005*y {
			status = "uncertain"
		}
		fmt.Printf("\n%s frame=%d XYZ=(%s) lampZ=%.7f %s\n", p.name, p.frame, rgb(p.point), p.lamp().p[2], status)
		fmt.Printf("  coarse          %s  Y=%.8f SE=%.3g\n", rgb(a.rgb), Y(a.rgb), ase)
		fmt.Printf("  fine            %s  Y=%.8f SE=%.3g drift=%+.3g panelY=%.8f\n", rgb(b.rgb), y, se, y-Y(a.rgb), b.panel)
		for j, c := range p.candidate[:arms] {
			fmt.Printf("  %-15s %s  Y=%.8f", labels[j], rgb(c), Y(c))
			if y > 0 {
				fmt.Printf(" bias=%+.2f%%", 100*(Y(c)/y-1))
			} else if c != (vec{}) {
				fmt.Print(" LEAK")
			}
			if p.mismatch[j] > 0 {
				fmt.Printf(" bilinear=unsupported diagonal-mismatches=%d\n", p.mismatch[j])
			} else {
				fmt.Printf(" bilinearY=%.8f", Y(p.filtered[j]))
				if y > 0 {
					fmt.Printf(" bias=%+.2f%%", 100*(Y(p.filtered[j])/y-1))
				} else if p.filtered[j] != (vec{}) {
					fmt.Print(" LEAK")
				}
				fmt.Println()
			}
		}
		if p.name == "Plinth" && b.panel == 0 {
			log.Fatal("no transfer from hidden panel")
		}
		if p.name == "Floor" || p.name == "Tile-near" || p.name == "Tile-step" {
			s.floorCeiling(p, low, high)
		}
		if (p.name == "EastPier" || p.name == "Pier-inner") && before.name == p.name {
			var delta samples
			for i := range delta {
				delta[i].rgb = high[i].rgb.Subtract(prev[i].rgb)
			}
			change, uncertainty := delta.stats()
			fmt.Printf("  %d->%d paired deltaY=%+.8f SE=%.3g\n", before.frame, p.frame, Y(change.rgb), uncertainty)
			for j, c := range p.candidate[:arms] {
				fmt.Printf("  %-15s deltaY=%+.8f", labels[j], Y(c.Subtract(before.candidate[j])))
				if p.mismatch[j] == 0 && before.mismatch[j] == 0 {
					fmt.Printf(" bilinear deltaY=%+.8f", Y(p.filtered[j].Subtract(before.filtered[j])))
				}
				fmt.Println()
			}
		}
		prev, before = high, p
	}
}

func main() {
	log.SetFlags(0)
	atlas := flag.String("atlas", "", "export idle RGBA8 diagnostic atlas")
	area := flag.Bool("area", false, "include adaptive 168-ray area sampling")
	compact := flag.Bool("compact", false, "compare refined sampling with compact sharing")
	holdout := flag.Bool("holdout", false, "test compact sharing on the frozen second set of Gallery probes")
	flag.Parse()
	if *holdout {
		*compact = true
	}
	if *compact {
		labels[6], labels[7] = "refined168/live", "compact/shared"
	}
	var s scene
	if err := json.NewDecoder(os.Stdin).Decode(&s); err != nil {
		log.Fatal(err)
	}
	im, err := png.Decode(bytes.NewReader(s.Stone))
	if err != nil {
		log.Fatal(err)
	}
	if im.Bounds().Dx() != 128 || im.Bounds().Dy() != 128 {
		log.Fatal("expected 128x128 limestone tile")
	}
	for i := range s.texels {
		r, g, b, a := im.At(i%128, i/128).RGBA()
		if r != g || g != b || a != 65535 {
			log.Fatal("expected opaque grey tile")
		}
		s.texels[i] = float64(r) / 65535
	}
	s.prepare(false)
	if *atlas != "" {
		if err := s.exportAtlas(*atlas); err != nil {
			log.Fatal(err)
		}
		return
	}
	fmt.Println("Linear RGB incident irradiance/pi. 8 batches, coarse 131072 rays, fine 2097152 rays per probe.")
	if *holdout {
		s.holdout()
		return
	}
	fmt.Println("Authored scene")
	s.report([]probe{
		{name: "Plinth", object: "Plinth", frame: 1, face: 3, point: vec{-.95, .54, .1}},
		{name: "Floor", object: "Atrium", frame: 1, face: 2, point: vec{.3, 0, -1.6}},
		{name: "Floor", object: "Atrium", frame: 46, face: 2, point: vec{.3, 0, -1.6}},
		{name: "Floor", object: "Atrium", frame: 101, face: 2, point: vec{.3, 0, -1.6}},
		{name: "EastPier", object: "EastPier", frame: 101, face: 3, point: vec{2.5, 2.7, -2.325}},
		{name: "EastPier", object: "EastPier", frame: 102, face: 3, point: vec{2.5, 2.7, -2.325}},
		{name: "Partition-room", object: "Partition", frame: 1, face: -1, point: vec{4, 1.5, -1.85}},
		{name: "Partition-vault", object: "Partition", frame: 1, face: 1, point: vec{4.2, 1.5, .1}, vault: true, sealed: true},
		{name: "Control-sealed", object: "Control", frame: 1, face: 3, point: vec{5.7, .55, .1}, vault: true, sealed: true},
	}, true, *area, *compact)
	fmt.Println("\nOpened partition (+10 m Y)")
	s.prepare(true)
	s.report([]probe{{name: "Control-open", object: "Control", frame: 1, face: 3, point: vec{5.7, .55, .1}, vault: true}}, false, *area, *compact)
}

// Keep the held-out inputs separate from solver and reference code. Only
// change a probe if visibility or scene geometry invalidates the test.
func (s *scene) holdout() {
	fmt.Println("Held-out Gallery probes")
	control := probe{name: "Vault-dark", object: "Control", frame: 91, face: 3, point: vec{5.9, .36, .1}, vault: true, sealed: true}
	s.report([]probe{
		{name: "Tile-near", object: "Atrium", frame: 64, face: 2, point: vec{.2, 0, -1.3}},
		{name: "Tile-step", object: "Atrium", frame: 110, face: 2, point: vec{.1, 0, -2}},
		{name: "Pier-inner", object: "EastPier", frame: 39, face: 3, point: vec{1.62, 2.3, -2.325}},
		{name: "Pier-inner", object: "EastPier", frame: 40, face: 3, point: vec{1.62, 2.3, -2.325}},
		{name: "Pier-lower", object: "EastPier", frame: 92, face: 3, point: vec{3.1, 1.18, -2.325}},
		{name: "Pier-west", object: "WestPier", frame: 16, face: 3, point: vec{-2.8, 2, -2.325}},
		{name: "Pedestal", object: "Plinth", frame: 60, face: 3, point: vec{-.67, .61, .1}},
		{name: "Seat", object: "Bench", frame: 80, face: 2, point: vec{2.23, .65, -.6}},
		control,
	}, true, false, true)
	s.prepare(true)
	control.name, control.sealed = "Vault-open", false
	s.report([]probe{control}, false, false, true)
}
