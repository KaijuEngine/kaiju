// Copyright (c) 2015-present Brent Farris. MIT License.

package incident_test

import (
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func regionConfig() incident.RegionConfig {
	return incident.RegionConfig{
		Directions: 32, Cell: .2, Orders: 3,
		MaxBytes: 1 << 20, MaxRegions: 128, MaxGenerations: 4, MaxPins: 3,
	}
}

// Closed opaque rooms in local coordinates. Vary source strength and
// wall reflectance so a chart from another room is observably wrong.
func room(id int, generation uint64) incident.RegionInput {
	in := incident.RegionInput{Key: incident.RegionKey{ID: id, Generation: generation}, Isolated: true}
	a, u, v, w := matrix.Vec3{}, matrix.Vec3{5, 0, 0}, matrix.Vec3{0, 3, 0}, matrix.Vec3{0, 0, 4}
	wall := func(p, x, y matrix.Vec3) {
		in.Faces = append(in.Faces, dynamicQuad(p, x, y, matrix.Vec3{.55, .45, .2 + matrix.Float(id%7)/10})...)
		in.Levels = append(in.Levels, 2, 2)
	}
	wall(a, u, v)
	wall(w, v, u)
	wall(a, v, w)
	wall(u, w, v)
	wall(a, w, u)
	wall(v, u, w)
	in.Lights = []incident.Point{{
		Position: matrix.Vec3{2, 2, 1}, Radiance: matrix.Vec3{2 + matrix.Float(id)/10, 3, 5},
		Constant: 1, Quadratic: .5,
	}}
	return in
}

func newRegions(t *testing.T, cfg incident.RegionConfig) *incident.Regions {
	t.Helper()
	r, err := incident.NewRegions(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func regionCheck(t *testing.T, got, want error) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func pinRoom(t *testing.T, r *incident.Regions, k incident.RegionKey) incident.RegionPin {
	t.Helper()
	p, err := r.Pin(k)
	regionCheck(t, err, nil)
	return p
}

func readRoom(t *testing.T, p incident.RegionPin) []matrix.Vec3 {
	t.Helper()
	n, err := p.CopyTo(nil)
	regionCheck(t, err, nil)
	dst := make([]matrix.Vec3, n)
	written, err := p.CopyTo(dst)
	if err != nil || written != n || n == 0 {
		t.Fatalf("read %d/%d sites, %v", written, n, err)
	}
	return dst
}

func TestRegionsTraversal(t *testing.T) {
	cfg := regionConfig()
	r := newRegions(t, cfg)
	type frame struct {
		pin  incident.RegionPin
		want []matrix.Vec3
	}
	pending := make([]frame, 0, cfg.MaxPins)
	complete := func() {
		t.Helper()
		if !slices.Equal(readRoom(t, pending[0].pin), pending[0].want) {
			t.Fatal("pending frame changed")
		}
		regionCheck(t, pending[0].pin.Release(), nil)
		pending = pending[1:]
	}
	var generations [129]uint64
	route := make([]int, 24)
	for i := range route {
		route[i] = i + 1
	}
	route = append(route, 128, 127, 126, 1, 2, 3, 24, 128, 1)
	for _, id := range route {
		generations[id]++
		in := room(id, generations[id])
		_, err := r.Pin(in.Key)
		regionCheck(t, err, incident.ErrRegionMissing)
		if generations[id] > 1 {
			old := room(id, generations[id]-1)
			_, err = r.Pin(old.Key)
			regionCheck(t, err, incident.ErrRegionMissing)
			regionCheck(t, r.Publish(old), incident.ErrRegionStale)
		}
		regionCheck(t, r.Publish(in), nil)
		f, err := incident.NewGuidedPropagation(in.Faces, in.Levels, cfg.Directions, nil, cfg.Cell, cfg.Orders)
		regionCheck(t, err, nil)
		want, _, err := f.Update(in.Lights)
		regionCheck(t, err, nil)
		p := pinRoom(t, r, in.Key)
		if want[0][0] <= 0 || !slices.Equal(readRoom(t, p), want) {
			t.Fatalf("room %v differs from fresh solve or is black", in.Key)
		}
		pending = append(pending, frame{p, want})
		if len(pending) == cfg.MaxPins {
			complete()
		}
	}
	for len(pending) != 0 {
		complete()
	}
	s := r.Stats()
	if s.Evictions != uint64(len(route)-cfg.MaxGenerations) || s.PeakBytes > cfg.MaxBytes ||
		s.Pins != 0 || s.Retired != 0 || s.Active != cfg.MaxGenerations || s.Misses != uint64(len(route)+6) {
		t.Fatalf("unexpected traversal counts %+v", s)
	}
	t.Logf("visits %d, final %+v", len(route), s)
}

func TestRegionsRetirePending(t *testing.T) {
	cfg := regionConfig()
	cfg.MaxGenerations = 2
	r := newRegions(t, cfg)
	base := r.Stats().Bytes
	in := room(1, 1)
	regionCheck(t, r.Publish(in), nil)
	p, q := pinRoom(t, r, in.Key), pinRoom(t, r, in.Key)
	copyOfP := p
	lit := readRoom(t, p)
	clear(in.Faces)
	clear(in.Lights)
	black := room(1, 2)
	black.Lights = nil
	regionCheck(t, r.Publish(black), nil)
	_, err := r.Pin(in.Key)
	regionCheck(t, err, incident.ErrRegionStale)
	regionCheck(t, r.Retire(in.Key), incident.ErrRegionStale)
	b := pinRoom(t, r, black.Key)
	checkBlack(t, readRoom(t, b))
	_, err = r.Pin(black.Key)
	regionCheck(t, err, incident.ErrRegionPressure)
	regionCheck(t, r.Publish(room(2, 1)), incident.ErrRegionPressure)
	regionCheck(t, p.Release(), nil)
	another := pinRoom(t, r, black.Key)
	regionCheck(t, copyOfP.Release(), incident.ErrRegionReleased)
	_, err = copyOfP.CopyTo(nil)
	regionCheck(t, err, incident.ErrRegionReleased)
	regionCheck(t, r.Retire(black.Key), nil)
	_, err = r.Pin(black.Key)
	regionCheck(t, err, incident.ErrRegionMissing)
	if s := r.Stats(); s.Retired != 2 || s.Active != 0 || s.Pins != 3 {
		t.Fatalf("forgot retired charts %+v", s)
	}
	if !slices.Equal(lit, readRoom(t, q)) {
		t.Fatal("old frame lost illumination")
	}
	checkBlack(t, readRoom(t, another))
	for _, p := range []incident.RegionPin{b, q, another} {
		regionCheck(t, p.Release(), nil)
	}
	if s := r.Stats(); s.Bytes != base || s.Pins != 0 || s.Retired != 0 {
		t.Fatalf("leaked retirement %+v", s)
	}
	regionCheck(t, r.Publish(black), incident.ErrRegionStale)
	regionCheck(t, r.Publish(room(2, 1)), nil)
}

func TestRegionsBytePressure(t *testing.T) {
	cfg := regionConfig()
	probe := newRegions(t, cfg)
	base := probe.Stats().Bytes
	regionCheck(t, probe.Publish(room(1, 1)), nil)
	single := probe.Stats().Bytes - base
	cfg.MaxBytes = base + 2*single
	r := newRegions(t, cfg)
	a, b, c := room(1, 1), room(2, 1), room(3, 1)
	regionCheck(t, r.Publish(a), nil)
	regionCheck(t, r.Publish(b), nil)
	regionCheck(t, pinRoom(t, r, a.Key).Release(), nil)
	regionCheck(t, r.Publish(c), nil)
	_, err := r.Pin(b.Key)
	regionCheck(t, err, incident.ErrRegionMissing)
	p := pinRoom(t, r, a.Key)
	large := room(1, 2)
	for i := range large.Levels {
		large.Levels[i] = 3 // 10 sites per face instead of 6
	}
	before := r.Stats()
	regionCheck(t, r.Publish(large), incident.ErrRegionPressure)
	if before != r.Stats() || before.Bytes != cfg.MaxBytes {
		t.Fatal("failed replacement disrupted the working set")
	}
	regionCheck(t, p.Release(), nil)
	regionCheck(t, r.Publish(large), nil)
	if s := r.Stats(); s.PeakBytes != cfg.MaxBytes || s.Active != 1 || s.Evictions != 2 {
		t.Fatalf("bad byte cap %+v", s)
	}
	cfg.MaxBytes = base + single - 1
	regionCheck(t, newRegions(t, cfg).Publish(a), incident.ErrRegionPressure)
}

func TestRegionsInvalid(t *testing.T) {
	cfg := regionConfig()
	r := newRegions(t, cfg)
	for _, k := range []incident.RegionKey{{}, {ID: 1}, {ID: -1, Generation: 1}, {ID: 129, Generation: 1}} {
		_, err := r.Pin(k)
		regionCheck(t, err, incident.ErrRegionIdentity)
		regionCheck(t, r.Retire(k), incident.ErrRegionIdentity)
		regionCheck(t, r.Publish(incident.RegionInput{Key: k}), incident.ErrRegionIdentity)
	}
	for _, field := range []*int{&cfg.MaxBytes, &cfg.MaxRegions, &cfg.MaxGenerations, &cfg.MaxPins, &cfg.Directions, &cfg.Orders} {
		old := *field
		*field = 0
		if _, err := incident.NewRegions(cfg); err == nil {
			t.Fatal("accepted empty limit")
		}
		*field = old
	}
	in := room(1, 1)
	regionCheck(t, r.Publish(in), nil)
	next := room(1, 2)
	next.Isolated = false
	regionCheck(t, r.Publish(next), incident.ErrRegionTransport)
	next.Isolated = true
	next.Lights[0].Constant = -1
	if r.Publish(next) == nil {
		t.Fatal("accepted invalid light")
	}
	_, err := r.Pin(next.Key)
	regionCheck(t, err, incident.ErrRegionMissing)
	p := pinRoom(t, r, in.Key)
	dst := []matrix.Vec3{{-1, 0, 0}}
	if _, err := p.CopyTo(dst); err == nil || dst[0][0] != -1 {
		t.Fatal("partial copy")
	}
	regionCheck(t, p.Release(), nil)
	regionCheck(t, incident.RegionPin{}.Release(), incident.ErrRegionReleased)
}

func TestRegionsConcurrentCompletion(t *testing.T) {
	r := newRegions(t, regionConfig())
	in := room(3, 1)
	regionCheck(t, r.Publish(in), nil)
	p := pinRoom(t, r, in.Key)
	ref := readRoom(t, p)
	var tasks sync.WaitGroup
	tasks.Go(func() {
		for generation := uint64(2); generation <= 10; generation++ {
			if err := r.Publish(room(3, generation)); err != nil {
				t.Error(err)
			}
		}
	})
	tasks.Go(func() {
		for range 100 {
			dst := make([]matrix.Vec3, len(ref))
			if _, err := p.CopyTo(dst); err != nil || !slices.Equal(dst, ref) {
				t.Error("corrupted pinned frame", err)
			}
		}
		if err := p.Release(); err != nil {
			t.Error(err)
		}
	})
	tasks.Wait()
	if s := r.Stats(); s.Pins != 0 || s.Active != 1 || s.Retired != 0 {
		t.Fatalf("bad completion %+v", s)
	}
}
