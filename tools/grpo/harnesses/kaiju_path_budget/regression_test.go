package gameplay

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestRegression(t *testing.T) {
	a := []matrix.Vec3{{3, 4}, {3, 4}, {3, 4, 5}}
	for _, q := range []struct {
		d matrix.Float
		p matrix.Vec3
		i int
	}{{-1, matrix.Vec3{}, 0}, {5, a[0], 2}, {7, matrix.Vec3{3, 4, 2}, 2}, {12, a[2], 3}} {
		v, i := Advance(matrix.Vec3{}, a, q.d)
		if v != q.p || i != q.i {
			t.Error(v, i)
		}
	}
}
