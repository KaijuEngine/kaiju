package vfx

import (
	"slices"

	"kaijuengine.com/matrix"
)

// Each schedule is a finite list of changes in births per tick. An edge
// shifts every source change by a constant delay. Compile these change
// points in dependency order. Never unroll an effect's duration, and cap
// expansion of graphs with many paths through a common ancestor.
const maxSchedulePhases = 256

type gpuSchedule struct {
	words  []uint32
	phases []birthPhase
	end    uint64 // Exclusive end of direct emission, or zero if continuous.
}

// Prefixes are for exact synchronous Live, Dropped and Finished queries.
// The renderer never uploads these results. It sends only the authored
// demands, topology and budgets and runs the admission kernel on-device.
type birthPhase struct {
	start, direct                    uint32
	first, accepted, dropped, missed uint64
}

func (s *gpuSchedule) phase(tick uint64) int {
	lo, hi := 0, len(s.phases)
	for lo+1 < hi {
		m := (lo + hi) / 2
		if uint64(s.phases[m].start) <= tick {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}

func (s *gpuSchedule) prefix(end uint64) (births, drops uint64) {
	p := s.phases[s.phase(end)]
	n := end - uint64(p.start)
	return p.first + n*p.accepted, p.dropped + n*p.missed
}

func (p *Plan) compileGPUSchedules(members []int) {
	if len(members) < 2 {
		return
	}
	var built [maxLayers]*gpuSchedule
	remaining := maxSchedulePhases
	for _, i := range members {
		l := &p.layers[i]
		m := &l.emission
		// Runtime changes in demand use the existing host-counted GPU
		// path. A missing attachment can silence a scheduled emission.
		if l.events.trigger || l.spatial != nil || m.loop && len(m.bursts) != 0 ||
			l.rate != float64(uint32(l.rate/tickRate)*tickRate) || len(m.bursts) > remaining {
			return
		}
		if l.bindings != nil {
			for _, b := range l.bindings.inputs {
				if b.target == bindRate {
					return
				}
			}
		}
		graph := l.events.graph
		s := &gpuSchedule{}
		starts := []uint64{0}
		rate := uint32(l.rate / tickRate)
		if rate > 0 {
			starts = append(starts, m.delay)
			if m.duration > 0 && !m.loop {
				s.end = m.delay + m.duration
				starts = append(starts, s.end)
			}
		}
		for _, b := range m.bursts {
			start := m.delay + b.tick
			starts = append(starts, start, start+1)
			if rate == 0 {
				s.end = start + 1
			}
		}
		for _, edge := range graph.edges {
			for _, phase := range built[edge.source].phases {
				starts = append(starts, uint64(phase.start)+uint64(edge.delay))
			}
		}
		slices.Sort(starts)
		starts = slices.Compact(starts)
		remaining -= len(starts)
		if remaining < 0 {
			return
		}
		burst := 0
		for _, tick := range starts {
			phase := birthPhase{start: uint32(tick)}
			if tick >= m.delay && (s.end == 0 || tick < s.end) {
				phase.direct = rate
			}
			if burst < len(m.bursts) && m.delay+m.bursts[burst].tick == tick {
				phase.direct += uint32(m.bursts[burst].count)
				burst++
			}
			var requested uint64
			for _, edge := range graph.edges {
				if tick >= uint64(edge.delay) {
					src := built[edge.source]
					requested += src.phases[src.phase(tick-uint64(edge.delay))].accepted * uint64(edge.count)
				}
			}
			events := min(requested, uint64(l.events.budget))
			phase.accepted = uint64(phase.direct) + events
			phase.missed = requested - events
			if tick != 0 {
				phase.first, phase.dropped = s.prefix(tick)
			}
			s.phases = append(s.phases, phase)
		}
		// A full queue feeds back into future retirements. Admit only
		// schedules that fit, including simultaneous bursts. The window
		// sum changes slope at starts and starts displaced by lifetime.
		life := uint64(graph.life)
		for _, tick := range starts {
			for _, end := range [2]uint64{tick, tick + life} {
				a, _ := s.prefix(end)
				b, _ := s.prefix(max(life, end) - life)
				if a-b > uint64(l.capacity) {
					return
				}
			}
		}
		built[i] = s
	}
	for _, i := range members {
		g := p.layers[i].events.graph
		g.schedule = built[i]
		g.schedule.words = p.scheduleWords(i, &built)
	}
}

// Device program for this layer and only its ancestors. A hidden source
// need never be dispatched. Addresses are in uvec4 records relative to the
// program. Each phase has one instruction and one device-written result.
func (p *Plan) scheduleWords(layer int, built *[maxLayers]*gpuSchedule) []uint32 {
	nodes := p.layers[layer].events.graph.nodes
	if len(nodes) == 0 {
		nodes = []gpuEventNode{{index: layer}}
	}
	words := make([]uint32, 4*(1+len(nodes)))
	words[0] = uint32(len(nodes))
	var offsets [maxLayers]uint32
	for j := len(nodes) - 1; j >= 0; j-- {
		node := nodes[j]
		i := node.index
		l := &p.layers[i]
		phases := built[i].phases
		offsets[i] = uint32(len(words) / 4)
		k := (j + 1) * 4
		words[k], words[k+1] = uint32(node.at), offsets[i]
		words[k+2], words[k+3] = uint32(len(phases)), uint32(l.events.budget)
		first := len(words)
		words = append(words, make([]uint32, len(phases)*8)...)
		for n, phase := range phases {
			at := first + n*8
			words[at], words[at+1], words[at+2] = phase.start, phase.direct, uint32(len(words)/4)
			for _, edge := range l.events.graph.edges {
				if int(phase.start) < edge.delay {
					continue
				}
				source := built[edge.source].phase(uint64(phase.start) - uint64(edge.delay))
				words = append(words, offsets[edge.source]+uint32(2*source+1), uint32(edge.count), 0, 0)
				words[at+3]++
			}
		}
	}
	return words
}

// Only transforms and external forces have to cross to the device each
// frame. No per-tick route traversal, admission, serial or cohort uploads.
func (s *stream) tickScheduled(l *layerPlan, origin, wind matrix.Vec3) {
	g, e := s.gpu, s.events
	if e.owner.stopEvents && g.DrainTicks == maxGPUHistory {
		// No downstream window can still contain a pre-stop tick.
		return
	}
	g.Tick = s.tickIndex
	s.tickIndex++
	if e.owner.stopEvents {
		g.DrainTicks++
	}
	program := l.events.graph.schedule
	if program.end > 0 && s.tickIndex >= program.end {
		s.stopped = true
	}
	end := s.tickIndex - uint64(g.DrainTicks)
	g.NextSerial, s.dropped = program.prefix(end)
	life := uint64(len(g.history))
	oldest, _ := program.prefix(min(end, max(life, s.tickIndex)-life))
	g.Live = int(g.NextSerial - oldest)
	ptr := &g.history[g.next]
	*ptr = GPUTick{Origin: origin.Add(l.offset), Acceleration: l.acceleration.Add(wind.Scale(l.windResponse))}
	if len(e.trace) > 0 {
		e.trace[g.Tick%uint64(len(e.trace))] = *ptr
	}
	g.next = (g.next + 1) % len(g.history)
	g.used = min(g.used+1, len(g.history))
}
