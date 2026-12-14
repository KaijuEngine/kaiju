package vfx

import (
	"math/rand/v2"

	"kaijuengine.com/matrix"
)

// Tick is the fixed simulation interval in seconds. Step limits catch-up to
// 250 ms. Advance a long preview explicitly in ticks to preserve all births.
const tickRate = 60
const Tick = 1.0 / tickRate

// Sprite is the packed renderer contract, four vec4 lanes. Velocity orients
// streaks in camera space. Phase is a stable per-particle noise coordinate.
type Sprite struct {
	Position                  matrix.Vec3
	Phase                     matrix.Float
	Color                     matrix.Color
	Width, Height, Age, Shape matrix.Float
	Velocity                  matrix.Vec3
	Spin                      matrix.Float
}

// Only births and swaps write this side array. Unsigned tick subtraction
// remains exact across rollover since the maximum life is 216,000 ticks.
type lifetime struct {
	born     uint32
	duration matrix.Float
}

type stream struct {
	plan       *layerPlan // Shared unless this lease drives layer properties.
	rng        rand.PCG
	carry      float64
	tickIndex  uint64
	burstIndex int
	stopped    bool
	motionSeed uint32
	dropped    uint64
	life       []lifetime
	sprites    []Sprite
	strip      *stripState
	gpu        *GPUStream
	spatial    *spatialState
	events     *eventState
}

type slot struct {
	pool        *Pool
	index       int
	next        *slot
	generation  uint64
	seed        uint64
	wind        matrix.Vec3
	target      matrix.Vec3
	hasTarget   bool
	elapsed     float64
	streams     []stream
	pose        *playbackPose
	query       CollisionQuery
	stopEvents  bool
	inputs      []parameterInput
	inputsDirty bool
}

// Pool reserves all simulation and sprite memory up front. Use it and its
// handles on one thread, or synchronize ownership externally.
type Pool struct {
	plan     *Plan
	free     *slot
	sim      simulation
	hasCoils bool
}

// Player is a generation-checked lease. A stale copy cannot stop a new user.
type Player struct {
	slot       *slot
	generation uint64
}

func (p *Plan) NewPool(count int) *Pool {
	return p.newPool(count, 0, false)
}

func (p *Plan) newPool(count, gpuMinCapacity int, resident bool) *Pool {
	if count < 1 || p.renderCapacity == 0 || count > int(^uint(0)>>1)/p.renderCapacity {
		panic("invalid vfx pool size")
	}
	pool := &Pool{plan: p}
	var gpu []*GPUPlan
	if gpuMinCapacity > 0 {
		gpu = p.gpuPlans(count, gpuMinCapacity, resident)
	}
	total, largest := 0, 0
	for i := range p.layers {
		if gpu == nil || gpu[i] == nil {
			total += p.layers[i].capacity
			largest = max(largest, p.layers[i].capacity)
		}
	}
	pool.sim.reserve(largest)
	slots := make([]slot, count)
	streams := make([]stream, count*len(p.layers))
	life := make([]lifetime, count*total)
	sprites := make([]Sprite, len(life))
	strips := p.reserveStrips(count, gpu)
	pool.hasCoils = len(strips.frames) != 0
	for i := range slots {
		s := &slots[i]
		s.pool = pool
		s.index = i
		s.next = pool.free
		pool.free = s
		s.streams, streams = streams[:len(p.layers):len(p.layers)], streams[len(p.layers):]
		for j := range p.layers {
			s.streams[j].plan = &p.layers[j]
			if gpu != nil && gpu[j] != nil {
				s.streams[j].gpu = gpu[j].newStream()
				continue
			}
			n := p.layers[j].capacity
			s.streams[j].life, life = life[:0:n], life[n:]
			s.streams[j].sprites, sprites = sprites[:0:n], sprites[n:]
			s.streams[j].strip = strips.bind(&p.layers[j])
		}
	}
	p.reserveSpatial(slots)
	p.reserveEvents(slots)
	p.reserveParameters(slots)
	return pool
}

// Acquire uses the fixed seed in the effect asset.
func (p *Pool) Acquire() (Player, bool) { return p.AcquireSeeded(p.plan.seed) }

// AcquireInstance chooses a fresh random seed for this lease. Capture
// Player.Seed to reproduce the instance later with AcquireSeeded.
func (p *Pool) AcquireInstance() (Player, bool) { return p.AcquireSeeded(rand.Uint64()) }

