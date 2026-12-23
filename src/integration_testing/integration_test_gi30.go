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
	"kaijuengine.com/integration_testing/gi30"
	"kaijuengine.com/integration_testing/gi30/present"
	"kaijuengine.com/integration_testing/gi31"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["gi30"] = startGI30 }

type frame30 struct{ draw, upload time.Duration }

func startGI30(host *engine.Host) { startTraceDemo(host, "30", gi30.Run) }

func startTraceDemo(host *engine.Host, version string, launch func(int, int, string, func(gi30.Draw) error) error) {
	key := "GI" + version
	label := "Kaiju GI " + version
	if version == "31" {
		label += " " + gi31.Profile()
	}
	w, h := 640, 400
	if os.Getenv("KAIJU_"+key+"_SMALL") == "1" {
		w, h = 320, 200
	}
	upload, err := present.Bind(host, w, h)
	meshMust(err)
	path := os.Getenv(key + "_GALLERY")
	if path == "" {
		path = "docs/examples/velvet/Content/models/Nocturne.glb"
	}
	// Keep the compute session on its callback goroutine. Output remains
	// borrowed until the main thread has synchronously copied the pixels.
	requests := make(chan gi30.Pose)
	frames := make(chan []uint32)
	done := make(chan error, 1)
	go func() {
		done <- launch(w, h, path, func(draw gi30.Draw) error {
			for pose := range requests {
				pixels, err := draw(pose)
				if err != nil {
					return err
				}
				frames <- pixels
			}
			return nil
		})
		close(done)
	}()
	host.OnClose.Add(func() {
		close(requests)
		meshMust(<-done)
	})
	update := func(p gi30.Pose) frame30 {
		var clock chrono.HighResolutionTimer
		clock.Start()
		select {
		case requests <- p:
		case err := <-done:
			meshMust(err)
			panic("GI30 renderer closed")
		}
		select {
		case pixels := <-frames:
			elapsed := clock.Elapsed()
			meshMust(upload(pixels))
			return frame30{elapsed, clock.Elapsed() - elapsed}
		case err := <-done:
			meshMust(err)
			panic("GI30 renderer closed")
		}
	}
	fmt.Printf(key+" render=%dx%d staging=%d\n", w, h, 4*w*h)
	if dir := os.Getenv("KAIJU_" + key + "_CAPTURE"); dir != "" {
		if version == "31" && os.Getenv("GI31_SECONDS") != "" {
			sustain31(host, dir, update)
			return
		}
		measure30(host, dir, w, h, update, key)
		return
	}
	host.SetFrameRateLimit(60)
	fmt.Println("G Gallery  R Room  C City (32)  L City (1)  1 Combined  2 Direct  3 Indirect  Space Play  T Travel  Arrows Move/Turn  PgUp/PgDn Jump  Home Reset  End Last")
	const cityEnd = 16*(32+3) - 3 // 16 lanes, 15 three-pitch turns
	var pose gi30.Pose
	var playing, travel bool
	remaining := 32
	first := true
	host.Updater.AddUpdate(func(dt float64) {
		old, wasPlaying, wasTravel := pose, playing, travel
		k := &host.Window.Keyboard
		reset := first || k.KeyDown(hid.KeyboardKeyHome)
		first = false
		for i, key := range [...]hid.KeyboardKey{hid.KeyboardKeyG, hid.KeyboardKeyR, hid.KeyboardKeyC, hid.KeyboardKeyL} {
			if k.KeyDown(key) {
				pose.Scene = i
				reset = true
			}
		}
		if reset {
			pose = gi30.Pose{Scene: pose.Scene}
			playing, travel = false, false
		}
		for i, key := range [...]hid.KeyboardKey{hid.KeyboardKey1, hid.KeyboardKey2, hid.KeyboardKey3} {
			if k.KeyDown(key) {
				pose.Mode = i
			}
		}
		if k.KeyDown(hid.KeyboardKeySpace) {
			playing = !playing
			travel = false
		}
		if k.KeyDown(hid.KeyboardKeyT) && pose.Scene >= 2 {
			travel = !travel
			if travel {
				playing = true
				if pose.Distance >= cityEnd {
					pose.Distance = 0
				}
			}
		}
		step := matrix.Float(min(dt, .2))
		if k.KeyHeld(hid.KeyboardKeyLeft) {
			pose.Yaw -= step * 55
		}
		if k.KeyHeld(hid.KeyboardKeyRight) {
			pose.Yaw += step * 55
		}
		maxDistance, speed := matrix.Float(4), matrix.Float(1)
		if pose.Scene >= 2 {
			maxDistance = cityEnd
			switch {
			case k.KeyDown(hid.KeyboardKeyPageUp):
				travel = false
				pose.Distance += 32
			case k.KeyDown(hid.KeyboardKeyPageDown):
				travel = false
				pose.Distance -= 32
			case k.KeyDown(hid.KeyboardKeyEnd):
				travel = false
				pose.Distance = maxDistance
			}
			if pose.Distance < 1 {
				speed = .3
			}
			if pose.Yaw > 180 {
				pose.Yaw -= 360
			}
			if pose.Yaw < -180 {
				pose.Yaw += 360
			}
		} else {
			pose.Yaw = matrix.Clamp(pose.Yaw, -48, 48)
		}
		if k.KeyHeld(hid.KeyboardKeyDown) {
			travel = false
			pose.Distance -= step * speed
		}
		if k.KeyHeld(hid.KeyboardKeyUp) || travel {
			pose.Distance += step * speed
		}
		pose.Distance = matrix.Clamp(pose.Distance, 0, maxDistance)
		if pose.Distance >= maxDistance {
			travel = false
		}
		if playing {
			pose.Phase += step * .8
		}
		if reset || pose != old || playing != wasPlaying || travel != wasTravel {
			remaining = 32
		}
		if remaining == 0 {
			return
		}
		if reset || pose.Mode != old.Mode || playing != wasPlaying || travel != wasTravel {
			state := "Paused"
			if playing {
				state = "Playing"
			}
			if travel {
				state = "Travel"
			}
			host.Window.SetTitle(fmt.Sprintf(label+"  |  %s  %s  %s  |  G Gallery   R Room   C City   L Local   1/2/3 View   Space Play   T Travel   Arrows Move/Turn   Home Reset", [...]string{"Gallery", "Room", "City (32)", "City (1)"}[pose.Scene], [...]string{"Combined", "Direct", "Indirect"}[pose.Mode], state))
		}
		p := pose
		p.Reset = reset || playing != wasPlaying
		update(p)
		remaining--
	})
}

