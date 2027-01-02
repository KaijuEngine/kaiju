// Copy this package into an isolated project's src/bench folder.
package bench

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/rendering"
)

const warmup = 120
const routeFrames = 300

var frames = routeFrames

// Motion is indexed by frame, including on slower devices. Each run visits
// the same locations. The linked end marker and both transforms live in Stage.
type path struct{ from, to matrix.Vec3 }

func (p *path) start(c engine.Context, end engine.EntityId) {
	e := c.Host.EntityById(end)
	if e == nil {
		panic("missing route endpoint")
	}
	p.from, p.to = c.Entity.Transform.WorldPosition(), e.Transform.WorldPosition()
}
func (p path) place(c engine.Context, frame int) {
	frame %= routeFrames
	t := matrix.Float(min(frame, routeFrames-frame)) / (routeFrames / 2)
	c.Entity.Transform.SetWorldPosition(matrix.Vec3Lerp(p.from, p.to, t))
}

//kaiju:component bench.Move
type Move struct {
	EndPoint engine.EntityId `field:"endPoint"`
	path     path
	frame    int
}

func (m *Move) Start(c engine.Context) {
	m.path.start(c, m.EndPoint)
}
func (m *Move) Update(c engine.Context, _ matrix.Float) {
	if m.frame >= warmup && m.frame <= warmup+frames {
		m.path.place(c, m.frame-warmup)
	}
	m.frame = (m.frame + 1) % (warmup + frames + settle)
}

type distribution struct{ Median, P95, Max float64 }

func metrics(values []float64) distribution {
	slices.Sort(values)
	return distribution{(values[(len(values)-1)/2] + values[len(values)/2]) / 2, values[(95*len(values)+99)/100-1], values[len(values)-1]}
}

type sample struct {
	Mode              string
	Iteration         int
	Presentation      display.PresentationPolicy
	WallMS            distribution
	WallOver25MS      int
	FPS               float64
	ProcessMSPerFrame *float64
	GPUMS, OpaqueMS   *distribution
	TimestampFrames   int
	TimingError       string
	CaptureError      string
	Probes            any
	UploadPeakBytes   int
	LocalShadows      rendering.LocalShadowStats
	RayDispatch       bool
}
type report struct {
	Device, Adapter, Backend, Platform string
	RequestedPresentation              string
	Driver, API                        uint32
	Extent, Raster                     [2]int
	Warmup, Frames                     int
	Error                              string
	Runs                               []sample
}
type mode struct {
	name  string
	apply func(*rendering.RenderView) error
}

var modes = []mode{{"baseline", func(*rendering.RenderView) error { return nil }}}
var probes = func(*rendering.RenderView) (any, int) { return nil, 0 }
var validateRun = func(sample) error { return nil }
var processTime = func() (time.Duration, bool) { return 0, false }
var configureRun = func(*Route) {}

const settle = 48

//kaiju:component bench.Route
type Route struct {
	EndPoint             engine.EntityId `field:"endPoint"`
	Repeats              int             `field:"repeats" default:"1"`
	path                 path
	view                 *rendering.RenderView
	report               report
	previous             time.Time
	cpuStart, cpuElapsed time.Duration
	timedCPU             bool
	frame, run, uploads  int
	data                 []rendering.GPUFrameTiming
	wall                 []float64
	dir                  string
}

