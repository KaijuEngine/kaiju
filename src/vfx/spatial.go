package vfx

import (
	"slices"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// A plan resolves names and orders dependent emitters once. Normal layers
// retain their existing CPU/GPU paths and never reserve spatial buffers.
type attachment uint8

const (
	sourceAttachment attachment = iota
	targetAttachment
	namedAttachment
	layerAttachment
	particleAttachment
	endAttachment
)

type spatialPlan struct {
	kind             attachment
	index, aim       int
	local, transform bool
	needsHead        bool
	velocity, rate   matrix.Float
}

func validateSpatial(l Layer) error {
	if l.Space != "" && l.Space != "world" && l.Space != "local" {
		return localization.Errorf("space must be world or local")
	}
	if !(l.InheritVelocity >= 0 && l.InheritVelocity <= 1) {
		return localization.Errorf("inheritVelocity must be in [0,1]")
	}
	if !(l.RatePerUnit >= 0 && l.RatePerUnit <= MaxParticles) {
		return localization.Errorf("ratePerUnit must be in [0,%d]", MaxParticles)
	}
	if l.Aim != "" && (l.Appearance.Shape != "beam" || strings.TrimSpace(l.Aim) != l.Aim) {
		return localization.Errorf("aim requires a beam and a nonblank anchor name")
	}
	switch l.Attach {
	case "", "source", "target":
		return nil
	}
	prefix, name, _ := strings.Cut(l.Attach, ":")
	if name != "" && strings.TrimSpace(name) == name {
		switch prefix {
		case "anchor", "layer", "particle", "end":
			return nil
		}
	}
	return localization.Errorf("invalid attach %q, expected source, target, anchor:name, layer:name, particle:name or end:name", l.Attach)
}

// AnchorIndex resolves a named input at binding time. -1 indicates an unknown input.
func (p *Plan) AnchorIndex(name string) int { return slices.Index(p.anchors, name) }
func (p *Plan) AnchorCount() int            { return len(p.anchors) }
func (p *Plan) anchor(name string) int {
	if i := p.AnchorIndex(name); i >= 0 {
		return i
	}
	p.anchors = append(p.anchors, name)
	return len(p.anchors) - 1
}

// Always resolve dependencies before use, including forward references.
// Authoring indices remain unchanged for stats, rendering, solo and mute.
func (p *Plan) compileAttachments(layers []Layer) error {
	dependencies := false
	for i, l := range layers {
		if e := p.layers[i].events; e != nil && len(e.sources) != 0 {
			dependencies = true
		}
		if (l.Attach == "" || l.Attach == "source") && l.Aim == "" && l.Space != "local" && !l.InheritTransform && l.InheritVelocity == 0 && l.RatePerUnit == 0 {
			continue
		}
		p.spatialInputs = true
		a := &spatialPlan{aim: -1, local: l.Space == "local", transform: l.InheritTransform || l.Space == "local", rate: l.RatePerUnit, velocity: l.InheritVelocity}
		p.layers[i].spatial = a
		if l.Aim != "" {
			a.aim = p.anchor(l.Aim)
		}
		prefix, name, _ := strings.Cut(l.Attach, ":")
		switch prefix {
		case "target":
			a.kind = targetAttachment
		case "anchor":
			a.kind, a.index = namedAttachment, p.anchor(name)
		case "layer", "particle", "end":
			j := slices.IndexFunc(layers, func(other Layer) bool { return other.Name == name })
			if j < 0 {
				return localization.Errorf("vfx: layer %q references missing layer %q", l.Name, name)
			}
			a.kind, a.index = layerAttachment, j
			if prefix == "end" {
				if layers[j].Appearance.Shape != "beam" {
					return localization.Errorf("vfx: %q is not a beam", name)
				}
				a.kind = endAttachment
			} else if prefix == "particle" {
				if layers[j].Capacity != 1 {
					return localization.Errorf("vfx: particle attachment %q requires capacity 1", name)
				}
				a.kind = particleAttachment
			}
		}
	}
	if !p.spatialInputs && !dependencies {
		return nil
	}
	// Track the referenced emitter even before its first birth. A particle
	// reference needs an actual CPU head, never a GPU readback.
	for i := range p.layers {
		if a := p.layers[i].spatial; a != nil && (a.kind == particleAttachment || a.kind == endAttachment) {
			parent := &p.layers[a.index]
			if parent.spatial == nil {
				parent.spatial = &spatialPlan{aim: -1}
			}
			if a.kind == particleAttachment {
				parent.spatial.needsHead = true
			}
		}
	}
	var mark [maxLayers]uint8
	var visit func(int) error
	visit = func(i int) error {
		if mark[i] == 2 {
			return nil
		}
		if mark[i] == 1 {
			return localization.Errorf("vfx: event or attachment cycle at %q", layers[i].Name)
		}
		mark[i] = 1
		if e := p.layers[i].events; e != nil {
			for _, src := range e.sources {
				if err := visit(src); err != nil {
					return err
				}
			}
		}
		if a := p.layers[i].spatial; a != nil && a.kind >= layerAttachment {
			if err := visit(a.index); err != nil {
				return err
			}
		}
		mark[i] = 2
		p.order = append(p.order, i)
		return nil
	}
	for i := range layers {
		if err := visit(i); err != nil {
			return err
		}
	}
	// Already ordered event chains can use the ordinary contiguous tick
	// loop. Neither form of event routing needs an emitter pose by itself.
	if !p.spatialInputs && slices.IsSorted(p.order) {
		p.order = nil
	}
	return nil
}

type playbackPose struct {
	source   matrix.Mat4
	anchors  []matrix.Mat4
	bindings []*matrix.Transform
}

type spatialState struct {
	frame                 matrix.Mat4 // World basis, centered at the emitter including its offset.
	world                 []Sprite    // Local simulation only. Published heads always use world coordinates.
	previous, delta       matrix.Vec3
	initialized, missing  bool
	carry, first, spacing float64
	remaining             int
}

func (p *Plan) reserveSpatial(slots []slot) {
	if !p.spatialInputs {
		return
	}
	count, heads := 0, 0
	for i := range p.layers {
		if a := p.layers[i].spatial; a != nil {
			count++
			if a.local {
				heads += p.layers[i].capacity
			}
		}
	}
	poses := make([]playbackPose, len(slots))
	frames := make([]spatialState, len(slots)*count)
	anchors := make([]matrix.Mat4, len(slots)*len(p.anchors))
	bindings := make([]*matrix.Transform, len(anchors))
	world := make([]Sprite, len(slots)*heads)
	for i := range slots {
		s := &slots[i]
		s.pose = &poses[i]
		n := len(p.anchors)
		s.pose.anchors, anchors = anchors[:n:n], anchors[n:]
		s.pose.bindings, bindings = bindings[:n:n], bindings[n:]
		for j := range s.streams {
			l := &p.layers[j]
			if l.spatial == nil {
				continue
			}
			a := &frames[0]
			frames = frames[1:]
			s.streams[j].spatial = a
			if l.spatial.local {
				a.world, world = world[:0:l.capacity], world[l.capacity:]
			}
		}
	}
}

func validPose(m matrix.Mat4) bool {
	if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return false
	}
	for _, v := range m {
		if !finite(v) {
			return false
		}
	}
	return true
}

