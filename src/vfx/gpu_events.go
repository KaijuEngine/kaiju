package vfx

import (
	"slices"

	"kaijuengine.com/matrix"
)

// A graph dispatch follows a child's ancestry back to the original emitter.
// The scheduler tracks counts per tick and rule, never individual event particles.
// The device selects the contributing source and serial, reproduces its
// launch and computes the positions and inherited velocities along the path.
type GPUEvent struct {
	owner *slot
	graph *gpuEventPlan
}

type gpuEventGroup struct {
	first, layers, minCapacity, records int
}

type gpuEventPlan struct {
	schedule    *gpuSchedule // Optional immutable device-side birth program.
	group       *gpuEventGroup
	life, trace int            // Own live window and longest downstream dependency.
	edges       []gpuEventEdge // Incoming rules in emission order.
	nodes       []gpuEventNode // Only this receiver's ancestors, each stored once.
	header      []GPUTick      // Compiled node and route table, see vfx_event.glsl.
	records     int            // Maximum packed size, including birth histories.
}

type gpuEventEdge struct {
	source, delay, count int
	inherit              matrix.Float
}

type gpuEventNode struct {
	index, at, ticks int
}

// Eligibility is per connected component. No readback or cross-backend
// queue is needed even when one source feeds both eligible and CPU layers.
func (p *Plan) compileGPUEvents() {
	var visited [maxLayers]bool
	for first := range p.layers {
		if visited[first] || p.layers[first].events == nil || p.layers[first].events.gpuCollider() {
			continue
		}
		var members []int
		var visit func(int)
		visit = func(i int) {
			if visited[i] {
				return
			}
			visited[i] = true
			members = append(members, i)
			e := p.layers[i].events
			for _, src := range e.sources {
				visit(src)
			}
			for _, routes := range [][]route{e.birth, e.death, e.threshold, e.collision, e.distance} {
				for _, r := range routes {
					visit(r.dest)
				}
			}
		}
		visit(first)
		p.compileGPUComponent(members)
	}
}

func (p *Plan) compileGPUComponent(members []int) {
	if len(members) > maxGPUStreams {
		return
	}
	group := &gpuEventGroup{first: members[0], layers: len(members), minCapacity: MaxParticles}
	for _, i := range members {
		l := &p.layers[i]
		e := l.events
		if !l.gpuEligible(1) || l.lifetime[0] != l.lifetime[1] || l.strip.segments != 0 ||
			e.collider.Shape != "" || len(e.distance)+len(e.collision) != 0 {
			return
		}
		// The last generation can use the state cache and per-particle motion
		// stack. Ancestors must be evaluable directly at the event age.
		if !l.analytical() {
			if len(e.birth)+len(e.death)+len(e.threshold) != 0 {
				return
			}
			for _, op := range l.motion {
				if op.kind == flock {
					return
				}
			}
		}
		// Historical offsets must remain stable for secondary launches.
		if l.bindings != nil {
			for _, b := range l.bindings.inputs {
				if b.target == bindOffset && len(l.events.sources) != 0 {
					return
				}
			}
		}
		group.minCapacity = min(group.minCapacity, l.capacity)
	}
	var rank [maxLayers]int
	for i := range p.layers {
		j := i
		if p.order != nil {
			j = p.order[i]
		}
		rank[j] = i
	}
	slices.SortFunc(members, func(a, b int) int { return rank[a] - rank[b] })
	for _, i := range members {
		l := &p.layers[i]
		l.events.graph = &gpuEventPlan{group: group, life: max(1, int(matrix.Ceil(l.lifetime[0]*tickRate)))}
	}
	for _, i := range members {
		l := &p.layers[i]
		e := l.events
		add := func(r route, delay int) {
			dst := p.layers[r.dest].events.graph
			dst.edges = append(dst.edges, gpuEventEdge{i, delay, r.count, r.inherit})
		}
		for _, r := range e.threshold {
			add(r, int(matrix.Ceil(r.threshold*(l.lifetime[0]*tickRate))))
		}
		for _, r := range e.death {
			add(r, e.graph.life)
		}
		for _, r := range e.birth {
			add(r, 0)
		}
	}
	for _, i := range members {
		g := p.layers[i].events.graph
		// Group rules that see the same cohort. Preserve rule order per
		// particle, including a threshold reached on the tick of death.
		slices.SortStableFunc(g.edges, func(a, b gpuEventEdge) int {
			if a.source != b.source {
				return rank[a.source] - rank[b.source]
			}
			return b.delay - a.delay
		})
		if len(g.edges) != 0 {
			p.buildGPUAncestry(i, members)
		}
		group.records += g.life + g.records
	}
	p.compileGPUSchedules(members)
}

