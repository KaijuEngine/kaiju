package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestSignedDistanceField(t *testing.T) {
	type v = matrix.Vec3
	field := SignedDistanceField{Distance: func(p v) matrix.Float { return p.Length() - 1 }}
	c := Collision{Shape: "scene"}
	query := field.Sweep
	from, to := v{-30, 0, 0}, v{70, 0, 0}
	hit, ok := c.sweep(from, to, query)
	checkContact(t, hit, ok, matrix.Vec3Left(), matrix.Vec3Left(), .29)
	hit, ok = field.Sweep(v{2, 0, 0}, v{1, 0, 0})
	checkContact(t, hit, ok, matrix.Vec3Right(), matrix.Vec3Right(), 1)
	hit, ok = field.Sweep(v{-2, .6, 0}, v{2, .6, 0})
	want := v{-.8, .6, 0}
	if !ok || !matrix.Vec3ApproxTo(hit.Position, want, .0002) || !matrix.Vec3ApproxTo(hit.Normal, want, .001) || matrix.Abs(hit.Normal.Length()-1) > .00001 {
		t.Fatalf("oblique contact %+v", hit)
	}
	for _, segment := range [][2]v{
		{{0, 0, 0}, {5, 0, 0}}, {{1, 0, 0}, {2, 0, 0}}, {{0, 2, 0}, {1, 2, 0}},
		{{2, 0, 0}, {1.1, 0, 0}}, {{1, 0, 0}, {1, 0, 0}},
	} {
		if _, ok := query(segment[0], segment[1]); ok {
			t.Fatalf("unexpected hit on %v", segment)
		}
	}
	if n := testing.AllocsPerRun(100, func() { c.sweep(from, to, query) }); n != 0 {
		t.Fatalf("SDF sweep allocated %v times", n)
	}
}

func TestSignedDistanceFieldBounds(t *testing.T) {
	type v = matrix.Vec3
	calls := 0
	field := SignedDistanceField{Distance: func(p v) matrix.Float {
		calls++
		return p.Y()
	}}
	if _, ok := field.Sweep(v{0, .01, 0}, v{100, .01, 0}); ok || calls != 64 {
		t.Fatalf("parallel trace took %d samples, hit %v", calls, ok)
	}
	field.Distance = func(p v) matrix.Float { return p.Y() - 100000 }
	hit, ok := field.Sweep(v{0, 100001, 0}, v{0, 99999, 0})
	checkContact(t, hit, ok, v{0, 100000, 0}, matrix.Vec3Up(), .5)
	for _, bad := range []SignedDistanceField{
		{}, {Distance: field.Distance, Epsilon: -1},
		{Distance: func(v) matrix.Float { return matrix.NaN() }},
		{Distance: func(v) matrix.Float { return 0 }},
		{Distance: func(p v) matrix.Float {
			if p.X() != 0 {
				return matrix.Inf(1)
			}
			return p.Y()
		}},
	} {
		if _, ok := bad.Sweep(matrix.Vec3Up(), matrix.Vec3Down()); ok {
			t.Fatal("invalid field produced a hit")
		}
	}
}