// SetAnchor places an external socket in world space. Unbound inputs use
// the source pose. A beam with an unbound aim keeps its authored endpoint.
func (h Player) SetAnchor(name string, pose matrix.Mat4) bool {
	return h.setAnchor(name, pose, nil)
}

func (h Player) setAnchor(name string, pose matrix.Mat4, binding *matrix.Transform) bool {
	if !h.Valid() || !validPose(pose) {
		return false
	}
	i := h.slot.pool.plan.AnchorIndex(name)
	if i < 0 {
		return false
	}
	h.slot.pose.bindings[i] = binding
	h.slot.pose.anchors[i] = pose
	h.refreshAttachments()
	return true
}

// BindAnchor borrows a transform until replaced, cleared or released. Resolve
// by name only at bind time, then sample world matrices on the owning thread.
func (h Player) BindAnchor(name string, transform *matrix.Transform) bool {
	return h.Valid() && transform != nil && h.setAnchor(name, transform.WorldMatrix(), transform)
}

func (h Player) ClearAnchor(name string) bool {
	if !h.Valid() {
		return false
	}
	i := h.slot.pool.plan.AnchorIndex(name)
	if i < 0 {
		return false
	}
	h.slot.pose.anchors[i] = matrix.Mat4{}
	h.slot.pose.bindings[i] = nil
	h.refreshAttachments()
	return true
}

