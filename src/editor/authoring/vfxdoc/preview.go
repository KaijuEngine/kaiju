package vfxdoc

import (
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// PreviewOrigin gives editor and headless replays the same unit-radius
// horizontal orbit. Sampling by tick keeps scrubbing independent of frame rate.
func PreviewOrigin(center matrix.Vec3, tick int, moving bool) matrix.Vec3 {
	if !moving {
		return center
	}
	const period = 4 / vfx.Tick
	angle := matrix.Float(tick%period) * (2 * math.Pi / period)
	return center.Add(matrix.Vec3{matrix.Sin(angle), 0, -matrix.Cos(angle)})
}
