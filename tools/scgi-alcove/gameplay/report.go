// Copyright (c) 2015-present Brent Farris. MIT License.
package gameplay

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering"
)

const warmup = 48
const routeFrames = 120

type sample struct {
	Stats                                              rendering.SurfaceGIStats
	Index                                              int
	Updates                                            uint64
	PrepareNS                                          int64
	FullCascades, ShadowPagesUpdated, ShadowDispatches int
	Passes                                             []rendering.GPUPassTiming `json:",omitempty"`
	Frame                                              uint64
	Position                                           matrix.Vec3
	IntervalNS                                         time.Duration
	GPUSequence                                        uint64
	GPUNS, PatchesNS, OpaqueNS                         time.Duration
	Dropped                                            int
	CPU                                                rendering.RenderCPUTiming
}

type report struct {
	Lighting struct {
		Enabled, Cache, Stable, StageSun, OverrideSun bool
		MemoryMiB, Cascades, Pages                    int
		Near, Distance, MinRadius, Detail             matrix.Float
	}
	FirstStats                                        rendering.SurfaceGIStats
	FirstStatsFrame                                   uint64
	CompleteTimestamps                                bool
	PushConstantBytes                                 uint32
	Run                                               options
	Settings                                          rendering.SurfaceGISettings
	Stats                                             rendering.SurfaceGIStats
	Device                                            string
	Driver                                            uint32
	Graphics                                          rendering.GPUQueueFamily
	TimestampPeriod                                   matrix.Float
	TimestampComputeAndGraphics                       bool
	StorageRange, StorageBindings, ComputeInvocations uint32
	MaxGroupCount, MaxGroupSize                       [3]uint32
	Raster, Output                                    [2]int
	Warmup                                            int
	Samples                                           []sample
}

func (r *report) save() {
	b, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(run.Output, "report.json"), b, 0644); err != nil {
		logging.ExtPlatformLogError("SCGI_WRITE " + err.Error())
	}
	for i := 0; i < len(b); i += 3000 {
		logging.ExtPlatformLogInfo(fmt.Sprintf("SCGI_REPORT %d %s", i, b[i:min(len(b), i+3000)]))
	}
	logging.ExtPlatformLogInfo("SCGI_DONE " + run.Output)
}

