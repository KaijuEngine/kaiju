/******************************************************************************/
/* sample_stages.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package samples

import (
	"fmt"
	"math"
	"reflect"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

const (
	SampleStageDistanceChain = "physics_distance_chain"
	SampleStageRope          = "physics_rope"
	SampleStageBridge        = "physics_bridge"
	SampleStageHingePendulum = "physics_hinge_pendulum"
	SampleStageBodyWorld     = "physics_body_world_anchor"
)

func ConstraintSampleStages() map[string]stages.Stage {
	return map[string]stages.Stage{
		SampleStageDistanceChain: DistanceChainSampleStage(),
		SampleStageRope:          RopeSampleStage(),
		SampleStageBridge:        BridgeSampleStage(),
		SampleStageHingePendulum: HingePendulumSampleStage(),
		SampleStageBodyWorld:     BodyWorldAnchorSampleStage(),
	}
}

func DistanceChainSampleStage() stages.Stage {
	positions := []matrix.Vec3{
		matrix.NewVec3(-3, 0, 0),
		matrix.NewVec3(-2, 0, 0),
		matrix.NewVec3(-1, 0, 0),
		matrix.NewVec3(0, 0, 0),
		matrix.NewVec3(1, 0, 0),
		matrix.NewVec3(2, 0, 0),
		matrix.NewVec3(3, 0, 0),
	}
	stage := sampleBodyChainStage(SampleStageDistanceChain, "chain", positions, func(i int) engine_entity_data_physics.Box3DBodyEntityData {
		body := sampleSphereBody(false)
		if i == 0 || i == len(positions)-1 {
			body.BodyType = engine_entity_data_physics.BodyStatic
		}
		return body
	})
	for i := 0; i < len(stage.Entities)-1; i++ {
		addSampleBinding(&stage.Entities[i], engine_entity_data_physics.Box3DDistanceJoint{
			ConnectedEntityId:      engine.EntityId(stage.Entities[i+1].Id),
			Length:                 1,
			ConstraintHertz:        60,
			ConstraintDampingRatio: 2,
			ForceThreshold:         math.MaxFloat32,
			TorqueThreshold:        math.MaxFloat32,
		})
	}
	return stage
}

func RopeSampleStage() stages.Stage {
	positions := []matrix.Vec3{
		matrix.NewVec3(0, 0, 0),
		matrix.NewVec3(0, -1, 0),
		matrix.NewVec3(0, -2, 0),
		matrix.NewVec3(0, -3, 0),
		matrix.NewVec3(0, -4, 0),
	}
	stage := sampleBodyChainStage(SampleStageRope, "rope", positions, func(i int) engine_entity_data_physics.Box3DBodyEntityData {
		body := sampleSphereBody(false)
		if i == 0 {
			body.BodyType = engine_entity_data_physics.BodyStatic
		}
		return body
	})
	for i := 0; i < len(stage.Entities)-1; i++ {
		addSampleBinding(&stage.Entities[i], engine_entity_data_physics.Box3DDistanceJoint{
			ConnectedEntityId:      engine.EntityId(stage.Entities[i+1].Id),
			ConstraintHertz:        60,
			ConstraintDampingRatio: 2,
			ForceThreshold:         math.MaxFloat32,
			TorqueThreshold:        math.MaxFloat32,
			Length:                 1,
			EnableLimit:            true,
			EnableSpring:           true,
			MaxLength:              1,
		})
	}
	return stage
}

func BridgeSampleStage() stages.Stage {
	positions := []matrix.Vec3{
		matrix.NewVec3(-3, 0, 0),
		matrix.NewVec3(-2, 0, 0),
		matrix.NewVec3(-1, 0, 0),
		matrix.NewVec3(0, 0, 0),
		matrix.NewVec3(1, 0, 0),
		matrix.NewVec3(2, 0, 0),
		matrix.NewVec3(3, 0, 0),
	}
	stage := sampleBodyChainStage(SampleStageBridge, "bridge", positions, func(i int) engine_entity_data_physics.Box3DBodyEntityData {
		body := sampleBoxBody(false)
		if i == 0 || i == len(positions)-1 {
			body.BodyType = engine_entity_data_physics.BodyStatic
		}
		return body
	})
	for i := 0; i < len(stage.Entities)-1; i++ {
		addSampleBinding(&stage.Entities[i], engine_entity_data_physics.Box3DDistanceJoint{
			ConnectedEntityId:      engine.EntityId(stage.Entities[i+1].Id),
			ConstraintHertz:        60,
			ConstraintDampingRatio: 2,
			ForceThreshold:         math.MaxFloat32,
			TorqueThreshold:        math.MaxFloat32,
			Length:                 1,
		})
	}
	return stage
}

func HingePendulumSampleStage() stages.Stage {
	anchor := sampleEntity("hinge_anchor", "Hinge Anchor", matrix.Vec3Zero(), sampleSphereBody(true))
	arm := sampleEntity("hinge_arm", "Hinge Arm", matrix.NewVec3(0, -2, 0), sampleBoxBody(false))
	addSampleBinding(&anchor, engine_entity_data_physics.Box3DRevoluteJoint{
		ConnectedEntityId:      engine.EntityId(arm.Id),
		LocalAnchorA:           matrix.Vec3Zero(),
		TargetAnchorB:          matrix.NewVec3(0, 2, 0),
		ConstraintHertz:        60,
		ConstraintDampingRatio: 2,
		ForceThreshold:         math.MaxFloat32,
		TorqueThreshold:        math.MaxFloat32,
	})
	return stages.Stage{
		Id:       SampleStageHingePendulum,
		Entities: []stages.EntityDescription{anchor, arm},
	}
}

func BodyWorldAnchorSampleStage() stages.Stage {
	body := sampleEntity("anchored_body", "Body World Anchor", matrix.NewVec3(0, -1.5, 0), sampleSphereBody(false))
	addSampleBinding(&body, engine_entity_data_physics.Box3DDistanceJoint{
		LocalAnchorA:           matrix.Vec3Zero(),
		TargetAnchorB:          matrix.Vec3Zero(),
		ConstraintHertz:        60,
		ConstraintDampingRatio: 2,
		ForceThreshold:         math.MaxFloat32,
		TorqueThreshold:        math.MaxFloat32,
		Length:                 1.5,
	})
	return stages.Stage{
		Id:       SampleStageBodyWorld,
		Entities: []stages.EntityDescription{body},
	}
}

func sampleBodyChainStage(id, prefix string, positions []matrix.Vec3, bodyAt func(int) engine_entity_data_physics.Box3DBodyEntityData) stages.Stage {
	stage := stages.Stage{
		Id:       id,
		Entities: make([]stages.EntityDescription, len(positions)),
	}
	for i, pos := range positions {
		entityId := fmt.Sprintf("%s_%02d", prefix, i)
		stage.Entities[i] = sampleEntity(entityId, entityId, pos, bodyAt(i))
	}
	return stage
}

func sampleEntity(id, name string, position matrix.Vec3, body engine_entity_data_physics.Box3DBodyEntityData) stages.EntityDescription {
	desc := stages.EntityDescription{
		Id:       id,
		Name:     name,
		Position: position,
		Scale:    matrix.Vec3One(),
	}
	addSampleBinding(&desc, body)
	return desc
}

func sampleSphereBody(static bool) engine_entity_data_physics.Box3DBodyEntityData {
	bodyType := engine_entity_data_physics.BodyDynamic
	if static {
		bodyType = engine_entity_data_physics.BodyStatic
	}
	return engine_entity_data_physics.Box3DBodyEntityData{
		Density:  1,
		Radius:   0.25,
		Shape:    engine_entity_data_physics.ShapeSphere,
		BodyType: bodyType,
	}
}

func sampleBoxBody(static bool) engine_entity_data_physics.Box3DBodyEntityData {
	bodyType := engine_entity_data_physics.BodyDynamic
	if static {
		bodyType = engine_entity_data_physics.BodyStatic
	}
	return engine_entity_data_physics.Box3DBodyEntityData{
		Extent:   matrix.NewVec3(0.45, 0.12, 0.12),
		Density:  1,
		Radius:   0.25,
		Height:   0.25,
		Shape:    engine_entity_data_physics.ShapeBox,
		BodyType: bodyType,
	}
}

func addSampleBinding[T any](desc *stages.EntityDescription, data T) {
	desc.RawDataBinding = append(desc.RawDataBinding, data)
	desc.DataBinding = append(desc.DataBinding, stages.EntityDataBinding{
		RegistraionKey: pod.QualifiedNameForLayout(data),
		Fields:         sampleBindingFields(data),
	})
}

func sampleBindingFields(data any) map[string]any {
	value := reflect.ValueOf(data)
	fields := make(map[string]any, value.NumField())
	for i := range value.NumField() {
		fields[value.Type().Field(i).Name] = value.Field(i).Interface()
	}
	return fields
}
