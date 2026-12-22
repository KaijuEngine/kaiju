package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

const (
	convergence = iota
	response
	replay
	scaling
)

var studyNames = []string{"Convergence", "Light switch", "Replay", "Scaling"}
var replayNames = []string{"Right view", "Left view", "Move lamp", "Close door", "Reopen door"}

const (
	warmup     = 128
	transition = 320
	shotFrames = 24
)

type studyConfig struct {
	speed, temporal, confidence, localized, guided, visibility, correction, recovery bool
	ranked, uniform                                                                  bool
	events, hold                                                                     bool
	pipeline                                                                         bool
	direct                                                                           bool
	selective                                                                        bool
	bounds                                                                           boundsMode
	predictive                                                                       bool
	kind, scene, rays, columns                                                       int
	adaptive                                                                         bool
	spatial                                                                          bool
	traversal                                                                        string
}
type probe struct {
	h   hit
	ref vec
}

type measurement struct {
	stages                                     [6]time.Duration
	directSamples                              int
	fallbacks                                  int
	predicted                                  int
	reused, merged                             int
	gathered, rejected                         int
	frame, phase, update                       int
	mae, brightness, progress                  scalar
	slots, visible, active, evictions, dropped int
	traced, lookups, misses, escapes, positive int
	bytes, scratch, faint                      int
	deviation, donorShare                      scalar
	elapsed, build, discovery                  time.Duration
}

type study struct {
	studyConfig
	s              *solution
	c              *surfaceCache
	hits           []hit
	points         []probe
	series         []measurement
	previous       []measurement
	previousConfig studyConfig
	target         scalar
	crossings      [2][3]int
	picked, mode   int
	paused         bool
}

func (o studyConfig) length() int {
	switch o.kind {
	case response:
		return warmup + 2*transition
	case replay:
		return shotFrames * len(replayNames)
	}
	return 96
}

func (o studyConfig) phase(frame int) (int, int) {
	switch o.kind {
	case response:
		if frame > warmup+transition {
			return 2, frame - warmup - transition
		}
		if frame > warmup {
			return 1, frame - warmup
		}
	case replay:
		return (frame - 1) / shotFrames, (frame-1)%shotFrames + 1
	}
	return 0, frame
}

func (o studyConfig) event(phase int) string {
	switch o.kind {
	case response:
		return []string{"Warmup", "Lamp off", "Lamp on"}[phase]
	case replay:
		return replayNames[phase]
	case scaling:
		return "Columns"
	}
	return scenes[o.scene]
}

func (o studyConfig) pose(phase int) (settings, camera) {
	opt := settings{size: .2, samples: 192, scene: o.scene}
	if o.kind == scaling {
		opt.scene = 1
		opt.columns = o.columns
	}
	if o.kind == replay {
		opt.scene = 0
		opt.closed = phase == 3
		if phase >= 2 {
			opt.step = 4
		}
		if phase == 1 || phase == 2 {
			return opt, preset(1)
		}
	}
	if opt.scene == 0 || opt.scene == 6 {
		return opt, preset(0)
	}
	return opt, preset(2)
}

func newStudy(o studyConfig) *study {
	if o.pipeline || o.hold || o.events || o.ranked || o.uniform || o.speed || o.temporal || o.confidence || o.localized || o.guided || o.visibility || o.correction || o.recovery {
		o.direct = true
	}
	if o.direct {
		o.selective = true
	}
	if o.selective {
		o.predictive = true
	}
	if o.predictive {
		o.spatial, o.adaptive = true, true
	}
	m := &study{studyConfig: o, hits: make([]hit, vw*vh), series: make([]measurement, 0, o.length())}
	m.next()
	return m
}

