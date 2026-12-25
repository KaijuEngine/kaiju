//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package gameplay

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

var longCache string
var longTexels bool

func longHex(s string, n int) bool {
	return len(s) == n && strings.Trim(s, "0123456789abcdef") == ""
}

func requestVisibleLong(id, archive, transfer, texels, opaque string) {
	mobile := runtime.GOOS == "android" && sessionID == id && Sustain == "log" && os.Getenv("AFTERLIGHT_SUSTAIN") == ""
	desktop := runtime.GOOS == "windows" && sessionID == "" && Sustain == "" && os.Getenv("AFTERLIGHT_SUSTAIN") != ""
	tile := transfer == "22" || transfer == "24" || transfer == "26"
	if !longHex(id, 16) || !longHex(archive, 64) || !mobile && !desktop ||
		!tile && !(desktop && transfer == "23") || tile && opaque != "depth" ||
		(texels != "0" && texels != "1") || ExpectedFaces != 276 || !fixedStep || Route != "tour" ||
		(Mode != "live" && Mode != "off") || visibleTiming || sampleVisibleLong != nil ||
		reportSceneCounters != nil || reportBeforeSamples != nil || Measure != "" ||
		os.Getenv("AFTERLIGHT_CAPTURE") != "" || os.Getenv("AFTERLIGHT_MEASURE") != "" ||
		os.Getenv("AFTERLIGHT_SAMPLER") != "" || os.Getenv("KAIJU_GPU_STATS") == "1" ||
		os.Getenv("KAIJU_GI_PREPARE") != "" || os.Getenv("KAIJU_GI_EXPORT_PLACEMENTS") != "" {
		panic("invalid sustained Gallery session")
	}
	file, digest := os.Getenv("KAIJU_GI_PREPARED"), os.Getenv("KAIJU_GI_PREPARED_SHA256")
	if Mode == "live" {
		if file == "" || !longHex(digest, 64) {
			panic("sustained live requires prepared unlit geometry")
		}
	} else if file != "" || digest != "" {
		panic("geometry supplied on disabled arm")
	} else {
		digest = "none"
	}
	longCache, longTexels = " transfer="+transfer, texels == "1"
	r := &galleryRun{id: id, depth: opaque == "depth", upload: 128, sites: 35668, phases: transfer == "26"}
	if mobile {
		r.sites = 35727
	}
	if tile {
		r.upload = 524288
	}
	r.identity = fmt.Sprintf("id=%s mode=%s route=tour size=1280x720 raster=1280x720 transfer=%s stationary=reuse texels=%s opaque=%s archive=%s prepared=%s pixels=false",
		id, Mode, transfer, texels, opaque, archive, digest)
	sampleVisibleLong = r.sample
}

type galleryRun struct {
	id, identity  string
	depth         bool
	upload, sites int
	// Main thread only. The route continues for 12 unmeasured frames to
	// retire in-flight timestamp slots after the final interval.
	first     uint64
	ending    bool
	lit, dark int
	// Render thread only until the stream is stopped.
	baseline                 rendering.SurfaceGIStats
	stop, checked, lastDepth uint64
	bad                      rendering.GPUFrameTiming
	failed                   atomic.Bool
	phases                   bool
	firstRetired             time.Time
	split                    [6][3]galleryPhase
}

// Keep the thermal diagnostic separate from qualification. These are
// completed submissions grouped by retirement time, not host samples.
// Durations may overlap. Emit totals only after the timed stream drains.
type galleryPhase struct {
	count                              int
	gpu, opaque, shadow, combine, blit time.Duration
}

func (r *galleryRun) tally(f *rendering.GPUFrameTiming) {
	if r.firstRetired.IsZero() {
		r.firstRetired = time.Now()
	}
	window := min(5, int(time.Since(r.firstRetired)/(5*time.Minute)))
	phase := 0
	switch i := (f.Sequence - 1) % 360; {
	case i == 324:
		phase = 1 // first blackout, one upload
	case i > 324:
		phase = 2 // continued camera motion, no upload
	}
	bin := &r.split[window][phase]
	bin.count++
	bin.gpu += f.Duration
	for i := range f.Count {
		p := &f.Passes[i]
		switch p.Name {
		case "opaque":
			bin.opaque += p.Duration
		case "point_shadow":
			bin.shadow += p.Duration
		case "combine":
			bin.combine += p.Duration
		case "blit":
			bin.blit += p.Duration
		}
	}
}

