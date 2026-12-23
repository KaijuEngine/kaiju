//go:build debug && editor

package integration_testing

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["world-markers"] = testWorldMarkers }

func testWorldMarkers(host *engine.Host) {
	const dir = ".cache/markers/"
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(os.MkdirAll(dir, 0755))
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(false)
	profile := lighting.Default().Default
	profile.Atmosphere.FogDensity = .08
	must(view.SetLighting(profile))
	display := rendering.DefaultViewportDisplay()
	display.Grid.Visible = false
	must(view.SetViewportDisplay(display, rendering.GridXZ, 1))
	camera := host.PrimaryCamera().(*cameras.StandardCamera)
	camera.SetPositionAndLookAt(matrix.Vec3{0, 0, 8}, matrix.Vec3Zero())
	attach := func(kind markers.Kind, pos matrix.Vec3, id uint32) *markers.Marker {
		e := host.NewEntity()
		e.Transform.SetPosition(pos)
		m := markers.AttachEditor(host, e, kind, id)
		if m == nil {
			panic("marker failed to load")
		}
		return m
	}
	center := attach(markers.Light, matrix.Vec3Zero(), 41)
	cam := attach(markers.Camera, matrix.Vec3{-2, 1, 0}, 42)
	cam.SetSelected(true)
	effect := attach(markers.Effect, matrix.Vec3{2, 1, 0}, 43)
	effect.SetHovered(true)
	pin := attach(markers.Pin, matrix.Vec3{0, -1, 0}, 44)
	sound := attach(markers.Sound, matrix.Vec3{-2, -1, 0}, 45)
	music := attach(markers.Music, matrix.Vec3{2, -1, 0}, 46)
	device := host.Window.GpuInstance.PrimaryDevice()
	stop := device.ObserveGPUTiming()
	material, err := host.MaterialCache().Material(assets.MaterialDefinitionMarkerPick)
	must(err)
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: "marker-pick", Width: 640, Height: 360})
	must(err)
	picking, err := host.RenderViews.Create(rendering.RenderViewOptions{Name: "marker-pick", Target: target,
		LayerMask: rendering.RenderLayerEditorPicking, Camera: camera, Clear: true, Sort: -90})
	must(err)
	picking.SetEnabled(true)
	checkPick := func() {
		tex := material.RenderPass().Texture(0)
		var data []byte
		host.RunOnRenderThread(func(g *rendering.GPUDevice) {
			data, err = g.TextureReadRegion(tex, matrix.Vec4i{int32(tex.Width/2 - 24), int32(tex.Height/2 - 24), 48, 48})
		})
		must(err)
		at := func(x, y int) uint32 { return binary.LittleEndian.Uint32(data[4*(y*48+x):]) }
		if at(24, 24) != 41 || at(4, 4) != 0 || at(44, 44) != 0 {
			panic("marker pick mask missed the bulb or included transparent corners")
		}
		host.RunOnRenderThread(func(g *rendering.GPUDevice) {
			data, err = g.TextureReadRegion(tex, matrix.Vec4i{0, 0, int32(tex.Width), int32(tex.Height)})
		})
		must(err)
		coverage := map[uint32]int{}
		for i := 0; i < len(data); i += 4 {
			coverage[binary.LittleEndian.Uint32(data[i:])]++
		}
		for _, id := range []uint32{45, 46} {
			if coverage[id] < 12 {
				panic(fmt.Sprintf("missing audio marker %d in GPU picking", id))
			}
		}
		picking.SetEnabled(false)
	}
	frames := map[string]*image.RGBA{}
	shots := []struct {
		name  string
		setup func()
	}{
		{"sky", func() {}},
		{"dim", func() {
			dim := profile
			dim.Post.Exposure = .1
			must(view.SetLighting(dim))
		}},
		{"far", func() {
			must(view.SetLighting(profile))
			checkPick()
			camera.SetPositionAndLookAt(matrix.Vec3{0, 0, 24}, matrix.Vec3Zero())
		}},
		{"ghost", func() {
			camera.SetPositionAndLookAt(matrix.Vec3{0, 0, 8}, matrix.Vec3Zero())
			draw, _ := newPBRTestSphereDrawing(host)
			draw.Mesh = rendering.NewMeshTexturableCube(host.MeshCache())
			draw.Transform.SetScale(matrix.Vec3One())
			draw.Transform.SetPosition(matrix.Vec3{0, 0, 1})
			host.Drawings.AddDrawing(draw)
		}},
		{"visible", func() { center.SetOcclusion("visible") }},
		{"occluded", func() { center.SetOcclusion("occluded") }},
		{"disabled", func() { center.Deactivate() }},
		{"production", func() {
			display.Helpers = false
			must(view.SetViewportDisplay(display, rendering.GridXZ, 1))
		}},
		{"stress", func() {
			center.Destroy()
			cam.Destroy()
			effect.Destroy()
			pin.Destroy()
			sound.Destroy()
			music.Destroy()
			// Runtime markers still render with editor helpers off.
			for i := range 4096 {
				e := host.NewEntity()
				e.Transform.SetPosition(matrix.Vec3{matrix.Float(i%96-48) * .135, matrix.Float(i/96-21) * .135, 0})
				_, err := markers.Attach(host, e, markers.Kind(i%6))
				must(err)
			}
		}},
	}
	var next func(int)
	next = func(i int) {
		if i == len(shots) {
			checkMarkerFrames(frames)
			const samples = 60
			timings := make([]rendering.GPUFrameTiming, samples)
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(timings) })
			host.RunAfterFrames(samples+16, func() {
				must(host.WaitForRenderThread())
				var times []time.Duration
				for _, frame := range timings {
					for _, pass := range frame.Passes[:frame.Count] {
						if pass.Name == "gizmo_overlay" {
							times = append(times, pass.Duration)
						}
					}
				}
				stop()
				slices.Sort(times)
				if len(times) != samples {
					panic(fmt.Sprintf("expected %d overlay timings, got %d", samples, len(times)))
				}
				fmt.Printf("World markers passed, 4096 marker stress overlay GPU p50=%v p95=%v\n", times[samples/2], times[samples*95/100])
				os.Exit(0)
			})
			return
		}
		s := shots[i]
		s.setup()
		host.RunAfterFrames(12, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, dir+s.name+".png"))
			frames[s.name] = img
			next(i + 1)
		})
	}
	next(0)
}

