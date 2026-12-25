//go:build android && afterlight_session && surfacegi

package gameplay

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/rendering"
)

// Only marked test packages can select a diagnostic receiver.
var sessionDiagnostic string
var sessionBuild string
var chartCostArchive string
var Stationary string
var sessionOpaque string

// Only the afterlightpixels diagnostic build registers this readback.
var verifyPixels func(*engine.Host)

// Only a gipeak process can select pressure. Such a process must never
// supply ordinary benchmark, play or pixel evidence.
var sessionPeakPressure *bool
var sessionIntervalPeak func(string, string, string)

// NativeActivity writes exactly one request to app-private storage before
// spawning AndroidMain. Read it before mesh uploads or any simulation ticks.
func loadSession(host *engine.Host) {
	root, err := filesystem.GameDirectory()
	if err == nil {
		var raw []byte
		raw, err = os.ReadFile(filepath.Join(root, "afterlight-launch"))
		if err == nil {
			pid, rest, _ := strings.Cut(string(raw), "\n")
			size, request, found := strings.Cut(rest, "\n")
			tourPixels := strings.HasPrefix(request, "pixels:")
			if found && pid == strconv.Itoa(os.Getpid()) && (size == "720p" || size == "native" && !tourPixels && sessionPeakPressure == nil && sessionDiagnostic != "charts" && sessionDiagnostic != "chartcost" && sessionDiagnostic != "visible") && applySession(request) {
				if (PrimitiveRequests == "21" || PrimitiveRequests == "22" || PrimitiveRequests == "24" || PrimitiveRequests == "26") && Mode == "live" {
					prepareIntervalSession(host, root, tourPixels || startIntervalPeak != nil)
				}
				if sessionDiagnostic == "visible" && Sustain == "log" {
					requestVisibleLong(sessionID, chartCostArchive, PrimitiveRequests, MaterialTexels, sessionOpaque)
				}
				switch Stationary {
				case "proof":
					host.Window.GpuInstance.PrimaryDevice().EnableStationaryProof()
				case "reuse":
					host.Window.GpuInstance.PrimaryDevice().EnableStationaryReuse()
				}
				diagnostic := Receiver == "filtered" || Receiver == "published" || Receiver == "temporal16" || Receiver == "charts"
				identify := func() {
					logging.ExtPlatformLogInfo("AFTERLIGHT_SESSION " + request)
					if diagnostic {
						logging.ExtPlatformLogInfo("AFTERLIGHT_DIAGNOSTIC " + sessionDiagnostic + " " + sessionID)
						if Receiver == "published" || Receiver == "temporal16" || Receiver == "charts" {
							logging.ExtPlatformLogInfo("AFTERLIGHT_BUILD " + sessionBuild + " " + sessionID)
						}
					}
				}
				// Android can drop the first log burst during Activity startup.
				// Publish identity on the update thread before the view at frame
				// twelve and before all measured or sampled diagnostic intervals.
				if tourPixels || (diagnostic && sessionPeakPressure == nil) {
					host.RunAfterFrames(8, identify)
				} else {
					identify()
				}
				if diagnostic {
					if sessionDiagnostic == "chartcost" || visibleTiming {
						chartCostControls(host)
					}
					if verifyPixels != nil && size == "720p" && (Route == "idle" && sessionDiagnostic != "visible" || tourPixels) && Measure == "" && Sustain == "" {
						fixedStep = true
						verifyPixels(host)
					}
				}
				host.RunAfterFrames(12, func() {
					w, h := host.Window.Width(), host.Window.Height()
					view, _ := host.RenderViews.Default()
					var rw, rh int
					host.RunOnRenderThread(func(g *rendering.GPUDevice) { rw, rh = g.SceneRasterSize(view) })
					logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_VIEW %s size=%dx%d raster=%dx%d", size, w, h, rw, rh))
					if size == "720p" && (w != 1280 || h != 720 || rw != 1280 || rh != 720) {
						logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID size")
						host.Close()
					}
				})
				return
			}
		}
	}
	Mode, Measure, Sustain = "off", "", ""
	logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID launch")
	host.Close()
}

