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

type lifetime struct{ age, duration matrix.Float }

type stream struct {
	rng     rand.PCG
	carry   float64
	dropped uint64
	life    []lifetime
	sprites []Sprite
}

type slot struct {
	pool       *Pool
	index      int
	next       *slot
	generation uint64
	wind       matrix.Vec3
	elapsed    float64
	streams    []stream
}

// Pool reserves all simulation and sprite memory up front. Use it and its
// handles on one thread, or synchronize ownership externally.
type Pool struct {
	plan *Plan
	free *slot
}

// Player is a generation-checked lease. A stale copy cannot stop a new user.
type Player struct {
	slot       *slot
	generation uint64
}

func (p *Plan) NewPool(count int) *Pool {
	if count < 1 || p.capacity == 0 || count > int(^uint(0)>>1)/p.capacity {
		panic("invalid vfx pool size")
	}
	pool := &Pool{plan: p}
	slots := make([]slot, count)
	streams := make([]stream, count*len(p.layers))
	life := make([]lifetime, count*p.capacity)
	sprites := make([]Sprite, len(life))
	for i := range slots {
		s := &slots[i]
		s.pool = pool
		s.index = i
		s.next = pool.free
		pool.free = s
		s.streams, streams = streams[:len(p.layers):len(p.layers)], streams[len(p.layers):]
		for j := range p.layers {
			n := p.layers[j].capacity
			s.streams[j].life, life = life[:0:n], life[n:]
			s.streams[j].sprites, sprites = sprites[:0:n], sprites[n:]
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
		l.life, l.sprites = l.life[:0], l.sprites[:0]
	}
}

func (h Player) SetWind(wind matrix.Vec3) bool {
	if !h.Valid() || !validVector(wind) {
		return false
	}
	h.slot.wind = wind
	return true
}

// Sprites borrows the live prefix until the next mutation. Its capacity is
// the reserved layer budget. Consumers must treat the slice as read-only.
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

// Step emits in world space. Existing particles remain behind when the
// origin moves. Excess births are dropped without creating a backlog.
func (h Player) Step(dt float64, origin matrix.Vec3) {
	if !h.Valid() || !(dt > 0) || matrix.IsInf(dt, 0) || !validVector(origin) {
		return
	}
	s := h.slot
	s.elapsed += min(dt, 0.25)
	for s.elapsed >= Tick {
		s.elapsed -= Tick
		for i := range s.streams {
			s.streams[i].tick(&s.pool.plan.layers[i], origin, s.wind)
		}
	}
}

func (s *stream) tick(l *layerPlan, origin, wind matrix.Vec3) {
	dv := l.acceleration.Add(wind.Scale(l.windResponse)).Scale(Tick)
	half := dv.Scale(0.5)
	life, sprites := s.life, s.sprites
	n := len(life)
	for i := 0; i < n; {
		lt := &life[i]
		lt.age++ // Count ticks exactly, including integer-second lifetimes.
		if lt.age >= lt.duration {
			n--
			life[i], sprites[i] = life[n], sprites[n]
			continue
		}
		b := &sprites[i]
		b.Position[0] += (b.Velocity[0] + half[0]) * Tick
		b.Position[1] += (b.Velocity[1] + half[1]) * Tick
		b.Position[2] += (b.Velocity[2] + half[2]) * Tick
		b.Velocity.AddAssign(dv)
		l.style(b, lt.age/lt.duration)
		i++
	}
	s.carry += l.rate
	due := int(s.carry / tickRate)
	s.carry -= float64(due * tickRate)
	emit := min(due, l.capacity-n)
	s.dropped += uint64(due - emit)
	s.life, s.sprites = life[:n+emit], sprites[:n+emit]
	for i := n; i < n+emit; i++ {
		pos := origin.Add(l.offset)
		if l.radius > 0 {
			angle := s.random() * matrix.Float(6.283185307179586)
			radius := matrix.Sqrt(s.random()) * l.radius
			pos[0] += matrix.Cos(angle) * radius
			pos[2] += matrix.Sin(angle) * radius
		}
		v := l.velocity
		for j := range 3 {
			v[j] += l.spread[j] * (2*s.random() - 1)
		}
		s.life[i] = lifetime{duration: matrix.Lerp(l.lifetime[0], l.lifetime[1], s.random()) * tickRate}
		b := &s.sprites[i]
		*b = Sprite{Position: pos, Velocity: v, Phase: s.random(), Shape: l.shape, Spin: s.random()*2 - 1}
		l.style(b, 0)
	}
}

func (l *layerPlan) style(b *Sprite, t matrix.Float) {
	k := &l.curve[int(t*(samples-1))]
	b.Age = t
	b.Width, b.Height = k.size, k.size*l.aspect
	b.Color = k.color
}

func (s *stream) random() matrix.Float {
	return matrix.Float(s.rng.Uint64()>>40) * (1.0 / (1 << 24))
}
