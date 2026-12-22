package integration_testing

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["motion-output"] = integrationTestMotionOutput }

// Sample the animated texture on a world mesh while another isolated view and
// the HUD render independently. Read back the actual attachment, not the HUD.
func integrationTestMotionOutput(h *engine.Host) {
	time.AfterFunc(60*time.Second, func() { panic("motion-output timeout") })
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	h.PrimaryCamera().SetFOV(40)
	h.SetSwapChainClearColor(matrix.Color{.02, .04, .08, 1})
	nv, nt := len(h.RenderViews.Views()), len(h.RenderTargets.Targets())
	// Exercise a target larger than the window before resizing down to a
	// different aspect ratio. The first frame has no drawing registrations.
	height := h.Window.Height() + 64
	output, err := motion.NewOutput(h, 640, height)
	must(err)
	other, err := motion.NewOutput(h, 128, 128)
	must(err)
	blue := motion.New(128, 128)
	blue.Rect(0, 0, 128, 128).Fill("#0000FF")
	must(other.DrawAt(blue, 0))
	hud := motion.New(1280, 720)
	hud.Rect(568, 51, 144, 18).Fill("#00FFFF")
	must(hud.Draw(h))

	c := motion.New(640, 320)
	c.Rect(0, 32, 640, 256).Fill("#A0D0FF80").Radius(32)
	c.Rect(4, 36, 632, 248).FillPaint(motion.Linear("#102334", "#172634")).Radius(28)
	c.Rect(32, 140, 576, 40).Fill("#8090A0").Blend(motion.Multiply)
	c.Circle(320, 160, 90).Fill("#082330").Stroke("#435D77", 4)
	c.Arc(320, 160, 90, -90, 350).Stroke("#55C0F0", 6).Blend(motion.Additive).
		Animate(motion.Track{Property: "trimEnd", From: .25, To: 1, Duration: 1})
	c.Circle(320, 160, 55).Animate(motion.Track{Property: "fill", From: "#FF3020", To: "#20FF70", Duration: 1})
	mat, err := h.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	panel := engine.NewEntity(h.WorkGroup())
	panel.Transform.SetScale(matrix.Vec3{2.4, 1.2, .12})
	initial, err := h.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	must(err)
	surface := mat.DynamicInstance([]*rendering.Texture{initial})
	bind, err := h.Drawings.BindTextureSlot(surface, 0)
	must(err)
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.Color, sd.UVs = matrix.ColorWhite(), matrix.Vec4{0, 0, 1, 1}
	h.Drawings.AddDrawing(rendering.Drawing{
		Material: surface, Mesh: rendering.NewMeshTexturableCube(h.MeshCache()),
		ShaderData: sd, Transform: &panel.Transform, ViewCuller: &h.Cameras.Primary,
	})
	binds := 0
	output.OnTextureChanged(func(tex *rendering.Texture) {
		bind(tex)
		if tex != nil {
			binds++
		}
	})

	second, err := blue.Preview(context.Background(), 128, 128)
	must(err)
	var last *rendering.Texture
	steps := []struct {
		width, height        int
		at                   float64
		hideOutput, hideCube bool
	}{
		{640, height, 0, true, false},
		{640, height, 1, false, false},
		{640, 320, 0, false, false},
		{640, 320, 1, false, false},
		{384, 256, 1, false, false}, // Letterbox independently of the window.
		{384, 256, 1, true, false},
		{384, 256, 0, false, false},
		{384, 256, 0, false, true}, // Texture stays live but cannot leak into the HUD.
	}
	step := 0
	wantBinds := 1
	cancel := h.AddPoseFollower(func(float64) {
		changed, err := output.Refresh()
		must(err)
		if changed && !steps[step].hideOutput {
			must(output.DrawAt(c, steps[step].at))
		}
		changed, err = other.Refresh()
		must(err)
		if changed {
			must(other.DrawAt(blue, 0))
		}
	})
	var run func()
	run = func() {
		s := steps[step]
		resized := step > 0 && (s.width != steps[step-1].width || s.height != steps[step-1].height)
		if resized {
			must(output.Resize(s.width, s.height))
			if surface.Textures[0] != initial {
				panic("motion-output retained retired texture during resize")
			}
			wantBinds++
		}
		if s.hideCube {
			sd.Deactivate()
		}
		if s.hideOutput {
			output.Hide()
		} else {
			must(output.DrawAt(c, s.at))
		}
		h.RunAfterFrames(8, func() {
			tex := output.Texture()
			if tex == nil || tex.Width != s.width || tex.Height != s.height {
				panic(fmt.Sprintf("motion-output step %d: expected %dx%d texture", step, s.width, s.height))
			}
			if binds != wantBinds || (last != nil && resized != (tex != last)) {
				panic(fmt.Sprintf("motion-output step %d: unexpected texture replacement (%d binds)", step, binds))
			}
			last = tex
			expected := image.NewRGBA(image.Rect(0, 0, s.width, s.height))
			if !s.hideOutput {
				must(c.PreviewInto(context.Background(), expected, s.at))
			}
			checkMotionAttachment(h, tex, expected)
			checkMotionAttachment(h, other.Texture(), second)

			img, err := captureScreenshotImage(h)
			must(err)
			if dir := os.Getenv("KAIJU_MOTION_OUTPUT"); dir != "" {
				must(writeScreenshotImage(img, filepath.Join(dir, fmt.Sprintf("motion-output-%d.png", step))))
			}
			w, height := img.Bounds().Dx(), img.Bounds().Dy()
			scale := min(float64(w)/1280, float64(height)/720)
			top := img.RGBAAt(w/2, height/2-int(scale*300))
			mid := img.RGBAAt(w/2, height/2)
			fmt.Printf("motion-output step %d: HUD %v, cube %v, binds %d\n", step, top, mid, binds)
			if top.R > 50 || top.G < 200 || top.B < 200 {
				panic("motion-output HUD missing")
			}
			switch {
			case s.hideOutput || s.hideCube:
				if mid.R > 80 || mid.G > 80 || mid.B > 80 {
					panic("motion-output stale world texture")
				}
			case s.at == 0:
				if mid.R < 180 || mid.G > 100 {
					panic("motion-output missing red world texture")
				}
			default:
				if mid.G < 180 || mid.R > 100 {
					panic("motion-output missing green world texture")
				}
			}
			step++
			if step == 4 {
				measureMotionOutput(h, output, c, run)
				return
			}
			if step < len(steps) {
				run()
				return
			}
			cancel()
			output.Close()
			other.Close()
			hud.Close()
			c.Close()
			blue.Close()
			if surface.Textures[0] != initial || len(h.RenderViews.Views()) != nv || len(h.RenderTargets.Targets()) != nt {
				panic("motion-output retained binding, view or target after Close")
			}
			sd.Destroy()
			h.RunAfterFrames(4, func() { os.Exit(0) })
		})
	}
	run()
}

