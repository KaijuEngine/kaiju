// Copyright (c) 2015-present Brent Farris. MIT License.
package incident

import "kaijuengine.com/matrix"

// SurfaceQuery identifies a position on an original triangle without
// introducing a dependency between chart preparation and the ray solver.
// U and V are barycentric weights of the second and third vertices.
type SurfaceQuery struct {
	Face uint32
	U, V matrix.Float
}