func (r *Route) Start(c engine.Context) {
	r.path.start(c, r.EndPoint)
	r.Repeats = max(1, min(20, r.Repeats))
	configureRun(r)
	h := c.Host
	r.view, _ = h.RenderViews.Default()
	h.SetFrameRateLimit(0)
	d := h.Window.GpuInstance.PrimaryDevice()
	d.SetGPUTimingEnabled(true)
	p := d.PhysicalDevice.Properties
	r.report = report{Device: p.DeviceName, Adapter: fmt.Sprintf("%04x:%04x", p.VendorID, p.DeviceID), Backend: d.Backend(),
		Platform: runtime.GOOS, Driver: p.DriverVersion, API: p.ApiVersion, Warmup: warmup, Frames: frames, RequestedPresentation: "auto"}
	if runtime.GOOS == "js" {
		return
	}
	if runtime.GOOS == "windows" {
		request := os.Getenv("KAIJU_GI_PRESENT")
		if request != "" && request != "auto" {
			mode, ok := map[string]display.PresentMode{"immediate": display.PresentModeNoVSync, "vsync": display.PresentModeVSync}[request]
			if !ok {
				panic("KAIJU_GI_PRESENT must be auto, immediate or vsync")
			}
			if err := h.SetPresentMode(mode); err != nil {
				panic(err)
			}
			r.report.RequestedPresentation = request
		}
	}
	r.dir = os.Getenv("KAIJU_GI_RESULTS")
	if runtime.GOOS == "android" {
		base, err := filesystem.GameDirectory()
		if err != nil {
			panic(err)
		}
		r.dir = filepath.Join(base, "benchmark")
	}
	if r.dir == "" {
		r.dir = "benchmark"
	}
	if err := os.MkdirAll(r.dir, 0755); err != nil {
		panic(err)
	}
}
func (r *Route) Update(c engine.Context, _ matrix.Float) {
	if r.frame < 0 {
		return
	}
	h, v, i := c.Host, r.view, r.frame
	// Reverse alternating rounds to reduce bias from warming or throttling.
	index := r.run % len(modes)
	if r.run/len(modes)%2 == 1 {
		index = len(modes) - 1 - index
	}
	mode := modes[index]
	if i == 0 {
		r.uploads = 0
		r.data = nil
		r.wall = make([]float64, frames)
		r.path.place(c, 0)
		if err := mode.apply(v); err != nil {
			r.finish(h, err)
			return
		}
	}
	if i == warmup {
		h.RunOnRenderThread(func(d *rendering.GPUDevice) {
			size := d.LogicalDevice.SwapChain.Extent
			width, height := d.SceneRasterSize(v)
			extent, raster := [2]int{int(size.X()), int(size.Y())}, [2]int{width, height}
			if r.run > 0 && (r.report.Extent != extent || r.report.Raster != raster) {
				r.report.Error = "render size changed"
			}
			r.report.Extent, r.report.Raster = extent, raster
			if d.GPUTiming().Supported {
				// A long run holds thousands of pointer-bearing pass records.
				// Don't make GC scan them on backends without timestamps.
				r.data = make([]rendering.GPUFrameTiming, frames)
				d.CaptureGPUTimings(r.data)
			}
		})
		if err := h.WaitForRenderThread(); err != nil {
			r.finish(h, err)
			return
		}
		r.cpuStart, r.timedCPU = processTime()
		r.previous = time.Now()
	}
	if i > warmup && i <= warmup+frames {
		now := time.Now()
		r.wall[i-warmup-1] = float64(now.Sub(r.previous)) / 1e6
		r.previous = now
		_, n := probes(v)
		r.uploads = max(r.uploads, n)
	}
	if i >= warmup && i < warmup+frames {
		r.path.place(c, i-warmup)
	}
	if i == warmup+frames {
		if elapsed, ok := processTime(); ok && r.timedCPU && elapsed > r.cpuStart {
			r.cpuElapsed = elapsed - r.cpuStart
		} else {
			r.timedCPU = false
		}
		r.path.place(c, 0)
	}
	if i == warmup+frames+settle-1 {
		if err := h.WaitForRenderThread(); err != nil {
			r.finish(h, err)
			return
		}
		p, _ := probes(v)
		status := h.PresentationStatus()
		if runtime.GOOS == "windows" && (status.LastError != nil || status.Pending) {
			r.finish(h, fmt.Errorf("presentation mode unresolved: %+v", status))
			return
		}
		s := sample{Mode: mode.name, Iteration: r.run/len(modes) + 1, Probes: p, UploadPeakBytes: r.uploads, LocalShadows: v.LocalShadowStats(),
			Presentation: status.Active, RayDispatch: h.Window.GpuInstance.PrimaryDevice().RayTracingStats().Dispatched}
		var sum float64
		for _, dt := range r.wall {
			sum += dt
			if dt > 25 {
				s.WallOver25MS++
			}
		}
		if sum <= 0 {
			r.finish(h, fmt.Errorf("invalid wall timer"))
			return
		}
		s.FPS = 1000 * float64(frames) / sum
		if r.timedCPU {
			ms := float64(r.cpuElapsed) / float64(frames) / 1e6
			s.ProcessMSPerFrame = &ms
		}
		s.WallMS = metrics(r.wall)
		s.addGPU(r.data)
		if s.Iteration == 1 && runtime.GOOS != "js" {
			if err := r.capture(h, s.Mode); err != nil {
				s.CaptureError = err.Error()
			}
		}
		r.report.Runs = append(r.report.Runs, s)
		if err := validateRun(s); err != nil {
			r.finish(h, err)
			return
		}
		r.run++
		if r.run >= r.Repeats*len(modes) || r.report.Error != "" {
			r.finish(h, nil)
			return
		}
		if runtime.GOOS == "android" || runtime.GOOS == "js" {
			r.save("progress.json")
		}
		r.frame = 0
		return
	}
	r.frame++
}
func (s *sample) addGPU(data []rendering.GPUFrameTiming) {
	if len(data) == 0 {
		s.TimingError = "GPU timestamps unavailable"
		return
	}
	var whole, opaque []float64
	var prev uint64
	for _, v := range data {
		if !v.Supported || v.Sequence == 0 || v.Count == 0 || v.Duration <= 0 || v.Dropped != 0 || prev != 0 && v.Sequence != prev+1 {
			s.TimingError = "GPU timestamps unavailable or incomplete"
			return
		}
		prev = v.Sequence
		s.TimestampFrames++
		whole = append(whole, float64(v.Duration)/1e6)
		var duration time.Duration
		for _, pass := range v.Passes[:v.Count] {
			if pass.Name == "opaque" {
				duration += pass.Duration
			}
		}
		if duration > 0 {
			opaque = append(opaque, float64(duration)/1e6)
		}
	}
	gpu := metrics(whole)
	s.GPUMS = &gpu
	if len(opaque) == len(data) {
		o := metrics(opaque)
		s.OpaqueMS = &o
	}
}
func (r *Route) capture(h *engine.Host, name string) error {
	var px []byte
	var err error
	h.RunOnRenderThread(func(d *rendering.GPUDevice) { px, err = d.ScreenshotRGBA() })
	if e := h.WaitForRenderThread(); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	w, height := r.report.Extent[0], r.report.Extent[1]
	if len(px) != w*height*4 {
		return fmt.Errorf("unexpected capture size")
	}
	f, err := os.Create(filepath.Join(r.dir, name+".png"))
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, &image.RGBA{Pix: px, Stride: w * 4, Rect: image.Rect(0, 0, w, height)})
}
func (r *Route) finish(h *engine.Host, err error) {
	if err != nil {
		r.report.Error = err.Error()
	}
	r.frame = -1
	r.save("report.json")
	if runtime.GOOS == "js" {
		return
	}
	h.Close()
}
func (r *Route) save(filename string) {
	if runtime.GOOS == "js" {
		data, err := json.Marshal(r.report)
		if err != nil {
			panic(err)
		}
		fmt.Printf("GI %s %s\n", filename, data)
		return
	}
	data, err := json.MarshalIndent(r.report, "", "  ")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(r.dir, filename), data, 0644); err != nil {
		panic(err)
	}
}
