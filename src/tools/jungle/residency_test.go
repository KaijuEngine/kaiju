package jungle

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestPathWindowRetainsTurnAndAdjacentLevels(t *testing.T) {
	c := Camera{Width: 200, Height: 200, VerticalFOV: 90, Near: .1, Far: 100, Path: []Pose{
		{Forward: matrix.Vec3{0, 0, -1}, Up: matrix.Vec3Up()},
		{Eye: matrix.Vec3{2, 0, 0}, Forward: matrix.Vec3{1, 0, 0}, Up: matrix.Vec3Up()},
	}}
	m := Mesh{Low: matrix.Vec3{-.6, -.8, 0}, High: matrix.Vec3{.6, .8, 0}, Triangles: 500}
	// The second camera sees a radius of 12.5 px. The first sees a
	// radius of 10 px if the object were in its field of view.
	world := matrix.Mat4Identity()
	world[12] = 10
	tiers, n := c.Window(0).Tiers(m, []matrix.Mat4{world})
	if n != 1 || len(tiers[0].Models) != 1 || len(tiers[1].Models) != 1 || tiers[0].CastsShadow {
		t.Fatalf("incorrect loading volume or detail crossover: %+v", tiers)
	}
	for _, tier := range tiers[2:] {
		if len(tier.Models) != 0 {
			t.Fatalf("staged unreachable level: %+v", tier)
		}
	}
}
