package integration_testing

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() {
	tests["campfire"] = func(host *engine.Host) { campfire(host, false) }
	tests["campfire-alloc"] = func(host *engine.Host) { campfire(host, true) }
}

func campfire(host *engine.Host, profile bool) {
	plan, err := vfx.Campfire()
	if err != nil {
		panic(err)
	}
	fire, err := effects.New(host, plan)
	if err != nil {
		panic(err)
	}
	campfireScene(host)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 1.45, 3.95}, matrix.Vec3{.25, .99, 0})
	for range 180 {
		fire.Step(vfx.Tick, matrix.Vec3Zero())
	}
	if profile {
		var before, after runtime.MemStats
		host.AddAnimationUpdate(func(float64) { fire.Step(vfx.Tick, matrix.Vec3Zero()) })
		host.RunAfterFrames(120, func() { readSettledMemStats(host, &before) })
		host.RunAfterFrames(300, func() { fire.SetWind(plan.Wind().Negative()) })
		host.RunAfterFrames(480, func() {
			readSettledMemStats(host, &after)
			fmt.Printf("Campfire 360 rendered frames: %d mallocs, %d bytes, %d GCs\n", after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc, after.NumGC-before.NumGC)
			requireZeroAllocations(&before, &after)
			fire.Close()
			os.Exit(0)
		})
		return
	}
	host.RunAfterFrames(8, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		hot := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 230 && img.Pix[i+1] > 115 && img.Pix[i+2] < 100 {
				hot++
			}
		}
		if hot < 100 {
			panic("campfire did not render")
		}
		if err = writeScreenshotImage(img, "campfire.png"); err != nil {
			panic(err)
		}
		if path := os.Getenv("KAIJU_CAMPFIRE_VIDEO"); path != "" {
			rec, err := startVideoRecording(host, videoRecordingOptions{OutputPath: path, FPS: 30})
			if err != nil {
				panic(err)
			}
			frame := 0
			host.AddAnimationUpdate(func(float64) {
				if frame == 180 {
					if err := host.WaitForRenderThread(); err != nil {
						panic(err)
					}
					if err := rec.Stop(); err != nil {
						panic(err)
					}
					fire.Close()
					os.Exit(0)
				}
				if frame == 75 {
					fire.SetWind(plan.Wind().Negative())
				}
				fire.Step(2*vfx.Tick, matrix.Vec3Zero())
				frame++
			})
			return
		}
		fire.Close()
		os.Exit(0)
	})
}

