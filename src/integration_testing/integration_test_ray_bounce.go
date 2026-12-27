package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["ray-bounce"] = testRayBounce }

// After a one-segment control, move the emitter behind the receiver at
// z=0, outside its +Z hemisphere. Only the matte wall behind the camera
// can redirect a path around the receiver's right edge to the emitter.
// There are no direct lights or environment lighting.
func testRayBounce(host *engine.Host) {
	if os.Getenv("KAIJU_RAY_TRACING") != "" {
		panic("ray-bounce requires KAIJU_RAY_TRACING unset for live profile changes")
	}
	view, _ := host.RenderViews.Default()
	device := host.Window.GpuInstance.PrimaryDevice()
	camera := host.PrimaryCamera().(*cameras.StandardCamera)
	camera.SetPositionAndLookAt(matrix.Vec3{0, 0, .6}, matrix.Vec3Zero())
	camera.SetFOV(25)
	p, _ := lighting.Preset("off")
	r, _ := lighting.RayTracingPreset("advanced")
	r.Debug, r.Reflections = lighting.RayDebugGI, false
	r.ContactShadows, r.AmbientOcclusion, r.DirectionalShadows, r.LocalShadows = false, false, false, false
	r.GIDistance = 10
	p.RayTracing = r

	quad := rendering.NewMeshQuad(host.MeshCache())
	white, err := host.TextureCache().InsertRawLinearTextureWithPriority("bounce-white.raw", []byte{255, 255, 255, 255}, 1, 1, textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
	if err != nil {
		panic(err)
	}
	panel := func(pos, size matrix.Vec3, tint matrix.Color) (*matrix.Transform, *shader_data_registry.ShaderDataPBR) {
		d, sd := newPBRTestSphereDrawing(host)
		d.Mesh, d.SkipShadows = quad, true
		slots := slices.Clone(d.Material.Textures)
		slots[0], slots[2], slots[3] = white, white, white
		d.Material = d.Material.CreateInstance(slots)
		sd.VertColors = tint
		sd.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
		d.Transform.SetPosition(pos)
		d.Transform.SetScale(size)
		host.Drawings.AddDrawing(d)
		return d.Transform, sd
	}
	receiverTransform, receiver := panel(matrix.Vec3Zero(), matrix.Vec3{.8, 2, 1}, matrix.ColorWhite())
	wall, paint := panel(matrix.Vec3{0, 0, 1.1}, matrix.Vec3{8, 8, 1}, matrix.ColorRed())
	wall.SetRotation(matrix.Vec3{0, 180, 0})
	card, lamp := panel(matrix.Vec3{0, 0, .9}, matrix.Vec3{4, 8, 1}, matrix.ColorWhite())
	lamp.MeRoEmAo[2] = 2
	open, closed := matrix.Vec3{16, 0, -.05}, matrix.Vec3{2.6, 0, -.05}
	shutter, _ := panel(open, matrix.Vec3{5, 9, 1}, matrix.ColorBlack())

	// The half-transparent pane contributes only blue. Independent red and
	// green measurements identify reflections and the diffuse backdrop.
	glass, err := host.MaterialCache().Material("pbr_transparent.material")
	if err != nil {
		panic(err)
	}
	blue, err := host.TextureCache().InsertRawLinearTextureWithPriority("bounce-blue.raw", []byte{0, 0, 255, 255}, 1, 1, textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
	if err != nil {
		panic(err)
	}
	pane, surface := newPBRTestSphereDrawing(host)
	pane.Mesh, pane.SkipShadows = quad, true
	slots := slices.Clone(pane.Material.Textures)
	slots[0], slots[2], slots[3] = white, white, blue
	pane.Material = glass.CreateInstance(slots)
	surface.VertColors = matrix.Color{0, 0, 0, .5}
	surface.MeRoEmAo = matrix.Vec4{0, 1, .5, 1}
	pane.Transform.SetPosition(matrix.Vec3{2, 0, .3})
	host.Drawings.AddDrawing(pane)

	// At Medium the four rows just above the screen center share a single
	// lighting footprint. Divide the receiver into three coplanar panels.
	// The middle one covers rows -3 and -2, flanked by white at -4 and -1.
	// Check white first so a gap between panels cannot pass as black paint.
	var stripe, upper *shader_data_registry.ShaderDataPBR
	splitReceiver := func() {
		pixel := 2 * camera.Position()[2] / (matrix.Abs(camera.Projection()[5]) * matrix.Float(host.Window.Height()))
		receiverTransform.SetPosition(matrix.Vec3{0, (pixel - 1) / 2, 0})
		receiverTransform.SetScale(matrix.Vec3{.8, 1 + pixel, 1})
		_, stripe = panel(matrix.Vec3{0, 2 * pixel, 0}, matrix.Vec3{.8, 2 * pixel, 1}, matrix.ColorWhite())
		_, upper = panel(matrix.Vec3{0, (1 + 3*pixel) / 2, 0}, matrix.Vec3{.8, 1 - 3*pixel, 1}, matrix.ColorWhite())
	}
	restoreReceiver := func() {
		stripe.Deactivate()
		upper.Deactivate()
		stripe, upper = nil, nil
		receiverTransform.SetPosition(matrix.Vec3Zero())
		receiverTransform.SetScale(matrix.Vec3{.8, 2, 1})
	}

	// Read the live pitch so quality tuning can change the footprint.
	gridPitch := func() int {
		s := device.RayTracingStats()
		return max(1, int((s.TraceWidth+s.SurfaceWidth/2)/max(s.SurfaceWidth, 1)))
	}
	coverage := func() { p.RayTracing.Debug = lighting.RayDebugCoverage }
	bounce := func() { p.RayTracing.Debug = lighting.RayDebugGI }
	type exposure struct {
		name, quality, want string
		frames              int
		edit                func()
	}
	steps := []exposure{
		{"one segment", "low", "white", 32, nil},
		{"red wall", "low", "dark", 20, func() { card.SetPosition(matrix.Vec3{2.6, 0, -.1}) }},
		{"red wall", "medium", "red", 20, nil},
		{"grid coverage", "medium", "coverage", 3, coverage},
		{"between centers", "medium", "gap", 3, func() {
			// Place a two-pixel-wide receiver on a cell boundary. Neither
			// adjoining center samples it, so the strip should turn orange.
			pitch := gridPitch()
			dx := (host.Window.Width()/2/pitch)*pitch - host.Window.Width()/2
			pixel := 2 * camera.Position()[2] / (matrix.Abs(camera.Projection()[0]) * matrix.Float(host.Window.Width()))
			receiverTransform.SetPosition(matrix.Vec3{matrix.Float(dx) * pixel, 0, 0})
			receiverTransform.SetScale(matrix.Vec3{2 * pixel, 2, 1})
		}},
		{"white stripe", "medium", "red", 16, func() {
			bounce()
			splitReceiver()
		}},
		{"black stripe", "medium", "red", 16, func() { stripe.VertColors = matrix.ColorBlack() }},
		{"restored stripe", "medium", "red", 16, func() { stripe.VertColors = matrix.ColorWhite() }},
		{"red wall", "high", "red", 20, restoreReceiver},
		{"green wall", "high", "green", 20, func() { paint.VertColors = matrix.ColorGreen() }},
		{"shutter closed", "high", "dark", 6, func() { shutter.SetPosition(closed) }},
		{"shutter open", "high", "green", 16, func() { shutter.SetPosition(open) }},
		// Change the relay and cut to a view of the same receiver. Its
		// depth is nearly unchanged but the previous color is invalid.
		{"cut to red", "high", "red", 3, func() {
			paint.VertColors = matrix.ColorRed()
			camera.SetPositionAndLookAt(matrix.Vec3{.04, 0, .6}, matrix.Vec3Zero())
			view.ResetTemporalHistory()
		}},
		{"cut back", "high", "green", 16, func() {
			paint.VertColors = matrix.ColorGreen()
			camera.SetPositionAndLookAt(matrix.Vec3{0, 0, .6}, matrix.Vec3Zero())
			view.ResetTemporalHistory()
		}},
		{"emission off", "high", "dark", 16, func() { lamp.MeRoEmAo[2] = 0 }},
		{"emission restored", "high", "green", 16, func() { lamp.MeRoEmAo[2] = 2 }},
		{"black wall", "high", "dark", 16, func() { paint.VertColors = matrix.ColorBlack() }},
		{"dark coverage", "high", "coverage", 3, coverage},
		{"outside cutoff", "high", "dark", 3, func() { p.RayTracing.MaxDistance = .2 }},
		{"uncovered", "high", "green", 16, func() {
			p.RayTracing.MaxDistance = r.MaxDistance
			paint.VertColors = matrix.ColorGreen()
			// Keep raster PBR's default ambient term out of the comparison
			// once the isolated GI view gives way to the normal composite.
			view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
			p.RayTracing.Debug = lighting.RayDebugOff
		}},
		{"glass over GI", "high", "cyan", 16, func() { pane.Transform.SetPosition(matrix.Vec3{0, 0, .3}) }},
		{"glass over dark", "high", "blue", 16, func() { lamp.MeRoEmAo[2] = 0 }},
		{"glass over restored GI", "high", "cyan", 16, func() { lamp.MeRoEmAo[2] = 2 }},
		{"full coverage", "high", "blue", 16, func() { surface.VertColors[3] = 1 }},
		{"half coverage", "high", "cyan", 16, func() { surface.VertColors[3] = .5 }},
	}
	// Combined mode runs on the hardware backends. Isolate each lobe with
	// the same receiver, first fully rough, then a smooth metal.
	combined := []exposure{
		{"combined diffuse", "high", "cyan", 16, func() { p.RayTracing.Reflections = true }},
		{"combined metal", "high", "blue", 16, func() { receiver.MeRoEmAo = matrix.Vec4{1, .05, 0, 1} }},
		{"combined reflection", "high", "white", 16, func() { card.SetPosition(matrix.Vec3{0, 0, .9}) }},
		{"GI without reflection", "high", "dark", 3, func() {
			pane.Transform.SetPosition(matrix.Vec3{2, 0, .3})
			bounce()
		}},
		{"metal coverage", "high", "dark", 3, coverage},
		{"combined coverage", "high", "coverage", 3, func() { receiver.MeRoEmAo[0] = 0 }},
		{"raw coverage", "high", "coverage", 3, func() {
			p.RayTracing.Reflections, p.RayTracing.Denoise = false, false
		}},
		{"custom single", "custom", "white", 8, func() {
			bounce()
			receiver.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
			p.RayTracing.Denoise, p.RayTracing.IndirectSamples = true, 1
		}},
		{"custom four", "custom", "white", 8, func() { p.RayTracing.IndirectSamples = 4 }},
		{"reference", "ultra", "white", 8, nil},
	}
	var failures []string
	read := func(step exposure, frames int) [3]int {
		name := step.name
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		var rgb [3]int
		half := min(img.Rect.Dx(), img.Rect.Dy()) / 8
		if step.want == "coverage" || step.want == "gap" {
			pitch := gridPitch()
			x, y := img.Rect.Dx()/2/pitch*pitch, img.Rect.Dy()/2/pitch*pitch
			center := img.RGBAAt(x+pitch/2, y+pitch/2)
			edge := img.RGBAAt(x, y)
			fmt.Printf("ray-bounce %s pitch=%d center=%v edge=%v\n", name, pitch, center, edge)
			if step.want == "gap" {
				// Only the strip belongs to a surface. The uncovered center
				// retains the normal background compositing.
				if edge.R <= edge.G || edge.G <= 10 || edge.B > 6 {
					failures = append(failures, "missing unsupported orange strip")
				}
			} else if center.R > 6 || min(center.G, center.B) < 30 || edge.R > 6 || edge.B < 30 || (edge.G > 30) != (pitch == 1) {
				failures = append(failures, name+" did not distinguish sampled and reconstructed pixels")
			}
		}
		if stripe != nil {
			var rows [4]int
			for i := range rows {
				for x := -half; x < half; x++ {
					rows[i] += int(img.RGBAAt(img.Rect.Dx()/2+x, img.Rect.Dy()/2-4+i).R)
				}
				rows[i] /= 2 * half
			}
			fmt.Printf("ray-bounce %s receiver rows -4..-1 red %v\n", name, rows)
			if min(rows[0], rows[3]) < 20 {
				failures = append(failures, fmt.Sprintf("%s lost adjacent white diffuse response %v", name, rows))
			}
			if stripe.VertColors == matrix.ColorBlack() {
				if max(rows[1], rows[2]) > 6 {
					failures = append(failures, fmt.Sprintf("diffuse light leaked onto black stripe %v", rows))
				}
			} else if min(rows[1], rows[2]) < 20 {
				failures = append(failures, fmt.Sprintf("white stripe control did not receive diffuse light %v", rows))
			}
		}
		for y := -half; y < half; y++ {
			for x := -half; x < half; x++ {
				c := img.RGBAAt(img.Rect.Dx()/2+x, img.Rect.Dy()/2+y)
				rgb[0] += int(c.R)
				rgb[1] += int(c.G)
				rgb[2] += int(c.B)
			}
		}
		for i := range rgb {
			rgb[i] /= 4 * half * half
		}
		s := device.RayTracingStats()
		fmt.Printf("ray-bounce software=%t pipeline=%t reflections=%t %s %dx%d %s after %d frames RGB %v\n", s.SoftwareGI, s.DedicatedPipeline, s.Reflections, s.GIQuality, s.SurfaceWidth, s.SurfaceHeight, name, frames, rgb)
		return rgb
	}
	var uncovered int
	var previousWidth uint32
	var run func(int)
	run = func(index int) {
		step := steps[index]
		before := p.RayTracing
		if step.edit != nil {
			step.edit()
		}
		changeQuality := index == 0 || step.quality != p.RayTracing.GIQuality
		p.RayTracing.GIQuality = step.quality
		if changeQuality || before != p.RayTracing {
			if err := view.SetLighting(p); err != nil {
				panic(err)
			}
		}
		if step.name == "shutter closed" || step.name == "shutter open" {
			for _, delay := range []int{1, 3, 6} {
				if delay < step.frames {
					host.RunAfterFrames(delay, func() { read(step, delay) })
				}
			}
		}
		host.RunAfterFrames(step.frames, func() {
			rgb := read(step, step.frames)
			s := device.RayTracingStats()
			instances := 4
			if stripe != nil {
				instances += 2
			}
			wantReflections := p.RayTracing.Reflections && p.RayTracing.Debug != lighting.RayDebugGI
			if !s.Dispatched || !s.GlobalIllumination || s.Reflections != wantReflections || s.Denoised != p.RayTracing.Denoise || s.GIQuality != step.quality ||
				s.Instances != instances || s.SurfaceWidth == 0 || s.SurfaceHeight == 0 || changeQuality && s.SurfaceWidth <= previousWidth {
				panic(fmt.Sprintf("unexpected %s GI configuration %+v", step.quality, s))
			}
			// Compare successive diffuse presets independently of the
			// full-raster reflection and unfiltered controls.
			if !wantReflections && s.Denoised {
				previousWidth = s.SurfaceWidth
			}
			if step.name == "uncovered" {
				uncovered = rgb[1]
			}
			// Preserve the remaining diagnostics even if one comparison fails.
			fail := func(reason string) {
				failures = append(failures, fmt.Sprintf("%s %s RGB %v: %s", step.quality, step.name, rgb, reason))
			}
			switch step.want {
			case "coverage", "gap":
				// Individual pixels checked in read. Averaging hides missed cells.
				if (gridPitch() == 1) != (wantReflections || !p.RayTracing.Denoise) {
					fail("coverage changed the active sampling footprint")
				}
			case "white":
				if min(rgb[0], rgb[1], rgb[2]) < 20 {
					fail("receiver did not see the unoccluded emitter")
				}
			case "red":
				if rgb[0] < max(rgb[1], rgb[2])+20 {
					fail("red diffuse wall did not relay emitter light")
				}
			case "green":
				if rgb[1] < max(rgb[0], rgb[2])+20 {
					fail("second bounce did not follow green diffuse material or recover after obstruction")
				}
			case "dark":
				if max(rgb[0], rgb[1], rgb[2]) > 6 {
					fail("unexpected illumination without a valid two-segment path")
				}
			case "cyan":
				if min(rgb[1], rgb[2]) < rgb[0]+20 || step.name == "glass over GI" && rgb[1] >= uncovered-5 {
					fail("glass failed to transmit and attenuate the GI backdrop")
				}
			case "blue":
				if rgb[2] < 20 || max(rgb[0], rgb[1]) > 6 {
					fail("pane changed or backdrop remained lit")
				}
			default:
				panic("unknown expected receiver color")
			}
			if index == 0 && !s.SoftwareGI {
				steps = append(steps, combined...)
			}
			if index+1 == len(steps) {
				if len(failures) > 0 {
					panic(fmt.Sprintf("ray-bounce comparisons failed %v", failures))
				}
				os.Exit(0)
			}
			run(index + 1)
		})
	}
	run(0)
}
