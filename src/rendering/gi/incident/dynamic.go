// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

// DynamicConfig bounds each world and the total retained CPU storage.
// MaxBytes excludes construction scratch, the caller's inputs and rendering.
type DynamicConfig struct {
	Directions int
	Cell       matrix.Float
	Orders     int
	MaxBytes   int
}

// Dynamic keeps at most the current and previous opaque snapshots. Repeated
// light changes use their resident visibility. Editing geometry can change
// the proposal density of every receiver, even without a ray intersection.
// Rebuild a changed snapshot before replacing the active one. Alternating
// door states can reuse both solutions. Serialize calls on a given instance.
type Dynamic struct {
	config            DynamicConfig
	current, previous *snapshot
	builds, reuses    uint64
}

type snapshot struct {
	faces  []Triangle
	levels []uint8
	field  *Field
}

func NewDynamic(config DynamicConfig) (*Dynamic, error) {
	if config.Directions < 1 || config.Directions > 4096 ||
		!(config.Cell >= .0001 && config.Cell <= 1e6) ||
		config.Orders < 1 || config.Orders > 16 || config.MaxBytes < int(unsafe.Sizeof(Dynamic{})) {
		return nil, errors.New("incident: invalid dynamic limits")
	}
	return &Dynamic{config: config}, nil
}

func (s *snapshot) matches(faces []Triangle, levels []uint8) bool {
	return s != nil && slices.Equal(s.faces, faces) && slices.Equal(s.levels, levels)
}

func (s *snapshot) bytes() int {
	if s == nil {
		return 0
	}
	return int(unsafe.Sizeof(*s)) + s.field.Bytes() + cap(s.faces)*int(unsafe.Sizeof(Triangle{})) + cap(s.levels)
}

// Bytes includes both snapshots and reserved light storage.
func (d *Dynamic) Bytes() int {
	return int(unsafe.Sizeof(*d)) + d.current.bytes() + d.previous.bytes()
}

// Revisions reports successful builds and returns to a cached snapshot.
func (d *Dynamic) Revisions() (builds, returns uint64) { return d.builds, d.reuses }

// Update returns the current borrowed chart and whether it needs publication.
// The previous result stays intact on error. Treat errors as a disabled
// contribution for this frame. Never display the old field over a new mesh.
func (d *Dynamic) Update(faces []Triangle, levels []uint8, lights []Point) ([]matrix.Vec3, bool, error) {
	if d.current.matches(faces, levels) {
		return d.current.field.Update(lights)
	}
	if d.previous.matches(faces, levels) {
		values, _, err := d.previous.field.Update(lights)
		if err != nil {
			return nil, false, err
		}
		d.current, d.previous = d.previous, d.current
		d.reuses++
		return values, true, nil
	}
	if len(lights) > 32 {
		return nil, false, errors.New("incident: more than 32 lights")
	}
	c := d.config
	f, err := NewGuidedPropagation(faces, levels, c.Directions, nil, c.Cell, c.Orders)
	if err != nil {
		return nil, false, err
	}
	f.lights = make([]Point, 0, 32)
	s := &snapshot{field: f, faces: slices.Clone(faces), levels: slices.Clone(levels)}
	if int(unsafe.Sizeof(*d))+s.bytes() > c.MaxBytes {
		return nil, false, errors.New("incident: dynamic snapshot exceeds storage limit")
	}
	result, _, err := f.Update(lights)
	if err != nil {
		return nil, false, err
	}
	d.previous, d.current = d.current, s
	if d.Bytes() > c.MaxBytes {
		d.previous = nil
	}
	d.builds++
	return result, true, nil
}
