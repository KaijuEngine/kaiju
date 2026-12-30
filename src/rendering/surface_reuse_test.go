// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestSoftwareGIReuse(t *testing.T) {
	t.Setenv("KAIJU_GI_REUSE", "1")
	var cache surfaceReuse
	e := rayEffects{filtered: true, raw: &geometryBlock{capacity: 1280 * 720 * 4}}
	for i := range e.history {
		e.history[i] = &geometryBlock{capacity: 1280 * 720 * 8}
	}
	data := rayLighting{raster: [4]uint32{1280, 720, 2, 1}}
	materials := rayMaterials{records: []uint32{1, 2, 3}}
	e.push.ao[2], e.push.shadows[3], e.push.filter[0] = 4, 2, 1
	revision := uint64(1)
	prepare := func(bank int, canRead, history, keepDisplay bool) {
		t.Helper()
		e.dst = bank
		e.push.ao[1] = 0
		e.push.filter[1] = 0
		if history {
			e.push.filter[1] = .85
		}
		e.motionReprojection = history
		e.prepareSurfaceReuse(&data, &cache, revision, &materials)
		want := matrix.Float(1 + bank)
		if canRead {
			want += 2
		}
		if e.push.ao[1] != want || (e.push.filter[1] > 0) != keepDisplay || e.motionReprojection != keepDisplay {
			t.Fatalf("expected bank mode %v, got %+v, motion %v", want, e.push, e.motionReprojection)
		}
	}
	prepare(0, false, false, false)
	prepare(1, true, true, true)
	// Submission parity and display history validity are independent.
	prepare(0, false, false, false)
	data.lights[2].radiation[1] = 4
	prepare(1, true, true, true)
	for _, change := range []func(){
		func() { data.lights[0].radiation[0] = 4 },
		func() { data.lights[0].position[0] = 2 },
		func() { e.push.sunlight[0] = .5 },
		func() { e.push.filter[0] = 0 },
		func() { data.raster[0] = 1279 },
	} {
		change()
		prepare(0, false, true, false)
		prepare(1, true, true, true)
	}
	// Repacking the material table must not discard accumulated display
	// samples while panning across changing visibility sets.
	for _, change := range []func(){
		func() { materials.records[1]++ },
		func() { materials.resetAtlas() },
		func() { revision++ },
	} {
		change()
		prepare(0, false, true, true)
		prepare(1, true, true, true)
	}
}

func TestSoftwareGIReuseCapacity(t *testing.T) {
	t.Setenv("KAIJU_GI_REUSE", "1")
	var cache surfaceReuse
	var materials rayMaterials
	var data rayLighting
	e := rayEffects{filtered: true, raw: &geometryBlock{}}
	e.push.ao[2], e.push.shadows[3] = 4, 2
	check := func(w, h uint32, capacity int, enabled bool) {
		t.Helper()
		e.raw.capacity = capacity
		data.raster = [4]uint32{w, h}
		e.push.ao[1] = 0
		e.prepareSurfaceReuse(&data, &cache, 1, &materials)
		if got := e.push.ao[1] != 0; got != enabled {
			t.Fatalf("size %dx%d capacity %d got %v", w, h, capacity, got)
		}
	}
	check(4, 4, 64, false) // missing destination
	e.history[0] = &geometryBlock{capacity: 16 * 8}
	check(4, 4, 60, true)
	check(4, 4, 59, false)
	check(5, 4, 80, false)
	// Two partial cells need 30 entries plus the counter pair. Check the
	// actual destination bank, including when only the raw buffer fits.
	e.history[0].capacity = 30 * 8
	check(5, 4, 120, false)
	e.history[0].capacity = 31 * 8
	check(5, 4, 120, true)
	e.dst = 1
	check(5, 4, 120, false)
	e.history[1] = &geometryBlock{capacity: 1280 * 720 * 8}
	check(1, 1, 4, false)
	check(1280, 720, 1280*720*4, true)
	e.push.filter[3] = 2
	check(4, 4, 64, false)
	e.push.filter[3] = 0
	e.filtered = false
	check(4, 4, 64, false)
	e.filtered = true
	e.push.ao[2] = 2
	check(4, 4, 64, false)
	e.push.ao[2] = 4
	t.Setenv("KAIJU_GI_REUSE", "0")
	check(4, 4, 64, false)
}
