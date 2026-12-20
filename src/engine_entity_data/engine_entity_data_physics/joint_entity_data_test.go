/******************************************************************************/
/* joint_entity_data_test.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_physics

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"kaijuengine.com/box3d"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

func testPhysicsHost(t *testing.T) *engine.Host {
	t.Helper()
	h := engine.NewHost("Box3D", nil, nil)
	h.Physics().Start()
	t.Cleanup(h.Physics().Destroy)
	return h
}

func testBody(t *testing.T, host *engine.Host, name engine.EntityId, x float32) *engine.Entity {
	t.Helper()
	e := engine.NewEntity(host.WorkGroup())
	host.SetEntityId(e, name)
	e.Transform.SetPosition(matrix.NewVec3(x, 0, 0))
	Box3DBodyEntityData{Shape: ShapeSphere, Radius: 0.2, Density: 1, BodyType: BodyDynamic}.Init(e, host)
	return e
}

func TestJointCatalogArchiveAndNativeCreation(t *testing.T) {
	types := []box3d.JointType{box3d.DistanceJoint, box3d.FilterJoint, box3d.MotionLockJoint, box3d.MotorJoint, box3d.MoverJoint, box3d.ParallelJoint, box3d.PogoJoint, box3d.PrismaticJoint, box3d.RevoluteJoint, box3d.SphericalJoint, box3d.TireJoint, box3d.WeldJoint, box3d.WheelJoint}
	if len(JointBindings()) != len(types) {
		t.Fatal("incomplete joint catalog")
	}
	for i, binding := range JointBindings() {
		t.Run(reflect.TypeOf(binding).Name(), func(t *testing.T) {
			h := testPhysicsHost(t)
			source := testBody(t, h, "source", 0)
			target := testBody(t, h, "target", 2)
			var entry entity_data_binding.EntityDataEntry
			entry.ReadEntityDataBindingType(codegen.GeneratedTypeFromValue(pod.QualifiedNameForLayout(binding), binding))
			entry.SetFieldByName("ConnectedEntityId", engine.EntityId("target"))
			entry.SetFieldByName("LocalAnchorA", matrix.NewVec3(0.3, 0, 0))
			entry.SetFieldByName("ForceThreshold", float32(23))
			value := reflect.ValueOf(entry.BoundData).Elem().Interface()
			data, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			restored := reflect.New(reflect.TypeOf(binding))
			if err = json.Unmarshal(data, restored.Interface()); err != nil {
				t.Fatal(err)
			}
			stage := stages.Stage{Entities: []stages.EntityDescription{{Id: "source", RawDataBinding: []any{restored.Elem().Interface()}}}}
			var buf bytes.Buffer
			if err = pod.NewEncoder(&buf).Encode(stage); err != nil {
				t.Fatal(err)
			}
			loaded, err := stages.ArchiveDeserializer(buf.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got := loaded.Entities[0].RawDataBinding[0]
			if !reflect.DeepEqual(value, got) {
				t.Fatal("authored settings changed on save/load")
			}
			got.(engine.EntityData).Init(source, h)
			joints := source.NamedData(engine.PhysicsJointNamedData)
			if len(joints) != 1 {
				t.Fatal("missing joint")
			}
			id := joints[0].(box3d.JointId)
			if box3d.JointGetType(id) != types[i] || box3d.JointGetForceThreshold(id) != 23 || box3d.JointGetLocalFrameA(id).P.X != 0.3 {
				t.Fatal("incorrect native joint or settings")
			}
			target.OnDestroy.Execute()
			if box3d.JointIsValid(id) || len(source.NamedData(engine.PhysicsJointNamedData)) != 0 {
				t.Fatal("joint outlived endpoint")
			}
		})
	}
}

func TestRevoluteMotorAndWorldAnchor(t *testing.T) {
	h := testPhysicsHost(t)
	source := testBody(t, h, "source", 0)
	Box3DRevoluteJoint{EnableLimit: true, LowerAngleDegrees: -12, UpperAngleDegrees: 30, EnableMotor: true, MotorSpeedDegrees: 90, MaxMotorTorque: 12}.Init(source, h)
	id := source.NamedData(engine.PhysicsJointNamedData)[0].(box3d.JointId)
	if box3d.JointGetBodyB(id) != h.Physics().WorldAnchor() || box3d.RevoluteJointGetLowerLimit(id) != float32(matrix.Deg2Rad(-12)) || box3d.RevoluteJointGetMotorSpeed(id) != float32(matrix.Deg2Rad(90)) || box3d.RevoluteJointGetMaxMotorTorque(id) != 12 {
		t.Fatal("incorrect revolute world joint")
	}
	box3d.DestroyJoint(id, true)
	h.Physics().Update(0)
	if len(source.NamedData(engine.PhysicsJointNamedData)) != 0 {
		t.Fatal("stale joint ID")
	}
	Box3DRevoluteJoint{ConnectedEntityId: "missing"}.Init(source, h)
	if len(source.NamedData(engine.PhysicsJointNamedData)) != 0 {
		t.Fatal("created joint with missing endpoint")
	}
}

func TestRopeAllowsSlack(t *testing.T) {
	h := testPhysicsHost(t)
	source := testBody(t, h, "source", 1)
	Box3DDistanceJoint{Length: 3, EnableLimit: true, EnableSpring: true, MaxLength: 3}.Init(source, h)
	box3d.WorldSetGravity(h.Physics().World(), box3d.Vec3{})
	for range 30 {
		h.Physics().Update(1.0 / 60)
	}
	if x := source.Transform.WorldPosition().X(); matrix.Abs(x-1) > 0.01 {
		t.Fatalf("slack rope pushed body to %v", x)
	}
}