// One static vertex-colored mesh provides depth intersections, a cold
// silhouette behind the smoke, and a warm reference around the fire pit.
func campfireScene(host *engine.Host) {
	rng := rand.New(rand.NewPCG(19, 57))
	rnd := func() matrix.Float { return matrix.Float(rng.Float32()) }
	type v = matrix.Vec3
	type color = matrix.Color
	var verts []rendering.Vertex
	var ids []uint32
	tri := func(a, b, c v, tint color) {
		n := uint32(len(verts))
		for _, p := range []v{a, b, c} {
			verts = append(verts, rendering.Vertex{Position: p, Color: tint})
		}
		ids = append(ids, n, n+1, n+2, n, n+2, n+1)
	}
	// A distant hillside and layers of evergreen silhouettes.
	for j := range 3 {
		z := -18 + matrix.Float(j)*5
		col := []color{{.053, .081, .14, 1}, {.031, .047, .086, 1}, {.015, .022, .042, 1}}[j]
		if j == 0 {
			tri(v{-60, -24, z}, v{60, -24, z}, v{0, 50, z}, color{.075, .12, .2, 1})
		}
		for i := -45; i < 46; i++ {
			x := matrix.Float(i) * .55
			y := .25 + matrix.Sin(x*.43)*.61
			height := 1 + rnd()*3.3
			for k := range 5 {
				f := matrix.Float(k) / 5
				r := (.95 - f*.86) * height * .24
				base := y + height*f
				tri(v{x - r, base, z + .2}, v{x + r, base, z + .2}, v{x, base + height*.36, z + .2}, col)
			}
			tri(v{x - 2, -1, z + .1}, v{x + 2, -1, z + .1}, v{x, y + height*.4, z + .1}, col)
		}
	}
	// Faceted ground with a baked pool of amber light.
	tri(v{-100, -.12, -60}, v{100, -.12, -60}, v{0, -.12, 60}, color{.018, .025, .041, 1})
	for i := -55; i < 55; i++ {
		for j := -85; j < 30; j++ {
			a := v{matrix.Float(i) * .105, -.115, matrix.Float(j) * .105}
			b, c := a.Add(v{.105, 0, 0}), a.Add(v{0, 0, .105})
			heat := float32((.7 + .3*rnd()) / (1 + matrix.Pow(a.Dot(a)*1.45, 2)))
			tint := color{.018 + .41*heat, .025 + .122*heat, .041 + .024*heat, 1}
			tri(a, b, c, tint)
			tri(b, c, b.Add(v{0, 0, .105}), tint)
		}
	}
	// Irregular rings form tapered rocks, coals and charred logs.
	solid := func(center, axis v, radius matrix.Float, bark bool, coal bool) {
		up := axis.Normal()
		right := up.Cross(v{0, 0, 1}).Normal()
		front := up.Cross(right)
		const sides = 9
		var last [sides]v
		for row, scale := range []matrix.Float{0, .86, 1, .78, 0} {
			var ring [sides]v
			for i := range ring {
				a := matrix.Float(i) * 6.283185 / sides
				r := radius * scale * (.76 + .42*rnd())
				t := matrix.Float(row)*.25 - .5
				if bark {
					t = []matrix.Float{-.5, -.49, 0, .49, .5}[row]
				}
				ring[i] = center.Add(axis.Scale(t)).Add(right.Scale(r * matrix.Cos(a))).Add(front.Scale(r * matrix.Sin(a)))
			}
			if row > 0 {
				for i, p := range ring {
					j := (i + 1) % sides
					n := p.Subtract(last[i]).Cross(ring[j].Subtract(last[i]))
					if row == 4 {
						n = up
					} else {
						n = n.Normal()
					}
					if n.Dot(p.Subtract(center)) < 0 {
						n = n.Negative()
					}
					light := v{0, .57, 0}.Subtract(p)
					h := float32(max(0, n.Dot(light.Normal())) * (.64 + .35*rnd()) / (.35 + light.Dot(light)))
					moon := float32(.04 + .042*n[1])
					tint := color{moon + .75*h, moon + .32*h, moon*1.57 + .1*h, 1}
					if bark {
						tint = color{.05 + .39*h, .021 + .081*h, .02 + .014*h, 1}
					}
					if coal {
						tint = color{.43 + .56*rng.Float32(), .034 + .19*rng.Float32(), .006, 1}
					}
					if row > 1 {
						tri(last[i], last[j], p, tint)
					}
					if row < 4 {
						tri(p, ring[j], last[j], tint)
					}
				}
			}
			last = ring
		}
	}
	for i := range 16 {
		a := matrix.Float(i) * 6.283185 / 16
		solid(v{.79 * matrix.Cos(a), -.033, .79 * matrix.Sin(a)}, v{.04, .24 + .16*rnd(), 0}, .165+.05*rnd(), false, false)
	}
	for range 90 {
		a, r := rnd()*6.283185, rnd()*.64
		solid(v{r * matrix.Cos(a), -.076, r * matrix.Sin(a)}, v{0, .09, 0}, .024+.06*rnd(), false, rnd() > .48)
	}
	for i := range 6 {
		a := matrix.Float(i)*6.283185/6 + .24
		dir := v{matrix.Cos(a), 0, matrix.Sin(a)}
		solid(dir.Scale(.29).Add(v{0, .064, 0}), dir.Scale(.73).Subtract(v{0, .173, 0}), .082+.034*rnd(), true, false)
	}
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	if err != nil {
		panic(err)
	}
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.UVs = matrix.Vec4{0, 0, 1, 1}
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: host.MeshCache().Mesh("campfire-scene", verts, ids), Material: mat, ShaderData: sd})
}
