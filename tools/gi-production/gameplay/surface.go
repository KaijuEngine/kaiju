//go:build surfacegi

package gameplay

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/rendering"
)

// The spatial lookup is the original control. Mobile selects the receiver
// at link time so the authored material graphs and the Stage stay identical.
var Receiver = "spatial"

// Keep the old SDK benchmark runnable. Only this build knows about chart
// eligibility and the optional, non-timing pipeline statistics counters.
func init() {
	reportChartCapture = func(g *rendering.GPUDevice, tick int) {
		if os.Getenv("KAIJU_OPAQUE_DEPTH") == "1" {
			fmt.Fprintf(os.Stderr, "AFTERLIGHT_PREPASS %d %d\n", tick, g.OpaqueDepthFrames())
		}
		if proof := g.StationaryProof(); proof != "" {
			fmt.Fprintf(os.Stderr, "AFTERLIGHT_REUSE %d %s\n", tick, proof)
		}
	}
	reportChartDiagnostics = func(samples []rendering.GPUFrameTiming) {
		stats := os.Getenv("KAIJU_GPU_STATS") == "1"
		for i := range samples {
			f := &samples[i]
			if !visibleTiming && f.StationaryProof != "" {
				fmt.Fprintf(os.Stderr, "AFTERLIGHT_STATIONARY %d %s\n", f.Sequence, f.StationaryProof)
			}
			if !stats {
				continue
			}
			s := &f.Statistics
			opaque := s.EarlySolid.Add(s.EarlyMasked).Add(s.LateSolid).Add(s.LateMasked)
			fmt.Fprintf(os.Stderr, "AFTERLIGHT_OPAQUE %d %t %t %d %d %d %d %d %d %d %d\n",
				f.Sequence, s.Supported, s.PreciseOcclusion, s.Queries, s.Dropped, f.Dropped,
				opaque.InputPrimitives, opaque.Vertex, opaque.Clipping, opaque.Fragment, opaque.SamplesPassed)
		}
	}
}

var Subdivisions = "6"
var PointShadows = "0"
var OpaqueReplacement = "0"

func replacementEnabled() bool {
	return OpaqueReplacement == "1" || os.Getenv("AFTERLIGHT_OPAQUE_REPLACEMENT") == "1"
}

var MaterialTexels = "0"
var ChartCompute = "0"
var startIntervalPeak func(*engine.Host)

func useMaterialTexels() bool {
	return Receiver == "charts" && (MaterialTexels == "1" || os.Getenv("AFTERLIGHT_MATERIAL_TEXELS") == "1")
}

func usePointShadows() bool {
	return Receiver == "charts" && (visibleDirections != 0 || PointShadows == "1" || os.Getenv("AFTERLIGHT_POINT_SHADOWS") == "1")
}

// ExpectedFaces is the authored Gallery count. Other fixtures set their own
// count at initialization, independently of the runtime capture being tested.
var ExpectedFaces = 276

// Prepare runs before loading Stage meshes and texture products.
func Prepare(host *engine.Host) {
	loadSession(host)
	if r := os.Getenv("AFTERLIGHT_RECEIVER"); r != "" {
		Receiver = r
	}
	if n := os.Getenv("AFTERLIGHT_SUBDIVISIONS"); n != "" {
		Subdivisions = n
	}
	prepareVisible(host)
	if Receiver == "charts" {
		if replacementEnabled() {
			host.Window.GpuInstance.PrimaryDevice().EnableOpaqueReplacement()
			host.RunAfterFrames(8, func() {
				n := host.Window.GpuInstance.PrimaryDevice().OpaqueReplacementCount()
				if n == 0 {
					panic("no eligible opaque pipelines")
				}
				fmt.Fprintf(os.Stderr, "AFTERLIGHT_REPLACEMENTS %d\n", n)
			})
		}
		if os.Getenv("AFTERLIGHT_STATIONARY_REUSE") == "1" {
			host.Window.GpuInstance.PrimaryDevice().EnableStationaryReuse()
		} else if os.Getenv("AFTERLIGHT_STATIONARY_PROOF") == "1" {
			host.Window.GpuInstance.PrimaryDevice().EnableStationaryProof()
		}
		if useMaterialTexels() {
			host.Window.GpuInstance.PrimaryDevice().EnableMaterialTexels()
		}
		switch Mode {
		case "off":
		case "live", "lookup", "reference", "indirect":
			if Mode == "indirect" && (!visibleTransfer || visibleDirections != 32) {
				panic("indirect chart capture requires a visible interval receiver")
			}
			if Mode == "reference" && (Route != "idle" || os.Getenv("AFTERLIGHT_CAPTURE") == "" ||
				os.Getenv("AFTERLIGHT_MEASURE") != "" || os.Getenv("AFTERLIGHT_SUSTAIN") != "" || Measure != "" || Sustain != "") {
				panic("chart reference requires an untimed stationary capture")
			}
			g := host.Window.GpuInstance.PrimaryDevice()
			g.EnableSurfaceChartInputs()
			if Mode == "lookup" && visibleCache != "" && !visibleTransfer {
				g.EnableSurfaceCacheSuffix()
			}
		default:
			panic("unsupported chart diagnostic")
		}
		return
	}
	if Receiver != "spatial" && Receiver != "lattice" && Receiver != "adaptive" && Receiver != "temporal16" {
		panic("unknown Afterlight receiver")
	}
	if Mode != "off" {
		host.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()
	}
}

