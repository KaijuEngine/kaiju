package vfx

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Emission schedules a layer's continuous rate and bursts. Times are in
// seconds, rounded to the nearest tick. The first cycle starts at the named
// effect marker (zero if At is empty) plus Delay. Neither repeats on loop.
// A zero duration runs indefinitely. Path points and triangle vertices are
// relative to the emitter plus its offset. Other shapes use the layer radius.
type Emission struct {
	At       string        `json:"at,omitempty"`
	Delay    matrix.Float  `json:"delay,omitempty"`
	Duration matrix.Float  `json:"duration,omitempty"`
	Loop     bool          `json:"loop,omitempty"`
	Bursts   []Burst       `json:"bursts,omitempty"`
	Shape    string        `json:"shape,omitempty"`
	Path     []matrix.Vec3 `json:"path,omitempty"`
	// Surface vertices in triples. Winding determines the direction of
	// NormalSpeed, which also works on the outward faces of a box.
	Triangles   []matrix.Vec3 `json:"triangles,omitempty"`
	NormalSpeed matrix.Float  `json:"normalSpeed,omitempty"`
}

// Burst emits Count extra particles at the named marker plus Time, both
// relative to each cycle start. An empty At uses the start of the cycle.
type Burst struct {
	At    string       `json:"at,omitempty"`
	Time  matrix.Float `json:"time"`
	Count int          `json:"count"`
}

type spawnShape uint8

const (
	spawnDisk spawnShape = iota
	spawnRing
	spawnSphere
	spawnBall
	spawnPath
	spawnSurface
	spawnBox
)

const MaxPathPoints = 128

type pathSegment struct {
	start, delta matrix.Vec3
	first, end   float64
}

type emissionPlan struct {
	delay, duration uint64
	loop            bool
	shape           spawnShape
	bursts          []burstPlan
	path            []pathSegment
	surface         []surfaceFace
	normalSpeed     matrix.Float
}

type burstPlan struct {
	tick  uint64
	count int
}

const (
	maxMarkers = 128
	maxBursts  = 4096
)

func validateMarkers(markers map[string]matrix.Float) error {
	if len(markers) > maxMarkers {
		return localization.Errorf("markers exceeds %d entries", maxMarkers)
	}
	for _, name := range slices.Sorted(maps.Keys(markers)) {
		if strings.TrimSpace(name) == "" {
			return localization.Errorf("markers[%q] needs a nonblank name", name)
		}
		if at := markers[name]; !(at >= 0 && at <= 3600) {
			return localization.Errorf("markers[%q] must be in [0,3600]", name)
		}
	}
	return nil
}

// Add in seconds before quantizing, so a marker and an offset smaller
// than half a tick can together advance the schedule by a full tick.
func resolveTime(markers map[string]matrix.Float, at, field string, offset matrix.Float) (matrix.Float, error) {
	if !(offset >= 0 && offset <= 3600) {
		return 0, localization.Errorf("%s must be in [0,3600]", field)
	}
	if at == "" {
		return offset, nil
	}
	base, ok := markers[at]
	if !ok {
		return 0, localization.Errorf("at references unknown marker %q", at)
	}
	if base+offset > 3600 {
		return 0, localization.Errorf("%s plus marker %q exceeds 3600 seconds", field, at)
	}
	return base + offset, nil
}

