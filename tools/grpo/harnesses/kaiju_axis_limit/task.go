package gameplay

import (
	"kaijuengine.com/matrix"
)

func Velocity(v matrix.Vec2, s matrix.Float) matrix.Vec3 { return matrix.Vec3{v[0] * s, 0, v[1] * s} }