// AcquireSeeded plays as if the effect had been compiled with seed, including
// zero. Restart reuses this seed. Other leases and the shared plan are unchanged.
func (p *Pool) AcquireSeeded(seed uint64) (Player, bool) {
	s := p.free
	if s == nil {
		return Player{}, false
	}
	p.free = s.next
	s.next = nil
	s.generation++
	s.seed = seed
	s.wind = p.plan.wind
	s.hasTarget = false
	if s.pose != nil {
		clear(s.pose.anchors)
	}
	h := Player{s, s.generation}
	h.ResetParameters()
	if s.inputsDirty {
		// GPUStream exposes the appearance table even before the first tick.
		s.applyParameters()
	}
	h.Restart()
	return h, true
}

func (h Player) Valid() bool { return h.slot != nil && h.slot.generation == h.generation }

// Seed returns the effective effect seed, or zero for an expired lease.
func (h Player) Seed() uint64 {
	if !h.Valid() {
		return 0
	}
	return h.slot.seed
}

// Index identifies the reserved slot for parallel resources such as GPU streams.
// It is stable for the duration of this lease.
func (h Player) Index() int {
	if !h.Valid() {
		return -1
	}
	return h.slot.index
}

func (h Player) Release() {
	if !h.Valid() {
		return
	}
	s := h.slot
	// A renderer binding can outlive the lease. Never draw stale GPU births.
	s.query = nil
	if s.pose != nil {
		clear(s.pose.bindings)
	}
	for i := range s.streams {
		if g := s.streams[i].gpu; g != nil {
			g.clear()
		}
	}
	s.generation++
	s.next = s.pool.free
	s.pool.free = s
}

// Restart preserves user parameters and rewinds all random streams.
func (h Player) Restart() {
	if !h.Valid() {
		return
	}
	s := h.slot
	s.elapsed = 0
	s.stopEvents = false
	if s.pose != nil {
		s.pose.source = matrix.Mat4Identity()
	}
	for i := range s.streams {
		l := &s.streams[i]
		plan := &s.pool.plan.layers[i]
		seed := plan.seed
		if s.seed != s.pool.plan.seed {
			seed = layerSeed(s.seed, plan.name)
		}
		l.motionSeed = foldSeed(seed)
		l.rng.Seed(seed, seed^0x9e3779b97f4a7c15)
		l.carry, l.dropped = 0, 0
		l.tickIndex, l.burstIndex = 0, 0
		l.stopped = false
		l.life, l.sprites = l.life[:0], l.sprites[:0]
		if e := l.events; e != nil {
			e.reset()
			// Event-only layers have no scheduled work to drain.
			l.stopped = plan.events.budget > 0 && plan.rate == 0 && len(plan.emission.bursts) == 0
		}
		if a := l.spatial; a != nil {
			*a = spatialState{world: a.world[:0], frame: matrix.Mat4Identity()}
		}
		if l.strip != nil {
			l.strip.reset()
		}
		if l.gpu != nil {
			l.gpu.Seed = l.motionSeed
			l.gpu.restart()
		}
	}
}

// Stop prevents future births. Continue stepping until Finished to let the
// current particles fade out. Restart enables emission again.
func (h Player) Stop() {
	if h.Valid() {
		h.slot.stopEvents = true
		for i := range h.slot.streams {
			h.slot.streams[i].stopped = true
			if e := h.slot.streams[i].events; e != nil {
				e.reset()
			}
		}
	}
}

// Finished reports whether a one-shot or stopped player has drained.
// An expired lease is always finished. This does not return it to the pool.
func (h Player) Finished() bool {
	if !h.Valid() {
		return true
	}
	for i := range h.slot.streams {
		s := &h.slot.streams[i]
		if !s.stopped || s.live() > 0 || (s.events != nil && s.events.triggered != 0) {
			return false
		}
	}
	return true
}

func (h Player) SetWind(wind matrix.Vec3) bool {
	if !h.Valid() || !validVector(wind) {
		return false
	}
	h.slot.wind = wind
	return true
}

// Sprites borrows the live prefix until the next mutation. Its capacity is
// the reserved CPU layer budget. GPU layers return nil. Consumers must
// treat the slice as read-only.
func (h Player) Sprites(layer int) []Sprite {
	if !h.Valid() {
		return nil
	}
	return h.worldSprites(layer)
}

func (h Player) worldSprites(i int) []Sprite {
	s := &h.slot.streams[i]
	if a := s.spatial; a != nil && a.world != nil {
		return a.world
	}
	return s.sprites
}

func (h Player) Dropped(layer int) uint64 {
	if !h.Valid() {
		return 0
	}
	return h.slot.streams[layer].dropped
}