// Both controls move the authored camera and lamp. Count actual source
// states at the end of simulation, independent of GPU result latency.
func (r *galleryRun) watchRoute(host *engine.Host) {
	var visitor, lamp *engine.Entity
	var bulb *light.LightModule
	for _, id := range host.EntityIDs() {
		e := host.EntityById(id)
		if e == nil || !e.IsActive() {
			continue
		}
		switch e.Name() {
		case "Visitor":
			visitor = e
		case "Track lamp":
			lamp = e
			for _, data := range e.NamedData("LightModule") {
				if mod, ok := data.(*light.LightModule); ok {
					bulb = mod
				}
			}
		}
	}
	if visitor == nil || lamp == nil || bulb == nil {
		panic("missing Gallery route")
	}
	host.OnFrameEnd.Add(func() {
		if r.ending {
			return
		}
		i := (r.lit + r.dark) % 360
		a := matrix.Float(i) / 360 * 2 * matrix.Deg2Rad(180)
		eye := matrix.Vec3{.8 * matrix.Sin(a), 1.55, 3.5 - .8*(1-matrix.Cos(a))}
		source := matrix.Vec3{-3, 2.35, 2.1 + 1.25*matrix.Sin(2*a)}
		if !visitor.IsActive() || !lamp.IsActive() || !(visitor.Transform.Position().Subtract(eye).LengthSquared() < 1e-10) ||
			!(lamp.Transform.Position().Subtract(source).LengthSquared() < 1e-10) {
			panic("sustained Gallery pose mismatch")
		}
		switch {
		case i < 324 && bulb.Data.Intensity == 12:
			r.lit++
		case i >= 324 && bulb.Data.Intensity == 0:
			r.dark++
		default:
			panic("sustained Gallery power mismatch")
		}
	})
}

// Counters are exact for a live 360-tick tour. Every powered frame differs,
// the first dark frame removes the lamp, and the remaining 35 reuse black.
func (r *galleryRun) valid(s rendering.SurfaceGIStats, seq uint64) bool {
	if Mode == "off" {
		return s == (rendering.SurfaceGIStats{})
	}
	i := (seq - 1) % 360
	want := r.baseline
	want.Updates = (seq-1)/360*325 + min(i+1, 325)
	if i < 324 {
		want.Lights = 1
	}
	if i < 325 {
		want.UploadedBytes = r.upload
	}
	return s == want
}

// Executed on the render thread, without waiting for timestamps or
// retaining samples. The host timing stream may skip/repeat completed
// frames and cannot by itself prove that every submission was current.
func (r *galleryRun) retired(f rendering.GPUFrameTiming) {
	if f.Sequence <= 360 || r.stop != 0 && f.Sequence > r.stop {
		return
	}
	r.checked++
	if r.phases {
		r.tally(&f)
	}
	shadows, opaque, combine, blit := 0, 0, 0, 0
	for i := 0; i < f.Count; i++ {
		switch f.Passes[i].Name {
		case "point_shadow":
			shadows++
		case "opaque":
			opaque++
		case "combine":
			combine++
		case "blit":
			blit++
		}
	}
	want := 0
	if (f.Sequence-1)%360 < 324 {
		want = 6
	}
	if !r.failed.Load() && (f.Sequence != r.checked+360 || !f.Supported || f.Duration <= 0 || f.Dropped != 0 ||
		f.Statistics.Supported || shadows != want || opaque != 1 || combine != 1 || blit != 1 ||
		f.StationaryProof == "" || f.StationaryProof == "reused" || f.OpaqueReplacementCount != 0 || f.OpaqueReplacementFrames != 0 ||
		r.depth != (f.OpaqueDepthFrames != 0) || r.depth && r.checked > 1 && f.OpaqueDepthFrames != r.lastDepth+1 ||
		!r.valid(f.SurfaceGI, f.Sequence)) {
		r.bad = f
		r.failed.Store(true)
	}
	r.lastDepth = f.OpaqueDepthFrames
}

