package vfx

import (
	"math"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// A strip costs one simulated head and at most segments rendered quads.
// The compiled beam stores the radius and axial fraction of each interior
// point in a local orthonormal basis, shared across all players.
type stripPlan struct {
	segments int
	target   matrix.Vec3
	interior []matrix.Vec3
	initial  beamFrame
}

func (p *stripPlan) compile(a Appearance, capacity int) error {
	if a.Shape != "beam" && (a.Target != (matrix.Vec3{}) || a.Coil != 0 || a.Turns != 0) {
		return localization.Errorf("appearance.target, coil and turns require a beam")
	}
	if a.Shape != "beam" && a.Shape != "ribbon" {
		if a.Segments != 0 {
			return localization.Errorf("appearance.segments requires a beam or ribbon")
		}
		return nil
	}
	if a.Segments < 0 || a.Segments > 256 {
		return localization.Errorf("appearance.segments must be in [0,256]")
	}
	n := a.Segments
	if a.Shape == "beam" {
		if d := a.Target.LengthSquared(); !finite(d) || d == 0 {
			return localization.Errorf("appearance.target must be a finite nonzero beam offset")
		}
		if !finite(a.Coil) || a.Coil < 0 || !finite(a.Turns) || matrix.Abs(a.Turns) > 128 || (a.Coil > 0) != (a.Turns != 0) {
			return localization.Errorf("appearance.coil and turns need a positive radius and nonzero signed turns in [-128,128], or both zero")
		}
		if n == 0 {
			n = 1
			if a.Coil > 0 {
				n = min(256, max(4, int(matrix.Ceil(matrix.Abs(a.Turns)*16))))
			}
		}
		if a.Coil > 0 && n < 2 {
			return localization.Errorf("a coiled beam needs at least two segments")
		}
		p.target = a.Target
		if a.Coil > 0 {
			// Use the same seed frame across inspector edits, including when
			// recompiling a target that just crossed the vertical axis.
			p.initial = beamFrame{axis: matrix.Vec3Right(), radial: matrix.Vec3Backward()}
			p.initial.transport(a.Target)
		}
		p.interior = make([]matrix.Vec3, n-1)
		for j := range p.interior {
			u := matrix.Float(j+1) / matrix.Float(n)
			theta := 2 * math.Pi * a.Turns * u
			// Pin both ends to the axis, retaining a uniform middle.
			r := a.Coil * min(1, 8*u, 8*(1-u))
			p.interior[j] = matrix.Vec3{r * matrix.Cos(theta), r * matrix.Sin(theta), u}
		}
	} else if n == 0 {
		n = 16
	}
	if capacity > MaxParticles/n {
		return localization.Errorf("appearance.segments times capacity exceeds %d", MaxParticles)
	}
	p.segments = n
	return nil
}

// RenderCapacity is the maximum instance count after expanding strips.
func (p *Plan) RenderCapacity() int { return p.renderCapacity }

type stripState struct {
	origin  matrix.Vec3
	quads   []Sprite
	history []matrix.Vec3
	frames  []beamFrame
	free    []int32
	next    int32
}

// Reserve one set of contiguous arrays for the whole pool. Ordinary layers
// only pay for a nil pointer in the stream, regardless of player count.
type stripStorage struct {
	states  []stripState
	quads   []Sprite
	history []matrix.Vec3
	frames  []beamFrame
	free    []int32
}

func (p *Plan) reserveStrips(count int, gpu []*GPUPlan) stripStorage {
	var strips, quads, points, heads, coils int
	for i := range p.layers {
		l := &p.layers[i]
		if l.strip.segments != 0 && (gpu == nil || gpu[i] == nil) {
			strips++
			quads += l.capacity * l.strip.segments
			if int(l.shape)&15 == ribbonShape {
				points += l.capacity * l.strip.segments
				heads += l.capacity
			} else if l.strip.initial.axis != (matrix.Vec3{}) {
				coils += l.capacity
			}
		}
	}
	return stripStorage{
		states:  make([]stripState, count*strips),
		quads:   make([]Sprite, count*quads),
		history: make([]matrix.Vec3, count*points),
		frames:  make([]beamFrame, count*coils),
		free:    make([]int32, count*(heads+coils)),
	}
}

func (r *stripStorage) bind(l *layerPlan) *stripState {
	if l.strip.segments == 0 {
		return nil
	}
	n := l.strip.segments * l.capacity
	s := &r.states[0]
	r.states = r.states[1:]
	s.quads, r.quads = r.quads[:0:n], r.quads[n:]
	if int(l.shape)&15 == ribbonShape {
		s.history, r.history = r.history[:n:n], r.history[n:]
	} else if l.strip.initial.axis != (matrix.Vec3{}) {
		s.frames, r.frames = r.frames[:l.capacity:l.capacity], r.frames[l.capacity:]
	}
	if s.history != nil || s.frames != nil {
		s.free, r.free = r.free[:0:l.capacity], r.free[l.capacity:]
	}
	return s
}

func (s *stripState) reset() {
	s.origin = matrix.Vec3{}
	s.quads, s.free = s.quads[:0], s.free[:0]
	s.next = 0
}

// Strip heads don't use Spin. Reuse this otherwise unused lane for the
// stable history slot, which survives SIMD swaps and tile compaction.
// MaxParticles fits exactly in matrix.Float, including float32 builds.
func (p *stripState) assignHistory(births []Sprite, initial beamFrame) {
	for i := range births {
		if n := len(p.free); n > 0 {
			births[i].Spin = matrix.Float(p.free[n-1])
			p.free = p.free[:n-1]
		} else {
			births[i].Spin = matrix.Float(p.next)
			p.next++
		}
		if p.frames != nil {
			p.frames[int(births[i].Spin)] = initial
		}
	}
}

// Sample once per simulation tick, even when a preview seeks many ticks
// without rendering. Save the old world position before moving the source.
func (s *stream) advanceStrip(n int, origin matrix.Vec3) {
	p := s.strip
	move := origin.Subtract(p.origin)
	p.origin = origin
	if p.free == nil && move == (matrix.Vec3{}) {
		return
	}
	for i := range s.sprites {
		b := &s.sprites[i]
		if p.free != nil {
			lt := s.life[i]
			age := uint32(s.tickIndex) - lt.born
			if matrix.Float(age) >= lt.duration {
				// Same retirement test as simulation.updateScalar and SSE2.
				n := len(p.free)
				p.free = p.free[:n+1]
				p.free[n] = int32(b.Spin)
				continue
			}
			if p.history != nil {
				p.history[int(b.Spin)*n+int(age-1)%n] = b.Position
			}
		}
		b.Position.AddAssign(move)
	}
}

func (h Player) beamEnd(s *stream, l *layerPlan) matrix.Vec3 {
	if h.slot.hasTarget {
		return h.slot.target
	}
	if a := s.spatial; a != nil {
		if i := l.spatial.aim; i >= 0 {
			if m := h.slot.pose.anchors[i]; m[15] != 0 {
				return m.ExtractPosition()
			}
		}
		return a.frame.TransformPoint(l.strip.target)
	}
	return s.strip.origin.Add(l.offset).Add(l.strip.target)
}

// Each live helix carries its own untwisted basis across ticks, even when
// seeking without a draw. Repeated render captures do not advance the frame.
type beamFrame struct {
	axis, radial matrix.Vec3
}

func (f *beamFrame) transport(d matrix.Vec3) {
	n := d.Length()
	if n <= 0 || !finite(n) {
		return // coincident endpoints leave the last usable frame intact
	}
	axis := d.Shrink(n)
	if axis == f.axis {
		return
	}
	// Parallel transport along the shortest arc. For a reversal there is
	// no unique shortest rotation, so keep the old radial as the pivot.
	x := f.radial
	if denom := 1 + f.axis.Dot(axis); denom > 1e-4 {
		x = x.Subtract(f.axis.Add(axis).Scale(x.Dot(axis) / denom))
	}
	// Project out roundoff before using this frame for the next step.
	f.radial = x.Subtract(axis.Scale(x.Dot(axis))).Normal()
	f.axis = axis
}

func (h Player) syncBeamFrames() {
	if !h.slot.pool.hasCoils {
		return
	}
	for i := range h.slot.streams {
		s := &h.slot.streams[i]
		if s.strip == nil || s.strip.frames == nil {
			continue
		}
		end := h.beamEnd(s, s.plan)
		heads := h.worldSprites(i)
		for j := range heads {
			b := &heads[j]
			s.strip.frames[int(b.Spin)].transport(end.Subtract(b.Position))
		}
	}
}

// SetTarget overrides all authored beam endpoints in world space. Restart
// preserves this parameter. A new lease always starts with authored targets.
func (h Player) SetTarget(world matrix.Vec3) bool {
	if !h.Valid() || !validVector(world) {
		return false
	}
	h.slot.target, h.slot.hasTarget = world, true
	h.refreshAttachments()
	return true
}

// ClearTarget restores each beam's endpoint relative to its emitter.
func (h Player) ClearTarget() {
	if h.Valid() {
		h.slot.hasTarget = false
		h.refreshAttachments()
	}
}

// RenderSprites borrows the packed draw stream. Strips expand on demand
// into reserved memory, leaving the logical particles in Sprites untouched.
func (h Player) RenderSprites(layer int) []Sprite {
	if !h.Valid() {
		return nil
	}
	s := &h.slot.streams[layer]
	p := s.strip
	heads := h.worldSprites(layer)
	if p == nil {
		return heads
	}
	l := s.plan
	p.quads = p.quads[:0]
	if p.history != nil {
		for i := range heads {
			age := uint32(s.tickIndex-1) - s.life[i].born
			p.ribbon(&heads[i], int(age), l.strip.segments, s.spatial, l.offset)
		}
	} else {
		end := h.beamEnd(s, l)
		for i := range heads {
			p.beam(&heads[i], &l.strip, end)
		}
	}
	return p.quads
}

func (s *stripState) ribbon(b *Sprite, age, n int, a *spatialState, offset matrix.Vec3) {
	base := int(b.Spin) * n
	prev := b.Position
	count := min(n, age)
	for j := range count {
		point := s.history[base+(age-1-j)%n]
		if a != nil && a.world != nil {
			point = a.frame.TransformPoint(point.Subtract(offset))
		}
		s.segment(b, prev, point, matrix.Float(j)/matrix.Float(count), matrix.Float(j+1)/matrix.Float(count))
		prev = point
	}
}

func (s *stripState) beam(b *Sprite, p *stripPlan, end matrix.Vec3) {
	prev := b.Position
	var u matrix.Float
	if len(p.interior) != 0 {
		d := end.Subtract(prev)
		if length := d.LengthSquared(); length <= 0 || !finite(length) {
			return
		}
		var radial, tangent matrix.Vec3
		if s.frames != nil {
			f := &s.frames[int(b.Spin)]
			angle := (b.Phase + b.Age) * 2 * math.Pi
			radial = f.radial.Scale(matrix.Cos(angle)).Add(f.axis.Cross(f.radial).Scale(matrix.Sin(angle)))
			tangent = f.axis.Cross(radial)
		}
		for _, q := range p.interior {
			point := b.Position.Add(d.Scale(q[2])).Add(radial.Scale(q[0])).Add(tangent.Scale(q[1]))
			s.segment(b, prev, point, u, q[2])
			prev, u = point, q[2]
		}
	}
	s.segment(b, prev, end, u, 1)
}

// See vfx.vert. Phase and Spin carry the continuous longitudinal UV interval.
// Height includes the small overlap at joins so culling remains conservative.
func (s *stripState) segment(b *Sprite, from, to matrix.Vec3, u, v matrix.Float) {
	d := to.Subtract(from)
	length := d.Length()
	if length <= 0 || !finite(length) {
		return
	}
	n := len(s.quads)
	s.quads = s.quads[:n+1]
	s.quads[n] = Sprite{
		Position: from.Add(d.Scale(.5)), Velocity: d, Phase: u, Spin: v,
		Width: b.Width, Height: length + min(b.Width, length*.25),
		Color: b.Color, Age: b.Age, Shape: b.Shape,
	}
}
