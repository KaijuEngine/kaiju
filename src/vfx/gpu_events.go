package vfx

import "kaijuengine.com/matrix"

// GPUEvent describes the source of an analytical secondary emitter. The
// device reconstructs the event frame from the original spawn seed, serial
// and origin. It needs neither a parent dispatch nor a parent draw this frame.
type GPUEvent struct {
	Velocity, Spread, Acceleration, ChildAcceleration matrix.Vec3
	Radius, Inherit, Age                              matrix.Float
	Spawn, Seed, Count                                uint32
	pending                                           GPUTick
	serial                                            uint64
}

func (e *eventPlan) gpuRoute() (route, bool) {
	if len(e.birth) == 1 {
		return e.birth[0], false
	}
	return e.death[0], true
}

// A single birth or death rule has one contiguous parent serial range
// per tick. General graphs, callbacks and mixed emitters stay together on
// the CPU. Only a pure receiver can reuse its history for the parent IDs.
func (p *Plan) gpuEventPair(i, minCapacity int) (req GPURequirements, other int, pair GPURequirements, ok bool) {
	src := i
	if e := p.layers[i].events; e.budget != 0 {
		if len(e.sources) != 1 {
			return
		}
		src = e.sources[0]
	}
	producer := &p.layers[src]
	e := producer.events
	if e.budget != 0 || len(e.birth)+len(e.death) != 1 {
		return
	}
	r, _ := e.gpuRoute()
	receiver := &p.layers[r.dest]
	d := receiver.events
	if (i != src && i != r.dest) || len(d.sources) != 1 || len(d.birth)+len(d.death) != 0 ||
		receiver.rate != 0 || len(receiver.emission.bursts) != 0 {
		return
	}
	for _, l := range [...]*layerPlan{producer, receiver} {
		ev := l.events
		if ev.trigger || ev.collider.Shape != "" || len(ev.distance)+len(ev.collision)+len(ev.threshold) > 0 ||
			!l.gpuEligible(minCapacity) || !l.analytical() || l.lifetime[0] != l.lifetime[1] ||
			l.strip.segments != 0 || l.bindings != nil {
			return
		}
	}
	requirements := func(index int) GPURequirements {
		l := &p.layers[index]
		return GPURequirements{Event: index == r.dest, Analytical: true, Capacity: l.capacity,
			HistoryCapacity: max(1, int(matrix.Ceil(l.lifetime[1]*tickRate)))}
	}
	other = src
	if i == src {
		other = r.dest
	}
	return requirements(i), other, requirements(other), true
}

func (s *slot) newGPUEvent(l *layerPlan) *GPUEvent {
	src := &s.streams[l.events.sources[0]]
	p := src.gpu.Plan
	r, death := src.plan.events.gpuRoute()
	e := &GPUEvent{Velocity: p.Velocity, Spread: p.Spread, Acceleration: src.plan.acceleration,
		ChildAcceleration: l.acceleration, Radius: p.Radius, Spawn: p.Spawn,
		Count: uint32(r.count), Inherit: r.inherit}
	if death {
		// Death fires before integration, at the last visible position.
		e.Age = matrix.Float(src.gpu.HistoryCapacity() - 1)
	}
	return e
}

func (s *stream) tickGPUEvents(l *layerPlan, origin, wind matrix.Vec3) {
	g := s.gpu
	if !g.Plan.Event {
		r, death := l.events.gpuRoute()
		dst := s.events.owner.streams[r.dest].gpu.Parent
		dst.Seed = g.Seed
		idx := g.next
		if death {
			dst.pending = GPUTick{}
			if g.used == len(g.history) {
				dst.pending = g.history[idx]
				dst.serial = g.NextSerial - uint64(g.Live)
			}
		}
		s.tickGPU(l, origin, wind)
		if !death {
			dst.pending = g.history[idx]
			dst.serial = g.NextSerial - uint64(dst.pending.Count)
		}
		return
	}

	// The source always ticks first, including when a receiver appears
	// earlier in the asset. Bound the product before narrowing it to int.
	e := g.Parent
	g.Tick = s.tickIndex
	s.tickIndex++
	ptr := &g.history[g.next]
	if g.used == len(g.history) {
		g.Live -= int(ptr.Count)
	} else {
		g.used++
	}
	due := uint64(e.pending.Count) * uint64(e.Count)
	if s.events.owner.stopEvents {
		due = 0
	}
	emit := min(due, uint64(l.events.budget), uint64(l.capacity-g.Live))
	s.dropped += due - emit
	// Constant acceleration lives in GPUEvent. Three exact 22-bit integer
	// lanes fit the full source serial without denormal or NaN bit patterns.
	const mask = 1<<22 - 1
	serial := matrix.Vec3{matrix.Float(e.serial & mask), matrix.Float((e.serial >> 22) & mask), matrix.Float(e.serial >> 44)}
	*ptr = GPUTick{Origin: e.pending.Origin.Add(l.offset), First: uint32(g.NextSerial),
		Acceleration: serial, Count: uint32(emit)}
	g.Live += int(emit)
	g.NextSerial += emit
	g.next = (g.next + 1) % len(g.history)
}
