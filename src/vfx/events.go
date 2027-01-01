package vfx

import (
	"slices"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Event is an incoming birth rule on a receiving layer. Source names a
// particle layer, except for trigger rules which listen for Name instead.
// Threshold is either normalized age or distance between successive births.
type Event struct {
	On              string       `json:"on"`
	Source          string       `json:"source,omitempty"`
	Name            string       `json:"name,omitempty"`
	Count           int          `json:"count"`
	InheritVelocity matrix.Float `json:"inheritVelocity,omitempty"`
	Threshold       matrix.Float `json:"threshold,omitempty"`
}

const maxEventRules = 16

func validateEvents(l Layer) error {
	if err := l.Collision.validate(); err != nil {
		return err
	}
	if l.Collision.Shape != "" && (l.Space == "local" || l.Appearance.Shape == "beam" || l.Appearance.Shape == "ribbon") {
		return localization.Errorf("collision requires world-space particles without strips")
	}
	if l.EventBudget < 0 || l.EventBudget > l.Capacity || (l.EventBudget != 0 && len(l.Events) == 0) {
		return localization.Errorf("eventBudget requires events and must be in [0,capacity]")
	}
	if len(l.Events) > maxEventRules {
		return localization.Errorf("at most %d events per layer", maxEventRules)
	}
	if len(l.Events) > 0 && (l.Space == "local" || (l.Attach != "" && l.Attach != "source") || l.InheritTransform || l.InheritVelocity != 0 || l.RatePerUnit != 0) {
		return localization.Errorf("event receivers require world space, source attachment and no emitter inheritance or ratePerUnit")
	}
	for i, e := range l.Events {
		if e.Count < 1 || e.Count > MaxParticles {
			return localization.Errorf("events[%d].count must be in [1,%d]", i, MaxParticles)
		}
		if !(e.InheritVelocity >= 0 && e.InheritVelocity <= 1) {
			return localization.Errorf("events[%d].inheritVelocity must be in [0,1]", i)
		}
		if e.On == "trigger" {
			if strings.TrimSpace(e.Name) == "" || e.Source != "" || e.InheritVelocity != 0 {
				return localization.Errorf("events[%d] trigger requires a name and no source or inherited velocity", i)
			}
		} else if strings.TrimSpace(e.Source) == "" || e.Name != "" {
			return localization.Errorf("events[%d] requires a source layer and no trigger name", i)
		}
		switch e.On {
		case "birth", "death", "collision", "trigger":
			if e.Threshold != 0 {
				return localization.Errorf("events[%d].threshold requires threshold or distance", i)
			}
		case "threshold":
			if !(e.Threshold > 0 && e.Threshold < 1) {
				return localization.Errorf("events[%d].threshold must be strictly between 0 and 1", i)
			}
		case "distance":
			if !finite(e.Threshold) || e.Threshold <= 0 {
				return localization.Errorf("events[%d].threshold must be positive distance", i)
			}
		default:
			return localization.Errorf("events[%d] unknown event %q", i, e.On)
		}
	}
	return nil
}

type route struct {
	dest, count        int
	inherit, threshold matrix.Float
}

type eventPlan struct {
	graph                                        *gpuEventPlan
	trigger                                      bool
	collider                                     Collision
	sources                                      []int
	budget                                       int
	birth, death, collision, distance, threshold []route
}

// Bounces and slides preserve the host's exact birth and lifetime counts.
// Keep kills, callbacks and connected graphs on the CPU so gameplay never
// depends on visibility or on a delayed readback from a render view.
func (e *eventPlan) gpuCollider() bool {
	c := &e.collider
	return c.Shape != "" && c.Shape != "scene" && (c.Response == "bounce" || c.Response == "slide") &&
		!e.trigger && e.budget == 0 && len(e.birth)+len(e.death)+len(e.distance)+len(e.collision)+len(e.threshold) == 0
}

func (l *layerPlan) eventPlan() *eventPlan {
	if l.events == nil {
		l.events = &eventPlan{}
	}
	return l.events
}

// Resolve names once. Attachments and incoming particle events share a
// topological order, so every source finishes before its children integrate.
func (p *Plan) compileEvents(layers []Layer) error {
	for i, l := range layers {
		if l.Collision.Shape != "" {
			p.layers[i].eventPlan().collider = l.Collision
		}
		if len(l.Events) == 0 {
			continue
		}
		dst := p.layers[i].eventPlan()
		dst.budget = l.EventBudget
		if dst.budget == 0 {
			dst.budget = min(l.Capacity, 4096)
		}
		for k, e := range l.Events {
			r := route{i, e.Count, e.InheritVelocity, e.Threshold}
			if e.On == "trigger" {
				dst.trigger = true
				if p.triggers == nil {
					p.triggers = make(map[string][]route)
				}
				p.triggers[e.Name] = append(p.triggers[e.Name], r)
				continue
			}
			j := slices.IndexFunc(layers, func(src Layer) bool { return src.Name == e.Source })
			if j < 0 {
				return localization.Errorf("vfx: %q events[%d] missing source layer %q", l.Name, k, e.Source)
			}
			if layers[j].Space == "local" || p.layers[j].strip.segments != 0 {
				return localization.Errorf("vfx: %q events[%d] needs a world-space source without strips", l.Name, k)
			}
			dst.sources = append(dst.sources, j)
			src := p.layers[j].eventPlan()
			switch e.On {
			case "birth":
				src.birth = append(src.birth, r)
			case "death":
				src.death = append(src.death, r)
			case "collision":
				if layers[j].Collision.Shape == "" {
					return localization.Errorf("vfx: %q events[%d] needs collision on %q", l.Name, k, e.Source)
				}
				src.collision = append(src.collision, r)
			case "distance":
				src.distance = append(src.distance, r)
			case "threshold":
				src.threshold = append(src.threshold, r)
			}
		}
	}
	return nil
}

// Each entry consumes exactly one secondary birth. Memory and work are
// bounded even when a single contact requests millions of children.
type eventBirth struct{ position, velocity matrix.Vec3 }
type eventState struct {
	owner     *slot
	trace     []GPUTick // Per-birth-tick ancestry for analytical descendants.
	pending   []eventBirth
	triggered int
	travel    []float64
}

func (p *Plan) reserveEvents(slots []slot) {
	var states, births, distances int
	for i := range p.layers {
		l := &p.layers[i]
		if e := l.events; e != nil {
			states++
			if slots[0].streams[i].gpu == nil {
				births += e.budget
			}
			if len(e.distance) != 0 {
				distances += l.capacity
			}
		}
	}
	if states == 0 {
		return
	}
	pool := make([]eventState, states*len(slots))
	queue := make([]eventBirth, births*len(slots))
	travel := make([]float64, distances*len(slots))
	for i := range slots {
		s := &slots[i]
		for j := range s.streams {
			l := &p.layers[j]
			if l.events == nil {
				continue
			}
			e := &pool[0]
			pool = pool[1:]
			s.streams[j].events = e
			e.owner = s
			if g := s.streams[j].gpu; g != nil {
				if graph := l.events.graph; graph != nil {
					e.trace = make([]GPUTick, graph.trace)
				}
				if g.Plan.Event {
					g.Parent = &GPUEvent{owner: s, graph: l.events.graph}
				}
				continue
			}
			n := l.events.budget
			e.pending, queue = queue[:0:n], queue[n:]
			if len(l.events.distance) != 0 {
				e.travel, travel = travel[:l.capacity:l.capacity], travel[l.capacity:]
			}
		}
	}
}

func (e *eventState) reset() {
	e.pending = e.pending[:0]
	e.triggered = 0
}

func (p *Plan) HasTrigger(name string) bool { return len(p.triggers[name]) != 0 }

// UsesDepthCollision reports whether a layer targets rendered surfaces.
func (p *Plan) UsesDepthCollision(layer int) bool {
	if layer < 0 || layer >= len(p.layers) {
		return false
	}
	e := p.layers[layer].events
	return e != nil && e.collider.Shape == "depth"
}

// UsesSceneCollision reports whether CPU playback needs an external scene query.
func (p *Plan) UsesSceneCollision() bool {
	for i := range p.layers {
		if e := p.layers[i].events; e != nil && (e.collider.Shape == "scene" || e.collider.Shape == "depth") {
			return true
		}
	}
	return false
}

// Trigger queues a named burst at the source position of the next fixed
// tick. A recognized trigger returns true even if its layer budget is full.
func (h Player) Trigger(name string) bool {
	if !h.Valid() || h.slot.stopEvents {
		return false
	}
	routes := h.slot.pool.plan.triggers[name]
	for _, r := range routes {
		dst := &h.slot.streams[r.dest]
		e := dst.events
		n := min(r.count, dst.plan.events.budget-e.triggered)
		e.triggered += n
		dst.dropped += uint64(r.count - n)
	}
	return len(routes) != 0
}

// SetCollisionQuery binds a synchronous world-space cast to this lease.
// Restart preserves the binding. Release discards it. Pass nil to unbind.
func (h Player) SetCollisionQuery(query CollisionQuery) bool {
	if !h.Valid() {
		return false
	}
	h.slot.query = query
	return true
}

func (s *stream) enqueue(r route, position, velocity matrix.Vec3) {
	e := s.events
	n := min(r.count, cap(e.pending)-len(e.pending)-e.triggered)
	s.dropped += uint64(r.count - n)
	b := eventBirth{position, velocity.Scale(r.inherit)}
	for range n {
		e.pending = append(e.pending, b)
	}
}

func (e *eventState) send(routes []route, position, velocity matrix.Vec3) {
	if e.owner.stopEvents {
		return
	}
	for _, r := range routes {
		e.owner.streams[r.dest].enqueue(r, position, velocity)
	}
}

// A particle may cross many intervals during one tick. Interpolate the
// exact positions, stopping work as soon as the receiving queue is full.
func (e *eventState) emitDistance(routes []route, i int, from, to, velocity matrix.Vec3) {
	d := float64(to.Subtract(from).Length())
	if !(d > 0) || matrix.IsInf(d, 0) {
		return
	}
	start := e.travel[i]
	e.travel[i] += d
	for _, r := range routes {
		spacing := float64(r.threshold)
		before := matrix.Floor(start / spacing)
		count := matrix.Floor(e.travel[i]/spacing) - before
		dst := &e.owner.streams[r.dest]
		for count > 0 {
			q := dst.events
			if len(q.pending)+q.triggered == cap(q.pending) {
				dst.dropped += uint64(min(count*float64(r.count), float64(1<<62)))
				break
			}
			before++
			t := matrix.Float((before*spacing - start) / d)
			dst.enqueue(r, matrix.Vec3Lerp(from, to, t), velocity)
			count--
		}
	}
}

// Sources with per-particle callbacks run in deterministic slot order on
// the caller. Pure receivers and birth-only sources still use SIMD/worker
// compaction. Streams unrelated to events never enter this path.
func (s *stream) tickEvents(sim *simulation, l *layerPlan, origin, wind matrix.Vec3) {
	if s.gpu != nil {
		if s.gpu.Plan.Collision.Shape != "" {
			s.tickGPU(l, origin, wind)
			return
		}
		s.tickGPUEvents(l, origin, wind)
		return
	}
	e, p := s.events, l.events
	if s.stopped && len(s.life) == 0 && e.triggered == 0 && len(e.pending) == 0 {
		// Later events must sample motion at the effect's current time.
		s.tickIndex++
		return
	}
	if s.strip != nil {
		s.advanceStrip(l.strip.segments, origin)
	}
	var n int
	if p.collider.Shape != "" || len(p.death)+len(p.distance)+len(p.threshold) > 0 {
		n = s.advanceEvents(sim, l, origin, wind)
	} else {
		n = sim.update(s, l, origin, wind)
		if len(s.life) > tileSize {
			n = s.pack(sim.live[:(len(s.life)+tileSize-1)/tileSize])
		}
	}
	now := uint32(s.tickIndex)
	due := s.births(l) + e.triggered
	emit := min(due, l.capacity-n)
	m := min(len(e.pending), l.capacity-n-emit)
	s.dropped += uint64(due - emit + len(e.pending) - m)
	total := n + emit + m
	s.life, s.sprites = s.life[:total], s.sprites[:total]
	if emit > 0 {
		s.spawn(l, origin, now, n, emit)
	}
	if m > 0 {
		// Spawn offsets in the incoming event's frame, preserving the
		// receiver's authored radius, path, spread and velocity.
		s.spawn(l, matrix.Vec3{}, now, n+emit, m)
		for i, b := range e.pending[:m] {
			child := &s.sprites[n+emit+i]
			child.Position.AddAssign(b.position)
			child.Velocity.AddAssign(b.velocity)
		}
	}
	e.reset()
	if e.travel != nil {
		clear(e.travel[n:total])
	}
	if len(p.birth) > 0 {
		for i := n; i < total; i++ {
			b := &s.sprites[i]
			e.send(p.birth, b.Position, b.Velocity)
		}
	}
}

func (s *stream) advanceEvents(sim *simulation, l *layerPlan, origin, wind matrix.Vec3) int {
	e, p := s.events, l.events
	dv := l.acceleration.Add(wind.Scale(l.windResponse)).Scale(Tick)
	half := dv.Scale(.5)
	sim.prepareMotion(s, l, origin)
	n := len(s.life)
	for i := 0; i < n; {
		b, lt := &s.sprites[i], s.life[i]
		age := matrix.Float(uint32(s.tickIndex) - lt.born)
		reached := age
		dead := age >= lt.duration
		if !dead {
			from := b.Position
			if len(l.motion) > 0 {
				sim.applyMotion(b, age, lt.duration)
			}
			b.Position.AddAssign(b.Velocity.Add(half).Scale(Tick))
			b.Velocity.AddAssign(dv)
			if p.collider.Shape != "" {
				if hit, ok := p.collider.sweep(from, b.Position, e.owner.query); ok {
					e.send(p.collision, hit.Position, b.Velocity)
					// Split the path at contact. A slide can continue along
					// the surface with a different direction and speed.
					if e.travel != nil && !e.owner.stopEvents {
						e.emitDistance(p.distance, i, from, hit.Position, b.Velocity)
						from = hit.Position
					}
					dead = p.collider.respond(b, hit)
					if dead {
						reached = age - 1 + hit.Fraction
					}
				}
			}
			if e.travel != nil && !e.owner.stopEvents {
				e.emitDistance(p.distance, i, from, b.Position, b.Velocity)
			}
		}
		if !e.owner.stopEvents {
			for _, r := range p.threshold {
				if at := r.threshold * lt.duration; age-1 < at && reached >= at {
					e.owner.streams[r.dest].enqueue(r, b.Position, b.Velocity)
				}
			}
		}
		if dead {
			e.send(p.death, b.Position, b.Velocity)
			n--
			s.life[i], s.sprites[i] = s.life[n], s.sprites[n]
			if e.travel != nil {
				e.travel[i] = e.travel[n]
			}
			continue
		}
		l.style(b, age/lt.duration)
		i++
	}
	return n
}
