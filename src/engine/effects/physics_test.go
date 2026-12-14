package effects

import (
	"testing"

	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestPhysicsQuery(t *testing.T) {
	var stage engine.StagePhysics
	defer stage.Destroy()
	filter := box3d.DefaultQueryFilter()
	query := PhysicsQuery(&stage, filter)
	filter.MaskBits = 2
	far := PhysicsQuery(&stage, filter)
	from, to := matrix.Vec3{}, matrix.Vec3{8, 0, 0}
	for range 2 {
		if _, ok := query(from, to); ok {
			t.Fatal("hit while physics is stopped")
		}
		stage.Start()
		// Exercise separate broad-phase trees with different collision masks.
		for i, kind := range []box3d.BodyType{box3d.KinematicBody, box3d.StaticBody} {
			body := box3d.DefaultBodyDef()
			body.Type = kind
			body.Position.X = float32(3 + 4*i)
			id := box3d.CreateBody(stage.World(), &body)
			shape := box3d.DefaultShapeDef()
			shape.Filter.CategoryBits = 1 << i
			box3d.CreateSphereShape(id, &shape, &box3d.Sphere{Radius: 1})
		}
		want := vfx.Hit{Position: matrix.Vec3{2, 0, 0}, Normal: matrix.Vec3Left(), Fraction: .25}
		if h, ok := query(from, to); !ok || h != want {
			t.Fatalf("closest contact %v %v", h, ok)
		}
		if h, ok := far(from, to); !ok || h.Position[0] != 6 || h.Fraction != .75 {
			t.Fatalf("filtered contact %v %v", h, ok)
		}
		if h, ok := query(from, matrix.Vec3Up()); ok || h != (vfx.Hit{}) {
			t.Fatal("stale hit after miss")
		}
		if _, ok := query(from, matrix.Vec3{matrix.NaN(), 0, 0}); ok {
			t.Fatal("invalid cast")
		}
		if n := testing.AllocsPerRun(100, func() {
			query(from, to)
			query(from, matrix.Vec3Up())
		}); n != 0 {
			t.Fatalf("%v allocations per hit/miss pair", n)
		}
		stage.Destroy()
	}
}

func TestPhysicsQueryPooledImpacts(t *testing.T) {
	var stage engine.StagePhysics
	stage.Start()
	defer stage.Destroy()
	shape := box3d.DefaultShapeDef()
	box3d.CreateSphereShape(stage.WorldAnchor(), &shape, &box3d.Sphere{Radius: 1})
	drop := vfx.Layer{
		Name: "Drop", Capacity: 1, Lifetime: matrix.Vec2{1, 1},
		Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
		Velocity: matrix.Vec3{0, -240, 0}, Collision: vfx.Collision{Shape: "scene"},
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{.1}},
	}
	child := drop.Clone("Spark")
	child.Emission, child.Collision = vfx.Emission{}, vfx.Collision{}
	child.Events = []vfx.Event{{On: "collision", Source: "Drop", Count: 1}}
	plan, err := vfx.Compile(vfx.NewEffect("Impact", drop, child))
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(plan, 1, 0)
	defer pool.Close()
	pool.query = PhysicsQuery(&stage, box3d.DefaultQueryFilter())
	test := func() {
		fx, ok := pool.Acquire()
		if !ok {
			t.Fatal("no free lease")
		}
		from := matrix.Vec3{0, 2, 0}
		fx.Step(2*vfx.Tick, from)
		if hits := fx.player.Sprites(1); len(hits) != 1 || hits[0].Position != matrix.Vec3Up() {
			t.Fatalf("expected a surface spark, got %+v", hits)
		}
		fx.SetCollisionQuery(nil)
		fx.Restart()
		fx.Step(2*vfx.Tick, from)
		if fx.player.Live(0) != 1 || fx.player.Live(1) != 0 {
			t.Fatal("override failed")
		}
		fx.Close()
	}
	if n := testing.AllocsPerRun(100, test); n != 0 {
		t.Fatalf("%v allocations per play", n)
	}
}
