package vfx

import (
	"iter"

	"kaijuengine.com/matrix"
)

// The host only needs a record per birth tick, including empty ticks so
// stateful motion can recover the wind and moving origin during a render gap.
// Limit replay work for stateful layers and upload size for analytical ones.
const (
	maxGPUStatefulTicks   = 240
	maxGPUAnalyticalTicks = 4096
	// Charge pooled layers once for dispatch and separately for every
	// lease's retained ticks. Keep the original 8 MiB history bound.
	maxGPUStreams = 64
	maxGPUHistory = maxGPUStreams * maxGPUAnalyticalTicks
	maxBatchSize  = 4096
)

// GPUPlan contains layer parameters. Layers with exposed style controls
// reserve a private curve per lease, updated before sampling each tick.
// Lifetime is the maximum lifetime in ticks and may be fractional. Seed is the
// default folded layer seed. Use GPUStream.Seed when capturing a lease.
type GPUPlan struct {
	Schedule                      []uint32 // Immutable device event program. See NewResidentGPUPool.
	Collision                     Collision
	Event                         bool
	RibbonSegments                int
	Batched                       bool
	Capacity                      int
	Analytical, Procedural, Flock bool
	Variable                      bool
	MinLifetime                   matrix.Float
	Lifetime, Radius, Shape       matrix.Float
	Velocity, Spread              matrix.Vec3
	Seed, Spawn                   uint32
	Curve                         [samples]GPUStyle
	Motion                        []GPUMotion
	Points                        []matrix.Vec4 // Immutable, shared across leases, XYZ with zero padding.
}

// GPUStyle, GPUMotion and GPUTick are laid out in 16-byte lanes for Vulkan.
type GPUStyle struct {
	Color         matrix.Color
	Width, Height matrix.Float
	Reserved      [2]matrix.Float
}

// GPUMotion occupies three std430 lanes. Attract, repel and field reuse
// Axis for their center. These and flock use Inward for the radius.
// PointOffset and PointCount address entries in GPUPlan.Points, not bytes.
type GPUMotion struct {
	Kind                          uint32
	Gain, Frequency, Speed        matrix.Float
	Axis                          matrix.Vec3
	Inward                        matrix.Float
	Seed                          uint32
	PointOffset, PointCount, Side uint32
}

// First is the low word of the first accepted serial for this tick.
// Count is the number still alive, always a prefix of this tick's births.
// Origin includes the layer offset and Acceleration includes wind. Analytical
// event receivers reuse Acceleration for birth metadata (see gpu_events.go).
type GPUTick struct {
	Origin       matrix.Vec3
	First        uint32
	Acceleration matrix.Vec3
	Count        uint32
}

// GPUStream belongs to a single pool slot. Tick is the newest recorded
// simulation tick (zero-based). Each restart changes Generation. Only
// fixed lifetimes have contiguous live serials [NextSerial - Live, NextSerial).
// Capture the fields and history before crossing to the render thread.
type GPUStream struct {
	DrainTicks                   uint32 // Number of ticks since Stop, for resident schedules.
	Parent                       *GPUEvent
	Plan                         *GPUPlan
	Tick, Generation, NextSerial uint64
	Live                         int
	Seed                         uint32 // Per-lease spawn and turbulence seed.
	history                      []GPUTick
	survivors                    []uint32 // Parallel to history for flock layers only.
	next, used                   int
}

func (l *layerPlan) gpuEligible(minCapacity int) bool {
	if l.bindings != nil && l.bindings.cpu {
		return false
	}
	if l.capacity < minCapacity || l.emission.shape >= spawnPath || l.variation != nil {
		return false
	}
	// Reconstruct both endpoints of each ballistic segment from the
	// retained origin history. A changing offset would move old samples.
	if l.strip.segments != 0 && (int(l.shape)&15 != ribbonShape || !l.analytical() ||
		l.lifetime[0] != l.lifetime[1] || l.bindings != nil) {
		return false
	}
	// World-space anchor translations already fit the per-tick GPU
	// history. Only fall back for data not represented by that contract.
	if a := l.spatial; a != nil && (a.transform || a.needsHead || a.velocity != 0 || a.rate != 0) {
		return false
	}
	switch int(l.shape) & 15 {
	case decalShape, distortionShape, lightShape:
		return false
	}
	if l.analytical() {
		return l.lifetime[1]*tickRate <= maxGPUAnalyticalTicks
	}
	return l.lifetime[1]*tickRate <= maxGPUStatefulTicks
}

func (l *layerPlan) analytical() bool {
	return len(l.motion) == 0 && l.windResponse == 0 && (l.bindings == nil || !l.bindings.acceleration) &&
		(l.events == nil || l.events.collider.Shape == "")
}

// GPURequirements describes one stream before allocating its pool. Device
// limits apply to individual buffers, even when multiple layers share a pool.
type GPURequirements struct {
	ScheduleWords                         int // Extra device-local storage when using NewResidentGPUPool.
	EventTicks                            int // Maximum extra graph records after the tick directory.
	Collision                             Collision
	Event                                 bool
	RibbonSegments                        int
	Batched                               bool
	Capacity, HistoryCapacity, PointCount int
	Analytical, Procedural, Flock         bool
	Variable                              bool
}