// Walk the DAG once backwards. A descendant at age A following a rule with
// delay D needs the parent's birth A+D ticks ago. A diamond only retains
// the longest path to its shared ancestor, never the sum of both branches.
func (p *Plan) buildGPUAncestry(i int, members []int) {
	g := p.layers[i].events.graph
	var need, offset [maxLayers]int
	need[i] = g.life
	for j := len(members) - 1; j >= 0; j-- {
		k := members[j]
		if need[k] == 0 {
			continue
		}
		node := p.layers[k].events.graph
		offset[k] = len(g.header)
		g.nodes = append(g.nodes, gpuEventNode{k, offset[k], need[k]})
		g.header = append(g.header, make([]GPUTick, 3+len(node.edges))...)
		// Stateful leaves retain their own launch metadata separately.
		// Their simulation tick directory carries wind and acceleration.
		if k != i || !p.layers[k].analytical() {
			node.trace = max(node.trace, need[k])
			g.records += need[k]
		}
		for _, edge := range node.edges {
			need[edge.source] = max(need[edge.source], need[k]+edge.delay)
		}
	}
	g.records += len(g.header)
	for _, node := range g.nodes {
		l := &p.layers[node.index]
		edges := l.events.graph.edges
		h := g.header[node.at:]
		h[0] = GPUTick{Origin: l.offset, Acceleration: l.velocity, Count: uint32(len(edges))}
		h[1] = GPUTick{Origin: l.spread, Acceleration: l.acceleration}
		h[2] = GPUTick{Origin: matrix.Vec3{l.radius, matrix.Float(l.emission.shape)}}
		for j := 0; j < len(edges); {
			k, total := j, 0
			for k < len(edges) && edges[k].source == edges[j].source && edges[k].delay == edges[j].delay {
				total += edges[k].count
				k++
			}
			base := 0
			for _, e := range edges[j:k] {
				age := min(e.delay, p.layers[e.source].events.graph.life-1)
				h[3+j] = GPUTick{Origin: matrix.Vec3{matrix.Float(e.delay), matrix.Float(age), e.inherit},
					First: uint32(offset[e.source]), Count: uint32(total),
					Acceleration: matrix.Vec3{matrix.Float(base), matrix.Float(e.count)}}
				base += e.count
				j++
			}
		}
	}
}

func (s *stream) tickGPUEvents(l *layerPlan, origin, wind matrix.Vec3) {
	g, e := s.gpu, s.events
	graph := l.events.graph
	if len(g.Plan.Schedule) != 0 {
		s.tickScheduled(l, origin, wind)
		return
	}
	g.Tick = s.tickIndex
	ptr := &g.history[g.next]
	if g.used == len(g.history) {
		g.Live -= int(ptr.Count)
	} else {
		g.used++
	}
	// Direct and triggered births have priority. A triggered birth consumes
	// the same event allowance as an incoming route, even at capacity.
	due := s.births(l) + e.triggered
	direct := min(due, l.capacity-g.Live)
	s.dropped += uint64(due - direct)
	var incoming uint64
	if !e.owner.stopEvents {
		for _, edge := range graph.edges {
			if uint64(edge.delay) <= g.Tick {
				trace := e.owner.streams[edge.source].events.trace
				birth := trace[(g.Tick-uint64(edge.delay))%uint64(len(trace))]
				incoming += uint64(birth.Count) * uint64(edge.count)
			}
		}
	}
	events := min(incoming, uint64(l.events.budget-e.triggered), uint64(l.capacity-g.Live-direct))
	s.dropped += incoming - events
	e.triggered = 0
	emit := direct + int(events)
	*ptr = GPUTick{Origin: origin.Add(l.offset), First: uint32(g.NextSerial), Count: uint32(emit),
		Acceleration: l.acceleration.Add(wind.Scale(l.windResponse))}
	// Three exact integer lanes preserve the direct prefix and high word
	// of the serial. The low word is already in First.
	meta := matrix.Vec3{matrix.Float(direct), matrix.Float(uint16(g.NextSerial >> 32)), matrix.Float(g.NextSerial >> 48)}
	if g.Plan.Event && g.Plan.Analytical {
		ptr.Acceleration = meta
	}
	if len(e.trace) != 0 {
		t := &e.trace[g.Tick%uint64(len(e.trace))]
		*t = *ptr
		t.Acceleration = meta
	}
	g.Live += emit
	g.NextSerial += uint64(emit)
	g.next = (g.next + 1) % len(g.history)
}

// EventTicks returns the maximum extra input records required by PackEvents.
func (s *GPUStream) EventTicks() int {
	if s.Parent == nil {
		return 0
	}
	return s.Parent.graph.records
}

// PackEvents snapshots the route table and the required windows from the
// lease's birth rings. Offsets are relative to the start of this table.
func (s *GPUStream) PackEvents(dst []GPUTick) int {
	return s.WriteEventTicks(func(at int, src []GPUTick) {
		copy(dst[at:], src)
	}, func(at int, seed, offset, count uint32) {
		dst[at].First = seed
		dst[at+1].First, dst[at+1].Count = offset, count
	})
}

// WriteEventTicks streams the event table to a renderer without requiring
// a temporary CPU copy when simulation and shader floats differ in width.
// The ticks passed to write are read-only and valid only during the call.
// patch updates the seed and history range of an already written header.
func (s *GPUStream) WriteEventTicks(write func(at int, ticks []GPUTick), patch func(at int, seed, offset, count uint32)) int {
	if s.Parent == nil {
		return 0
	}
	graph := s.Parent.graph
	write(0, graph.header)
	at := len(graph.header)
	nodes := graph.nodes
	if s.Plan.Analytical {
		nodes = nodes[1:]
	}
	for _, node := range nodes {
		src := &s.Parent.owner.streams[node.index]
		trace := src.events.trace
		n := min(uint64(node.ticks), s.Tick+1)
		patch(node.at, src.gpu.Seed, uint32(at), uint32(n))
		start := (s.Tick + 1 - n) % uint64(len(trace))
		first := min(int(n), len(trace)-int(start))
		write(at, trace[start:int(start)+first])
		if int(n) > first {
			write(at+first, trace[:int(n)-first])
		}
		at += int(n)
	}
	return at
}
