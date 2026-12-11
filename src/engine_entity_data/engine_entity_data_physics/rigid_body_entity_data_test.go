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
	"kaijuengine.com/engine/terrain"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestTerrainSculptMovesNativeRayAndContactSurface(t *testing.T) {
	h := testPhysicsHost(t)
	e := engine.NewEntity(h.WorkGroup())
	e.Transform.SetPosition(matrix.NewVec3(10, 2, 3))
	model, err := terrain.NewModel(terrain.TerrainConfig{Resolution: 3, WorldSize: matrix.NewVec2(8, 6), MinHeight: -3, MaxHeight: 9})
	if err != nil {
		t.Fatal(err)
	}
	e.AddNamedData("Terrain", model)
	Box3DBodyEntityData{Shape: ShapeTerrain}.Init(e, h)
	p := h.Physics()
	checkHeight := func(want float32) {
		t.Helper()
		hit := box3d.WorldCastRayClosest(p.World(), box3d.Pos{X: 9, Y: 14, Z: 2}, box3d.Vec3{Y: -20}, box3d.DefaultQueryFilter())
		entry, ok := p.FindHit(hit)
		if !ok || entry.Entity != e || matrix.Abs(hit.Point.Y-want) > 0.002 {
			t.Fatalf("wanted terrain y=%v, got %+v", want, hit)
		}
	}
	checkHeight(2)
	for z := range 3 {
		for x := range 3 {
			model.HeightField.SetHeight(x, z, 3)
		}
	}
	model.HeightField.ClearDirty()
	p.Update(0)
	checkHeight(5)
	ball := engine.NewEntity(h.WorkGroup())
	ball.Transform.SetPosition(matrix.NewVec3(9, 7, 2))
	Box3DBodyEntityData{BodyType: BodyDynamic, Shape: ShapeSphere, Radius: 0.5, Density: 1}.Init(ball, h)
	for range 180 {
		p.Update(1.0 / 60)
	}
	if y := ball.Transform.WorldPosition().Y(); matrix.Abs(y-5.5) > 0.04 {
		t.Fatalf("sphere settled at %v", y)
	}
}

func TestTerrainColliderMatchesRenderedCellDiagonal(t *testing.T) {
	for _, scale := range []matrix.Vec3{{2, 1, 3}, {-2, 1, 3}, {2, 1, -3}, {-2, 1, -3}} {
		h := testPhysicsHost(t)
		e := engine.NewEntity(h.WorkGroup())
		e.Transform.SetRotation(matrix.NewVec3(0, 32, 0))
		e.Transform.SetScale(scale)
		e.Transform.SetPosition(matrix.NewVec3(5, 1, -3))
		model, err := terrain.NewModel(terrain.TerrainConfig{Resolution: 2, WorldSize: matrix.NewVec2(8, 4), MinHeight: 0, MaxHeight: 8})
		if err != nil {
			t.Fatal(err)
		}
		model.HeightField.SetHeight(1, 1, 8)
		e.AddNamedData("Terrain", model)
		Box3DBodyEntityData{Shape: ShapeTerrain}.Init(e, h)
		// The rendered diagonal joins (0,0,0) and (1,8,1). At grid
		// coordinates (0.6,0.4) the rendered triangle has height 3.2.
		worldPoint := e.Transform.WorldMatrix().TransformPoint(matrix.NewVec3(0.8, 3.2, -0.4))
		ray := engine.PhysicsVector(worldPoint)
		ray.Y += 5
		hit := box3d.WorldCastRayClosest(h.Physics().World(), ray, box3d.Vec3{Y: -15}, box3d.DefaultQueryFilter())
		if !hit.Hit || matrix.Abs(hit.Point.Y-worldPoint.Y()) > 0.002 {
			t.Fatalf("scale %v: want %v, ray hit %+v", scale, worldPoint, hit)
		}
	}
}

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