// Use successful presents for the interval clock. GPU timestamps retire
// asynchronously, so wait extra frames before inspecting the result slots.
// No screenshot transfer, image encoding or disk I/O in the timed interval.
func observe(h *engine.Host, v *rendering.RenderView, settings rendering.SurfaceGISettings) {
	frames := routeFrames
	if run.Variant == "steady" {
		frames = 480
	}
	measure := run.Action == "measure"
	timed := measure || run.FullShadows
	if timed {
		h.Window.GpuInstance.PrimaryDevice().SetGPUTimingEnabled(true)
	}
	var clock chrono.HighResolutionTimer
	clock.Start()
	var last time.Duration
	gpu := make([]rendering.GPUFrameTiming, frames)
	r := report{Run: run, Settings: settings, Warmup: warmup, Samples: make([]sample, 0, frames)}
	n := 0
	var presented func(*rendering.GPUDevice, engine.RenderFrame)
	presented = func(g *rendering.GPUDevice, f engine.RenderFrame) {
		now := clock.Elapsed()
		n++
		stats := v.SurfaceGIStats()
		if r.FirstStats == (rendering.SurfaceGIStats{}) && stats != (rendering.SurfaceGIStats{}) {
			r.FirstStats, r.FirstStatsFrame = stats, uint64(f.ID)
		}
		if n == warmup && timed {
			g.CaptureGPUTimings(gpu)
		}
		if n > warmup && n <= warmup+frames {
			index := n - warmup - 1
			if measure || run.Action == "capture" || index < 2 || index%12 == 11 || index == 48 || index == 72 || index == 73 {
				s := sample{Stats: stats, Frame: uint64(f.ID), Position: f.PrimaryCamera.Position(), Index: index, Updates: stats.Updates, PrepareNS: stats.PatchPrepareNS}
				if measure {
					s.IntervalNS = now - last
				} else {
					savePNG(g, index)
				}
				r.Samples = append(r.Samples, s)
			}
		}
		last = now
		if n < warmup+frames+12 {
			h.RunAfterRender(presented)
			return
		}
		if timed {
			g.CaptureGPUTimings(nil)
			r.CompleteTimestamps = true
			for i := range r.Samples {
				s := &r.Samples[i]
				frame := &gpu[s.Index]
				if !frame.Supported || frame.Sequence == 0 || frame.Dropped != 0 ||
					frame.Duration <= 0 || s.Index > 0 && frame.Sequence != gpu[s.Index-1].Sequence+1 {
					r.CompleteTimestamps = false
				}
				s.FullCascades, s.ShadowPagesUpdated, s.ShadowDispatches = frame.FullCascades, frame.ShadowPagesUpdated, frame.ShadowDispatches
				s.Passes = frame.Passes[:frame.Count]
				s.GPUSequence, s.GPUNS, s.Dropped, s.CPU = frame.Sequence, frame.Duration, frame.Dropped, frame.CPU
				for _, p := range frame.Passes[:frame.Count] {
					switch p.Name {
					case "surface-patches":
						s.PatchesNS += p.Duration
					case "opaque":
						s.OpaqueNS += p.Duration
					}
				}
			}
		}
		r.Stats = v.SurfaceGIStats()
		p := v.Lighting()
		r.Lighting.Enabled, r.Lighting.Cache, r.Lighting.Stable = p.Enabled, p.Cache, p.Stable
		r.Lighting.StageSun, r.Lighting.OverrideSun = p.Atmosphere.StageSun, p.OverrideSun
		r.Lighting.MemoryMiB, r.Lighting.Cascades, r.Lighting.Pages = p.MemoryMiB, p.Cascades(), p.Pages
		r.Lighting.Near, r.Lighting.Distance, r.Lighting.MinRadius, r.Lighting.Detail = p.Near, p.Distance, p.MinRadius, p.Detail
		pd := g.PhysicalDevice
		r.Graphics = pd.FindGraphicsFamiliy()
		r.Device, r.Driver = pd.Properties.DeviceName, pd.Properties.DriverVersion
		lim := pd.Properties.Limits
		r.PushConstantBytes = lim.MaxPushConstantsSize
		r.TimestampPeriod = matrix.Float(lim.TimestampPeriod)
		r.TimestampComputeAndGraphics = lim.TimestampComputeAndGraphics
		r.StorageRange, r.StorageBindings = lim.MaxStorageBufferRange, lim.MaxPerStageDescriptorStorageBuffers
		r.ComputeInvocations = lim.MaxComputeWorkGroupInvocations
		r.MaxGroupSize, r.MaxGroupCount = lim.MaxComputeWorkGroupSize, lim.MaxComputeWorkGroupCount
		r.Raster[0], r.Raster[1] = g.SceneRasterSize(v)
		e := g.LogicalDevice.SwapChain.Extent
		r.Output = [2]int{int(e.X()), int(e.Y())}
		r.save()
		h.RunOnMainThread(h.Close)
	}
	h.RunAfterRender(presented)
}

func savePNG(g *rendering.GPUDevice, i int) {
	e := g.LogicalDevice.SwapChain.Extent
	w, h := int(e.X()), int(e.Y())
	rgba, err := g.ScreenshotRGBA()
	if err != nil || len(rgba) != 4*w*h {
		panic(fmt.Sprintf("readback %dx%d: %d bytes, %v", w, h, len(rgba), err))
	}
	file, err := os.Create(filepath.Join(run.Output, fmt.Sprintf("%03d.png", i)))
	if err != nil {
		panic(err)
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(file, &image.RGBA{Pix: rgba, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}); err != nil {
		panic(err)
	}
	if err := file.Close(); err != nil {
		panic(err)
	}
}
