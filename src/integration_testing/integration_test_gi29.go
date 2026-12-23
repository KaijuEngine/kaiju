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
	demo "kaijuengine.com/integration_testing/gi29"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gi/surface"
)

func init() { tests["gi29"] = startGI29 }

type frame29 struct {
	solve, pack, submit time.Duration
	links, bytes        int
}

func startGI29(host *engine.Host) {
	begin := time.Now()
	w, err := demo.NewWorld()
	meshMust(err)
	build := time.Since(begin)
	view, err := surface.NewDynamic("gi29", w.Triangles, demo.N, host.MeshCache(), host.MaterialCache(), host.TextureCache())
	meshMust(err)
	e := engine.NewEntity(host.WorkGroup())
	host.Drawings.AddDrawing(rendering.Drawing{Material: view.Material, Mesh: view.Mesh, ShaderData: view.Instance, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
	e.OnDestroy.Add(view.Instance.Destroy)
	host.PrimaryCamera().SetFOV(demo.FovY)
	fmt.Printf("GI29 faces=%d solver=%d atlas=%d geometry=%d build=%v setup=%v\n", len(w.Triangles), w.Solver.Bytes(), view.UploadBytes(), view.GeometryBytes(), build, time.Since(begin))
	lastMode := -1
	update := func(p demo.Pose) frame29 {
		eye, target := p.Camera()
		host.PrimaryCamera().SetPositionAndLookAt(eye, target)
		var clock chrono.HighResolutionTimer
		clock.Start()
		sites, dirty, err := w.Step(p)
		meshMust(err)
		f := frame29{solve: clock.Elapsed(), links: w.Solver.Repaired(), bytes: w.Solver.Bytes()}
		if !dirty && lastMode == p.Mode {
			return f
		}
		meshMust(view.SetGeometry(w.Triangles))
		meshMust(view.Pack(sites, surface.Mode(p.Mode)))
		f.pack = clock.Elapsed() - f.solve
		host.RunOnRenderThread(view.Upload)
		f.submit = clock.Elapsed() - f.solve - f.pack
		lastMode = p.Mode
		return f
	}
	if dir := os.Getenv("KAIJU_GI29_CAPTURE"); dir != "" {
		measure29(host, dir, update)
		return
	}
	host.SetFrameRateLimit(60)
	p, paused := demo.Start(), true
	old := demo.Pose{}
	wasPaused := false
	fmt.Println("1 Combined  2 Direct  3 Indirect  Space Play  Arrows Camera  Q/E Step  B Bounces  R Reset")
	fmt.Println("G Gem  H Shutter  M Rotate gem  K Bend shutter  T Move lamp  L Main  J Second  O Emission  U Sun  Y Sky  P Paint")
	host.Updater.AddUpdate(func(dt float64) {
		p, paused = controls29(&host.Window.Keyboard, p, paused, dt)
		if p.Mode != old.Mode || p.Flags != old.Flags || p.Bounces != old.Bounces || paused != wasPaused {
			state := func(bit int) string {
				if (p.Flags&bit != 0) != (bit == demo.NoPrimary) {
					return "+"
				}
				return "-"
			}
			play := "Playing"
			if paused {
				play = "Paused"
			}
			host.Window.SetTitle(fmt.Sprintf("Kaiju GI 29  |  %s  %dx   %s  |  Space Play   1/2/3 View   G Gem%s   H Shutter%s   L Lamp%s   J Fill%s   O Glow%s   U Sun%s   Y Sky%s   P Paint%s   R Reset",
				[...]string{"Combined", "Direct", "Indirect"}[p.Mode], p.Bounces, play, state(demo.Gem), state(demo.Shutter), state(demo.NoPrimary), state(demo.Second), state(demo.Emissive), state(demo.Sun), state(demo.Sky), state(demo.Paint)))
			old, wasPaused = p, paused
		}
		update(p)
	})
}

func controls29(k *hid.Keyboard, p demo.Pose, paused bool, dt float64) (demo.Pose, bool) {
	if k.KeyDown(hid.KeyboardKeyR) {
		return demo.Start(), true
	}
	for i, key := range [...]hid.KeyboardKey{hid.KeyboardKey1, hid.KeyboardKey2, hid.KeyboardKey3} {
		if k.KeyDown(key) {
			p.Mode = i
		}
	}
	for _, toggle := range [...]struct {
		key  hid.KeyboardKey
		flag int
	}{
		{hid.KeyboardKeyG, demo.Gem}, {hid.KeyboardKeyH, demo.Shutter}, {hid.KeyboardKeyP, demo.Paint},
		{hid.KeyboardKeyM, demo.MoveGem}, {hid.KeyboardKeyK, demo.Bend}, {hid.KeyboardKeyT, demo.MoveLamp},
		{hid.KeyboardKeyL, demo.NoPrimary}, {hid.KeyboardKeyJ, demo.Second}, {hid.KeyboardKeyO, demo.Emissive},
		{hid.KeyboardKeyU, demo.Sun}, {hid.KeyboardKeyY, demo.Sky},
	} {
		if k.KeyDown(toggle.key) {
			p.Flags ^= toggle.flag
		}
	}
	if k.KeyDown(hid.KeyboardKeyB) {
		p.Bounces = 4 - p.Bounces
	}
	if k.KeyDown(hid.KeyboardKeySpace) {
		paused = !paused
	}
	step := matrix.Float(min(.1, dt))
	if !paused {
		p.Phase += step * .8
	}
	if k.KeyHeld(hid.KeyboardKeyQ) {
		p.Phase -= step * 1.6
	}
	if k.KeyHeld(hid.KeyboardKeyE) {
		p.Phase += step * 1.6
	}
	if k.KeyHeld(hid.KeyboardKeyLeft) {
		p.Yaw -= step * 45
	}
	if k.KeyHeld(hid.KeyboardKeyRight) {
		p.Yaw += step * 45
	}
	if k.KeyHeld(hid.KeyboardKeyUp) {
		p.Pitch += step * 35
	}
	if k.KeyHeld(hid.KeyboardKeyDown) {
		p.Pitch -= step * 35
	}
	p.Yaw = matrix.Clamp(p.Yaw, -48, 48)
	p.Pitch = matrix.Clamp(p.Pitch, -10, 24)
	return p, paused
}

// Timing brackets complete engine intervals. Drain once at each boundary.
// Shader readback and PNG encoding happen after the last timed block.
func measure29(host *engine.Host, dir string, update func(demo.Pose) frame29) {
	meshMust(os.MkdirAll(dir, 0755))
	host.SetFrameRateLimit(0)
	dev := host.Window.GpuInstance.PrimaryDevice()
	extent := dev.LogicalDevice.SwapChain.Extent
	drain := func() {
		host.RunOnRenderThread(func(d *rendering.GPUDevice) { d.LogicalDevice.WaitIdle() })
		meshMust(host.WaitForRenderThread())
	}
	var csv bytes.Buffer
	fmt.Fprintln(&csv, "block,index,width,height,frame_us,solve_us,pack_us,upload_us,links,bytes")
	var clock chrono.HighResolutionTimer
	clock.Start()
	var prev time.Duration
	var last frame29
	block, index := 0, 0
	shots := demo.Shots()
	host.Updater.AddUpdate(func(float64) {
		if dev.LogicalDevice.SwapChain.Extent != extent {
			panic("resized during GI29 benchmark")
		}
		if block < len(demo.Blocks) {
			name := demo.Blocks[block]
			if index == demo.Warm || index == demo.Warm+demo.Frames {
				drain()
			}
			now := clock.Elapsed()
			if index > demo.Warm {
				fmt.Fprintf(&csv, "%s,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", name, index-1-demo.Warm, extent.Width(), extent.Height(), (now - prev).Microseconds(), last.solve.Microseconds(), last.pack.Microseconds(), last.submit.Microseconds(), last.links, last.bytes)
			}
			if index == demo.Warm+demo.Frames {
				block++
				index = 0
				return
			}
			prev = now
			last = update(demo.Benchmark(name, index))
			index++
			return
		}
		shot := shots[block-len(demo.Blocks)]
		if index == 8 {
			drain()
			img, err := captureScreenshotImage(host)
			meshMust(err)
			meshMust(writeScreenshotImage(img, filepath.Join(dir, shot.Name+".png")))
			block++
			index = 0
			if block == len(demo.Blocks)+len(shots) {
				meshMust(os.WriteFile(filepath.Join(dir, "frames.csv"), csv.Bytes(), 0644))
				fmt.Printf("GI29 complete backend=%s %s\n", dev.Backend(), dir)
				host.Close()
			}
			return
		}
		update(shot.Pose)
		index++
	})
}
