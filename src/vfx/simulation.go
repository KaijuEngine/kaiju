package vfx

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
)

// Tile boundaries are independent of worker count. Each tile can retire
// particles without touching another worker's data. The owner closes the
// remaining holes in a fixed order before appending the next generation.
const tileSize = 4096
const tilesPerJob = 16
const ballisticTilesPerJob = 32

// One scratch area per pool. Steps on leases of the same pool are serialized
// by the caller. All jobs complete before any sprite slice is published.
type simulation struct {
	threads          *concurrent.Threads
	job              concurrent.RangeJob
	run              func(start, end, chunk int)
	live             []int
	stream           *stream
	layer            *layerPlan
	center, dv, half matrix.Vec3
	seconds          matrix.Float
}

func (sim *simulation) reserve(p *Plan) {
	largest := 0
	for i := range p.layers {
		largest = max(largest, p.layers[i].capacity)
	}
	if largest > tileSize {
		sim.live = make([]int, (largest+tileSize-1)/tileSize)
	}
	if len(sim.live) > tilesPerJob {
		sim.run = sim.updateTiles
	}
}

// SetThreads enables parallel simulation on a borrowed, started worker pool.
// Pass nil to return to serial execution (the default). Call from the owning
// thread, outside Step and outside jobs on these workers. Stop the workers
// only after the last Step. Small layers always run on the calling thread.
func (p *Pool) SetThreads(threads *concurrent.Threads) {
	sim := &p.sim
	sim.threads = threads
	if threads != nil && sim.run != nil {
		// Warm the job closures and queue to the largest possible submission.
		jobs := min(threads.ThreadCount(), (len(sim.live)+tilesPerJob-1)/tilesPerJob)
		sim.job.Run(threads, jobs, 1, func(int, int, int) {})
	}
}

// update returns the end of the last tile's live range. Earlier tiles
// may still have gaps, recorded in live for the refill and pack stage.
func (sim *simulation) update(s *stream, l *layerPlan, origin, wind matrix.Vec3) int {
	n := len(s.life)
	if n == 0 {
		return 0
	}
	sim.stream, sim.layer = s, l
	sim.dv = l.acceleration.Add(wind.Scale(l.windResponse)).Scale(Tick)
	sim.half = sim.dv.Scale(0.5)
	if len(l.motion) != 0 {
		sim.center = origin.Add(l.offset)
		sim.seconds = matrix.Float(s.tickIndex%(1<<23)) * Tick
	}
	if n <= tileSize {
		return sim.updateTile(s.life, s.sprites)
	}
	tiles := (n + tileSize - 1) / tileSize
	perJob := tilesPerJob
	if len(l.motion) == 0 {
		perJob = ballisticTilesPerJob
	}
	if sim.threads != nil && tiles > perJob {
		sim.job.Run(sim.threads, tiles, perJob, sim.run)
	} else {
		sim.updateTiles(0, tiles, 0)
	}
	return sim.live[tiles-1] + (tiles-1)*tileSize
}

func (sim *simulation) updateTiles(start, end, _ int) {
	s := sim.stream
	// Revisit the most recently touched tiles first on alternate ticks.
	for k := start; k < end; k++ {
		j := k
		if s.tickIndex&1 != 0 {
			j = end - 1 - (k - start)
		}
		lo := j * tileSize
		hi := min(lo+tileSize, len(s.life))
		sim.live[j] = sim.updateTile(s.life[lo:hi], s.sprites[lo:hi])
	}
}

func (sim *simulation) updateTile(life []lifetime, sprites []Sprite) int {
	if len(sim.layer.motion) == 0 && len(life) >= 32 {
		return sim.ballistic(life, sprites)
	}
	return sim.updateScalar(life, sprites)
}

func (sim *simulation) updateScalar(life []lifetime, sprites []Sprite) int {
	now := uint32(sim.stream.tickIndex)
	l, half, dv := sim.layer, sim.half, sim.dv
	n := len(life)
	for i := 0; i < n; {
		lt := life[i]
		age := matrix.Float(now - lt.born)
		if age >= lt.duration {
			n--
			life[i], sprites[i] = life[n], sprites[n]
			continue
		}
		b := &sprites[i]
		if len(l.motion) != 0 {
			l.applyMotion(b, sim.seconds, sim.center)
		}
		b.Position[0] += (b.Velocity[0] + half[0]) * Tick
		b.Position[1] += (b.Velocity[1] + half[1]) * Tick
		b.Position[2] += (b.Velocity[2] + half[2]) * Tick
		b.Velocity.AddAssign(dv)
		l.style(b, age/lt.duration)
		i++
	}
	return n
}

// Fill each gap with runs of already updated survivors from the last
// nonempty tile. A full tile incurs no copying or per-sprite bookkeeping.
func (s *stream) pack(live []int) int {
	tail := len(live) - 1
	for j := 0; j < tail; j++ {
		dst := j*tileSize + live[j]
		end := (j + 1) * tileSize
		for dst < end {
			for tail > j && live[tail] == 0 {
				tail--
			}
			if tail == j {
				return dst
			}
			count := min(end-dst, live[tail])
			live[tail] -= count
			src := tail*tileSize + live[tail]
			copy(s.sprites[dst:dst+count], s.sprites[src:src+count])
			copy(s.life[dst:dst+count], s.life[src:src+count])
			dst += count
		}
	}
	return tail*tileSize + live[tail]
}