func applySession(request string) bool {
	parts := strings.Split(request, ":")
	if len(parts) != 6 || slices.Contains([]string{"12", "13", "14", "15", "16", "17", "23", "25", "27"}, PrimitiveRequests) {
		return false
	}
	action, mode, route, receiver, subdiv, id := parts[0], parts[1], parts[2], parts[3], parts[4], parts[5]
	longVisible := action == "long" && receiver == "visible" && route == "tour" && (mode == "off" || mode == "live") &&
		(PrimitiveRequests == "22" || PrimitiveRequests == "24" || PrimitiveRequests == "26") && reportSceneCounters == nil && reportBeforeSamples == nil
	liveOnly := PrimitiveRequests == "9" || PrimitiveRequests == "10" || PrimitiveRequests == "11" || PrimitiveRequests == "21" || PrimitiveRequests == "22" || PrimitiveRequests == "24" || PrimitiveRequests == "26"
	liveTransfer := PrimitiveRequests == "7" || liveOnly
	transferReuse := receiver == "visible" && (liveTransfer || slices.Contains([]string{"8", "18", "19", "20"}, PrimitiveRequests)) && Stationary == "reuse"
	if (PrimitiveRequests == "20" || PrimitiveRequests == "22" || PrimitiveRequests == "24" || PrimitiveRequests == "26") && (!transferReuse || sessionOpaque != "depth") {
		return false
	}
	if (Stationary != "" || sessionOpaque != "") && ((Stationary != "" && Stationary != "proof" && Stationary != "reuse") ||
		(sessionOpaque != "" && (Stationary != "" && !(transferReuse && sessionOpaque == "depth") ||
			(sessionOpaque != "depth" && sessionOpaque != "replacement") ||
			(receiver == "charts" && action != "pixels"))) ||
		(sessionOpaque == "replacement") != replacementEnabled() ||
		(sessionOpaque == "replacement") != (OpaqueReplacement == "1") ||
		os.Getenv("AFTERLIGHT_CHART_COMPUTE") == "1" || os.Getenv("AFTERLIGHT_STATIONARY_REUSE") == "1" ||
		os.Getenv("AFTERLIGHT_STATIONARY_PROOF") == "1" ||
		(receiver != "charts" && receiver != "chartcost" && !(receiver == "visible" && sessionOpaque == "depth") && !transferReuse) || PointShadows != "1" || ChartCompute != "0" ||
		(MaterialTexels != "0" && MaterialTexels != "1") || len(chartCostArchive) != 64 ||
		strings.Trim(chartCostArchive, "0123456789abcdef") != "") {
		return false
	}
	if (action == "peak") != (sessionPeakPressure != nil) {
		return false
	}
	peakVisible := action == "peak" && receiver == "visible" && sessionDiagnostic == "intervalpeak" &&
		mode == "live" && (PrimitiveRequests == "24" || PrimitiveRequests == "26") && MaterialTexels == "1" && sessionIntervalPeak != nil &&
		verifyPixels == nil && reportSceneCounters == nil && reportBeforeSamples == nil
	if action == "peak" && (!peakVisible && (receiver != "temporal16" || mode != "shared") || !slices.Contains([]string{"tour", "door", "pressure"}, route)) {
		return false
	}
	if receiver == "visible" || sessionDiagnostic == "visible" || Visible != "0" {
		// Keep the mobile live path restricted to CPU transfers. A stale
		// tracer build must never start work in response to a live request.
		if mode == "live" && !liveTransfer {
			return false
		}
		build, marked := strings.CutPrefix(sessionBuild, "session-visible-")
		if peakVisible {
			build, marked = strings.CutPrefix(sessionBuild, "session-intervalpeak-")
		}
		play := action == "play" && (route == "idle" || route == "tour")
		tour := action == "pixels" && (route == "tour" || route == "door" ||
			route == "lamp" && transferReuse && liveTransfer)
		short := action == "short" && (route == "idle" || route == "tour") && reportSceneCounters == nil && reportBeforeSamples == nil
		lookup := mode == "lookup" && VisibleRays == "32" && (short || tour && route == "tour")
		if (liveOnly || slices.Contains([]string{"3", "4", "5", "6", "7", "8", "18", "19", "20"}, PrimitiveRequests)) &&
			(VisibleRays != "32" || mode == "live" && !liveTransfer || mode == "lookup" && liveOnly) {
			return false
		}
		if receiver != "visible" || !peakVisible && sessionDiagnostic != receiver || Visible != "1" || visibleRayCount(VisibleRays) == 0 ||
			!marked || len(build) != 32 || strings.Trim(build, "0123456789abcdef") != "" ||
			len(chartCostArchive) != 64 || strings.Trim(chartCostArchive, "0123456789abcdef") != "" ||
			PointShadows != "1" || (MaterialTexels != "0" && MaterialTexels != "1") ||
			!peakVisible && verifyPixels == nil || ChartCompute != "0" || (Stationary != "" && !transferReuse) || (sessionOpaque != "" && sessionOpaque != "depth") || replacementEnabled() ||
			(!play && !tour && !short && !longVisible && !peakVisible) || subdiv != "6" || (mode != "off" && mode != "live" && !lookup) {
			return false
		}
		receiver = "charts"
	} else if receiver == "chartcost" || sessionDiagnostic == "chartcost" {
		build, marked := strings.CutPrefix(sessionBuild, "session-chartcost-")
		if receiver != "chartcost" || sessionDiagnostic != receiver || verifyPixels != nil || reportSceneCounters != nil ||
			!marked || len(build) != 32 || strings.Trim(build, "0123456789abcdef") != "" ||
			len(chartCostArchive) != 64 || strings.Trim(chartCostArchive, "0123456789abcdef") != "" ||
			PointShadows != "1" || (MaterialTexels != "0" && MaterialTexels != "1") ||
			action != "short" || (route != "tour" && route != "idle") || subdiv != "6" || (mode != "off" && mode != "lookup") {
			return false
		}
		// Identical chart setup to the separately verified pixel controls.
		receiver = "charts"
	} else if receiver == "charts" || sessionDiagnostic == "charts" {
		build, marked := strings.CutPrefix(sessionBuild, "session-charts-")
		// Receiver is set only after the request passes. Require the two
		// build switches for moving evidence, independently of environment.
		idle := action == "play" && route == "idle"
		tour := action == "pixels" && route == "tour" && PointShadows == "1" && (MaterialTexels == "0" || MaterialTexels == "1")
		if receiver != "charts" || sessionDiagnostic != receiver || verifyPixels == nil ||
			!marked || len(build) != 32 || strings.Trim(build, "0123456789abcdef") != "" ||
			(!idle && !tour) || subdiv != "6" || !slices.Contains([]string{"off", "live", "lookup"}, mode) {
			return false
		}
	}
	if !slices.Contains([]string{"play", "short", "long", "pixels", "peak"}, action) ||
		(action == "pixels" && receiver != "charts" && (verifyPixels == nil || receiver != "temporal16" || route != "tour" || (mode != "off" && mode != "shared"))) ||
		!slices.Contains([]string{"off", "lookup", "live", "shared", "indirect", "shared-indirect"}, mode) ||
		(action != "peak" && !(sessionDiagnostic == "visible" && route == "door") && !slices.Contains([]string{"tour", "idle", "lamp", "vault"}, route)) ||
		!slices.Contains([]string{"spatial", "lattice", "adaptive", "filtered", "published", "temporal16", "charts"}, receiver) ||
		((sessionDiagnostic == "published" || sessionDiagnostic == "temporal16") && receiver != sessionDiagnostic) ||
		((receiver == "published" || receiver == "temporal16") && (sessionDiagnostic != receiver || !strings.HasPrefix(sessionBuild, "session-"+receiver+"-") ||
			subdiv != "6" || !slices.Contains([]string{"off", "lookup", "shared"}, mode))) ||
		(receiver == "filtered" && (sessionDiagnostic != "filtered" || action == "long" ||
			subdiv != "6" || !slices.Contains([]string{"off", "lookup", "live", "shared"}, mode))) ||
		(subdiv != "6" && subdiv != "13") || (receiver == "adaptive" && subdiv != "6") ||
		(action == "long" && !longVisible && (route != "tour" || (mode != "off" && mode != "shared"))) ||
		len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" {
		return false
	}
	Mode, Route, Receiver, Subdivisions = mode, route, receiver, subdiv
	lampCheck = action == "pixels" && sessionDiagnostic == "visible" && route == "lamp"
	fixedStep, Measure, Sustain = action != "play", "", ""
	switch action {
	case "peak":
		*sessionPeakPressure = route == "pressure"
		if *sessionPeakPressure {
			Route = "door"
		}
		if peakVisible {
			sessionIntervalPeak(id, chartCostArchive, PrimitiveRequests)
		} else {
			// Reuse the temporal16 completion marker. Ignore timings.
			Measure = "log"
		}
	case "short":
		if sessionDiagnostic == "visible" {
			// The same APK also supports untimed captures. Drop the image
			// callback before scheduling any measurement in this process.
			visibleTiming, verifyPixels = true, nil
		}
		Measure = "log"
	case "long":
		if longVisible {
			verifyPixels = nil
		}
		Sustain = "log"
	}
	sessionID = id
	return true
}