func (r *GPURequirements) includeMotion(ops []motionPlan) {
	for i := range ops {
		r.PointCount += len(ops[i].points)
		r.Procedural = r.Procedural || ops[i].kind > vortex
		r.Flock = r.Flock || ops[i].kind == flock
	}
}

// GPULayers yields the exact layer selection that NewGPUPool will use.
func (p *Plan) GPULayers(count, minCapacity int) iter.Seq2[int, GPURequirements] {
	return func(yield func(int, GPURequirements) bool) {
		if count < 1 || count > maxBatchSize {
			return
		}
		remaining, history := maxGPUStreams, maxGPUHistory
		var reserved [maxLayers]bool
		for i := range p.layers {
			l := &p.layers[i]
			if l.events != nil && !l.events.gpuCollider() {
				graph := l.events.graph
				if graph == nil {
					continue
				}
				// Admission is atomic for the entire connected component,
				// including parents that are hidden or authored out of order.
				group := graph.group
				if i == group.first {
					if group.minCapacity < minCapacity || count*group.layers > remaining || group.records > history/count {
						continue
					}
					remaining -= count * group.layers
					history -= group.records * count
					reserved[i] = true
				} else if !reserved[group.first] {
					continue
				}
				req := GPURequirements{Analytical: l.analytical(), Event: len(graph.edges) > 0, EventTicks: graph.records,
					Capacity: l.capacity, HistoryCapacity: graph.life}
				if graph.schedule != nil {
					req.ScheduleWords = len(graph.schedule.words)
				}
				req.includeMotion(l.motion)
				if !yield(i, req) {
					return
				}
				continue
			}
			if !l.gpuEligible(1) {
				continue
			}
			req := GPURequirements{
				RibbonSegments: l.strip.segments,
				Capacity:       l.capacity, HistoryCapacity: max(1, int(matrix.Ceil(l.lifetime[1]*tickRate))),
				Analytical: l.analytical(), Variable: l.lifetime[0] != l.lifetime[1],
			}
			req.includeMotion(l.motion)
			if l.events != nil {
				req.Collision = l.events.collider
				// One collision kernel per surface family. Use the survivor
				// directory even when the lifetime interval degenerates to a
				// single value. Its retirement loop is empty in that case.
				req.Procedural, req.Variable = true, true
			}
			basicMotion := !req.Procedural
			// Flock replay reads a contiguous survivor interval at prior ticks.
			// Variable lifetimes can leave holes anywhere in that interval.
			if req.Variable {
				if req.Flock {
					continue
				}
				req.Procedural = true
			}
			// One dispatch per layer can serve the entire pool when its
			// leases share all baked constants. Never promote sparse small
			// effects based only on a large reservation.
			req.Batched = count > 1 && basicMotion && l.strip.segments == 0 &&
				(l.bindings == nil || !l.bindings.style) && l.capacity <= (1<<20)/count
			cost := count
			if req.Batched {
				cost = 1
			}
			// Avoid uploading a long, sparsely populated tick history that
			// would cost more bandwidth than the sprites it replaces.
			densePool := req.Batched && l.capacity >= max(32, req.HistoryCapacity) && l.capacity*count >= minCapacity
			if !densePool && req.Collision.Shape != "depth" && l.capacity*max(1, l.strip.segments) < minCapacity {
				continue
			}
			if cost > remaining || req.HistoryCapacity > history/count {
				continue
			}
			history -= req.HistoryCapacity * count
			remaining -= cost
			if !yield(i, req) {
				return
			}
		}
	}
}

// HasGPULayers lets the host avoid initializing a compute pipeline for
// plans that would only use CPU simulation.
func (p *Plan) HasGPULayers(count, minCapacity int) bool {
	for range p.GPULayers(count, minCapacity) {
		return true
	}
	return false
}

func (p *Plan) gpuPlans(count, minCapacity int, resident bool) []*GPUPlan {
	var plans []*GPUPlan
	for i, req := range p.GPULayers(count, minCapacity) {
		if plans == nil {
			plans = make([]*GPUPlan, len(p.layers))
		}
		l := &p.layers[i]
		g := &GPUPlan{
			Collision:      req.Collision,
			Event:          req.Event,
			RibbonSegments: req.RibbonSegments,
			Batched:        req.Batched,
			// Even sub-tick lives draw once. Clamp to avoid division by
			// denormal values when the device flushes them to zero.
			Capacity: req.Capacity, Analytical: req.Analytical, Lifetime: max(1, l.lifetime[1]*tickRate),
			Variable: req.Variable, MinLifetime: l.lifetime[0] * tickRate,
			Radius: l.radius, Shape: l.shape, Velocity: l.velocity, Spread: l.spread,
			Seed: foldSeed(l.seed), Spawn: uint32(l.emission.shape),
			Procedural: req.Procedural, Flock: req.Flock,
			Motion: make([]GPUMotion, len(l.motion)),
			Points: make([]matrix.Vec4, 0, req.PointCount),
		}
		if resident && req.ScheduleWords != 0 {
			g.Schedule = l.events.graph.schedule.words
		}
		for k, s := range l.curve {
			g.Curve[k] = GPUStyle{Color: s.color, Width: s.width, Height: s.height}
		}
		for k, op := range l.motion {
			m := GPUMotion{Kind: uint32(op.kind), Gain: op.gain, Frequency: op.frequency,
				Speed: op.speed, Axis: op.axis, Inward: op.inward, Seed: op.seed}
			switch op.kind {
			case attract, repel, field:
				m.Axis, m.Inward = op.center, op.radius
			case flock:
				m.Inward = op.radius
			}
			if len(op.points) != 0 {
				m.PointOffset, m.PointCount, m.Side = uint32(len(g.Points)), uint32(len(op.points)), uint32(op.side)
				for _, point := range op.points {
					g.Points = append(g.Points, point.AsVec4WithW(0))
				}
			}
			g.Motion[k] = m
		}
		plans[i] = g
	}
	return plans
}