func trialState(host *engine.Host) string {
	v, _ := host.RenderViews.Default()
	stats := v.SurfaceGIStats()
	want := ExpectedFaces
	if Mode == "off" {
		want = 0
	}
	if ExpectedFaces <= 0 || stats.Fallback != "" || stats.Skipped != 0 || stats.Faces != want {
		panic(fmt.Sprintf("invalid trial: %+v", stats))
	}
	return fmt.Sprintf("faces=%d updates=%d", stats.Faces, stats.Updates)
}

func configure(host *engine.Host) {
	v, _ := host.RenderViews.Default()
	if Receiver == "charts" {
		// Use identical full source triangles for all three diagnostic arms.
		v.SetGeometryView(rendering.GeometryOriginal)
		v.SetPointShadows(usePointShadows())
	}
	s := rendering.SurfaceGISettings{Mode: rendering.SurfaceGILive, Subdivisions: 6, Directions: 32}
	switch Subdivisions {
	case "13":
		s.Subdivisions = 13
	case "6":
	default:
		panic("unsupported Afterlight subdivisions")
	}
	s.VertexLattice = Receiver != "spatial" && Receiver != "charts" && Mode != "off"
	s.Adaptive = (Receiver == "adaptive" || Receiver == "temporal16") && Mode != "off"
	sampler := os.Getenv("AFTERLIGHT_SAMPLER")
	if Receiver == "temporal16" {
		sampler = "temporal16"
	}
	multi := sampler == "orders16" || sampler == "temporal16"
	if (sampler == "area" || sampler == "refined" || sampler == "compact" || multi) && Mode != "off" {
		if !s.Adaptive {
			panic("area sampling requires the adaptive receiver")
		}
		s.AreaSampling = true
		s.RefinedSampling = sampler != "area"
		s.Directions = 168
		fmt.Fprintf(os.Stderr, "%s directions=%d\n", sampler, s.Directions)
	}
	switch Mode {
	case "shared", "audit", "shared-indirect":
		s.DonorCell = .35
		s.AuditDonors = Mode == "audit"
		if Mode == "shared-indirect" {
			s.Mode = rendering.SurfaceGIIndirect
		}
	case "off":
		s.Mode = rendering.SurfaceGIOff
	case "lookup":
		s.Mode = rendering.SurfaceGILookup
	case "indirect":
		s.Mode = rendering.SurfaceGIIndirect
	}
	if multi && Mode != "off" {
		if Mode != "shared" && Mode != "shared-indirect" && Mode != "lookup" {
			panic("propagation requires shared or frozen lookup")
		}
		s.Orders = 16
		s.GuideOpenings = true
		s.TemporalPropagation = sampler == "temporal16" && Mode != "lookup"
	}
	if (sampler == "compact" || multi) && !s.AuditDonors && (s.DonorCell != 0 || Mode == "lookup") {
		s.DonorCell = .35
		s.CompactDonors = true
	}
	if visibleDirections != 0 && Mode == "lookup" {
		s = rendering.SurfaceGISettings{Mode: rendering.SurfaceGILookup, ChartCheck: visibleReceiver(), Directions: 32}
	} else if visibleDirections != 0 && Mode == "live" {
		s = rendering.SurfaceGISettings{Mode: rendering.SurfaceGILive, ChartCheck: visibleReceiver(), Directions: visibleDirections}
	} else if visibleDirections != 0 && Mode == "indirect" {
		s = rendering.SurfaceGISettings{Mode: rendering.SurfaceGIIndirect, ChartCheck: visibleReceiver(), Directions: visibleDirections}
	} else if Receiver == "charts" && Mode != "off" {
		// Both controls are frozen. Keep the zero texture active to
		// exercise the identical draw, sample and descriptor paths.
		s = rendering.SurfaceGISettings{Mode: rendering.SurfaceGILookup, ChartCheck: rendering.SurfaceChartZero}
		if Mode == "lookup" {
			s.ChartCheck = rendering.SurfaceChartPlacement
		} else if Mode == "reference" {
			s.ChartCheck = rendering.SurfaceChartReference
			s.Directions = 1024
			if os.Getenv("AFTERLIGHT_REFERENCE_RAYS") == "256" {
				s.Directions = 256
			}
		}
		if ChartCompute == "1" || os.Getenv("AFTERLIGHT_CHART_COMPUTE") == "1" {
			switch s.ChartCheck {
			case rendering.SurfaceChartZero:
				s.ChartCheck = rendering.SurfaceChartComputeZero
			case rendering.SurfaceChartPlacement:
				s.ChartCheck = rendering.SurfaceChartComputePlacement
			default:
				panic("unsupported chart computation")
			}
		}
	}
	v.SetSurfaceGI(s)
	if pressureTest && Route == "door" {
		host.RunAfterFrames(100, func() { v.SetSurfaceGI(rendering.SurfaceGISettings{}) })
		host.RunAfterFrames(120, func() { v.SetSurfaceGI(s) })
	}
	if startIntervalPeak != nil {
		startIntervalPeak(host)
		return // the dedicated ledger already records every prepare
	}
	if Mode == "audit" {
		for tick := 3; tick <= 372; tick++ {
			host.RunAfterFrames(tick, func() {
				host.RunOnRenderThread(func(*rendering.GPUDevice) {
					stats := v.SurfaceGIStats()
					fmt.Fprintf(os.Stderr, "audit %d %d %d %.9g\n", tick, stats.Updates, stats.Lights, stats.RelativeError)
				})
			})
		}
	}
	ticks := []int{10, 60, 180}
	if Route == "door" && Measure == "" && Sustain == "" {
		ticks = []int{10, 39, 40, 41, 42, 60, 79, 80, 81, 82, 120, 121, 122, 150}
	}
	report := func(tick int, stats rendering.SurfaceGIStats) {
		line := fmt.Sprintf("Afterlight tick=%d mode=%s route=%s receiver=%s GI=%+v", tick, Mode, Route, Receiver, stats)
		if useMaterialTexels() && Measure == "" && Sustain == "" {
			fmt.Fprintf(os.Stderr, "AFTERLIGHT_MATERIAL_TEXELS tick=%d %+v\n", tick, host.Window.GpuInstance.PrimaryDevice().MaterialTexelStats())
		}
		if usePointShadows() && Measure == "" && Sustain == "" {
			fmt.Fprintf(os.Stderr, "AFTERLIGHT_POINT_SHADOWS tick=%d %+v\n", tick, v.PointShadowStats())
		}
		if Mode == "reference" && (stats.Fallback != "" || stats.Skipped != 0 || stats.Faces != ExpectedFaces || stats.Updates != 1 || stats.Orders != 1) {
			panic("invalid reference capture " + line)
		}
		if Measure == "log" || Sustain == "log" {
			logging.ExtPlatformLogInfo(line)
		} else {
			fmt.Fprintln(os.Stderr, line)
		}
	}
	// configure precedes startMeasurement on desktop. Save the actual
	// tick snapshot here but keep formatting and IO outside the interval.
	if Measure != "" || os.Getenv("AFTERLIGHT_MEASURE") != "" {
		samples := make([]rendering.SurfaceGIStats, len(ticks))
		count := 0
		for i, tick := range ticks {
			host.RunAfterFrames(tick, func() {
				samples[i] = v.SurfaceGIStats()
				count = i + 1
			})
		}
		reportMeasurementState = func() {
			for i := range count {
				report(ticks[i], samples[i])
			}
		}
		return
	}
	for _, tick := range ticks {
		host.RunAfterFrames(tick, func() { report(tick, v.SurfaceGIStats()) })
	}
}
