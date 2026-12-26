// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/tinybvh"
)

// Shift refreshes a resident scene before packing a moved grid. The caller
// supplies immutable placement-local faces for concurrent reads. Missing
// placements and small scenes can use the regular serial collector instead.
// The returned scratch estimate covers job records and private cell tables.
func (c *RigidCache) Shift(v Volume, placements []tinybvh.Instance, face func(placement, triangle int) Face) (int, error) {
	if c.volume == v || len(c.objects) < 2 || runtime.GOMAXPROCS(0) < 2 {
		return 0, nil
	}
	if check, err := Around(v.Center, v.Step, v.Levels); err != nil || check != v || face == nil {
		return 0, errors.New("patches: invalid rigid shift")
	}
	// Keep an independent index table per worker, bounded to 54 MiB
	// across twelve workers at the maximum six cascade levels.
	type job struct {
		index, count int
		object       rigidObject
		err          error
	}
	next := RigidCache{volume: v, objects: make(map[tinybvh.Instance]rigidObject, len(c.objects))}
	jobs := make([]job, 0, len(c.objects))
	for i, p := range placements {
		if _, exists := next.objects[p]; exists {
			continue
		}
		obj, ok := c.objects[p]
		if !ok {
			return 0, nil
		}
		next.objects[p] = obj
		jobs = append(jobs, job{index: i, count: p.BLAS.PrimitiveCount(), object: obj})
	}
	if len(jobs) < 2 {
		return 0, nil
	}
	// Large meshes start first. Only the private per-placement refresh is
	// unordered. collectRigid still reduces candidates in placement order.
	slices.SortFunc(jobs, func(a, b job) int { return b.count - a.count })
	move := movement(c.volume, v)
	workers := min(runtime.GOMAXPROCS(0), 12, len(jobs))
	words := v.Levels * cells * orientations
	scratch := workers*words*4 + cap(jobs)*int(unsafe.Sizeof(job{}))
	var cursor atomic.Int32
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			ids := make([]uint32, words)
			for {
				i := int(cursor.Add(1)) - 1
				if i >= len(jobs) {
					return
				}
				j := &jobs[i]
				get := func(tri int) (Face, MappedFace) {
					return face(j.index, tri), MappedFace{}
				}
				j.err = j.object.refresh(v, &move, 0, j.count, get, ids)
				if j.err != nil {
					return
				}
			}
		})
	}
	group.Wait()
	for i := range jobs {
		j := &jobs[i]
		if j.err != nil {
			return scratch, j.err
		}
		next.objects[placements[j.index]] = j.object
		next.Bytes += j.object.bytes()
		next.Reused += j.count
	}
	*c = next
	return scratch, nil
}