// One changing 640x320 target and one held 128x128 target share the GPU.
// Count passes rather than imposing a device-dependent frame time limit.
func measureMotionOutput(h *engine.Host, out *motion.Output, c *motion.Canvas, done func()) {
	device := h.Window.GpuInstance.PrimaryDevice()
	stop := device.ObserveGPUTiming()
	tex := out.Texture()
	frame := 0
	cancel := h.AddPoseFollower(func(float64) {
		frame++
		if err := out.DrawAt(c, float64(frame%60)/60); err != nil {
			panic(err)
		}
	})
	measure := func(count, expected int, next func()) {
		samples := make([]rendering.GPUFrameTiming, count)
		h.RunAfterFrames(12, func() {
			h.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(samples) })
		})
		h.RunAfterFrames(count+24, func() {
			var durations []time.Duration
			h.RunOnRenderThread(func(g *rendering.GPUDevice) {
				for i := range samples {
					s := &samples[i]
					for _, pass := range s.Passes[:s.Count] {
						if pass.Name == "ui_target" {
							durations = append(durations, pass.Duration)
						}
					}
				}
			})
			if tex != out.Texture() || device.GPUTiming().Supported && len(durations) != expected {
				panic(fmt.Sprintf("motion-output: expected stable attachment and %d passes, saw %d", expected, len(durations)))
			}
			if n := len(durations); n > 0 {
				slices.Sort(durations)
				fmt.Printf("motion-output 640x320 GPU median %v p95 %v (%d passes in %d frames)\n", durations[n/2], durations[n*95/100], n, count)
			} else if device.GPUTiming().Supported {
				fmt.Printf("motion-output held both targets for %d frames without redrawing\n", count)
			}
			next()
		})
	}
	measure(60, 60, func() {
		cancel()
		measure(12, 0, func() {
			stop()
			done()
		})
	})
}

func checkMotionAttachment(h *engine.Host, tex *rendering.Texture, expected *image.RGBA) {
	var raw []byte
	var err error
	h.RunOnRenderThread(func(device *rendering.GPUDevice) { raw, err = device.TextureRead(tex) })
	if err != nil {
		panic(err)
	}
	if len(raw) != len(expected.Pix) {
		panic("motion-output invalid texture readback size")
	}
	if tex.Format == gpu_types.FormatB8g8r8a8Unorm || tex.Format == gpu_types.FormatB8g8r8a8Srgb {
		for i := 0; i < len(raw); i += 4 {
			raw[i], raw[i+2] = raw[i+2], raw[i]
		}
	}
	bad, first := 0, 0
	for i := 0; i < len(raw); i += 4 {
		for j := range 4 {
			delta := int(raw[i+j]) - int(expected.Pix[i+j])
			if delta < -12 || delta > 12 {
				if bad == 0 {
					first = i
				}
				bad++
				break
			}
		}
	}
	if bad > tex.Width*tex.Height/500 {
		panic(fmt.Sprintf("motion-output %dx%d: %d mismatched pixels, first at (%d,%d) GPU %v CPU %v",
			tex.Width, tex.Height, bad, first/4%tex.Width, first/4/tex.Width, raw[first:first+4], expected.Pix[first:first+4]))
	}
}
