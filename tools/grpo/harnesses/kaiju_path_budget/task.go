package gameplay

import (
	"kaijuengine.com/matrix"
)

func Advance(p matrix.Vec3, path []matrix.Vec3, d matrix.Float) (matrix.Vec3, int) {
	if len(path) == 0 {
		return p, 0
	}
	return path[0], 1
}
