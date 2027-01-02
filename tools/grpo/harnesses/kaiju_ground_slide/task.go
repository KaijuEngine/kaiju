package gameplay

import (
	"kaijuengine.com/matrix"
)

func Slide(v, n matrix.Vec3) matrix.Vec3 { return v.Subtract(n.Scale(v.Dot(n))) }