// Everything is indexed by update, independent of wall time or draw rate.
// Camera cuts retain history. Door changes rebuild just as in the live lab.
func (m *study) setPose(phase int) (build, discovery time.Duration) {
	o, cam := m.pose(phase)
	if m.s == nil || m.s.opts.closed != o.closed {
		m.s, m.c = newSurface(o, m.rays)
		m.c.bounds = m.bounds
		if m.spatial {
			m.c.initSpatial(m.s, m.traversal != "scalar")
			if m.recovery {
				m.c.enableRecovery(m.s)
			} else if m.correction {
				m.c.enableCorrection(m.s)
			} else if m.visibility {
				m.c.enableVisibility(m.s)
			} else if m.guided {
				m.c.enableGuided(m.s)
			} else if m.localized {
				m.c.enableLocalized(m.s)
			} else if m.confidence {
				m.c.enableConfidence(m.s)
			} else if m.temporal {
				m.c.enableTemporal(m.s)
			} else if m.speed {
				m.c.enableSpeed(m.s)
			} else if m.ranked {
				m.c.enableRanked(m.s)
			} else if m.uniform {
				m.c.enableUniform(m.s)
			} else if m.events {
				m.c.enableEvents(m.s)
			} else if m.hold {
				m.c.enableHold(m.s)
			} else if m.pipeline {
				m.c.enablePipeline(m.s)
			} else if m.direct {
				m.c.enableDirect(m.s)
			} else if m.selective {
				m.c.enableSelective(m.s)
			} else if m.predictive {
				m.c.enablePredictive(m.s)
			}
		} else {
			if m.adaptive {
				m.c.enableAdaptive()
			}
			if m.traversal == "packed" {
				start := time.Now()
				m.s.transport.accel.enableSIMD()
				m.s.buildTime += time.Since(start)
			}
		}
		monitor(m.s, m.c)
		build = m.s.buildTime
	}
	s, c := m.s, m.c
	s.opts = o
	s.light = o.emitter()
	if m.kind == response && phase == 1 {
		s.light.power = vec{}
	}
	s.transport.light = s.light
	s.camera = cam
	if m.kind == response && phase != 0 {
		return
	}
	start := time.Now()
	view := *s.transport
	view.camera = cam
	parallel(vh, func(y int) {
		for x := range vw {
			m.hits[y*vw+x] = view.pick((scalar(x)+.5)/vw, (scalar(y)+.5)/vh)
		}
	})
	c.discover(s, m.hits, false)
	discovery = time.Since(start)
	m.picked = s.patch(m.hits[(vh/3)*vw+vw*2/3])
	m.points = sampleReference(s.world)
	return
}

// Independent, deterministic continuous paths. These pixels are a fixed
// screen-space sample, not a sample selected according to cache residency.
func sampleReference(w *world) []probe {
	var points []probe
	for y := 8; y < vh; y += 32 {
		for x := 8; x < vw; x += 32 {
			h := w.pick(scalar(x)/vw, scalar(y)/vh)
			if h.face >= 0 {
				points = append(points, probe{h: h})
			}
		}
	}
	parallel(len(points), func(i int) {
		r := rng(uint32(i+1) * 2654435769)
		var sum vec
		for range 256 {
			path := w.path(points[i].h, &r)
			sum = sum.Add(path.sum(bounces, false).Subtract(path[0]))
		}
		points[i].ref = sum.Scale(1.0 / 256)
	})
	return points
}

func probeError(points []probe, dark bool, estimate func(hit) vec) (scalar, scalar) {
	var mae, light scalar
	for _, p := range points {
		v := estimate(p.h)
		light += luminance(v)
		if !dark {
			v = v.Subtract(p.ref)
		}
		for _, ch := range v {
			mae += matrix.Abs(ch)
		}
	}
	return mae / scalar(3*len(points)), light / scalar(len(points))
}

func (m *study) next() bool {
	if len(m.series) >= m.length() {
		return false
	}
	frame := len(m.series) + 1
	phase, step := m.phase(frame)
	r := measurement{frame: frame, phase: phase, update: step}
	if step == 1 {
		r.build, r.discovery = m.setPose(phase)
	}
	s, c := m.s, m.c
	// Picking a patch is observational only. Don't pin it for the solver.
	c.advance(s, -1)
	c.prepare(s, bounces, false, false)
	r.mae, r.brightness = probeError(m.points, m.kind == response && phase == 1, func(h hit) vec { return c.estimate(s, h) })
	if m.kind == response {
		if phase == 0 && step > warmup-16 {
			m.target += r.brightness / 16
		}
		if phase != 0 && m.target > 0 {
			r.progress = r.brightness / m.target
			if phase == 1 {
				r.progress = 1 - r.progress
			}
			for i, t := range []scalar{.5, .9, .99} {
				cross := &m.crossings[phase-1][i]
				if *cross == 0 && r.progress >= t {
					*cross = step
				}
			}
		}
	}
	d := c.diagnostics
	r.directSamples = d.directSamples
	r.slots, r.visible, r.active, r.evictions, r.dropped = s.count, len(c.visible), len(c.slots), c.evicted, c.dropped
	r.traced, r.lookups, r.misses, r.escapes, r.positive = c.traced, d.lookups, d.misses, d.escapes, d.positive
	r.bytes, r.scratch = cacheBytes(s, c), storage(d.tiles)+storage(d.samples)
	r.faint, r.deviation = d.faint, d.meanDeviation
	if d.total > 0 {
		r.donorShare = d.maxSent / d.total
	}
	r.elapsed = c.elapsed
	r.stages = c.stages
	r.gathered = c.sampledTiles()
	if c.predictive != nil {
		r.predicted = c.predictive.predicted
		r.fallbacks = c.predictive.fallbacks
	}
	if c.spatial != nil {
		r.reused, r.merged = c.spatial.reused, c.spatial.merged
	}
	if c.adaptive != nil {
		r.rejected = c.adaptive.rejected
	}
	m.series = append(m.series, r)
	if len(m.series) == m.length() {
		m.paused = true
	}
	return true
}