// Mirror the Android Activity trajectory. Costs include host scheduling,
// compute, readback, presentation transfer and the native draw.
func measure30(host *engine.Host, dir string, w, h int, update func(gi30.Pose) frame30, key string) {
	const warm, frames = 32, 120
	blocks := [...]string{"still", "mixed", "local", "crowd", "travel", "gallery"}
	scenes := [...]int{1, 1, 3, 2, 2, 0}
	meshMust(os.MkdirAll(dir, 0755))
	host.SetFrameRateLimit(0)
	dev := host.Window.GpuInstance.PrimaryDevice()
	extent := dev.LogicalDevice.SwapChain.Extent
	drain := func() {
		host.RunOnRenderThread(func(d *rendering.GPUDevice) { d.LogicalDevice.WaitIdle() })
		meshMust(host.WaitForRenderThread())
	}
	var csv bytes.Buffer
	fmt.Fprintln(&csv, "block,index,width,height,frame_us,draw_us,upload_us")
	var clock chrono.HighResolutionTimer
	clock.Start()
	var prev time.Duration
	var last frame30
	block, index := 0, 0
	shots := []struct {
		name string
		p    gi30.Pose
	}{
		{"gallery", gi30.Pose{}},
		{"room", gi30.Pose{Scene: 1}},
		{"shadow", gi30.Pose{Scene: 1, Mode: 1}},
		{"indirect", gi30.Pose{Scene: 1, Mode: 2}},
		{"motion", gi30.Pose{Scene: 1, Phase: 1.48}},
		{"inside", gi30.Pose{Scene: 2}},
		{"door", gi30.Pose{Scene: 2, Distance: .5}},
		{"street", gi30.Pose{Scene: 2, Distance: 2.35}},
		{"turn", gi30.Pose{Scene: 2, Distance: 33}},
		{"return", gi30.Pose{Scene: 2}},
	}
	host.Updater.AddUpdate(func(float64) {
		if dev.LogicalDevice.SwapChain.Extent != extent {
			panic("resized during GI30 benchmark")
		}
		if block < len(blocks) {
			if index == warm || index == warm+frames {
				drain()
			}
			now := clock.Elapsed()
			if index > warm {
				fmt.Fprintf(&csv, "%s,%d,%d,%d,%d,%d,%d\n", blocks[block], index-1-warm, w, h, (now - prev).Microseconds(), last.draw.Microseconds(), last.upload.Microseconds())
			}
			if index == warm+frames {
				block++
				index = 0
				return
			}
			p := gi30.Pose{Scene: scenes[block], Reset: index == 0}
			if block != 0 && block != 5 {
				p.Phase = matrix.Float(index) * .04
			}
			if block == 4 {
				p.Distance = matrix.Float(index) * .05
			}
			prev = now
			last = update(p)
			if index == 0 {
				fmt.Printf(key+" first %s draw_us=%d\n", blocks[block], last.draw.Microseconds())
			}
			index++
			return
		}
		shot := shots[block-len(blocks)]
		if index == 32 {
			drain()
			img, err := captureScreenshotImage(host)
			meshMust(err)
			meshMust(writeScreenshotImage(img, filepath.Join(dir, shot.name+".png")))
			block++
			index = 0
			if block == len(blocks)+len(shots) {
				meshMust(os.WriteFile(filepath.Join(dir, "frames.csv"), csv.Bytes(), 0644))
				fmt.Printf(key+" complete backend=%s viewport=%dx%d %s\n", dev.Backend(), extent.Width(), extent.Height(), dir)
				host.Close()
			}
			return
		}
		shot.p.Reset = index == 0
		update(shot.p)
		index++
	})
}
