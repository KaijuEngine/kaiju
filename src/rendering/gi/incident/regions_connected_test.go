// Copyright (c) 2015-present Brent Farris. MIT License.

package incident_test

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/incident"
)

// Two rooms share the z=1 plane. Only the upper room has a light and
// reflective material. The first two triangles measure incident light on
// the lower floor. The black divider, when present, blocks both directions.
func connectedRooms(generation uint64, sealed bool, power matrix.Float) incident.RegionInput {
	in := incident.RegionInput{Key: incident.RegionKey{ID: 3, Generation: generation}, Isolated: true}
	x, y, z := matrix.Vec3{4, 0, 0}, matrix.Vec3{0, 4, 0}, matrix.Vec3{0, 0, 1}
	a := matrix.Vec3{-2, -2, 0}
	black := matrix.Vec3{}
	quad := func(p, u, v, albedo matrix.Vec3) {
		in.Faces = append(in.Faces, dynamicQuad(p, u, v, albedo)...)
		in.Levels = append(in.Levels, 3, 3)
	}
	walls := func(p matrix.Vec3) {
		quad(p, y, z, black)
		quad(p.Add(x), z, y, black)
		quad(p, z, x, black)
		quad(p.Add(y), x, z, black)
	}
	quad(a, x, y, black)
	walls(a)
	quad(a.Add(z).Add(z), y, x, matrix.Vec3{.75, .5, .25})
	walls(a.Add(z))
	if sealed {
		quad(a.Add(z), x, y, black)
	}
	if power > 0 {
		in.Lights = []incident.Point{{Position: matrix.Vec3{0, 0, 1.5},
			Radiance: matrix.Vec3{power, power, power}, Constant: 1, Quadratic: .5}}
	}
	return in
}

// Test-only manifest for this fixed world. The caller asserts the exterior
// is closed. Neither half is isolated. Require every expected member and
// payload at the group generation before constructing one RegionInput.
type connectedPair struct {
	key               incident.RegionKey
	closed            bool
	upperFaces, lamps int
	parts             [2]incident.RegionInput
}

func splitRooms(in incident.RegionInput) connectedPair {
	if (len(in.Faces) != 20 && len(in.Faces) != 22) || len(in.Levels) != len(in.Faces) || len(in.Lights) > 1 {
		return connectedPair{}
	}
	p := connectedPair{key: in.Key, closed: in.Isolated, upperFaces: len(in.Faces) - 10, lamps: len(in.Lights)}
	p.parts[0] = incident.RegionInput{Key: incident.RegionKey{ID: 1, Generation: in.Key.Generation},
		Faces: in.Faces[:10:10], Levels: in.Levels[:10:10]}
	p.parts[1] = incident.RegionInput{Key: incident.RegionKey{ID: 2, Generation: in.Key.Generation},
		Faces: in.Faces[10:], Levels: in.Levels[10:], Lights: in.Lights}
	return p
}

func (p connectedPair) publish(r *incident.Regions) error {
	a, b := p.parts[0], p.parts[1]
	if !p.closed || p.key.ID != 3 || len(a.Faces) != 10 || len(b.Faces) != p.upperFaces ||
		len(a.Lights) != 0 || len(b.Lights) != p.lamps {
		return incident.ErrRegionTransport
	}
	for i, part := range p.parts {
		if part.Key.ID != i+1 || part.Key.Generation != p.key.Generation || len(part.Levels) != len(part.Faces) {
			return incident.ErrRegionTransport
		}
	}
	return r.Publish(incident.RegionInput{Key: p.key, Isolated: true, Faces: slices.Concat(a.Faces, b.Faces),
		Levels: slices.Concat(a.Levels, b.Levels), Lights: slices.Clone(b.Lights)})
}