func compileEmission(l Layer, markers map[string]matrix.Float) (emissionPlan, error) {
	e := l.Emission
	var p emissionPlan
	if !(l.Rate >= 0 && l.Rate <= MaxParticles) || (l.Rate == 0 && l.RatePerUnit == 0 && len(e.Bursts) == 0 && len(l.Events) == 0) {
		return p, localization.Errorf("rate must be in [0,%d] and zero requires emission.bursts, ratePerUnit or events", MaxParticles)
	}
	delay, err := resolveTime(markers, e.At, "delay", e.Delay)
	if err != nil {
		return p, localization.Errorf("emission.%w", err)
	}
	if !(e.Duration >= 0 && e.Duration <= 3600) {
		return p, localization.Errorf("emission.duration must be in [0,3600]")
	}
	if e.Loop && e.Duration == 0 {
		return p, localization.Errorf("emission.loop requires a positive duration")
	}
	p.delay = uint64(matrix.Round(delay * tickRate))
	if e.Duration > 0 {
		p.duration = max(1, uint64(matrix.Round(e.Duration*tickRate)))
	}
	p.loop = e.Loop
	if len(e.Path) != 0 && e.Shape != "path" {
		return p, localization.Errorf("emission.path requires the path shape")
	}
	if len(e.Triangles) != 0 && e.Shape != "surface" {
		return p, localization.Errorf("emission.triangles requires the surface shape")
	}
	if e.NormalSpeed != 0 {
		if !finite(e.NormalSpeed) || (e.Shape != "surface" && e.Shape != "box") {
			return p, localization.Errorf("emission.normalSpeed requires a finite speed and the surface or box shape")
		}
		p.normalSpeed = e.NormalSpeed
	}
	switch e.Shape {
	case "", "disk":
		p.shape = spawnDisk
	case "ring":
		p.shape = spawnRing
	case "sphere":
		p.shape = spawnSphere
	case "ball":
		p.shape = spawnBall
	case "box":
		if !(l.Radius > 0) {
			return p, localization.Errorf("box emission requires a positive radius (half extent)")
		}
		p.shape = spawnBox
	case "surface":
		p.shape = spawnSurface
		p.surface, err = compileSurface(e.Triangles)
		if err != nil {
			return p, localization.Errorf("emission.triangles: %w", err)
		}
	case "path":
		if len(e.Path) < 2 || len(e.Path) > MaxPathPoints {
			return p, localization.Errorf("emission.path requires 2..%d points", MaxPathPoints)
		}
		p.shape = spawnPath
		p.path = make([]pathSegment, len(e.Path)-1)
		var length float64
		for i := range p.path {
			d := e.Path[i+1].Subtract(e.Path[i])
			span := d.Length()
			if !finite(span) || span <= 0 || length+float64(span) == length {
				return p, localization.Errorf("emission.path segment %d needs a finite positive length", i)
			}
			p.path[i] = pathSegment{e.Path[i], d, length, length + float64(span)}
			length += float64(span)
		}
	default:
		return p, localization.Errorf("unknown emission.shape %q", e.Shape)
	}

	// Keep the plan sparse, even for multi-minute pauses between bursts.
	if len(e.Bursts) > maxBursts {
		return p, localization.Errorf("emission.bursts exceeds %d entries", maxBursts)
	}
	p.bursts = make([]burstPlan, len(e.Bursts))
	for i, b := range e.Bursts {
		time, err := resolveTime(markers, b.At, "time", b.Time)
		if err != nil {
			return p, localization.Errorf("emission.bursts[%d].%w", i, err)
		}
		if b.Count < 1 || b.Count > MaxParticles {
			return p, localization.Errorf("emission.bursts[%d].count must be in [1,%d]", i, MaxParticles)
		}
		tick := uint64(matrix.Round(time * tickRate))
		if p.duration != 0 && (time >= e.Duration || tick >= p.duration) {
			return p, localization.Errorf("emission.bursts[%d] must fall before emission.duration at %d Hz", i, tickRate)
		}
		p.bursts[i] = burstPlan{tick, b.Count}
	}
	slices.SortFunc(p.bursts, func(a, b burstPlan) int { return cmp.Compare(a.tick, b.tick) })
	// Fold simultaneous bursts so each tick examines at most one entry.
	merged := p.bursts[:0]
	for _, b := range p.bursts {
		if n := len(merged); n > 0 && merged[n-1].tick == b.tick {
			merged[n-1].count += b.count
			if merged[n-1].count > MaxParticles {
				return p, localization.Errorf("emission.bursts exceed %d particles on tick %d", MaxParticles, b.tick)
			}
		} else {
			merged = append(merged, b)
		}
	}
	p.bursts = merged
	return p, nil
}

func (s *stream) births(l *layerPlan) int {
	p := &l.emission
	tick := s.tickIndex
	s.tickIndex++
	if s.stopped || tick < p.delay {
		return 0
	}
	tick -= p.delay
	if p.loop && tick >= p.duration {
		// Preserve fractional births across cycles, even at very low rates.
		tick %= p.duration
		if tick == 0 {
			s.burstIndex = 0
		}
	}
	s.carry += l.rate
	due := int(s.carry / tickRate)
	s.carry -= float64(due * tickRate)
	if i := s.burstIndex; i < len(p.bursts) && p.bursts[i].tick == tick {
		due += p.bursts[i].count
		s.burstIndex++
	}
	distance := l.spatial != nil && l.spatial.rate > 0
	// A multiplier of zero can silence an otherwise continuous source
	// temporarily. Only an authored burst-only layer drains after its last burst.
	if !p.loop && (tick+1 == p.duration || (l.peakRate() == 0 && !distance && s.burstIndex == len(p.bursts))) {
		s.stopped = true
	}
	if s.spatial != nil {
		if s.spatial.missing {
			return 0
		}
		if distance {
			due += s.distanceBirths(l.spatial.rate)
		}
	}
	return due
}

func (s *stream) spawnPositionAndNormal(l *layerPlan, origin matrix.Vec3) (matrix.Vec3, matrix.Vec3) {
	pos := origin.Add(l.offset)
	if l.emission.surface != nil {
		point, normal := s.sampleSurface(l.emission.surface)
		return pos.Add(point), normal
	}
	if l.emission.shape == spawnBox {
		point, normal := s.sampleBox(l.radius)
		return pos.Add(point), normal
	}
	if path := l.emission.path; path != nil {
		// Arc-length sampling keeps the density independent of the number
		// of waypoints. The cumulative lengths are shared by all leases.
		d := float64(s.random()) * path[len(path)-1].end
		lo, hi := 0, len(path)-1
		for lo < hi {
			mid := (lo + hi) / 2
			if path[mid].end < d {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		seg := &path[lo]
		t := matrix.Float((d - seg.first) / (seg.end - seg.first))
		return pos.Add(seg.start.Add(seg.delta.Scale(t))), matrix.Vec3{}
	}
	r := l.radius
	if r == 0 {
		return pos, matrix.Vec3{}
	}
	angle := s.random() * matrix.Float(6.283185307179586)
	switch l.emission.shape {
	case spawnDisk:
		r *= matrix.Sqrt(s.random())
	case spawnSphere, spawnBall:
		if l.emission.shape == spawnBall {
			r *= matrix.Pow(s.random(), 1.0/3.0)
		}
		// Uniform height on the unit sphere avoids bunching at the poles.
		y := 2*s.random() - 1
		pos[1] += r * y
		r *= matrix.Sqrt(1 - y*y)
	}
	pos[0] += matrix.Cos(angle) * r
	pos[2] += matrix.Sin(angle) * r
	return pos, matrix.Vec3{}
}
