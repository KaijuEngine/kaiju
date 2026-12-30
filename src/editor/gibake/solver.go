// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"context"
	"fmt"
	"runtime"
	"sync"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// Result stores diffuse irradiance divided by pi, in constant, X, Y, Z
// order. Evaluate at a normal by linear combination, then clamp to zero.
// Visibility distances are +X, -X, +Y, -Y, +Z, -Z in world units. A clear
// ray has distance matrix.FloatMax.
type Result struct {
	Coefficients [4]matrix.Vec3
	Visibility   [6]matrix.Float
	Inside       bool
}

// Project the clamped-cosine kernel onto its first two spherical harmonic
// bands. In Cartesian form max(dot(N,L),0) becomes 1/4 + dot(N,L)/2.
// Integrate before clamping to retain the correct diffuse mean.
func (r *Result) accumulate(s Incident) {
	r.Coefficients[0].AddAssign(s.Energy.Scale(.25))
	for axis, d := range s.Direction {
		r.Coefficients[axis+1].AddAssign(s.Energy.Scale(.5 * d))
	}
}

func (t *transport) visibility(ctx context.Context, positions []matrix.Vec3, out []Result) error {
	t.rays = resizeSlice(t.rays, len(positions)*6)
	for i, p := range positions {
		for j := range 6 {
			var d matrix.Vec3
			d[j/2] = 1 - 2*matrix.Float(j%2)
			t.rays[i*6+j] = Ray{Origin: p, Direction: d, Limit: matrix.FloatMax}
		}
	}
	t.hits = resizeSlice(t.hits, len(t.rays))
	if err := t.query.trace(ctx, t.geometry, t.rays, t.hits, false); err != nil {
		return err
	}
	for i := range out {
		// Classify only if all six rays leave a back face. Open meshes and
		// single thin partitions must not invalidate exterior probes.
		inside := true
		for j := range 6 {
			h := t.hits[6*i+j]
			out[i].Visibility[j] = h.distance
			if h.distance == matrix.FloatMax || h.face.Dot(t.rays[6*i+j].Direction) <= 0 {
				inside = false
			}
		}
		out[i].Inside = inside
	}
	return nil
}

// Solve projects the same stream of directional samples that a surface
// receiver uses into probe coefficients. CPU workers own disjoint batches
// and local scratch. GPU submissions share a single queue. Progress is
// serialized and monotone, and failures never expose partially baked data.
func Solve(ctx context.Context, scene *Scene, tracer Tracer, positions []matrix.Vec3, settings lighting.BakedGI, progress func(done, total int)) ([]Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	g, err := newGeometry(scene, tracer)
	if err != nil {
		return nil, err
	}
	for i, p := range positions {
		if !finite(p) {
			return nil, fmt.Errorf("GI receiver %d: invalid position", i)
		}
	}
	settings = settings.Defaults("")
	dirs := directions(settings.Samples, settings.Seed)
	workers, batch := 1, 32768
	if _, ok := tracer.(*cpuTracer); ok {
		workers = runtime.GOMAXPROCS(0)
		if settings.Workers > 0 {
			workers = min(workers, settings.Workers)
		}
		batch = 1024
	}
	batch = max(batch, settings.Samples)
	count := batch / max(6, settings.Samples)
	workers = min(workers, (len(positions)+count-1)/count)
	out := make([]Result, len(positions))
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var lock sync.Mutex
	var wg sync.WaitGroup
	next, done := 0, 0
	for range workers {
		wg.Go(func() {
			t := transport{geometry: g, batch: batch}
			// Reserve the first wave once per worker. Subsequent bounces only
			// compact this storage. Skip receivers wholly inside solids.
			maxRays := count * settings.Samples
			t.rays = make([]Ray, 0, maxRays)
			t.paths = make([]pathState, 0, maxRays)
			active := make([]matrix.Vec3, 0, count)
			slots := make([]int, 0, count)
			var sub []Result
			t.emit = func(i int, s Incident) { sub[slots[i]].accumulate(s) }
			for ctx.Err() == nil {
				lock.Lock()
				start := next
				end := min(start+count, len(positions))
				next = end
				lock.Unlock()
				if start == end {
					return
				}
				sub = out[start:end]
				if err := t.visibility(ctx, positions[start:end], sub); err != nil {
					cancel(err)
					return
				}
				active, slots = active[:0], slots[:0]
				for i := range sub {
					if !sub[i].Inside {
						active = append(active, positions[start+i])
						slots = append(slots, i)
					}
				}
				if err := t.integrate(ctx, active, dirs, settings.Bounces, settings.Seed); err != nil {
					cancel(err)
					return
				}
				for i := range sub {
					for _, c := range sub[i].Coefficients {
						if !finite(c) {
							cancel(fmt.Errorf("GI receiver %d: non-finite lighting", start+i))
							return
						}
					}
				}
				if progress != nil {
					lock.Lock()
					done += len(sub)
					if ctx.Err() == nil {
						progress(done, len(positions))
					}
					lock.Unlock()
				}
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return out, nil
}