// StepTransform supplies a world transform including parent or socket motion.
// Invalid transforms cannot poison a pooled player's simulation.
func (h Player) StepTransform(dt float64, source matrix.Mat4) {
	if !h.Valid() || !(dt > 0) || matrix.IsInf(dt, 0) || !validPose(source) {
		return
	}
	if h.slot.pose == nil {
		h.Step(dt, source.ExtractPosition())
		return
	}
	h.stepSpatial(dt, source)
}

func (h Player) stepSpatial(dt float64, source matrix.Mat4) {
	s := h.slot
	s.pose.source = source
	for i, t := range s.pose.bindings {
		if t != nil {
			if m := t.WorldMatrix(); validPose(m) {
				s.pose.anchors[i] = m
			}
		}
	}
	s.elapsed += min(dt, .25)
	steps := 0
	for s.elapsed >= Tick {
		steps++
		s.elapsed -= Tick
	}
	if steps == 0 {
		h.refreshAttachments()
		return
	}
	if s.inputsDirty {
		s.applyParameters()
	}
	for ; steps > 0; steps-- {
		for _, i := range s.pool.plan.order {
			st := &s.streams[i]
			l := st.plan
			if st.spatial == nil {
				st.tick(&s.pool.sim, l, source.ExtractPosition(), s.wind)
				continue
			}
			h.resolve(i, steps)
			a := st.spatial
			// The normal spawn and motion kernels add l.offset. Center them
			// on the resolved frame, or leave local coordinates untransformed.
			origin := a.frame.ExtractPosition().Subtract(l.offset)
			if l.spatial.local {
				origin = matrix.Vec3{}
			}
			st.tick(&s.pool.sim, l, origin, s.wind)
			// During catch-up only dependents and coiled beams consume
			// intermediate world positions. Project other layers once.
			if steps == 1 || l.spatial.needsHead || (st.strip != nil && st.strip.frames != nil) {
				a.publish(l, st.sprites)
			}
		}
		h.syncBeamFrames()
	}
}

// Refresh attachment points even when a paused preview retargets a beam.
// Do not consume travel or advance simulation time here.
func (h Player) refreshAttachments() {
	if h.slot.pose != nil {
		for _, i := range h.slot.pool.plan.order {
			st := &h.slot.streams[i]
			if st.spatial == nil {
				continue
			}
			h.resolve(i, 0)
			st.spatial.publish(st.plan, st.sprites)
		}
	}
	h.syncBeamFrames()
}

// EmitterFrame returns the resolved emission volume pose for the last step.
// Flat streams do not store poses, so supply the source position of that step.
func (h Player) EmitterFrame(i int, origin matrix.Vec3) (matrix.Mat4, bool) {
	if !h.Valid() || i < 0 || i >= len(h.slot.streams) {
		return matrix.Mat4{}, false
	}
	s := &h.slot.streams[i]
	if a := s.spatial; a != nil {
		return a.frame, a.initialized && !a.missing
	}
	frame := matrix.Mat4Identity()
	frame.SetTranslation(origin.Add(s.plan.offset))
	return frame, true
}

