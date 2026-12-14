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
	rng        rand.PCG
	carry      float64
	tickIndex  uint64
	burstIndex int
	stopped    bool
	dropped    uint64
	life       []lifetime
	sprites    []Sprite
	strip      *stripState
	gpu        *GPUStream
}

type slot struct {
	pool       *Pool
	index      int
	next       *slot
	generation uint64
	wind       matrix.Vec3
	target     matrix.Vec3
	hasTarget  bool
	elapsed    float64
	streams    []stream
}

// Pool reserves all simulation and sprite memory up front. Use it and its
// handles on one thread, or synchronize ownership externally.
type Pool struct {
	plan *Plan
	free *slot
	sim  simulation
}

// Player is a generation-checked lease. A stale copy cannot stop a new user.
type Player struct {
	slot       *slot
	generation uint64
}

func (p *Plan) NewPool(count int) *Pool {
	return p.newPool(count, 0)
}

func (p *Plan) newPool(count, gpuMinCapacity int) *Pool {
	if count < 1 || p.renderCapacity == 0 || count > int(^uint(0)>>1)/p.renderCapacity {
		panic("invalid vfx pool size")
	}
	pool := &Pool{plan: p}
	var gpu []*GPUPlan
	if gpuMinCapacity > 0 {
		gpu = p.gpuPlans(count, gpuMinCapacity)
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
	strips := p.reserveStrips(count)
	for i := range slots {
		s := &slots[i]
		s.pool = pool
		s.index = i
		s.next = pool.free
		pool.free = s
		s.streams, streams = streams[:len(p.layers):len(p.layers)], streams[len(p.layers):]
		for j := range p.layers {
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
	return pool
}

func (p *Pool) Acquire() (Player, bool) {
	s := p.free
	if s == nil {
		return Player{}, false
	}
	p.free = s.next
	s.next = nil
	s.generation++
	s.wind = p.plan.wind
	s.hasTarget = false
	h := Player{s, s.generation}
	h.Restart()
	return h, true
}

func (h Player) Valid() bool { return h.slot != nil && h.slot.generation == h.generation }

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
	for i := range s.streams {
		l := &s.streams[i]
		seed := s.pool.plan.layers[i].seed
		l.rng.Seed(seed, seed^0x9e3779b97f4a7c15)
		l.carry, l.dropped = 0, 0
		l.tickIndex, l.burstIndex = 0, 0
		l.stopped = false
		l.life, l.sprites = l.life[:0], l.sprites[:0]
		if l.strip != nil {
			l.strip.reset()
		}
		if l.gpu != nil {
			l.gpu.restart()
		}
	}
}

// Stop prevents future births. Continue stepping until Finished to let the
// current particles fade out. Restart enables emission again.
func (h Player) Stop() {
	if h.Valid() {
		for i := range h.slot.streams {
			h.slot.streams[i].stopped = true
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
		if !s.stopped || s.live() > 0 {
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
	return h.slot.streams[layer].sprites
}

func (h Player) Dropped(layer int) uint64 {
	if !h.Valid() {
		return 0
	}
	return h.slot.streams[layer].dropped
}

// Step emits in world space. Beam and ribbon heads follow the origin,
// leaving ribbon samples behind. Other particles remain in world space.
// Excess births are dropped without creating a backlog.
func (h Player) Step(dt float64, origin matrix.Vec3) {
	if !h.Valid() || !(dt > 0) || matrix.IsInf(dt, 0) || !validVector(origin) {
		return
	}
	s := h.slot
	s.elapsed += min(dt, 0.25)
	for s.elapsed >= Tick {
		s.elapsed -= Tick
		for i := range s.streams {
			s.streams[i].tick(&s.pool.sim, &s.pool.plan.layers[i], origin, s.wind)
		}
	}
}

func (s *stream) tick(sim *simulation, l *layerPlan, origin, wind matrix.Vec3) {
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
	if s.strip != nil && s.strip.history != nil {
		s.strip.assignHistory(s.sprites[n : n+emit])
	}
}

func (s *stream) spawnHeads(l *layerPlan, origin matrix.Vec3, now uint32, n, emit int) {
	center := origin.Add(l.offset)
	randomVelocity := l.spread != (matrix.Vec3{})
	variableLife := l.lifetime[0] != l.lifetime[1]
	if !randomVelocity && !variableLife && l.radius == 0 {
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
		if l.radius != 0 {
			pos = s.spawnPosition(l, origin)
		}
		v := l.velocity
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
}

func (s *stream) random() matrix.Float {
	return matrix.Float(s.rng.Uint64()>>40) * (1.0 / (1 << 24))
}
