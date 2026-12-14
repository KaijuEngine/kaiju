package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestCollisionGeometryValidation(t *testing.T) {
	for _, c := range []Collision{
		{}, {Shape: "plane"}, {Shape: "sphere", Radius: 2, Response: "slide", Friction: .7},
		{Shape: "box", HalfExtents: matrix.Vec3One(), Response: "bounce", Restitution: .4}, {Shape: "scene"},
	} {
		if err := c.validate(); err != nil {
			t.Fatalf("rejected %+v: %v", c, err)
		}
	}
	for _, c := range []Collision{
		{Shape: "disk"}, {Response: "kill"}, {Shape: "plane", Response: "pass"},
		{Shape: "scene", Center: matrix.Vec3One()}, {Shape: "plane", Center: matrix.Vec3{0, matrix.Inf(1), 0}},
		{Shape: "plane", Normal: matrix.Vec3{matrix.NaN(), 0, 0}}, {Shape: "plane", Friction: matrix.NaN()},
		{Shape: "plane", Restitution: 1.01}, {Shape: "sphere"}, {Shape: "sphere", Radius: -1},
		{Shape: "sphere", Radius: 1, Normal: matrix.Vec3Up()}, {Shape: "box", HalfExtents: matrix.Vec3{1, 2, 0}},
		{Shape: "scene", Radius: 1}, {Shape: "plane", HalfExtents: matrix.Vec3One()},
	} {
		if err := c.validate(); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}

func checkContact(t *testing.T, h Hit, ok bool, p, n matrix.Vec3, fraction matrix.Float) {
	t.Helper()
	if !ok || !matrix.Vec3Approx(h.Position, p) || !matrix.Vec3Approx(h.Normal, n) || matrix.Abs(h.Fraction-fraction) > .00001 {
		t.Fatalf("got %+v, hit=%v, want %+v", h, ok, Hit{p, n, fraction})
	}
}

func TestCollisionGeometrySweep(t *testing.T) {
	type v = matrix.Vec3
	plane := Collision{Shape: "plane", Center: v{1, 0, 0}, Normal: v{2, 0, 0}}
	hit, ok := plane.sweep(v{4, 1, 0}, v{-8, 5, 0}, nil)
	checkContact(t, hit, ok, v{1, 2, 0}, v{1, 0, 0}, .25)
	sphere := Collision{Shape: "sphere", Radius: 1}
	box := Collision{Shape: "box", HalfExtents: v{1, 2, 3}}
	for _, c := range []Collision{plane, sphere, box} {
		hit, ok := c.sweep(v{10001, 0, 0}, v{-9999, 0, 0}, nil)
		checkContact(t, hit, ok, v{1, 0, 0}, v{1, 0, 0}, .5)
		hit, ok = c.sweep(v{1, 0, 0}, v{}, nil)
		checkContact(t, hit, ok, v{1, 0, 0}, v{1, 0, 0}, 0)
		for _, start := range []v{{1, 0, 0}, {0, 0, 0}} {
			if _, ok := c.sweep(start, v{4, 0, 0}, nil); ok {
				t.Fatalf("%s hit on exit", c.Shape)
			}
		}
	}
	hit, ok = sphere.sweep(v{-1.6, .6, 0}, v{1.6, .6, 0}, nil)
	checkContact(t, hit, ok, v{-.8, .6, 0}, v{-.8, .6, 0}, .25)
	hit, ok = box.sweep(v{0, -4, 0}, v{0, 4, 0}, nil)
	checkContact(t, hit, ok, v{0, -2, 0}, v{0, -1, 0}, .25)
	for _, c := range []Collision{sphere, box} {
		if _, ok := c.sweep(v{0, -8, 4}, v{0, 8, 4}, nil); ok {
			t.Fatal("parallel miss reported as contact")
		}
	}
}

func TestCollisionSlideOnSlope(t *testing.T) {
	n := matrix.Vec3{1, 3, 2}
	c := Collision{Shape: "plane", Normal: n, Response: "slide"}
	b := Sprite{Position: matrix.Vec3{0, .01, 0}, Velocity: matrix.Vec3{1, -3, .4}}
	for i := range 120 {
		b.Velocity[1] -= 9.81 * Tick
		from := b.Position
		b.Position.AddAssign(b.Velocity.Scale(Tick))
		if h, ok := c.sweep(from, b.Position, nil); ok {
			c.respond(&b, h)
		}
		if distance := b.Position.Dot(n.Normal()); distance < -.0001 {
			t.Fatalf("slid through incline at tick %d (%g)", i, distance)
		}
	}
}

func TestCollisionGeometryResponse(t *testing.T) {
	type v = matrix.Vec3
	hit := Hit{v{1, 0, 0}, matrix.Vec3Up(), .5}
	b := Sprite{Velocity: v{4, -8, 0}}
	c := Collision{Shape: "plane", Response: "bounce", Friction: .25, Restitution: .5}
	if c.respond(&b, hit) || b.Position != hit.Position || b.Velocity != (v{3, 4, 0}) {
		t.Fatalf("bounce %+v", b)
	}
	b.Velocity = v{4, -8, 0}
	c.Response = "slide"
	if c.respond(&b, hit) || b.Velocity != (v{3, 0, 0}) || !matrix.Vec3Approx(b.Position, v{1.025, 0, 0}) {
		t.Fatalf("slide %+v", b)
	}
	c.Response = ""
	if !c.respond(&b, hit) || b.Position != hit.Position {
		t.Fatal("default response must kill at contact")
	}
}

func TestCollisionSceneQuery(t *testing.T) {
	c := Collision{Shape: "scene"}
	a, b := matrix.Vec3Up(), matrix.Vec3Down()
	if _, ok := c.sweep(a, b, nil); ok {
		t.Fatal("unbound query produced contact")
	}
	for _, h := range []Hit{{}, {Normal: a, Fraction: -1}, {Normal: a, Fraction: matrix.NaN()},
		{Normal: a, Fraction: 2}, {Normal: a, Position: matrix.Vec3{0, 0, matrix.NaN()}}} {
		if _, ok := c.sweep(a, b, func(matrix.Vec3, matrix.Vec3) (Hit, bool) { return h, true }); ok {
			t.Fatalf("accepted invalid hit %+v", h)
		}
	}
}

func TestCollisionTerrain(t *testing.T) {
	type v = matrix.Vec3
	h := HeightField{Width: 3, Height: 2, Heights: []matrix.Float{0, 2, 0, 0, 2, 0}, CellSize: matrix.Vec2{2, 4}, Origin: v{5, 1, 3}}
	c := Collision{Shape: "scene"}
	a, b := v{-4, 2, 4}, v{16, 2, 4}
	query := h.Sweep
	hit, ok := c.sweep(a, b, query)
	checkContact(t, hit, ok, v{6, 2, 4}, v{-1, 1, 0}.Normal(), .5)
	hit, ok = h.Sweep(b, a)
	checkContact(t, hit, ok, v{8, 2, 4}, v{1, 1, 0}.Normal(), .4)
	hit, ok = h.Sweep(v{5.5, 3, 4}, v{5.5, 0, 4})
	checkContact(t, hit, ok, v{5.5, 1.5, 4}, v{-1, 1, 0}.Normal(), .5)
	if _, ok := h.Sweep(v{5, 3, 8}, v{5, -1, 8}); ok {
		t.Fatal("outside terrain")
	}
	if n := testing.AllocsPerRun(50, func() { c.sweep(a, b, query) }); n != 0 {
		t.Fatalf("terrain: %v allocations", n)
	}
	h.Heights = h.Heights[:4]
	if _, ok := h.Sweep(a, b); ok {
		t.Fatal("invalid dimensions")
	}
}

func TestCollisionVulkanDepth(t *testing.T) {
	type v = matrix.Vec3
	var projection matrix.Mat4
	projection.Perspective(1.1, 1, .1, 200)
	// Looking down -Z from z=1 at an opaque plane at z=-2.
	view := matrix.Mat4Identity()
	view.SetTranslation(v{0, 0, -1})
	vp := matrix.Mat4Multiply(view, projection)
	clip := matrix.Mat4MultiplyVec4(vp, v{0, 0, -2}.AsVec4())
	z := clip[2] / clip[3]
	d := DepthBuffer{Width: 2, Height: 2, Depth: []matrix.Float{z, z, z, z}, ViewProjection: vp}
	a, b := v{0, 0, 0}, v{0, 0, -8}
	query := d.Sweep
	c := Collision{Shape: "scene"}
	hit, ok := c.sweep(a, b, query)
	checkContact(t, hit, ok, v{0, 0, -2}, v{0, 0, 1}, .25)
	if n := testing.AllocsPerRun(50, func() { c.sweep(a, b, query) }); n != 0 {
		t.Fatalf("depth: %v allocations", n)
	}
	if _, ok := d.Sweep(b, a); ok {
		t.Fatal("hit backface")
	}
	if _, ok := d.Sweep(v{0, 0, 2}, b); ok {
		t.Fatal("hit behind eye")
	}
	for i := range d.Depth {
		d.Depth[i] = 1
	}
	if _, ok := d.Sweep(a, v{0, 0, -300}); ok {
		t.Fatal("hit background")
	}
}
