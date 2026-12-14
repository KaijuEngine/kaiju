package integration_testing

import (
	"fmt"
	"math/rand/v2"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

const ascensionSource = "docs/examples/vfx/violet-ascension.vfx"

func init() { tests["violet-ascension"] = violetAscension }

// Run from the checkout root so the artist's copy and the test use exactly
// the same source. Each capture holds the simulation still across frame lag.
func violetAscension(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	data, err := os.ReadFile(ascensionSource)
	must(err)
	plan, err := vfx.Parse(data)
	must(err)
	spell, err := effects.New(host, plan)
	must(err)
	ascensionTemple(host)
	cam := host.PrimaryCamera()
	cam.SetFOV(45)
	aim := matrix.Vec3{0, 1.32, 0}
	eye := matrix.Vec3{0, 3.7, 6.18}
	cam.SetPositionAndLookAt(eye, aim)
	step := func(ticks int) {
		for range ticks {
			spell.Step(vfx.Tick, matrix.Vec3Zero())
		}
	}
	// The temple stays below this threshold. Require both a luminous seal on
	// the floor and a distinct raised light, then verify the flash and decay.
	capture := func(name string) (above, below int) {
		img, err := captureScreenshotImage(host)
		must(err)
		if name != "" {
			must(writeScreenshotImage(img, name))
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		for y := range h {
			for x := w / 4; x < 3*w/4; x++ {
				p := img.PixOffset(x, y)
				if img.Pix[p+2] < 180 {
					continue
				}
				if y < h*3/5 {
					above++
				} else {
					below++
				}
			}
		}
		// Normalize coverage to pixels per megapixel for resolution-independent checks.
		coverage := func(n int) int { return int(int64(n) * 1_000_000 / int64(w*h)) }
		return coverage(above), coverage(below)
	}
	finish := func() {
		spell.Close()
		os.Exit(0)
	}
	video := func() {
		path := os.Getenv("KAIJU_VIOLET_VIDEO")
		if path == "" {
			finish()
			return
		}
		spell.Restart()
		rec, err := startVideoRecording(host, videoRecordingOptions{OutputPath: path, FPS: 30})
		must(err)
		frame := 0
		host.AddAnimationUpdate(func(float64) {
			if frame == 150 {
				must(host.WaitForRenderThread())
				must(rec.Stop())
				finish()
				return
			}
			angle := matrix.Float(frame) * 6.28318530718 / 150
			x := .48 * matrix.Sin(angle)
			cam.SetPositionAndLookAt(eye.Add(matrix.Vec3{x, -.16 * matrix.Sin(angle), .13 * matrix.Cos(angle)}), aim)
			step(2)
			frame++
		})
	}
	step(111)
	host.RunAfterFrames(8, func() {
		charge, seal := capture("violet-ascension.png")
		if seal < 700 || charge < 220 {
			panic(fmt.Sprintf("missing seal or charge: %d high and %d low pixels per megapixel", charge, seal))
		}
		step(20)
		host.RunAfterFrames(5, func() {
			flash, _ := capture("")
			step(61)
			host.RunAfterFrames(5, func() {
				after, _ := capture("violet-afterglow.png")
				if after < 80 {
					panic("missing floating shards")
				}
				if flash <= max(charge, after) {
					panic(fmt.Sprintf("release did not brighten: charge %d, flash %d, after %d", charge, flash, after))
				}
				video()
			})
		})
	})
}

// A single opaque mesh provides real depth at the feet of the spell. Keep
// the temple independent from the effect so the .vfx works on any stage.
func ascensionTemple(host *engine.Host) {
	type v = matrix.Vec3
	type f = matrix.Float
	type c = matrix.Color
	const tau = 6.28318530718
	random := rand.New(rand.NewPCG(114, 29)).Float32
	verts := []rendering.Vertex{}
	ids := []uint32{}
	quad := func(a, b, d, e v, low, high c) {
		n := uint32(len(verts))
		verts = append(verts, rendering.Vertex{Position: a, Color: low}, rendering.Vertex{Position: b, Color: low}, rendering.Vertex{Position: d, Color: high}, rendering.Vertex{Position: e, Color: high})
		ids = append(ids, n, n+1, n+2, n, n+2, n+3, n, n+2, n+1, n, n+3, n+2)
	}
	// A strip of violet haze behind broken ramparts at the edge of the abyss.
	night, haze := c{.012, .017, .051, 1}, c{.108, .084, .193, 1}
	quad(v{-36, -18, -24}, v{36, -18, -24}, v{36, -1, -24}, v{-36, -1, -24}, night, haze)
	quad(v{-36, -1, -24}, v{36, -1, -24}, v{36, 6, -24}, v{-36, 6, -24}, haze, night)
	for range 390 {
		x, y := f(random()*44-22), f(random()*9-4)
		r := f(.009 + .019*random())
		tint := c{.19, .21, .41, 1}
		quad(v{x - r, y, -23}, v{x, y - r, -23}, v{x + r, y, -23}, v{x, y + r, -23}, tint, tint)
	}
	for row := range 2 {
		z := f(-18 + row*7)
		base := f(-1 - row*2)
		ridge := []c{{.051, .047, .112, 1}, {.023, .022, .056, 1}}[row]
		peak := base
		for i := -96; i < 96; i++ {
			x := f(i) * .25
			h := base + 1.16*matrix.Sin(x*.87+f(row)) + .8*matrix.Cos(x*1.92) + f(random())*.78
			quad(v{x, -14, z}, v{x + .25, -14, z}, v{x + .25, h, z}, v{x, peak, z}, night, ridge)
			peak = h
		}
	}
	// Remains of a colonnade. Leave the sky clear behind the flash.
	for _, side := range []f{-1, 1} {
		for i := range 10 {
			x := side * (3.2 + f(i)*1.03)
			y := f(random()*2.9) - .1
			stone := c{.028, .025, .068, 1}
			quad(v{x - .36, -8, -15}, v{x + .36, -8, -15}, v{x + .23, y - .54, -15}, v{x - .16, y, -15}, night, stone)
			if i%3 != 0 {
				quad(v{x - .5, y - .9, -14.98}, v{x + .5, y - .9, -14.98}, v{x + .6, y - .64, -14.98}, v{x - .56, y - .55, -14.98}, stone, stone)
			}
		}
	}
	polar := func(a, r, y f) v { return v{matrix.Cos(a) * r, y, matrix.Sin(a) * r} }
	// Circular courses of dark stone with alternating narrow brass inlays.
	for row, course := range [][3]f{{0, 2.06, 0}, {2.06, 2.08, .006}, {2.08, 2.34, 0}, {2.34, 2.35, .005}, {2.35, 2.5, 0}, {2.5, 2.71, -.17}, {2.71, 3.0, -.35}, {3, 4.5, -.58}} {
		ri, ro, y := course[0], course[1], course[2]
		for i := range 96 {
			a, b := f(i)*tau/96, f(i+1)*tau/96
			k := .037 + .03*random()
			inner, outer := c{k * .8, k * .95, k * 1.65, 1}, c{k * .65, k * .8, k * 1.44, 1}
			if row == 0 {
				inner = c{.083, .026, .134, 1}
			}
			if row == 1 || row == 3 {
				inner, outer = c{.31, .21, .14, 1}, c{.125, .08, .072, 1}
			}
			quad(polar(a, ri, y), polar(b, ri, y), polar(b, ro, y), polar(a, ro, y), inner, outer)
			quad(polar(a, ro, y-.35), polar(b, ro, y-.35), polar(b, ro, y), polar(a, ro, y), c{.006, .01, .018, 1}, c{.027, .031, .06, 1})
			if row == 2 && i%4 == 0 {
				gold := c{.51, .36, .24, 1}
				quad(polar(a, 2.1, .008), polar(a+.018, 2.21, .008), polar(a, 2.32, .008), polar(a-.018, 2.21, .008), gold, c{.15, .094, .087, 1})
			}
		}
	}
	// Each front face meets its neighbor at a broken ridge. The lit seam
	// follows the same vertices as the rock, including during the camera move.
	shard := func(base v, radius, height, lean f, veins bool) {
		var left, mid, right, back v
		tilt := f(random()*.3 - .15)
		for j, h := range []f{0, .15, .29, .36, .4, .45, .58, .68, .74, .8, .85, .93, 1} {
			p := base.Add(v{lean * h, height * h, tilt * h})
			r := radius * min(1, (1-h)*2.4)
			w := r * f(.79+.27*random())
			l := p.Add(v{-w, r * f(random()-.5) * .4, 0})
			m := p.Add(v{r * f(random()-.5) * .9, 0, r * .73})
			q := p.Add(v{w * f(.75+.4*random()), r * f(random()-.5) * .36, 0})
			b := p.Add(v{0, 0, -r * .73})
			if j > 0 {
				k := random() * .024
				shadow := c{.013 + k, .009 + k, .029 + k, 1}
				lit := c{.066 + k, .035 + k, .129 + k*2, 1}
				if base[0] < 0 {
					shadow, lit = lit, shadow
				}
				// The cut faces reflect a thin cold edge near the point.
				glint := lit
				if j >= 10 {
					glint = c{.133, .16, .287, 1}
				}
				quad(left, mid, m, l, shadow, shadow)
				quad(mid, right, q, m, lit, glint)
				quad(right, back, b, q, night, shadow)
				quad(back, left, l, b, night, shadow)
				if veins && j < 12 {
					shine := float32(.3 + .34*random())
					hot := c{shine * .61, shine * .22, shine, 1}
					core := c{.17, .044, .32, 1}
					// Widen the fissure at fractured corners, taper at the tip.
					bias := v{0, 0, .003}
					from, to := mid.Add(bias), m.Add(bias)
					width := v{r * .023, 0, 0}
					quad(from.Subtract(width), from.Add(width), to.Add(width), to.Subtract(width), core, hot)
					if j == 3 || j == 7 || j == 9 {
						edge := l
						if j == 7 {
							edge = q
						}
						tip := to.Add(edge.Subtract(m).Scale(.87))
						quad(to, to.Add(mid.Subtract(m).Scale(.09)), tip, tip, hot, core)
					}
				}
			}
			left, mid, right, back = l, m, q, b
		}
	}
	for _, sign := range []f{-1, 1} {
		for i, base := range []v{{sign * 3.02, -.6, -.36}, {sign * 2.25, -.61, -3.38}} {
			// Stepped black basalt plinths.
			for row := range 3 {
				r, y := f(.9)-f(row)*.13, f(row)*.21
				for j := range 8 {
					a, b := f(j)*tau/8, f(j+1)*tau/8
					k := .019 + .036*random()
					stone := c{k, k * .82, k * 1.96, 1}
					u := base.Add(polar(a, r, y+.21))
					w := base.Add(polar(b, r, y+.21))
					quad(base.Add(polar(a, r, y)), base.Add(polar(b, r, y)), w, u, night, stone)
					center := base.Add(v{0, y + .21, 0})
					quad(u, w, center, center, stone, c{.087, .065, .14, 1})
				}
			}
			top := base.Add(v{0, .02, 0})
			h := f(3.44) - f(i)*1.18 + f(random())*.16
			shard(top, .46, h, -sign*.37, true)
			shard(top.Add(v{sign * .31, 0, -.19}), .33, h*.79, sign*.64, true)
			shard(top.Add(v{-sign * .29, 0, .17}), .21, h*.41, -sign*.46, false)
			for range 28 {
				a := f(random()) * tau
				foot := top.Add(polar(a, .35+f(random())*.23, -.09))
				shard(foot, .06+.12*f(random()), .16+.47*f(random()), .31*matrix.Cos(a), false)
			}
		}
	}
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	if err != nil {
		panic(err)
	}
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.UVs = matrix.Vec4{0, 0, 1, 1}
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: host.MeshCache().Mesh("ascension-temple", verts, ids), Material: mat, ShaderData: sd})
}