// Build one unlit geometry file on the first untimed tour. Reuse only
// within this exact session APK. The renderer checks the digest before
// and after loading and rebuilds on any geometry mismatch (e.g. a door).
func prepareIntervalSession(host *engine.Host, root string, pixels bool) {
	path := filepath.Join(root, sessionBuild+".intervals")
	metadata := path + ".sha256"
	set := func(key, value string) {
		if err := os.Setenv(key, value); err != nil {
			panic(err)
		}
	}
	data, err := os.ReadFile(metadata)
	if err == nil {
		if len(data) != 64 {
			panic("invalid prepared interval digest")
		}
		set("KAIJU_GI_PREPARED", path)
		set("KAIJU_GI_PREPARED_SHA256", string(data))
		return
	}
	if !os.IsNotExist(err) || !pixels || Route != "tour" {
		panic("run the interval pixel tour before reuse")
	}
	set("KAIJU_GI_PREPARE", path)
	host.RunAfterFrames(8, func() {
		if err := os.Unsetenv("KAIJU_GI_PREPARE"); err != nil {
			panic(err)
		}
		file, err := os.Open(path)
		if err != nil {
			panic(err)
		}
		defer file.Close()
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(file, 40000001))
		if err != nil || n < 32 || n > 40000000 {
			panic("invalid interval geometry size")
		}
		if err = os.WriteFile(metadata, []byte(fmt.Sprintf("%x", h.Sum(nil))), 0600); err != nil {
			panic(err)
		}
	})
}