func checkMarkerFrames(f map[string]*image.RGBA) {
	c := f["sky"].Bounds().Max.Div(2)
	pixel := func(name string) int { return int(f[name].RGBAAt(c.X, c.Y).R) }
	// The scene must respond to exposure while the marker is composited
	// in display space after the camera transform.
	if pixel("sky") != pixel("dim") || cinematicDelta(f["sky"], f["dim"]) < 1 {
		panic("camera exposure did not affect only the scene behind the marker")
	}
	// Compare a whole glyph at three times the camera distance.
	for y := c.Y - 12; y < c.Y+12; y++ {
		for x := c.X - 12; x < c.X+12; x++ {
			if f["sky"].RGBAAt(x, y) != f["far"].RGBAAt(x, y) {
				panic("marker coverage changed with distance")
			}
		}
	}
	if pixel("sky") < 240 || pixel("far") < 240 || pixel("visible") < 240 ||
		pixel("ghost") <= pixel("occluded") || pixel("ghost") >= pixel("visible") ||
		cinematicDelta(f["stress"], f["production"]) < 1 ||
		cinematicDelta(f["occluded"], f["disabled"]) > .01 || cinematicDelta(f["production"], f["disabled"]) == 0 {
		panic(fmt.Sprintf("marker visibility sky=%d far=%d visible=%d ghost=%d occluded=%d", pixel("sky"), pixel("far"), pixel("visible"), pixel("ghost"), pixel("occluded")))
	}
}
