// Copyright (c) 2015-present Brent Farris. MIT License.
package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering"
)

// Set by the benchmark build on mobile, or AFTERLIGHT_MEASURE on desktop.
// Use a fresh process for each arm so that no lookup inherits a warm field.
var Measure string

// Newer renderer counters are optional so the original SDK control can
// still compile and run this same measurement loop.
var reportBeforeSamples func(rendering.GPUFrameTiming)
var reportSceneCounters func([]rendering.GPUFrameTiming)
var reportMeasurementState func()
var reportChartDiagnostics func([]rendering.GPUFrameTiming)
var reportChartCapture func(*rendering.GPUDevice, int)

func startMeasurement(host *engine.Host) {
	if path := os.Getenv("AFTERLIGHT_MEASURE"); path != "" {
		Measure = path
	}
	if Measure == "" {
		if dir := os.Getenv("AFTERLIGHT_CAPTURE"); dir != "" {
			recordGallery(host, dir)
		}
		return
	}
	const warm, count = 32, 120
	device := host.Window.GpuInstance.PrimaryDevice()
	device.SetGPUTimingEnabled(true)
	// Start on the render thread one submission early. Do not measure the
	// scheduling barrier or the update that can run ahead immediately after it.
	gpu := make([]rendering.GPUFrameTiming, count+1)
	host.RunAfterFrames(warm-1, func() {
		host.RunOnRenderThread(func(g *rendering.GPUDevice) { g.CaptureGPUTimings(gpu) })
	})
	var ticks [count + 1]uint64
	var times [count + 1]time.Duration
	var clock chrono.HighResolutionTimer
	clock.Start()
	for i := range count + 1 {
		host.RunAfterFrames(warm+i, func() {
			ticks[i] = uint64(host.Frame())
			times[i] = clock.Elapsed()
		})
	}
	host.RunAfterFrames(warm+count+16, func() {
		view, _ := host.RenderViews.Default()
		var width, height int
		host.RunOnRenderThread(func(g *rendering.GPUDevice) {
			g.CaptureGPUTimings(nil)
			width, height = g.SceneRasterSize(view)
		})
		defer host.Close()
		if reportMeasurementState != nil {
			reportMeasurementState()
		}
		printLine := func(s string) { logging.ExtPlatformLogInfo("AFTERLIGHT " + s) }
		if Measure != "log" {
			f, err := os.Create(Measure)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}
			defer f.Close()
			printLine = func(s string) { fmt.Fprintln(f, s) }
		}
		printLine(fmt.Sprintf("# mode=%s route=%s size=%dx%d raster=%dx%d elapsed_ns=%d timestamp_ns=%g bits=%d gpu=%s",
			Mode, Route, host.Window.Width(), host.Window.Height(), width, height, times[count]-times[0], device.PhysicalDevice.Properties.Limits.TimestampPeriod,
			device.PhysicalDevice.FindGraphicsFamiliy().TimestampValidBits, device.PhysicalDevice.Properties.DeviceName))
		printLine("tick,ns,sequence,gpu_ns,dropped,record_ns,present_ns,pacing_ns,opaque_ns")
		for i, s := range gpu[1:] {
			var opaque time.Duration
			for _, p := range s.Passes[:s.Count] {
				if p.Name == "opaque" {
					opaque += p.Duration
				}
			}
			if ticks[i+1] != ticks[i]+1 {
				printLine("# skipped tick")
			}
			printLine(fmt.Sprintf("%d,%d,%d,%d,%d,%d,%d,%d,%d", ticks[i], times[i+1]-times[i], s.Sequence, s.Duration, s.Dropped, s.CPU.Record, s.CPU.Present, s.CPU.Pacing, opaque))
		}
		if reportChartDiagnostics != nil {
			reportChartDiagnostics(gpu[1:])
		}
		if reportBeforeSamples != nil {
			reportBeforeSamples(gpu[0])
		}
		if reportSceneCounters != nil {
			reportSceneCounters(gpu[1:])
		}
		if sessionID != "" {
			reportPasses(gpu[1:])
			logging.ExtPlatformLogInfo("AFTERLIGHT_DONE " + sessionID)
		}
	})
}

// Aggregate after capture. A pass can run several times per submitted frame.
func reportPasses(samples []rendering.GPUFrameTiming) {

	type passTime struct {
		Count int
		NS    int64
	}
	var total struct {
		Frames, ShadowPagesUpdated, ShadowDispatches, FullCascades, Cached, Deferred int
		GPU, PassNS                                                                  int64
		Passes                                                                       map[string]passTime
	}
	total.Frames = len(samples)
	total.Passes = make(map[string]passTime)
	for _, frame := range samples {
		total.GPU += frame.Duration.Nanoseconds()
		total.ShadowPagesUpdated += frame.ShadowPagesUpdated
		total.ShadowDispatches += frame.ShadowDispatches
		total.FullCascades += frame.FullCascades
		for _, c := range frame.ShadowCache {
			total.Cached += int(c.Cached)
			total.Deferred += int(c.Deferred)
		}
		for _, p := range frame.Passes[:frame.Count] {
			// The optional request timer is nested in opaque and retained
			// in AFTERLIGHT_FRAME. Never add its duration a second time.
			if p.Name == "surface-demand" {
				continue
			}
			v := total.Passes[p.Name]
			v.Count++
			v.NS += p.Duration.Nanoseconds()
			total.Passes[p.Name] = v
			total.PassNS += p.Duration.Nanoseconds()
		}
	}
	b, err := json.Marshal(total)
	if err != nil {
		panic(err)
	}
	logging.ExtPlatformLogInfo("AFTERLIGHT_PASSES " + string(b))
}