// Only the two endpoints and the post-trial drain synchronize with the
// render thread. Neither arm performs a screenshot or GPU readback.
func (r *galleryRun) boundary(host *engine.Host, seq uint64) rendering.SurfaceGIStats {
	v, _ := host.RenderViews.Default()
	var s rendering.SurfaceGIStats
	var ok bool
	host.RunOnRenderThread(func(g *rendering.GPUDevice) {
		w, h := g.SceneRasterSize(v)
		m := g.MaterialTexelStats()
		s = v.SurfaceGIStats()
		if seq == 360 {
			r.baseline = s
			if Mode == "live" && (s.Faces != 276 || s.Sites != r.sites || int(s.SiteCount) != r.sites || s.Donors != 16380 ||
				s.SiteFailure != 0 || s.Fallback != "" || s.Skipped != 0 || s.CacheRejected != 0 || s.CacheDrawBytes != 0 ||
				s.Orders != 1 || s.Lights != 0 || s.UploadedBytes != 0 || min(s.CPUBytes, s.GPUBytes) <= 0) {
				return
			}
			if !g.StreamGPUTimings(r.retired) {
				return
			}
		} else {
			r.stop = seq
		}
		ok = w == 1280 && h == 720 && v.GeometryView() == rendering.GeometryOriginal && usePointShadows() &&
			m.Enabled == longTexels && m.Invalidations == 0 && m.Rejected == 0 && r.valid(s, seq)
	})
	if !ok {
		panic(fmt.Sprintf("invalid sustained boundary %d GI=%+v", seq, s))
	}
	return s
}

func (r *galleryRun) sample(t *sustainedTrial, host *engine.Host) {
	if r.ending {
		return
	}
	log := func(line string) {
		if t.mobile != nil {
			logging.ExtPlatformLogInfo("AFTERLIGHT_LONG " + line)
		} else {
			fmt.Fprintln(os.Stderr, "AFTERLIGHT_LONG "+line)
		}
	}
	i := t.tick - 361
	if i == 0 {
		r.first = host.Frame()
		r.watchRoute(host)
		s := r.boundary(host, 360)
		log(fmt.Sprintf("start %s checked=0 lit=0 dark=0 invalid=0 GI=%+v", r.identity, s))
		t.clock.Start()
	}
	at := t.clock.Elapsed()
	if host.Frame() != r.first+uint64(i) || host.Window.Width() != 1280 || host.Window.Height() != 720 {
		panic("resized or skipped sustained update")
	}
	g := host.Window.GpuInstance.PrimaryDevice().GPUTiming()
	var row [40]byte
	for j, value := range [...]uint64{host.Frame(), uint64(at), g.Sequence, uint64(g.Duration), uint64(g.Dropped)} {
		binary.LittleEndian.PutUint64(row[j*8:], value)
	}
	if m := t.mobile; m != nil {
		m.used += copy(m.buf[m.used:], row[:])
		if m.used == len(m.buf) {
			m.flush()
		}
	} else if _, err := t.out.Write(row[:]); err != nil {
		panic(err)
	}
	if !r.failed.Load() && (i == 0 || i%360 != 0 || at < t.duration) {
		return
	}
	r.ending = true
	var s rendering.SurfaceGIStats
	if !r.failed.Load() {
		s = r.boundary(host, uint64(i+360))
	}
	if t.mobile != nil {
		t.mobile.flush()
	} else {
		if err := t.out.Flush(); err != nil {
			panic(err)
		}
		if err := t.file.Close(); err != nil {
			panic(err)
		}
	}
	host.RunAfterFrames(12, func() {
		var stopped bool
		host.RunOnRenderThread(func(g *rendering.GPUDevice) { stopped = g.StreamGPUTimings(nil) })
		if !stopped || r.checked != uint64(i) || r.failed.Load() || r.lit != i/360*324 || r.dark != i/360*36 {
			f := &r.bad
			log(fmt.Sprintf("invalid id=%s first_failure=%d checked=%d expected=%d lit=%d dark=%d stationary=%s depth=%d dropped=%d passes=%+v GI=%+v", r.id, f.Sequence, r.checked, i, r.lit, r.dark, f.StationaryProof, f.OpaqueDepthFrames, f.Dropped, f.Passes[:f.Count], f.SurfaceGI))
		} else {
			if r.phases {
				for w, bins := range r.split {
					for k, b := range bins {
						log(fmt.Sprintf("phase %s %d %d %d %d %d %d %d %d", r.id, w, k,
							b.count, b.gpu, b.opaque, b.shadow, b.combine, b.blit))
					}
				}
			}
			log(fmt.Sprintf("done rows=%d ns=%d %s checked=%d lit=%d dark=%d invalid=0 GI=%+v", i+1, at/time.Nanosecond, r.identity, r.checked, r.lit, r.dark, s))
		}
		host.Close()
	})
}
