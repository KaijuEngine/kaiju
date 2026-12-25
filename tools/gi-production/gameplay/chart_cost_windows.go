//go:build windows && surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package gameplay

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"

	"kaijuengine.com/engine"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/rendering"
)

// The normal game and capture paths leave this hook dormant. Timed launches
// retain bench.go's exact same 120 submissions, without an image readback.
func loadSession(host *engine.Host) {
	token := os.Getenv("AFTERLIGHT_CHART_COST")
	if id := os.Getenv("AFTERLIGHT_VISIBLE_LONG"); id != "" {
		exe, archive := os.Getenv("AFTERLIGHT_COST_EXE"), os.Getenv("AFTERLIGHT_COST_ARCHIVE")
		if !longHex(exe, 64) || token != "" || os.Getenv("AFTERLIGHT_VISIBLE_COST") != "" || os.Getenv("KAIJU_GI_VISIBLE") != "1" ||
			os.Getenv("AFTERLIGHT_SUSTAIN") == "" || os.Getenv("AFTERLIGHT_STATIONARY_REUSE") != "1" ||
			os.Getenv("AFTERLIGHT_POINT_SHADOWS") != "1" || os.Getenv("AFTERLIGHT_RECEIVER") != "charts" ||
			os.Getenv("AFTERLIGHT_SUBDIVISIONS") != "6" || os.Getenv("AFTERLIGHT_RESOLUTION") != "1280x720" {
			panic("invalid Windows sustained visible controls")
		}
		opaque := "none"
		if os.Getenv("KAIJU_OPAQUE_DEPTH") == "1" {
			opaque = "depth"
		}
		requestVisibleLong(id, archive, os.Getenv("KAIJU_GI_REQUESTS"), os.Getenv("AFTERLIGHT_MATERIAL_TEXELS"), opaque)
		fmt.Fprintf(os.Stderr, "AFTERLIGHT_WINDOWS %s %s %s\n", id, exe, archive)
		return
	}
	onMode := "lookup"
	if id := os.Getenv("AFTERLIGHT_VISIBLE_COST"); id != "" {
		if token != "" || os.Getenv("KAIJU_GI_VISIBLE") != "1" || os.Getenv("KAIJU_GPU_STATS") == "1" ||
			os.Getenv("AFTERLIGHT_POINT_SHADOWS") != "1" || os.Getenv("AFTERLIGHT_SAMPLER") != "" {
			panic("invalid Windows visible cost controls")
		}
		token, onMode, visibleTiming = id, "live", true
		if Mode == "lookup" {
			onMode = "lookup"
		}
	}
	if token == "" {
		return
	}
	archive := os.Getenv("AFTERLIGHT_COST_ARCHIVE")
	exe := os.Getenv("AFTERLIGHT_COST_EXE")
	measure := os.Getenv("AFTERLIGHT_MEASURE")
	if len(token) != 16 || len(archive) != 64 || len(exe) != 64 ||
		measure == "" || measure == "log" || !fixedStep || pressureTest ||
		os.Getenv("AFTERLIGHT_SUSTAIN") != "" || os.Getenv("AFTERLIGHT_CAPTURE") != "" ||
		os.Getenv("AFTERLIGHT_RECEIVER") != "charts" || os.Getenv("AFTERLIGHT_SUBDIVISIONS") != "6" ||
		reportSceneCounters != nil || reportBeforeSamples != nil || (Mode != "off" && Mode != onMode) ||
		(replacementEnabled() && os.Getenv("KAIJU_OPAQUE_DEPTH") == "1") ||
		(Route != "tour" && Route != "idle" && !(visibleTiming && Route == "door" && ExpectedFaces == 276 && Mode != "lookup")) {
		panic("invalid Windows chart cost request")
	}
	fmt.Fprintf(os.Stderr, "AFTERLIGHT_WINDOWS %s %s %s\n", token, exe, archive)
	// Prepare is one update before GalleryCamera.Start. Both probes are
	// outside the measured interval, as in the Android chart cost session.
	for _, tick := range []int{20, 160} {
		host.RunAfterFrames(tick+1, func() {
			v, _ := host.RenderViews.Default()
			var w, h int
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { w, h = g.SceneRasterSize(v) })
			g := host.Window.GpuInstance.PrimaryDevice()
			camera := host.PrimaryCamera()
			eye := camera.Position()
			if !usePointShadows() || useMaterialTexels() != (os.Getenv("AFTERLIGHT_MATERIAL_TEXELS") == "1") {
				panic("incorrect Windows chart controls")
			}
			for _, id := range host.EntityIDs() {
				e := host.EntityById(id)
				if e == nil || e.Name() != "Track lamp" || !e.IsActive() {
					continue
				}
				for _, data := range e.NamedData("LightModule") {
					if lamp, ok := data.(*light.LightModule); ok {
						p := e.Transform.WorldPosition()
						fmt.Fprintf(os.Stderr, "AFTERLIGHT_COST %s tick=%d mode=%s route=%s archive=%s faces=%d driver=%d raster=%dx%d geometry=%s shadows=1 texels=%s pixels=false view=%x projection=%x eye=%g,%g,%g lamp=%g,%g,%g,%g cube=%+v mirror=%+v GI=%+v\n",
							token, tick, Mode, Route, archive, ExpectedFaces, g.PhysicalDevice.Properties.DriverVersion,
							w, h, v.GeometryView(), os.Getenv("AFTERLIGHT_MATERIAL_TEXELS"),
							sha256.Sum256([]byte(fmt.Sprint(camera.View()))), sha256.Sum256([]byte(fmt.Sprint(camera.Projection()))),
							eye[0], eye[1], eye[2], p[0], p[1], p[2], lamp.Data.Intensity,
							v.PointShadowStats(), g.MaterialTexelStats(), v.SurfaceGIStats())
						return
					}
				}
			}
			panic("missing chart lamp")
		})
	}
	// Windows has no platform log sink. Write the individual pass ranges to
	// stderr after capture so replay can detect a missing face on any frame.
	// The counters are cumulative. Retain the preceding submitted frame to
	// distinguish actual use on the first measured frame from warmup work.
	reportBeforeSamples = func(f rendering.GPUFrameTiming) {
		if !f.Supported || f.Dropped != 0 || f.Sequence != 32 || f.Statistics.Supported {
			panic("invalid Windows opaque counter baseline")
		}
		fmt.Fprintf(os.Stderr, "AFTERLIGHT_BASE %s %d opaque=%d,%d,%d\n",
			token, f.Sequence, f.OpaqueDepthFrames, f.OpaqueReplacementCount, f.OpaqueReplacementFrames)
		if visibleTiming {
			fmt.Fprintf(os.Stderr, "AFTERLIGHT_SITES %s %d rays=%d%s GI=%+v\n", token, f.Sequence, visibleDirections, visibleTimingMarker(f.StationaryProof), f.SurfaceGI)
		}
	}
	reportSceneCounters = func(samples []rendering.GPUFrameTiming) {
		selection := make([]byte, len(samples))
		for i := range samples {
			f := &samples[i]
			if !f.Supported || f.Dropped != 0 || f.SelectionFreeScenes < 0 || f.SelectionFreeScenes > 1 || f.Statistics.Supported ||
				f.FullCascades != 0 || f.ShadowPagesUpdated != 0 || f.ShadowDispatches != 0 {
				panic(fmt.Sprintf("invalid chart timing sample %s index=%d sequence=%d supported=%t dropped=%d selectionFree=%d statistics=%t fullCascades=%d pages=%d dispatches=%d gpu_ns=%d passes=%+v",
					token, i, f.Sequence, f.Supported, f.Dropped, f.SelectionFreeScenes, f.Statistics.Supported,
					f.FullCascades, f.ShadowPagesUpdated, f.ShadowDispatches, f.Duration, f.Passes[:f.Count]))
			}
			selection[i] = '0' + byte(f.SelectionFreeScenes)
			for cascade, c := range f.ShadowCache {
				if c.Cached != 0 || c.Deferred != 0 {
					panic(fmt.Sprintf("unexpected directional shadow cache %s index=%d sequence=%d cascade=%d counters=%+v",
						token, i, f.Sequence, cascade, c))
				}
			}
			passes, err := json.Marshal(f.Passes[:f.Count])
			if err != nil {
				panic(err)
			}
			fmt.Fprintf(os.Stderr, "AFTERLIGHT_FRAME %s %d %d %d %d %d opaque=%d,%d,%d %s\n",
				token, f.Sequence, f.Duration, f.CPU.Record, f.CPU.Present, f.CPU.Pacing,
				f.OpaqueDepthFrames, f.OpaqueReplacementCount, f.OpaqueReplacementFrames, passes)
			if visibleTiming {
				// The timing slot has retired. Use the same submission's
				// feedback, never a sample of the current view on the host.
				fmt.Fprintf(os.Stderr, "AFTERLIGHT_SITES %s %d rays=%d%s GI=%+v\n", token, f.Sequence, visibleDirections, visibleTimingMarker(f.StationaryProof), f.SurfaceGI)
			}
		}
		fmt.Fprintf(os.Stderr, "AFTERLIGHT_DONE %s submitted=%d selection_free=%s\n", token, len(samples), selection)
	}
}
