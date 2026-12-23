// Copyright (c) 2015-present Brent Farris. MIT License.

// Run from src with go run ../tools/gi-production/verify/streaming/main.go
// This host-only check bypasses Regions for its reference solves.
package main

import (
	"fmt"
	"math"
	"runtime"
	"runtime/debug"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi/incident"
)

const (
	side     = 16
	hitBatch = 4096
)

var cfg = incident.RegionConfig{
	MaxRegions: side * side, MaxGenerations: 8, MaxPins: 3, MaxBytes: 16 << 10,
	Directions: 64, Orders: 8, Cell: .15,
}

type room struct {
	in   incident.RegionInput
	want []matrix.Vec3
}

func checked(err, want error) {
	if err != want {
		panic(fmt.Sprintf("got %v, want %v", err, want))
	}
}

func solve(id int, edited bool) room {
	in := incident.RegionInput{Key: incident.RegionKey{ID: id}, Isolated: true}
	// Inward-facing walls. Vary dimensions, albedo, subdivision and sources.
	x, z := (id-1)%side, (id-1)/side
	a := matrix.Vec3{matrix.Float(128*x - 1024), 0, matrix.Float(128*z - 1024)}
	u := matrix.Vec3{matrix.Float(4 + x%4), 0, 0}
	v := matrix.Vec3{0, 3, 0}
	w := matrix.Vec3{0, 0, matrix.Float(4 + z%3)}
	wall := func(p, s, t matrix.Vec3) {
		b, d := p.Add(s), p.Add(t)
		c := b.Add(t)
		rho := matrix.Vec3{.4 + matrix.Float(z)/64, .35 + matrix.Float(x)/64, .6}
		n := uint8(3 + id%3)
		in.Faces = append(in.Faces, incident.Triangle{P: [3]matrix.Vec3{p, b, c}, Albedo: rho},
			incident.Triangle{P: [3]matrix.Vec3{p, c, d}, Albedo: rho})
		in.Levels = append(in.Levels, n, n)
	}
	wall(a, u, v)
	wall(a.Add(w), v, u)
	wall(a, v, w)
	wall(a.Add(u), w, v)
	wall(a, w, u)
	wall(a.Add(v), u, w)
	for i := 0; i < 1+id%3; i++ {
		in.Lights = append(in.Lights, incident.Point{
			Position: a.Add(matrix.Vec3{matrix.Float(1 + i), 2, 1.5}),
			Radiance: matrix.Vec3{2 + matrix.Float(id)/64, 3, 4}, Constant: 1, Quadratic: .5,
		})
	}
	if edited {
		in.Lights[0].Position[2] += 1
		in.Lights[0].Radiance[0] *= 2
	}
	f, err := incident.NewGuidedPropagation(in.Faces, in.Levels, cfg.Directions, nil, cfg.Cell, cfg.Orders)
	checked(err, nil)
	values, _, err := f.Update(in.Lights)
	checked(err, nil)
	if len(values) == 0 || values[0][0] <= 0 {
		panic("empty or dark room")
	}
	for _, rgb := range values {
		for _, n := range rgb {
			if !(n >= 0) || math.IsInf(float64(n), 0) {
				panic("invalid reference")
			}
		}
	}
	return room{in, values}
}

type samples []int64

func (s samples) report(name string) {
	slices.Sort(s)
	var sum int64
	for _, n := range s {
		sum += n
	}
	fmt.Printf("%s n=%d mean=%.1f p95=%d worst=%d\n", name, len(s), float64(sum)/float64(len(s)), s[(95*len(s)+99)/100-1], s[len(s)-1])
}

