//go:build debug && editor && !F64

// Copyright (c) 2015-present Brent Farris. MIT License.
package integration_testing

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/engine"
	demo "kaijuengine.com/integration_testing/gi28"
	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/surface"
)

func init() { tests["gi28"] = startGI28 }

type pose28 struct {
	mode              surface.Mode
	yaw, pitch, phase matrix.Float
	bounces           int
	raw               bool
}
type frame28 struct {
	solve, pack, submit time.Duration
	bytes               int
}

func startGI28(host *engine.Host) {
	start := time.Now()
	faces := demo.Room()
	n, directions := demo.Subdivisions, demo.Directions
	gallery := os.Getenv("KAIJU_GI28_GALLERY") == "1"
	if gallery {
		var err error
		faces, err = gallery28()
		meshMust(err)
		n, directions = 1, 24
	}
	solver, err := gi.New(faces, n, directions)
	meshMust(err)
	built := time.Since(start)
	view, err := surface.New("gi28", faces, n, host.MeshCache(), host.MaterialCache(), host.TextureCache())
	meshMust(err)
	e := engine.NewEntity(host.WorkGroup())
	host.Drawings.AddDrawing(rendering.Drawing{Material: view.Material, Mesh: view.Mesh, ShaderData: view.Instance, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
	e.OnDestroy.Add(view.Instance.Destroy)
	host.PrimaryCamera().SetFOV(demo.FovY)
	if gallery {
		host.PrimaryCamera().SetFOV(55)
	}
	fmt.Printf("GI28 triangles=%d build=%s setup=%s solver_bytes=%d atlas_bytes=%d\n", len(faces), built, time.Since(start), solver.Bytes(), view.UploadBytes())
	var last pose28
	settled := false
	update := func(p pose28) frame28 {
		eye, target := demo.Camera(p.yaw, p.pitch)
		light := demo.Lamp(p.phase)
		if gallery {
			eye = matrix.Vec3{.065 * p.yaw, 1.65 + .04*p.pitch, 4.9}
			target = matrix.Vec3{-.02 * p.yaw, .35, -1.5}
			light = gi.Light{Position: matrix.Vec3{-.8 + 2.2*matrix.Sin(p.phase), 2.3, 1.1 + 1.3*(matrix.Cos(p.phase)-1)}, Power: matrix.Vec3{16, 14, 12}}
		}
		host.PrimaryCamera().SetPositionAndLookAt(eye, target)
		if p.mode == surface.Direct {
			p.bounces = 0
		}
		// Orbit alone changes no surface lighting. Let the second temporal
		// batch arrive before skipping both CPU work and the texture upload.
		p.yaw, p.pitch = 0, 0
		if p == last && settled {
			return frame28{}
		}
		settled = p == last
		last = p
		var begin chrono.HighResolutionTimer
		begin.Start()
		samples := solver.Update(light, p.bounces)
		if p.bounces > 0 && !p.raw {
			samples = solver.Filtered()
		}
		f := frame28{solve: begin.Elapsed(), bytes: view.UploadBytes()}
		meshMust(view.Pack(samples, p.mode))
		f.pack = begin.Elapsed() - f.solve
		host.RunOnRenderThread(view.Upload)
		f.submit = begin.Elapsed() - f.solve - f.pack
		return f
	}
	if dir := os.Getenv("KAIJU_GI28_CAPTURE"); dir != "" {
		measure28(host, dir, update)
		return
	}
	host.SetFrameRateLimit(60)
	p := pose28{bounces: 3}
	paused := true
	var old pose28
	var wasPaused bool
	host.Updater.AddUpdate(func(dt float64) {
		p, paused = controls28(&host.Window.Keyboard, p, paused, dt)
		if p.mode != old.mode || p.bounces != old.bounces || p.raw != old.raw || paused != wasPaused {
			state := fmt.Sprintf("Kaiju GI 28    |    %s    %dx    %s    %s    |    1 Combined   2 Direct   3 Indirect    Space Play/Pause   Arrows Camera   Q/E Light   B Bounces   F Filter   R Reset",
				[...]string{"Combined", "Direct", "Indirect"}[p.mode], p.bounces, map[bool]string{true: "raw", false: "filtered"}[p.raw], map[bool]string{true: "Paused", false: "Playing"}[paused])

			host.Window.SetTitle(state)
			old, wasPaused = p, paused
		}
		update(p)
	})
}

func controls28(k *hid.Keyboard, p pose28, paused bool, dt float64) (pose28, bool) {
	for i, key := range []hid.KeyboardKey{hid.KeyboardKey1, hid.KeyboardKey2, hid.KeyboardKey3} {
		if k.KeyDown(key) {
			p.mode = surface.Mode(i)
		}
	}
	if k.KeyDown(hid.KeyboardKeyB) {
		p.bounces = 4 - p.bounces
	}
	if k.KeyDown(hid.KeyboardKeyF) {
		p.raw = !p.raw
	}
	if k.KeyDown(hid.KeyboardKeySpace) {
		paused = !paused
	}
	step := matrix.Float(min(.1, dt))
	if !paused {
		p.phase += step * .8
	}
	if k.KeyHeld(hid.KeyboardKeyQ) {
		p.phase -= step * 1.6
	}
	if k.KeyHeld(hid.KeyboardKeyE) {
		p.phase += step * 1.6
	}
	if k.KeyHeld(hid.KeyboardKeyLeft) {
		p.yaw -= step * 45
	}
	if k.KeyHeld(hid.KeyboardKeyRight) {
		p.yaw += step * 45
	}
	if k.KeyHeld(hid.KeyboardKeyUp) {
		p.pitch += step * 35
	}
	if k.KeyHeld(hid.KeyboardKeyDown) {
		p.pitch -= step * 35
	}
	p.yaw = matrix.Clamp(p.yaw, -48, 48)
	p.pitch = matrix.Clamp(p.pitch, -10, 24)
	if k.KeyDown(hid.KeyboardKeyR) {
		p = pose28{bounces: 3}
		paused = true
	}
	return p, paused
}

// Capture only outside timing blocks. Each interval includes successive
// engine updates and any pacing. Account for the final GPU drain.
func measure28(host *engine.Host, dir string, update func(pose28) frame28) {
	meshMust(os.MkdirAll(dir, 0755))
	host.SetFrameRateLimit(0)
	device := host.Window.GpuInstance.PrimaryDevice()
	extent := device.LogicalDevice.SwapChain.Extent
	drain := func() {
		host.RunOnRenderThread(func(d *rendering.GPUDevice) { d.LogicalDevice.WaitIdle() })
		meshMust(host.WaitForRenderThread())
	}
	blocks := []struct {
		name string
		p    pose28
	}{
		{"moving3", pose28{bounces: 3}},
		{"direct", pose28{mode: surface.Direct}},
		{"moving1", pose28{bounces: 1}},
		{"repeat3", pose28{bounces: 3}},
		{"static3", pose28{bounces: 3}},
		{"raw3", pose28{bounces: 3, raw: true}},
	}
	shots := []struct {
		name string
		p    pose28
	}{
		{"combined", pose28{bounces: 3}},
		{"direct", pose28{mode: surface.Direct}},
		{"indirect", pose28{mode: surface.Indirect, bounces: 3}},
		{"cut", pose28{yaw: 34, bounces: 3}},
		{"move", pose28{phase: 2.2, bounces: 3}},
		{"first", pose28{bounces: 1}},
		{"raw", pose28{bounces: 3, raw: true}},
		{"return", pose28{bounces: 3}},
	}
	var csv bytes.Buffer
	fmt.Fprintln(&csv, "block,index,width,height,frame_us,solve_us,pack_us,upload_us,bytes")
	var prev time.Duration
	var clock chrono.HighResolutionTimer
	clock.Start()
	var last frame28
	const warm = 32
	block, index := 0, 0
	host.Updater.AddUpdate(func(float64) {
		if device.LogicalDevice.SwapChain.Extent != extent {
			panic("resized during GI28 benchmark")
		}
		if block < len(blocks) {
			b := blocks[block]
			if index == warm || index == warm+120 {
				drain()
			}
			now := clock.Elapsed()
			if index > warm {
				fmt.Fprintf(&csv, "%s,%d,%d,%d,%d,%d,%d,%d,%d\n", b.name, index-1-warm, extent.Width(), extent.Height(), (now - prev).Microseconds(), last.solve.Microseconds(), last.pack.Microseconds(), last.submit.Microseconds(), last.bytes)
			}
			if index == warm+120 {
				block++
				index = 0
				return
			}
			prev = now
			p := b.p
			if b.name != "static3" {
				p.phase = matrix.Float(index) * .04
			}
			last = update(p)
			index++
			return
		}
		shot := shots[block-len(blocks)]
		if index == 8 {
			drain()
			img, err := captureScreenshotImage(host)
			meshMust(err)
			meshMust(writeScreenshotImage(img, filepath.Join(dir, shot.name+".png")))
			block++
			index = 0
			if block == len(blocks)+len(shots) {
				meshMust(os.WriteFile(filepath.Join(dir, "frames.csv"), csv.Bytes(), 0644))
				fmt.Printf("GI28 complete backend=%s %s\n", device.Backend(), dir)
				host.Close()
			}
			return
		}
		update(shot.p)
		index++
	})
}

// Optional imported geometry control. Use the E26 placements unchanged,
// flattening instance transforms once. The lab supplies only the input mesh.
// Each nondegenerate triangle keeps its own winding and mean linear albedo.
func gallery28() ([]gi.Triangle, error) {
	scene, _, _, _, err := meshgi.Demo("docs/examples/velvet/Content/models/Nocturne.glb")
	if err != nil {
		return nil, err
	}
	faces := make([]gi.Triangle, 0, scene.Triangles)
	for _, item := range scene.Instances {
		m := item.Mesh
		count := len(m.Indices)
		if count == 0 {
			count = len(m.Positions)
		}
		for i := 0; i+2 < count; i += 3 {
			var t gi.Triangle
			for j := range 3 {
				index := i + j
				if len(m.Indices) > 0 {
					index = int(m.Indices[index])
				}
				t.P[j] = item.Transform.TransformPoint(m.Positions[index])
				if len(m.Colors) > 0 {
					t.Albedo.AddAssign(m.Colors[index].Scale(1.0 / 3))
				} else {
					t.Albedo = m.Albedo
				}
			}
			if t.P[1].Subtract(t.P[0]).Cross(t.P[2].Subtract(t.P[0])).LengthSquared() >= 1e-20 {
				faces = append(faces, t)
			}
		}
	}
	fmt.Printf("GI28 gallery input=%d degenerate=%d\n", scene.Triangles, scene.Triangles-len(faces))
	return faces, nil
}