func (p *GPUPlan) newStream() *GPUStream {
	g := &GPUStream{Plan: p, history: make([]GPUTick, int(matrix.Ceil(p.Lifetime)))}
	if p.Flock {
		g.survivors = make([]uint32, len(g.history))
	}
	return g
}

// NewGPUPool reserves GPU streams for eligible layers with at least
// minCapacity slots (aggregate for dense batchable layers with at least 32
// slots each). At most 64 dispatch groups share the pool's history budget.
// Other layers still provide CPU sprites. Use NewPool instead when all
// particles must be readable by the host.
func (p *Plan) NewGPUPool(count, minCapacity int) *Pool {
	return p.newPool(count, max(1, minCapacity), false)
}

// NewResidentGPUPool uses device event scheduling for eligible graphs.
// Their tick directories contain transforms and forces only. The renderer
// must dispatch the schedule kernel before consuming these streams.
// Custom renderers without a schedule pass should use NewGPUPool.
func (p *Plan) NewResidentGPUPool(count, minCapacity int) *Pool {
	return p.newPool(count, max(1, minCapacity), true)
}

// GPUStream borrows the GPU stream, or nil for CPU layers and expired leases.
// Its contents, including the two History slices, are read-only until the
// next mutation. Snapshot Plan.Curve as well for parameterized layers.
func (h Player) GPUStream(layer int) *GPUStream {
	if !h.Valid() || layer < 0 || layer >= len(h.slot.streams) {
		return nil
	}
	return h.slot.streams[layer].gpu
}

// Live returns the logical population without requiring a GPU readback.
func (h Player) Live(layer int) int {
	if !h.Valid() || layer < 0 || layer >= len(h.slot.streams) {
		return 0
	}
	return h.slot.streams[layer].live()
}

func (s *stream) live() int {
	if s.gpu != nil {
		return s.gpu.Live
	}
	return len(s.sprites)
}

func (g *GPUStream) HistoryCapacity() int { return len(g.history) }

// FlockSurvivors returns the population after deaths and before births
// on a retained tick (age zero is the latest). It includes neighbors
// that may since have expired, allowing replay across a render gap.
// Non-flock streams and ages outside the retained history return zero.
func (g *GPUStream) FlockSurvivors(age int) int {
	if g.survivors == nil || age < 0 || age >= g.used {
		return 0
	}
	i := g.next - 1 - age
	if i < 0 {
		i += len(g.survivors)
	}
	return int(g.survivors[i])
}

// History returns the time-ordered ring split at the wrap, oldest tick first.
func (g *GPUStream) History() (older, newer []GPUTick) {
	if g.used < len(g.history) {
		return g.history[:g.used:g.used], nil
	}
	return g.history[g.next:], g.history[:g.next:g.next]
}

func (g *GPUStream) clear() {
	g.DrainTicks = 0
	g.next, g.used, g.Live, g.Tick, g.NextSerial = 0, 0, 0, 0, 0
}

func (g *GPUStream) restart() {
	g.clear()
	g.Generation++
}

func (s *stream) tickGPU(l *layerPlan, origin, wind matrix.Vec3) {
	g := s.gpu
	g.Tick = s.tickIndex
	ptr := &g.history[g.next]
	if g.used == len(g.history) {
		// CPU particles retire before births when age >= lifetime.
		g.Live -= int(ptr.Count)
	} else {
		g.used++
	}
	if g.Plan.Variable {
		g.retireVariable()
	}
	if g.survivors != nil {
		g.survivors[g.next] = uint32(g.Live)
	}
	due := s.births(l)
	emit := min(due, l.capacity-g.Live)
	s.dropped += uint64(due - emit)
	*ptr = GPUTick{
		Origin: origin.Add(l.offset), First: uint32(g.NextSerial),
		Acceleration: l.acceleration.Add(wind.Scale(l.windResponse)), Count: uint32(emit),
	}
	g.Live += emit
	g.NextSerial += uint64(emit)
	g.next++
	if g.next == len(g.history) {
		g.next = 0
	}
}
