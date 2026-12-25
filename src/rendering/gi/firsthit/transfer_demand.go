// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"slices"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// IntervalDemand owns one paged operator. Current marks the rows valid for
// the exact source vector used for the full donor solve. The underlying
// operator must not be updated independently.
type IntervalDemand struct {
	field   *Transfer
	current []bool
	full    bool
}

func NewIntervalDemand(faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query, offsets []uint32, pages [][]uint32) (*IntervalDemand, error) {
	t, err := NewIntervalPages(faces, materials, receivers, basis, offsets, pages)
	if err != nil {
		return nil, err
	}
	return &IntervalDemand{field: t, current: make([]bool, len(receivers))}, nil
}

func (d *IntervalDemand) Bytes() int {
	return int(unsafe.Sizeof(*d)) + cap(d.current) + d.field.Bytes()
}

// Update returns borrowed values in receiver order. Needed rows must
// include the entire reconstruction support of every potential fragment.
// A nil mask demands all rows. After a source change every other row is
// zero until first exposure. No-source frames gather the complete field
// once, including emissive surfaces, then reuse it across camera motion.
func (d *IntervalDemand) Update(lights []incident.Source, needed []bool) ([]matrix.Vec3, bool, error) {
	if d == nil || d.field == nil || needed != nil && len(needed) != len(d.current) {
		return nil, false, errors.New("firsthit: invalid demand mask")
	}
	t := d.field
	if len(lights) != 0 {
		dark := true
		for _, light := range lights {
			dark = dark && light.Radiance == (matrix.Vec3{})
		}
		if dark {
			// A moving zero-intensity lamp cannot change any donor.
			// Never let canonicalization bypass source validation.
			var hdr [headerWords]uint32
			if _, err := updateHeader(hdr[:], t.Donors(), 0, lights, 1, 1, 0); err != nil {
				return nil, false, err
			}
			lights = nil
		}
	}
	full := needed == nil || len(lights) == 0
	if !t.valid || !slices.Equal(lights, t.sources[:t.count]) {
		if _, err := t.relight(lights); err != nil {
			return nil, false, err
		}
		clear(d.current)
		if !full {
			clear(t.values)
		}
	} else {
		if d.full {
			return t.values, false, nil
		}
		i := 0
		for i < len(d.current) && (d.current[i] || !full && !needed[i]) {
			i++
		}
		if i == len(d.current) {
			return t.values, false, nil
		}
	}
	var failed atomic.Bool
	t.updateBatches(len(t.values), 64, func(start, end int) {
		for i := start; i < end; {
			if d.current[i] || !full && !needed[i] {
				i++
				continue
			}
			first := i
			for i < end && !d.current[i] && (full || needed[i]) {
				d.current[i] = true
				i++
			}
			if !t.gatherIntervals(first, i) {
				failed.Store(true)
				return
			}
		}
	})
	t.valid = !failed.Load()
	d.full = full
	if !t.valid {
		return nil, false, errors.New("firsthit: demanded transfer outside publication range")
	}
	return t.values, true, nil
}
