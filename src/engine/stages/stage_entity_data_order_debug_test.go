//go:build debug

/******************************************************************************/
/* stage_entity_data_order_debug_test.go                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stages

import (
	"kaijuengine.com/box3d"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

var debugStageOrderFailures []string

type debugStageOrderConstraintData struct {
	Target string
}

func (d debugStageOrderConstraintData) Init(e *engine.Entity, host *engine.Host) {
	target := host.EntityById(engine.EntityId(d.Target))
	if target == nil {
		debugStageOrderFailures = append(debugStageOrderFailures, "target entity was not registered")
		return
	}
	if _, ok := host.Physics().FindEntity(e); !ok {
		debugStageOrderFailures = append(debugStageOrderFailures, "source body was not staged")
		return
	}
	if _, ok := host.Physics().FindEntity(target); !ok {
		debugStageOrderFailures = append(debugStageOrderFailures, "target body was not staged")
		return
	}
	dJoint := engine_entity_data_physics.Box3DDistanceJoint{ConnectedEntityId: engine.EntityId(d.Target), Length: 1}
	dJoint.Init(e, host)
	if len(e.NamedData(engine.PhysicsJointNamedData)) != 1 {
		debugStageOrderFailures = append(debugStageOrderFailures, "distance joint was not created")
	}
}

func (d debugStageOrderConstraintData) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func TestStageLoadDebugDataBindingOrdersConstraintAfterLaterRigidBody(t *testing.T) {
	debugStageOrderFailures = nil
	key := pod.QualifiedNameForLayout(debugStageOrderConstraintData{})
	if err := engine.RegisterEntityData(debugStageOrderConstraintData{}); err != nil {
		t.Fatalf("failed to register debug constraint data: %v", err)
	}
	t.Cleanup(func() {
		delete(engine.DebugEntityDataRegistry, key)
		pod.Unregister(debugStageOrderConstraintData{})
	})
	rigidBodyBinding := EntityDataBinding{
		RegistraionKey: engine_entity_data_physics.BindingKey(),
		Fields: map[string]any{
			"Extent":   []interface{}{1.0, 1.0, 1.0},
			"BodyType": 2.0,
		},
	}
	stage := Stage{
		Entities: []EntityDescription{
			{
				Id: "source", Scale: matrix.Vec3One(),
				DataBinding: []EntityDataBinding{
					{
						RegistraionKey: key,
						Fields: map[string]any{
							"Target": "target",
						},
					},
					rigidBodyBinding,
				},
			},
			{
				Id: "target", Scale: matrix.Vec3One(),
				DataBinding: []EntityDataBinding{
					rigidBodyBinding,
				},
			},
		},
	}

	host := engine.NewHost("test", nil, nil)
	host.Physics().Start()
	t.Cleanup(host.Physics().Destroy)
	stage.Load(host)

	if len(debugStageOrderFailures) > 0 {
		t.Fatalf("expected debug constraint to find staged rigid bodies, got %v", debugStageOrderFailures)
	}
	if box3d.WorldGetCounters(host.Physics().World()).JointCount != 1 {
		t.Fatalf("expected 1 debug-loaded constraint, got %d", box3d.WorldGetCounters(host.Physics().World()).JointCount)
	}
}
