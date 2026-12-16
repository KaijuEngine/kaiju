/******************************************************************************/
/* rigid_body_entity_data_test.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_physics

import (
	"testing"

	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestAuthoredColliderShapes(t *testing.T) {
	mesh := kaiju_mesh.KaijuMesh{Name: "ground", Verts: []rendering.Vertex{
		{Position: matrix.NewVec3(-2, 0, -2)}, {Position: matrix.NewVec3(0, 0, 2)}, {Position: matrix.NewVec3(2, 0, -2)},
	}, Indexes: []uint32{0, 1, 2}}
	data, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		shape  Shape
		native box3d.ShapeType
	}{
		{ShapeBox, box3d.HullShape}, {ShapeSphere, box3d.SphereShape}, {ShapeCapsule, box3d.CapsuleShape},
		{ShapeCylinder, box3d.HullShape}, {ShapeCone, box3d.HullShape}, {ShapeMesh, box3d.MeshShape},
	}
	for _, tc := range cases {
		host := engine.NewHost("shapes", nil, assets.NewMockDB(map[string][]byte{"mesh": data}))
		p := host.Physics()
		p.Start()
		t.Cleanup(p.Destroy)
		e := engine.NewEntity(host.WorkGroup())
		Box3DBodyEntityData{AssetKey: "mesh", Shape: tc.shape, Extent: matrix.Vec3One(), Radius: 1, Height: 2, Friction: 0.35, Restitution: 0.6}.Init(e, host)
		hit := box3d.WorldCastRayClosest(p.World(), box3d.Pos{X: 0.1, Y: 4}, box3d.Vec3{Y: -6}, box3d.DefaultQueryFilter())
		if !hit.Hit || box3d.ShapeGetType(hit.ShapeId) != tc.native {
			t.Fatalf("failed to hit authored shape %d: %+v", tc.shape, hit)
		}
		material := box3d.ShapeGetSurfaceMaterial(hit.ShapeId)
		if material.Friction != 0.35 || material.Restitution != 0.6 {
			t.Fatal("material settings lost")
		}
	}
}

func TestBoxOffsetUsesEntityScale(t *testing.T) {
	host := testPhysicsHost(t)
	e := engine.NewEntity(host.WorkGroup())
	e.Transform.SetScale(matrix.Vec3{2, 1, 1})
	Box3DBodyEntityData{Extent: matrix.Vec3{.5, .5, .5}, BoxOffset: matrix.Vec3{3, 0, 0}}.Init(e, host)
	for _, x := range []float32{0, 3, 6} {
		hit := box3d.WorldCastRayClosest(host.Physics().World(), box3d.Pos{X: x, Y: 4}, box3d.Vec3{Y: -6}, box3d.DefaultQueryFilter())
		if hit.Hit != (x == 6) {
			t.Fatalf("unexpected offset box hit at x=%v: %+v", x, hit)
		}
	}
}

func TestAuthoredSensorDetectsSolidBody(t *testing.T) {
	host := testPhysicsHost(t)
	sensor := engine.NewEntity(host.WorkGroup())
	Box3DBodyEntityData{Shape: ShapeSphere, Radius: 2, IsSensor: true}.Init(sensor, host)
	visitor := testBody(t, host, "visitor", 1)
	physics := host.Physics()
	physics.Update(physics.FixedTimeStep())
	events := box3d.WorldGetSensorEvents(physics.World())
	if len(events.BeginEvents) != 1 {
		t.Fatalf("expected one sensor entry, got %v", events)
	}
	event := events.BeginEvents[0]
	a, sensorFound := physics.FindBody(box3d.ShapeGetBody(event.SensorShapeId))
	b, visitorFound := physics.FindBody(box3d.ShapeGetBody(event.VisitorShapeId))
	if !sensorFound || a.Entity != sensor || !visitorFound || b.Entity != visitor {
		t.Fatalf("sensor entry has wrong endpoints: %v", event)
	}
}
