// Copyright (c) 2015-present Brent Farris. MIT License.
package load_result

import "kaijuengine.com/matrix"

// Camera stores the source projection. YFov is in radians. A zero perspective
// far plane means infinite depth and a zero aspect follows the viewport.
type Camera struct {
	Name, Type   string
	Perspective  *struct{ AspectRatio, YFov, ZNear, ZFar float32 }
	Orthographic *struct{ XMag, YMag, ZNear, ZFar float32 }
}

// PunctualLight stores glTF radiometric settings. Cone angles are radians.
type PunctualLight struct {
	Name, Type       string
	Color            matrix.Vec3
	Intensity, Range float32
	Spot             struct{ InnerConeAngle, OuterConeAngle float32 }
}
