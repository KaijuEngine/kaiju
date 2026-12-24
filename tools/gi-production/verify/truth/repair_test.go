// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"math"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

// Ignore donor renumbering, but require the same ordered weights, donor
// geometry and hit locations. Even matching rows may need new visibility,
// lighting and propagation. This is an optimistic test of full-row reuse.
func TestGalleryRepairCeiling(t *testing.T) {
	type link struct {
		Face          uint64
		World, Weight [3]uint32
	}
	read := func(open bool) [][]link {
		field := reflect.ValueOf(galleryColdBuild(t, open, false)()).Elem()
		center := field.FieldByName("center")
		cache := field.FieldByName("cache").Elem()
		donors, rows := cache.FieldByName("donors"), cache.FieldByName("rows")
		if rows.Len() != 6228 {
			t.Fatal("unexpected number of sites", rows.Len())
		}
		out := make([][]link, rows.Len())
		for i := range out {
			row := rows.Index(i)
			indices, weights := row.FieldByName("indices"), row.FieldByName("reflectance")
			if indices.Len() != weights.Len() {
				t.Fatal("incomplete cached row")
			}
			out[i] = make([]link, indices.Len())
			for j := range out[i] {
				h := donors.Index(int(indices.Index(j).Uint()))
				v := &out[i][j]
				v.Face = h.FieldByName("face").Uint()
				for axis := range 3 {
					p := matrix.Float(h.FieldByName("position").Index(axis).Float()) + matrix.Float(center.Index(axis).Float())
					v.World[axis] = math.Float32bits(float32(p))
					v.Weight[axis] = math.Float32bits(float32(weights.Index(j).Index(axis).Float()))
				}
			}
		}
		t.Logf("open=%v center=(%g,%g,%g)", open, center.Index(0).Float(), center.Index(1).Float(), center.Index(2).Float())
		return out
	}
	a, b := read(false), read(true)
	var empty, nonempty, sameLength, sameFaces, sameWeights, exact, links, reusable, lengthBound int
	for i, row := range b {
		links += len(row)
		if len(row) == 0 {
			if len(a[i]) == 0 {
				empty++
			}
			continue
		}
		nonempty++
		if len(a[i]) != len(row) {
			continue
		}
		sameLength++
		lengthBound += len(row)
		faces, weights, positions := true, true, true
		for j, v := range row {
			u := a[i][j]
			faces = faces && u.Face == v.Face
			weights = weights && u.Weight == v.Weight
			positions = positions && u.World == v.World
		}
		if !faces {
			continue
		}
		sameFaces++
		if !weights {
			continue
		}
		sameWeights++
		if !positions {
			continue
		}
		exact++
		reusable += len(row)
	}
	if links == 0 || nonempty == 0 {
		t.Fatal("no measured signal")
	}
	t.Logf("both_empty=%d open_nonempty=%d same_length=%d plus_faces=%d plus_weights=%d plus_positions=%d", empty, nonempty, sameLength, sameFaces, sameWeights, exact)
	t.Logf("open_links=%d same_length_links=%d exact_links=%d reusable=%.6f%%", links, lengthBound, reusable, 100*float64(reusable)/float64(links))
}