func TestRegionsConnectedPair(t *testing.T) {
	cfg := regionConfig()
	cfg.MaxRegions, cfg.MaxGenerations, cfg.MaxPins = 5, 2, 2
	base := newRegions(t, cfg).Stats().Bytes
	cfg.MaxBytes = base + (20+22)*gi.Stride(3)*int(unsafe.Sizeof(matrix.Vec3{}))
	r := newRegions(t, cfg)
	read := func(pin incident.RegionPin, want []matrix.Vec3) {
		t.Helper()
		if !slices.Equal(readRoom(t, pin), want) {
			t.Fatal("group chart differs from fresh monolithic solve")
		}
	}
	probe := gi.Index(3, 1, 1)
	load := func(generation uint64, sealed bool, power matrix.Float) (incident.RegionPin, []matrix.Vec3) {
		t.Helper()
		input := connectedRooms(generation, sealed, power)
		regionCheck(t, splitRooms(input).publish(r), nil)
		whole := connectedRooms(generation, sealed, power)
		if !slices.Equal(input.Faces, whole.Faces) || !slices.Equal(input.Levels, whole.Levels) || !slices.Equal(input.Lights, whole.Lights) {
			t.Fatal("publication modified the caller's inputs")
		}
		f, err := incident.NewGuidedPropagation(whole.Faces, whole.Levels, cfg.Directions, nil, cfg.Cell, cfg.Orders)
		regionCheck(t, err, nil)
		want, _, err := f.Update(whole.Lights)
		regionCheck(t, err, nil)
		pin := pinRoom(t, r, input.Key)
		read(pin, want)
		t.Logf("generation %d sealed %t power %g sites %d floor %v", generation, sealed, power, len(want), want[probe])
		return pin, want
	}
	missing := func(generation uint64, want error) {
		t.Helper()
		_, err := r.Pin(incident.RegionKey{ID: 3, Generation: generation})
		regionCheck(t, err, want)
	}
	open, lit := load(1, false, 4)
	if !(lit[probe][0] > 0) {
		t.Fatal("no cross-boundary light on the opposite floor")
	}
	next := splitRooms(connectedRooms(2, true, 4))
	regionCheck(t, r.Publish(next.parts[0]), incident.ErrRegionTransport)
	for _, change := range []func(*connectedPair){
		func(p *connectedPair) { p.closed = false },
		func(p *connectedPair) { p.parts[1] = incident.RegionInput{} },
		func(p *connectedPair) { p.parts[0].Key.Generation-- },
		func(p *connectedPair) { p.parts[1].Key.ID = 1 },
		func(p *connectedPair) { p.parts[1].Faces = p.parts[1].Faces[:10] },
		func(p *connectedPair) { p.parts[1].Lights = nil },
	} {
		bad := next
		change(&bad)
		regionCheck(t, bad.publish(r), incident.ErrRegionTransport)
		missing(2, incident.ErrRegionMissing)
	}
	closed, dark := load(2, true, 4)
	checkBlack(t, dark[:2*gi.Stride(3)])
	missing(1, incident.ErrRegionStale)
	missing(2, incident.ErrRegionPressure)
	regionCheck(t, splitRooms(connectedRooms(3, false, 2)).publish(r), incident.ErrRegionPressure)
	read(open, lit)
	regionCheck(t, open.Release(), nil)
	before := r.Stats()
	// One slot is free, but the pinned sealed chart leaves only 20 faces.
	regionCheck(t, splitRooms(connectedRooms(3, true, 2)).publish(r), incident.ErrRegionPressure)
	if r.Stats() != before {
		t.Fatal("failed replacement displaced a chart")
	}
	missing(3, incident.ErrRegionMissing)
	dim, changed := load(3, false, 2)
	if !(changed[probe][0] > 0 && changed[probe][0] < lit[probe][0]) {
		t.Fatal("opposite floor did not track the weaker source")
	}
	read(closed, dark)
	regionCheck(t, closed.Release(), nil)
	removed, black := load(4, false, 0)
	checkBlack(t, black)
	read(dim, changed)
	regionCheck(t, dim.Release(), nil)
	regionCheck(t, r.Retire(incident.RegionKey{ID: 3, Generation: 4}), nil)
	missing(4, incident.ErrRegionMissing)
	reloaded, _ := load(5, false, 4)
	read(removed, black)
	regionCheck(t, removed.Release(), nil)
	read(reloaded, lit)
	regionCheck(t, reloaded.Release(), nil)
	regionCheck(t, r.Publish(room(4, 1)), nil)
	regionCheck(t, r.Publish(room(5, 1)), nil)
	missing(5, incident.ErrRegionMissing)
	regionCheck(t, splitRooms(connectedRooms(5, false, 4)).publish(r), incident.ErrRegionStale)
	refill, _ := load(6, false, 4)
	read(refill, lit)
	regionCheck(t, refill.Release(), nil)
	if s := r.Stats(); s.PeakBytes != cfg.MaxBytes || s.Evictions != 2 || s.Pins != 0 || s.Retired != 0 {
		t.Fatalf("unexpected connected residency %+v", s)
	}
	t.Logf("connected residency %+v, limit %d", r.Stats(), cfg.MaxBytes)
}
