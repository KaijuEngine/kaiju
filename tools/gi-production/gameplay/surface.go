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
var Subdivisions = "6"

// Prepare runs before loading Stage meshes and texture products.
func Prepare(host *engine.Host) {
	loadSession(host)
	if r := os.Getenv("AFTERLIGHT_RECEIVER"); r != "" {
		Receiver = r
	}
	if n := os.Getenv("AFTERLIGHT_SUBDIVISIONS"); n != "" {
		Subdivisions = n
	}
	if Receiver != "spatial" && Receiver != "lattice" && Receiver != "adaptive" {
		panic("unknown Afterlight receiver")
	}
	if Mode != "off" {
		host.Window.GpuInstance.PrimaryDevice().EnableSurfaceGIInputs()
	}
}

func trialState(host *engine.Host) string {
	v, _ := host.RenderViews.Default()
	stats := v.SurfaceGIStats()
	if stats.Fallback != "" || stats.Skipped != 0 || Mode != "off" && stats.Faces != 276 || Mode == "off" && stats.Faces != 0 {
		panic(fmt.Sprintf("invalid trial: %+v", stats))
	}
	return fmt.Sprintf("faces=%d updates=%d", stats.Faces, stats.Updates)
}

func configure(host *engine.Host) {
	v, _ := host.RenderViews.Default()
	s := rendering.SurfaceGISettings{Mode: rendering.SurfaceGILive, Subdivisions: 6, Directions: 32}
	switch Subdivisions {
	case "13":
		s.Subdivisions = 13
	case "6":
	default:
		panic("unsupported Afterlight subdivisions")
	}
	s.VertexLattice = Receiver != "spatial" && Mode != "off"
	s.Adaptive = Receiver == "adaptive" && Mode != "off"
	sampler := os.Getenv("AFTERLIGHT_SAMPLER")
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
	v.SetSurfaceGI(s)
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
	for _, tick := range ticks {
		host.RunAfterFrames(tick, func() {
			line := fmt.Sprintf("Afterlight tick=%d mode=%s route=%s receiver=%s GI=%+v", tick, Mode, Route, Receiver, v.SurfaceGIStats())
			if Measure == "log" || Sustain == "log" {
				logging.ExtPlatformLogInfo(line)
			} else {
				fmt.Fprintln(os.Stderr, line)
			}
		})
	}
}
