// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// BakeSkyEnvironment uses the same optical model as a rendered view, without
// requiring a device, a camera or a frame capture. Beam points toward ground.
func BakeSkyEnvironment(a lighting.Atmosphere, beam matrix.Vec3) SkyEnvironment {
	var c atmosphereCache
	c.integrate(a, beam.Negative())
	return c.sky
}