func (h Player) resolve(i, steps int) {
	s := h.slot
	l := s.streams[i].plan
	a, p := s.streams[i].spatial, l.spatial
	frame := s.pose.source
	missing := false
	external := p.kind <= namedAttachment
	switch p.kind {
	case namedAttachment:
		if m := s.pose.anchors[p.index]; m[15] != 0 {
			frame = m
		}
	case targetAttachment:
		if s.hasTarget {
			frame = matrix.Mat4Identity()
			frame.SetTranslation(s.target)
		}
	case layerAttachment, particleAttachment, endAttachment:
		parent := &s.streams[p.index]
		if parent.spatial == nil {
			// A layer origin needs no simulated particle data. Leave its
			// parent eligible for GPU execution.
			external = true
			frame = matrix.Mat4Identity()
			frame.SetTranslation(s.pose.source.ExtractPosition().Add(parent.plan.offset))
			break
		}
		frame = parent.spatial.frame
		missing = parent.spatial.missing
		if p.kind == particleAttachment {
			if heads := h.worldSprites(p.index); len(heads) > 0 {
				frame.SetTranslation(heads[0].Position)
			} else {
				missing = true
			}
		} else if p.kind == endAttachment {
			beam := parent.plan
			frame.SetTranslation(h.beamEnd(parent, beam))
			// The fallback endpoint already follows the interpolated parent.
			aim := beam.spatial.aim
			external = s.hasTarget || (aim >= 0 && s.pose.anchors[aim][15] != 0)
		}
	}
	center := frame.ExtractPosition().Add(l.offset)
	if p.transform {
		center = frame.TransformPoint(l.offset)
	} else {
		frame = matrix.Mat4Identity()
	}
	if missing && a.initialized {
		center = a.previous
	}
	if steps > 0 {
		a.delta = matrix.Vec3{}
		a.remaining = 0
		if a.initialized && !missing && !a.missing {
			// External inputs are sampled once per host frame. Spread their
			// movement across catch-up ticks. Parent particles already advanced.
			if steps > 1 && external {
				center = matrix.Vec3Lerp(a.previous, center, 1/matrix.Float(steps))
			}
			a.delta = center.Subtract(a.previous)
		}
		a.previous, a.initialized = center, true
		a.missing = missing
	}
	frame.SetTranslation(center)
	a.frame = frame
}

func (s *stream) distanceBirths(rate matrix.Float) int {
	a := s.spatial
	travel := float64(a.delta.Length()) * float64(rate)
	if travel <= 0 || matrix.IsInf(travel, 0) {
		return 0
	}
	a.first = (1 - a.carry) / travel
	a.spacing = 1 / travel
	total := a.carry + travel
	// Bound work even across a teleport. Only the accepted prefix spawns.
	n := int(min(total, float64(MaxParticles)))
	a.carry = total - matrix.Floor(total)
	if total > MaxParticles {
		s.dropped += uint64(min(matrix.Floor(total)-MaxParticles, float64(1<<62)))
	}
	a.remaining = n
	return n
}

// Only apply a direction's linear part. An affine transform may include
// nonuniform scale or reflection.
func direction(m *matrix.Mat4, v matrix.Vec3) matrix.Vec3 {
	return matrix.Vec3{
		m[0]*v[0] + m[4]*v[1] + m[8]*v[2],
		m[1]*v[0] + m[5]*v[1] + m[9]*v[2],
		m[2]*v[0] + m[6]*v[1] + m[10]*v[2],
	}
}

func (a *spatialState) place(l *layerPlan, births []Sprite) {
	p := l.spatial
	if (!p.transform || p.local) && p.velocity == 0 && a.remaining == 0 {
		return // Translation was already applied by the normal spawn kernel.
	}
	delta := a.delta
	if p.local && delta != (matrix.Vec3{}) && (a.remaining != 0 || p.velocity != 0) {
		inverse := a.frame
		inverse.Inverse()
		delta = direction(&inverse, delta)
		if !validVector(delta) {
			delta = matrix.Vec3{}
		}
	}
	velocity := delta.Scale(p.velocity * tickRate)
	center := a.frame.ExtractPosition()
	for i := range births {
		b := &births[i]
		if p.transform && !p.local {
			b.Position = center.Add(direction(&a.frame, b.Position.Subtract(center)))
			b.Velocity = direction(&a.frame, b.Velocity)
		}
		if a.remaining > 0 {
			b.Position.AddAssign(delta.Scale(matrix.Float(a.first - 1)))
			a.first += a.spacing
			a.remaining--
		}
		b.Velocity.AddAssign(velocity)
	}
}

// Keep SIMD simulation and compaction in local coordinates. Publish world
// sprites to culling, lights, strips and gameplay without mutating that state.
func (a *spatialState) publish(l *layerPlan, live []Sprite) {
	if a.world == nil {
		return
	}
	a.world = a.world[:len(live)]
	if len(live) == 0 {
		return
	}
	width, height := a.frame.Right().Length(), a.frame.Up().Length()
	center := a.frame.ExtractPosition()
	for i := range live {
		b := live[i]
		b.Position = center.Add(direction(&a.frame, b.Position.Subtract(l.offset)))
		b.Velocity = direction(&a.frame, b.Velocity)
		b.Width *= width
		b.Height *= height
		a.world[i] = b
	}
}
