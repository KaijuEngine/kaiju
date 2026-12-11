/******************************************************************************/
/* physics_system_test.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"testing"

	"kaijuengine.com/box3d"
	"kaijuengine.com/matrix"
)

func stageSphere(t *testing.T, p *StagePhysics, e *Entity, kind box3d.BodyType) box3d.BodyId {
	t.Helper()
	def := box3d.DefaultBodyDef()
	def.Type = kind
	entry := p.AddEntity(e, def)
	if entry == nil {
		t.Fatal("body registration failed")
	}
	shape := box3d.DefaultShapeDef()
	box3d.CreateSphereShape(entry.Body, &shape, &box3d.Sphere{Radius: 0.25})
	return entry.Body
}

func TestBox3DStageTimingAndTransforms(t *testing.T) {
	p := StagePhysics{}
	p.SetMaxSubSteps(2)
	p.Start()
	defer p.Destroy()
	parent := NewEntity(nil)
	parent.Transform.SetPosition(matrix.NewVec3(3, 5, 4))
	parent.Transform.SetRotation(matrix.NewVec3(0, 25, 0))
	parent.Transform.SetScale(matrix.NewVec3XYZ(2))
	child := NewEntity(nil)
	child.SetParent(parent)
	child.Transform.SetPosition(matrix.NewVec3(1, 2, 0))
	child.Transform.SetRotation(matrix.NewVec3(10, 0, 30))
	initial := child.Transform.WorldPosition()
	scale := child.Transform.WorldScale()
	rotation := PhysicsRotation(child.Transform.WorldRotation())
	id := stageSphere(t, &p, child, box3d.DynamicBody)
	if box3d.BodyGetPosition(id) != PhysicsVector(initial) || box3d.BodyGetTransform(id).Q != rotation {
		t.Fatal("initial world pose")
	}
	p.Update(p.FixedTimeStep() / 2)
	if !matrix.Vec3ApproxTo(initial, child.Transform.WorldPosition(), 0.0001) {
		t.Fatal("advanced before a fixed tick")
	}
	p.Update(10)
	after := child.Transform.WorldPosition()
	if drop := initial.Y() - after.Y(); drop <= 0 || drop > 0.05 {
		t.Fatalf("fixed-step clamp: drop=%v", drop)
	}
	if !matrix.Vec3ApproxTo(scale, child.Transform.WorldScale(), 0.0001) {
		t.Fatal("dynamic sync changed entity scale")
	}
	q := PhysicsRotation(child.Transform.WorldRotation())
	if matrix.Abs(box3d.DotQuat(q, rotation)) < 0.999 {
		t.Fatalf("dynamic sync changed orientation: %v vs %v", q, rotation)
	}
}

func TestBox3DStageQueriesAndLifecycle(t *testing.T) {
	p := StagePhysics{}
	for range 2 {
		p.Start()
		e := NewEntity(nil)
		id := stageSphere(t, &p, e, box3d.KinematicBody)
		e.Transform.SetPosition(matrix.NewVec3(2, 0, 0))
		p.Update(0)
		direction := box3d.Vec3{X: 4}
		hit := box3d.WorldCastRayClosest(p.World(), box3d.Pos{}, direction, box3d.DefaultQueryFilter())
		if entry, ok := p.FindHit(hit); !ok || entry.Entity != e {
			t.Fatalf("ray lookup: %v", hit)
		}
		swept := false
		proxy := box3d.ShapeProxy{Points: []box3d.Vec3{{}}, Radius: 0.1}
		box3d.WorldCastShape(p.World(), box3d.Pos{}, &proxy, direction, box3d.DefaultQueryFilter(), func(shape box3d.ShapeId, _ box3d.Pos, _ box3d.Vec3, f float32, _ uint64, _, _ int, _ any) float32 {
			swept = box3d.ShapeGetBody(shape) == id
			return f
		}, nil)
		if !swept {
			t.Fatal("sphere cast missed")
		}
		box3d.DestroyBody(id)
		p.Update(0)
		if _, ok := p.FindHit(hit); ok {
			t.Fatal("stale hit resolved")
		}
		id = stageSphere(t, &p, e, box3d.DynamicBody)
		e.OnDestroy.Execute()
		if box3d.BodyIsValid(id) {
			t.Fatal("body outlived entity")
		}
		world := p.World()
		p.Destroy()
		if box3d.WorldIsValid(world) {
			t.Fatal("world outlived stage")
		}
	}
}