// Bracket bench.go's 32..152 interval. The bootstrap schedules callbacks
// one update before GalleryCamera.Start. No readback, extra render barrier
// or log formatting runs inside the measured interval.
func chartCostControls(host *engine.Host) {
	for _, tick := range []int{20, 160} {
		host.RunAfterFrames(tick+1, func() {
			view, _ := host.RenderViews.Default()
			var w, h int
			host.RunOnRenderThread(func(g *rendering.GPUDevice) { w, h = g.SceneRasterSize(view) })
			g := host.Window.GpuInstance.PrimaryDevice()
			camera := host.PrimaryCamera()
			eye := camera.Position()
			for _, id := range host.EntityIDs() {
				e := host.EntityById(id)
				if e == nil || e.Name() != "Track lamp" || !e.IsActive() {
					continue
				}
				for _, data := range e.NamedData("LightModule") {
					if lamp, ok := data.(*light.LightModule); ok {
						p := e.Transform.WorldPosition()
						logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_COST %s tick=%d mode=%s route=%s archive=%s faces=%d driver=%d raster=%dx%d geometry=%s shadows=%s texels=%s pixels=%t view=%x projection=%x eye=%g,%g,%g lamp=%g,%g,%g,%g cube=%+v mirror=%+v GI=%+v",
							sessionID, tick, Mode, Route, chartCostArchive, ExpectedFaces, g.PhysicalDevice.Properties.DriverVersion,
							w, h, view.GeometryView(), PointShadows, MaterialTexels, verifyPixels != nil,
							sha256.Sum256([]byte(fmt.Sprint(camera.View()))), sha256.Sum256([]byte(fmt.Sprint(camera.Projection()))),
							eye[0], eye[1], eye[2], p[0], p[1], p[2], lamp.Data.Intensity,
							view.PointShadowStats(), g.MaterialTexelStats(), view.SurfaceGIStats()))
						return
					}
				}
			}
			logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID missing chart lamp " + sessionID)
		})
	}
	// Also emit the submission just before the timed range. This lets
	// replay verify that the very first timed draw advanced the counter.
	if visibleTiming {
		reportBeforeSamples = func(frame rendering.GPUFrameTiming) {
			if !frame.Supported || frame.Dropped != 0 || frame.Sequence != 32 || frame.Statistics.Supported || (frame.StationaryProof != "") != (Stationary != "") {
				logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID visible boundary " + sessionID)
				return
			}
			logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_BASE %s %d opaque=%d,%d,%d",
				sessionID, frame.Sequence, frame.OpaqueDepthFrames, frame.OpaqueReplacementCount, frame.OpaqueReplacementFrames))
			reportVisibleSites(&frame)
		}
	} else if sessionOpaque != "" {
		reportBeforeSamples = func(frame rendering.GPUFrameTiming) {
			if !frame.Supported || frame.Dropped != 0 || frame.Sequence != 32 || frame.Statistics.Supported || frame.StationaryProof != "" {
				logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID opaque boundary " + sessionID)
				return
			}
			logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_OFRAME %s %s %d %d %d %d",
				sessionID, sessionOpaque, frame.Sequence, frame.OpaqueDepthFrames, frame.OpaqueReplacementCount, frame.OpaqueReplacementFrames))
		}
	}
	// Called after capture. Reject a missing shadow face or repeated draw
	// within a frame even if another frame compensates in the pass totals.
	reportSceneCounters = func(samples []rendering.GPUFrameTiming) {
		valid := 0
		selection := make([]byte, len(samples))
		var skyTimes strings.Builder
		for i, frame := range samples {
			// Android may discard the tail of a burst after the 120 CSV rows.
			// Pace only the extra evidence after all samples and timestamps are fixed.
			if ((sessionOpaque != "" || Stationary != "") && i%12 == 0) || (visibleTiming && i%6 == 0) {
				time.Sleep(8 * time.Millisecond)
			}
			var shadow, opaque, transition, combine, blit, sky, demand int
			var skyNS int64
			var passes strings.Builder
			for j, p := range frame.Passes[:frame.Count] {
				if Stationary != "" || sessionOpaque != "" {
					if j > 0 {
						passes.WriteByte(',')
					}
					fmt.Fprintf(&passes, "%s=%d", p.Name, p.Duration.Nanoseconds())
				}
				switch p.Name {
				case "point_shadow":
					shadow++
				case "opaque":
					opaque++
				case "surface-demand":
					// Nested in opaque. An extra or misplaced query leaves
					// the total record count inconsistent below.
					if visibleTiming && visibleCache != "" && !visibleTransfer && Mode == "lookup" && j > 0 &&
						frame.Passes[j-1].Name == "opaque" && p.Duration > 0 && p.Duration <= frame.Passes[j-1].Duration {
						demand++
					}
				case "stationary-inputs":
					transition++
				case "combine":
					combine++
				case "blit":
					blit++
				case "sky_visibility":
					sky++
					skyNS = p.Duration.Nanoseconds()
				}
			}
			if i > 0 {
				skyTimes.WriteByte(',')
			}
			skyTimes.WriteString(strconv.FormatInt(skyNS, 10))
			selection[i] = '0' + byte(frame.SelectionFreeScenes)
			expectedOpaque := 1
			if visibleTiming {
				raw, err := json.Marshal(frame.Passes[:frame.Count])
				if err != nil {
					panic(err)
				}
				line := fmt.Sprintf("AFTERLIGHT_FRAME %s %d %d %d %d %d opaque=%d,%d,%d %s",
					sessionID, frame.Sequence, frame.Duration, frame.CPU.Record, frame.CPU.Present, frame.CPU.Pacing,
					frame.OpaqueDepthFrames, frame.OpaqueReplacementCount, frame.OpaqueReplacementFrames, raw)
				// Eleven records with full-width integers fit in 1 KiB.
				if len(line) > 1024 {
					logging.ExtPlatformLogInfo("AFTERLIGHT_INVALID oversized frame " + sessionID)
					return
				}
				logging.ExtPlatformLogInfo(line)
				reportVisibleSites(&frame)
				if frame.Statistics.Supported || (frame.StationaryProof != "") != (Stationary != "") || frame.Sequence != uint64(33+i) {
					continue
				}
				if Stationary == "reuse" && Route == "idle" && frame.StationaryProof == "reused" {
					expectedOpaque = 0
				}
			}
			// Visible timing already emits the three counters in AFTERLIGHT_FRAME.
			if !visibleTiming && (sessionOpaque != "" || frame.OpaqueDepthFrames != 0 || frame.OpaqueReplacementCount != 0 || frame.OpaqueReplacementFrames != 0) {
				logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_OFRAME %s %s %d %d %d %d %s",
					sessionID, sessionOpaque, frame.Sequence, frame.OpaqueDepthFrames, frame.OpaqueReplacementCount, frame.OpaqueReplacementFrames, passes.String()))
				if frame.Statistics.Supported || frame.SelectionFreeScenes != 1 || frame.Sequence != uint64(33+i) || frame.StationaryProof != "" {
					continue
				}
			}
			if !visibleTiming && Stationary != "" {
				// Emit the measured queries themselves after capture, including
				// all six faces and any replacement transitions.
				logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_SFRAME %s %s %d %s %s",
					sessionID, Stationary, frame.Sequence, frame.StationaryProof, passes.String()))
				if Stationary == "reuse" && Route == "idle" {
					expectedOpaque = 0
				}
				if frame.Statistics.Supported || frame.SelectionFreeScenes != 1 || frame.Sequence != uint64(33+i) {
					continue
				}
			}
			if frame.Supported && frame.Dropped == 0 && frame.SelectionFreeScenes >= 0 && frame.SelectionFreeScenes <= 1 &&
				frame.Count == 9+sky+demand && demand <= 1 && (sky == 0 || sky == 1 && skyNS > 0 && skyNS <= frame.Duration.Nanoseconds()) &&
				shadow == 6 && opaque == expectedOpaque && transition == 1-expectedOpaque && combine == 1 && blit == 1 {
				valid++
			}
		}
		logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_COST_FRAMES %s submitted=%d valid=%d selection_free=%s sky_visibility_ns=%s", sessionID, len(samples), valid, selection, skyTimes.String()))
	}
}

func reportVisibleSites(frame *rendering.GPUFrameTiming) {
	logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_SITES %s %d rays=%d%s GI=%+v",
		sessionID, frame.Sequence, visibleDirections, visibleTimingMarker(frame.StationaryProof), frame.SurfaceGI))
}