// Step uses a translated source. StepTransform also supplies rotation and scale.
// Excess births are dropped without creating a backlog.
func (h Player) Step(dt float64, origin matrix.Vec3) {
	if !h.Valid() || !(dt > 0) || matrix.IsInf(dt, 0) || !validVector(origin) {
		return
	}
	s := h.slot
	if s.pose != nil {
		m := matrix.Mat4Identity()
		m.SetTranslation(origin)
		h.stepSpatial(dt, m)
		return
	}
	s.elapsed += min(dt, 0.25)
	if s.inputsDirty && s.elapsed >= Tick {
		s.applyParameters()
	}
	for s.elapsed >= Tick {
		s.elapsed -= Tick
		if order := s.pool.plan.order; order != nil {
			for _, i := range order {
				s.streams[i].tick(&s.pool.sim, s.streams[i].plan, origin, s.wind)
			}
		} else {
			for i := range s.streams {
				s.streams[i].tick(&s.pool.sim, s.streams[i].plan, origin, s.wind)
			}
		}
		h.syncBeamFrames()
	}
}

func (s *stream) tick(sim *simulation, l *layerPlan, origin, wind matrix.Vec3) {
	if s.events != nil {
		s.tickEvents(sim, l, origin, wind)
		return
	}
	if s.stopped && s.live() == 0 {
		return
	}
	if s.gpu != nil {
		s.tickGPU(l, origin, wind)
		return
	}
	if l.strip.segments != 0 {
		s.advanceStrip(l.strip.segments, origin)
	}
	n := sim.update(s, l, origin, wind)
	now := uint32(s.tickIndex)
	due := s.births(l)
	if len(s.life) > tileSize {
		// Refill retired ranges directly. At steady state this avoids moving
		// survivors twice and keeps particles of the same age together.
		live := sim.live[:(len(s.life)+tileSize-1)/tileSize]
		for j := 0; j < len(live)-1 && due > 0; j++ {
			if live[j] == tileSize {
				continue
			}
			count := min(tileSize-live[j], due)
			s.spawn(l, origin, now, j*tileSize+live[j], count)
			live[j] += count
			due -= count
		}
		if due == 0 {
			n = s.pack(live)
		}
	}
	emit := min(due, l.capacity-n)
	s.dropped += uint64(due - emit)
	s.life, s.sprites = s.life[:n+emit], s.sprites[:n+emit]
	if emit > 0 {
		s.spawn(l, origin, now, n, emit)
	}
}

func (s *stream) spawn(l *layerPlan, origin matrix.Vec3, now uint32, n, emit int) {
	s.spawnHeads(l, origin, now, n, emit)
	if s.spatial != nil {
		s.spatial.place(l, s.sprites[n:n+emit])
	}
	if s.strip != nil && s.strip.free != nil {
		s.strip.assignHistory(s.sprites[n:n+emit], l.strip.initial)
	}
}

func (s *stream) spawnHeads(l *layerPlan, origin matrix.Vec3, now uint32, n, emit int) {
	center := origin.Add(l.offset)
	randomVelocity := l.spread != (matrix.Vec3{})
	variableLife := l.lifetime[0] != l.lifetime[1]
	distributed := l.radius != 0 || l.emission.path != nil || l.emission.surface != nil
	if !randomVelocity && !variableLife && !distributed && l.variation == nil {
		b := Sprite{Position: center, Velocity: l.velocity, Shape: l.shape}
		l.style(&b, 0)
		lt := lifetime{born: now, duration: l.lifetime[0] * tickRate}
		for i := n; i < n+emit; i++ {
			b.Phase, b.Spin = s.random(), s.random()*2-1
			s.life[i], s.sprites[i] = lt, b
		}
		return
	}
	for i := n; i < n+emit; i++ {
		pos := center
		var normal matrix.Vec3
		if distributed {
			pos, normal = s.spawnPositionAndNormal(l, origin)
		}
		v := l.velocity
		if l.emission.normalSpeed != 0 {
			v.AddAssign(normal.Scale(l.emission.normalSpeed))
		}
		if randomVelocity {
			for j := range 3 {
				v[j] += l.spread[j] * (2*s.random() - 1)
			}
		}
		duration := l.lifetime[0]
		if variableLife {
			duration = matrix.Lerp(duration, l.lifetime[1], s.random())
		}
		s.life[i] = lifetime{born: now, duration: duration * tickRate}
		b := &s.sprites[i]
		*b = Sprite{Position: pos, Velocity: v, Phase: s.random(), Shape: l.shape, Spin: s.random()*2 - 1}
		l.style(b, 0)
	}
}

func (l *layerPlan) style(b *Sprite, t matrix.Float) {
	k := &l.curve[int(t*(samples-1))]
	b.Age = t
	b.Width, b.Height = k.width, k.height
	b.Color = k.color
	if l.variation != nil {
		l.varyStyle(b)
	}
}

func (s *stream) random() matrix.Float {
	return matrix.Float(s.rng.Uint64()>>40) * (1.0 / (1 << 24))
}
