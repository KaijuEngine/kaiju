// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestWindowBarriers(t *testing.T) {
	for axis := range 3 {
		a := matrix.Vec3{1, 1, 1}
		b, c := a, a
		b[(axis+1)%3] += 2
		c[(axis+2)%3] += 3
		d := b.Add(c).Subtract(a)
		tri := func(x, y, z matrix.Vec3) incident.Triangle { return incident.Triangle{P: [3]matrix.Vec3{x, y, z}} }
		test := func(want []bool, f ...incident.Triangle) {
			t.Helper()
			if got := WindowBarriers(f); !slices.Equal(got, want) {
				t.Fatalf("axis %d got %v want %v", axis, got, want)
			}
		}
		test([]bool{true, true, true}, tri(a, b, d), tri(d, b, a), tri(a, c, d))
		test([]bool{true, true}, tri(c, a, b), tri(d, c, b))
		test([]bool{false, false}, tri(a, b, d), tri(d, b, a))
		shift := a
		shift[(axis+1)%3] += 0x1p-23
		test([]bool{false, false}, tri(a, b, d), tri(shift, c, d))
		c[axis] += 0x1p-23
		test([]bool{false, false}, tri(a, b, d), tri(a, c, d))
	}
}
