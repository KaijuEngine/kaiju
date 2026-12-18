// Package visual2d defines the shared coordinate and asset conventions for 2D
// content. The same conversions run in authoring, picking and the game.
package visual2d

import (
	"errors"

	"kaijuengine.com/matrix"
)

// Frame describes an axis-aligned slice. Source and Trim use top-left pixel
// edges. Trim is the offset of the visible slice in the original logical Size.
// Pivot is in pixels relative to the untrimmed top left and may lie outside it.
type Frame struct {
	Source matrix.Vec4i `json:"source"`
	Size   matrix.Vec2i `json:"size"`
	Trim   matrix.Vec2i `json:"trim"`
	Pivot  matrix.Vec2  `json:"pivot"`
}

// Quad uses positive world dimensions. Center is relative to the authored
// pivot, before the entity transform. UVs follow kaiju.glsl's writeTexCoords.
type Quad struct {
	Center, Size matrix.Vec2
	UVs          matrix.Vec4
}

func finite(n matrix.Float) bool { return !matrix.IsNaN(n) && !matrix.IsInf(n, 0) }

// Quad maps a visible slice into its untrimmed frame. Flips reflect the
// center about the pivot and change the UV span without inverting geometry.
func (f Frame) Quad(texture matrix.Vec2i, pixelsPerUnit matrix.Float, flipX, flipY bool) (Quad, error) {
	if pixelsPerUnit <= 0 || !finite(pixelsPerUnit) {
		return Quad{}, errors.New("pixels per unit must be positive and finite")
	}
	var q Quad
	for i := range 2 {
		start, span := f.Source[i], f.Source[i+2]
		// Check bounds by subtraction so even extreme int32 inputs are safe.
		if start < 0 || span <= 0 || start > texture[i] || span > texture[i]-start ||
			f.Trim[i] < 0 || f.Trim[i] > f.Size[i] || span > f.Size[i]-f.Trim[i] || !finite(f.Pivot[i]) {
			return Quad{}, errors.New("invalid sprite source, trim, size or pivot")
		}
		extent := matrix.Float(span)
		q.Size[i] = extent / pixelsPerUnit
		q.Center[i] = (matrix.Float(f.Trim[i]) + extent/2 - f.Pivot[i]) / pixelsPerUnit
		if !finite(q.Size[i]) || !finite(q.Center[i]) {
			return Quad{}, errors.New("sprite exceeds world coordinate range")
		}
		if i == 1 {
			q.Center[i] = -q.Center[i]
			start = texture[i] - start - span
		}
		if (i == 0 && flipX) || (i == 1 && flipY) {
			q.Center[i] = -q.Center[i]
			start += span
			extent = -extent
		}
		q.UVs[i] = matrix.Float(start) / matrix.Float(texture[i])
		q.UVs[i+2] = extent / matrix.Float(texture[i])
	}
	return q, nil
}

// CellAt maps a grid-local point to the containing rectangular cell. Each
// cell includes its lower and left edges, including at negative coordinates.
func CellAt(point, origin, size matrix.Vec2) (matrix.Vec2i, bool) {
	var cell matrix.Vec2i
	for i := range 2 {
		if size[i] <= 0 || !finite(size[i]) {
			return matrix.Vec2i{}, false
		}
		n := matrix.Floor((point[i] - origin[i]) / size[i])
		if !finite(n) || n < -(1<<31) || n >= 1<<31 {
			return matrix.Vec2i{}, false
		}
		cell[i] = int32(n)
	}
	return cell, true
}