func replay(rooms, edits []room, memory bool) incident.RegionStats {
	cache, err := incident.NewRegions(cfg)
	checked(err, nil)
	base := cache.Stats().Bytes
	var cold, hits, returns, alloc, heap samples
	var before, after runtime.MemStats
	dst := make([]matrix.Vec3, 12*21)
	gen := make([]uint64, cfg.MaxRegions+1)
	var peakActive, peakPins, peakRetired, editsMade, refills, verified int
	var maxHeap uint64
	var timer chrono.HighResolutionTimer
	if memory {
		// Start each cold call with a clean heap. Keep uncollected
		// objects until the second sample to capture short-lived scratch.
		old := debug.SetGCPercent(-1)
		defer debug.SetGCPercent(old)
	}
	check := func() {
		s := cache.Stats()
		if s.Bytes < base || s.Bytes > s.PeakBytes || s.PeakBytes > cfg.MaxBytes ||
			s.Active+s.Retired > cfg.MaxGenerations || s.Pins > cfg.MaxPins || s.Retired > s.Pins {
			panic(s)
		}
		peakActive = max(peakActive, s.Active)
		peakPins = max(peakPins, s.Pins)
		peakRetired = max(peakRetired, s.Retired)
	}
	publish := func(r room, edit bool) {
		in := r.in
		id := in.Key.ID
		in.Key.Generation = gen[id]
		if !edit {
			// A refill must be missing but its watermark must survive.
			if gen[id] > 0 {
				_, err := cache.Pin(in.Key)
				checked(err, incident.ErrRegionMissing)
				checked(cache.Publish(in), incident.ErrRegionStale)
				refills++
			}
		} else {
			editsMade++
		}
		gen[id]++
		in.Key.Generation = gen[id]
		if memory {
			runtime.GC()
			runtime.ReadMemStats(&before)
		}
		timer.Start()
		err := cache.Publish(in)
		elapsed := timer.Elapsed().Nanoseconds()
		if memory {
			runtime.ReadMemStats(&after)
			if before.NumGC != after.NumGC {
				panic("collection inside allocation sample")
			}
			alloc = append(alloc, int64(after.TotalAlloc-before.TotalAlloc))
			heap = append(heap, int64(after.HeapAlloc)-int64(before.HeapAlloc))
			maxHeap = max(maxHeap, after.HeapAlloc)
		}
		checked(err, nil)
		cold = append(cold, elapsed)
		if !edit && gen[id] > 1 {
			returns = append(returns, elapsed)
		}
		if gen[id] > 1 {
			in.Key.Generation--
			_, err := cache.Pin(in.Key)
			checked(err, incident.ErrRegionStale)
		}
		check()
	}
	verify := func(r room, n int) {
		if n != len(r.want) || !slices.Equal(dst[:n], r.want) {
			panic(fmt.Sprintf("incorrect chart for room %d", r.in.Key.ID))
		}
		verified += n
	}
	read := func(r room, held, hit bool) incident.RegionPin {
		k := r.in.Key
		k.Generation = gen[k.ID]
		p, err := cache.Pin(k)
		checked(err, nil)
		check()
		n, err := p.CopyTo(dst)
		checked(err, nil)
		if !held {
			checked(p.Release(), nil)
		}
		verify(r, n)
		check()
		// A single read can fall below the host clock's resolution.
		// Batch only after independently checking this return.
		if hit && !memory {
			timer.Start()
			for range hitBatch {
				warm, err := cache.Pin(k)
				checked(err, nil)
				n, err = warm.CopyTo(dst)
				checked(err, nil)
				checked(warm.Release(), nil)
			}
			cost := timer.Elapsed().Nanoseconds()
			if cost == 0 {
				panic("unresolved timer")
			}
			hits = append(hits, cost)
			if n != len(r.want) || !slices.Equal(dst[:n], r.want) {
				panic("cached batch changed")
			}
		}
		return p
	}
	finish := func(p incident.RegionPin, r room) {
		n, err := p.CopyTo(dst)
		checked(err, nil)
		verify(r, n)
		checked(p.Release(), nil)
		check()
	}
	for row := range side {
		first := row*side + 1
		original := rooms[first]
		publish(original, false)
		old := read(original, true, false)
		publish(edits[row], true)
		fresh := read(edits[row], true, false)
		if s := cache.Stats(); s.Retired != 1 || s.Pins != 2 {
			panic(s)
		}
		rooms[first] = edits[row]
		for id := first + 1; id < first+side; id++ {
			publish(rooms[id], false)
			read(rooms[id], false, false)
			read(rooms[id-1], false, true)
		}
		read(rooms[first], false, true)
		finish(old, original)
		finish(fresh, edits[row])
	}
	// Jump seven rows at a time, then repeat the same eviction cycle.
	for range 2 {
		for j := range side {
			id := 1 + ((j*7)%side)*side
			publish(rooms[id], false)
			read(rooms[id], false, false)
			read(rooms[id], false, true)
		}
	}
	s := cache.Stats()
	if s.Retired != 0 || s.Pins != 0 || s.Evictions != uint64(cfg.MaxRegions+refills-s.Active) ||
		s.Misses != uint64(refills) || refills != 2*side || editsMade != side {
		panic(s)
	}
	// Independently sum the remaining chart payloads and drain the cache.
	charged, found := base, 0
	for id := 1; id <= cfg.MaxRegions; id++ {
		k := incident.RegionKey{ID: id, Generation: gen[id]}
		p, err := cache.Pin(k)
		if err == incident.ErrRegionMissing {
			continue
		}
		checked(err, nil)
		n, err := p.CopyTo(dst)
		checked(err, nil)
		verify(rooms[id], n)
		charged += n * int(unsafe.Sizeof(matrix.Vec3{}))
		found++
		checked(p.Release(), nil)
		checked(cache.Retire(k), nil)
		check()
	}
	if end := cache.Stats(); found != s.Active || charged != s.Bytes || end.Bytes != base || end.Active != 0 || end.Pins != 0 || end.Retired != 0 {
		panic(end)
	}
	if memory {
		alloc.report("Publish gross Go bytes")
		heap.report("Publish uncollected heap delta bytes")
		fmt.Printf("largest post-Publish Go heap snapshot=%d\n", maxHeap)
	} else {
		fmt.Printf("base=%d peakActive=%d peakRetired=%d peakHeld=%d edits=%d refills=%d sitesChecked=%d final=%+v\n", base, peakActive, peakRetired, peakPins, editsMade, refills, verified, s)
		cold.report("Publish ns")
		returns.report("refill Publish ns")
		hits.report(fmt.Sprintf("cached Pin+CopyTo+Release ns per %d", hitBatch))
	}
	return s
}

func main() {
	fmt.Printf("%s %s/%s GOMAXPROCS=%d %+v\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0), cfg)
	rooms := make([]room, cfg.MaxRegions+1)
	edits := make([]room, side)
	for id := 1; id <= cfg.MaxRegions; id++ {
		rooms[id] = solve(id, false)
	}
	for row := range side {
		id := row*side + 1
		edits[row] = solve(id, true)
		if slices.Equal(rooms[id].want, edits[row].want) {
			panic("unobservable edit")
		}
	}
	runtime.GC()
	timed := replay(slices.Clone(rooms), edits, false)
	runtime.GC()
	if replay(rooms, edits, true) != timed {
		panic("non-repeatable traversal")
	}
}
