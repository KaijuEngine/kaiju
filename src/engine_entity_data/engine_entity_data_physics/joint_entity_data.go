/******************************************************************************/
/* joint_entity_data.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_physics

import (
	"log/slog"

	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

func jointFrames(host *engine.Host, owner *engine.Entity, connected engine.EntityId, def *box3d.JointDef,
	anchorA, anchorB, rotationA, rotationB matrix.Vec3) bool {
	p := host.Physics()
	if !p.IsActive() {
		return false
	}
	a, ok := p.RigidBody(owner)
	if !ok {
		slog.Error("Box3D joint owner requires a staged body", "entity", owner.Name())
		return false
	}
	b := p.WorldAnchor()
	targetPoint := engine.PhysicsVector(anchorB)
	targetRotation := engine.PhysicsRotation(rotationB)
	if connected != "" {
		target := host.EntityById(connected)
		b, ok = p.RigidBody(target)
		if !ok || a == b {
			slog.Error("invalid Box3D joint endpoint", "entity", connected)
			return false
		}
		targetPoint = engine.PhysicsVector(target.Transform.WorldMatrix().TransformPoint(anchorB))
		targetRotation = bodyFrameRotation(target, b, rotationB)
	}
	def.BodyIdA, def.BodyIdB = a, b
	def.LocalFrameA = box3d.Transform{P: box3d.BodyGetLocalPoint(a, engine.PhysicsVector(owner.Transform.WorldMatrix().TransformPoint(anchorA))), Q: bodyFrameRotation(owner, a, rotationA)}
	def.LocalFrameB = box3d.Transform{P: box3d.BodyGetLocalPoint(b, targetPoint), Q: targetRotation}
	return true
}

func bodyFrameRotation(entity *engine.Entity, body box3d.BodyId, localDegrees matrix.Vec3) box3d.Quat {
	world := box3d.MulQuat(engine.PhysicsRotation(entity.Transform.WorldRotation()), engine.PhysicsRotation(localDegrees))
	return box3d.InvMulQuat(box3d.BodyGetRotation(body), world)
}

// JointBindings lists the concrete types available to editor inspectors and gizmos.
func JointBindings() []engine.EntityData {
	return []engine.EntityData{
		Box3DDistanceJoint{},
		Box3DFilterJoint{},
		Box3DMotionLockJoint{},
		Box3DMotorJoint{},
		Box3DMoverJoint{},
		Box3DParallelJoint{},
		Box3DPogoJoint{},
		Box3DPrismaticJoint{},
		Box3DRevoluteJoint{},
		Box3DSphericalJoint{},
		Box3DTireJoint{},
		Box3DWeldJoint{},
		Box3DWheelJoint{},
	}
}

func init() {
	pod.Register(engine.EntityId(""))
	// The editor source walker discovers concrete RegisterEntityData calls.
	engine.RegisterEntityData(Box3DDistanceJoint{})
	engine.RegisterEntityData(Box3DFilterJoint{})
	engine.RegisterEntityData(Box3DMotionLockJoint{})
	engine.RegisterEntityData(Box3DMotorJoint{})
	engine.RegisterEntityData(Box3DMoverJoint{})
	engine.RegisterEntityData(Box3DParallelJoint{})
	engine.RegisterEntityData(Box3DPogoJoint{})
	engine.RegisterEntityData(Box3DPrismaticJoint{})
	engine.RegisterEntityData(Box3DRevoluteJoint{})
	engine.RegisterEntityData(Box3DSphericalJoint{})
	engine.RegisterEntityData(Box3DTireJoint{})
	engine.RegisterEntityData(Box3DWeldJoint{})
	engine.RegisterEntityData(Box3DWheelJoint{})
}

type Box3DDistanceJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	Length                 float32 `default:"1"`
	EnableSpring           bool
	LowerSpringForce       float32 `default:"-3.4028235e38"`
	UpperSpringForce       float32 `default:"3.4028235e38"`
	Hertz                  float32
	DampingRatio           float32
	EnableLimit            bool
	MinLength              float32
	MaxLength              float32 `default:"100000"`
	EnableMotor            bool
	MaxMotorForce          float32
	MotorSpeed             float32
}

func (Box3DDistanceJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DDistanceJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultDistanceJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.Length = d.Length
	def.EnableSpring = d.EnableSpring
	def.LowerSpringForce = d.LowerSpringForce
	def.UpperSpringForce = d.UpperSpringForce
	def.Hertz = d.Hertz
	def.DampingRatio = d.DampingRatio
	def.EnableLimit = d.EnableLimit
	def.MinLength = d.MinLength
	def.MaxLength = d.MaxLength
	def.EnableMotor = d.EnableMotor
	def.MaxMotorForce = d.MaxMotorForce
	def.MotorSpeed = d.MotorSpeed
	if !def.IsValid() {
		slog.Error("invalid Box3D distance joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateDistanceJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DFilterJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
}

func (Box3DFilterJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DFilterJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultFilterJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	if !def.IsValid() {
		slog.Error("invalid Box3D filter joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateFilterJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DMotionLockJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	LockLinearX            bool
	LockLinearY            bool
	LockLinearZ            bool
	LockAngularXY          bool
}

func (Box3DMotionLockJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DMotionLockJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultMotionLockJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.LockLinearX = d.LockLinearX
	def.LockLinearY = d.LockLinearY
	def.LockLinearZ = d.LockLinearZ
	def.LockAngularXY = d.LockAngularXY
	if !def.IsValid() {
		slog.Error("invalid Box3D motionlock joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateMotionLockJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DMotorJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	LinearVelocity         matrix.Vec3
	MaxVelocityForce       float32
	AngularVelocityDegrees matrix.Vec3
	MaxVelocityTorque      float32
	LinearHertz            float32
	LinearDampingRatio     float32
	MaxSpringForce         float32
	AngularHertz           float32
	AngularDampingRatio    float32
	MaxSpringTorque        float32
}

func (Box3DMotorJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DMotorJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultMotorJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.LinearVelocity = engine.PhysicsVector(d.LinearVelocity)
	def.MaxVelocityForce = d.MaxVelocityForce
	def.AngularVelocity = engine.PhysicsVector(d.AngularVelocityDegrees.Scale(matrix.Deg2Rad(1)))
	def.MaxVelocityTorque = d.MaxVelocityTorque
	def.LinearHertz = d.LinearHertz
	def.LinearDampingRatio = d.LinearDampingRatio
	def.MaxSpringForce = d.MaxSpringForce
	def.AngularHertz = d.AngularHertz
	def.AngularDampingRatio = d.AngularDampingRatio
	def.MaxSpringTorque = d.MaxSpringTorque
	if !def.IsValid() {
		slog.Error("invalid Box3D motor joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateMotorJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DMoverJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	LinearVelocity         matrix.Vec3
	MaxForce               float32
}

func (Box3DMoverJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DMoverJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultMoverJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.LinearVelocity = engine.PhysicsVector(d.LinearVelocity)
	def.MaxForce = d.MaxForce
	if !def.IsValid() {
		slog.Error("invalid Box3D mover joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateMoverJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DParallelJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	Hertz                  float32 `default:"1"`
	DampingRatio           float32 `default:"1"`
	MaxTorque              float32 `default:"3.4028235e38"`
}

func (Box3DParallelJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DParallelJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultParallelJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.Hertz = d.Hertz
	def.DampingRatio = d.DampingRatio
	def.MaxTorque = d.MaxTorque
	if !def.IsValid() {
		slog.Error("invalid Box3D parallel joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateParallelJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DPogoJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	Normal                 matrix.Vec3 `default:"0,1,0"`
	Hertz                  float32
	DampingRatio           float32
	RestLength             float32
	MaxTensionForce        float32
	MaxCompressionForce    float32
}

func (Box3DPogoJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DPogoJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultPogoJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.Normal = engine.PhysicsVector(d.Normal.Normal())
	def.Hertz = d.Hertz
	def.DampingRatio = d.DampingRatio
	def.RestLength = d.RestLength
	def.MaxTensionForce = d.MaxTensionForce
	def.MaxCompressionForce = d.MaxCompressionForce
	if !def.IsValid() {
		slog.Error("invalid Box3D pogo joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreatePogoJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DPrismaticJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	EnableSpring           bool
	Hertz                  float32
	DampingRatio           float32
	TargetTranslation      float32
	EnableLimit            bool
	LowerTranslation       float32
	UpperTranslation       float32
	EnableMotor            bool
	MaxMotorForce          float32
	MotorSpeed             float32
}

func (Box3DPrismaticJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DPrismaticJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultPrismaticJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.EnableSpring = d.EnableSpring
	def.Hertz = d.Hertz
	def.DampingRatio = d.DampingRatio
	def.TargetTranslation = d.TargetTranslation
	def.EnableLimit = d.EnableLimit
	def.LowerTranslation = d.LowerTranslation
	def.UpperTranslation = d.UpperTranslation
	def.EnableMotor = d.EnableMotor
	def.MaxMotorForce = d.MaxMotorForce
	def.MotorSpeed = d.MotorSpeed
	if !def.IsValid() {
		slog.Error("invalid Box3D prismatic joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreatePrismaticJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DRevoluteJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	TargetAngleDegrees     float32
	EnableSpring           bool
	Hertz                  float32
	DampingRatio           float32
	EnableLimit            bool
	LowerAngleDegrees      float32
	UpperAngleDegrees      float32
	EnableMotor            bool
	MaxMotorTorque         float32
	MotorSpeedDegrees      float32
}

func (Box3DRevoluteJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DRevoluteJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultRevoluteJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.TargetAngle = float32(matrix.Deg2Rad(d.TargetAngleDegrees))
	def.EnableSpring = d.EnableSpring
	def.Hertz = d.Hertz
	def.DampingRatio = d.DampingRatio
	def.EnableLimit = d.EnableLimit
	def.LowerAngle = float32(matrix.Deg2Rad(d.LowerAngleDegrees))
	def.UpperAngle = float32(matrix.Deg2Rad(d.UpperAngleDegrees))
	def.EnableMotor = d.EnableMotor
	def.MaxMotorTorque = d.MaxMotorTorque
	def.MotorSpeed = float32(matrix.Deg2Rad(d.MotorSpeedDegrees))
	if !def.IsValid() {
		slog.Error("invalid Box3D revolute joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateRevoluteJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DSphericalJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	EnableSpring           bool
	Hertz                  float32
	DampingRatio           float32
	TargetRotationDegrees  matrix.Vec3
	EnableConeLimit        bool
	ConeAngleDegrees       float32
	EnableTwistLimit       bool
	LowerTwistAngleDegrees float32
	UpperTwistAngleDegrees float32
	EnableMotor            bool
	MaxMotorTorque         float32
	MotorVelocityDegrees   matrix.Vec3
}

func (Box3DSphericalJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DSphericalJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultSphericalJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.EnableSpring = d.EnableSpring
	def.Hertz = d.Hertz
	def.DampingRatio = d.DampingRatio
	def.TargetRotation = engine.PhysicsRotation(d.TargetRotationDegrees)
	def.EnableConeLimit = d.EnableConeLimit
	def.ConeAngle = float32(matrix.Deg2Rad(d.ConeAngleDegrees))
	def.EnableTwistLimit = d.EnableTwistLimit
	def.LowerTwistAngle = float32(matrix.Deg2Rad(d.LowerTwistAngleDegrees))
	def.UpperTwistAngle = float32(matrix.Deg2Rad(d.UpperTwistAngleDegrees))
	def.EnableMotor = d.EnableMotor
	def.MaxMotorTorque = d.MaxMotorTorque
	def.MotorVelocity = engine.PhysicsVector(d.MotorVelocityDegrees.Scale(matrix.Deg2Rad(1)))
	if !def.IsValid() {
		slog.Error("invalid Box3D spherical joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateSphericalJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DTireJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	Normal                 matrix.Vec3 `default:"0,1,0"`
	Radius                 float32     `default:"0.5"`
	HalfWidth              float32
	MaxSuspensionLength    float32 `default:"0.1"`
	RestLength             float32 `default:"0.1"`
	SuspensionHertz        float32 `default:"2"`
	SuspensionDampingRatio float32 `default:"0.5"`
	BumpDampingRatio       float32 `default:"0.5"`
	MaxSuspensionForce     float32 `default:"3.4028235e38"`
	BumpStopHertz          float32
	BumpStopDampingRatio   float32 `default:"1"`
	LateralFriction        float32 `default:"0.8"`
	RollingFriction        float32 `default:"0.8"`
	RollingResistance      float32 `default:"0.02"`
	BrakeForce             float32
	TireForceHeight        float32
}

func (Box3DTireJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DTireJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultTireJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.Normal = engine.PhysicsVector(d.Normal.Normal())
	def.Radius = d.Radius
	def.HalfWidth = d.HalfWidth
	def.MaxSuspensionLength = d.MaxSuspensionLength
	def.RestLength = d.RestLength
	def.SuspensionHertz = d.SuspensionHertz
	def.SuspensionDampingRatio = d.SuspensionDampingRatio
	def.BumpDampingRatio = d.BumpDampingRatio
	def.MaxSuspensionForce = d.MaxSuspensionForce
	def.BumpStopHertz = d.BumpStopHertz
	def.BumpStopDampingRatio = d.BumpStopDampingRatio
	def.LateralFriction = d.LateralFriction
	def.RollingFriction = d.RollingFriction
	def.RollingResistance = d.RollingResistance
	def.BrakeForce = d.BrakeForce
	def.TireForceHeight = d.TireForceHeight
	if !def.IsValid() {
		slog.Error("invalid Box3D tire joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateTireJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DWeldJoint struct {
	ConnectedEntityId      engine.EntityId
	LocalAnchorA           matrix.Vec3
	TargetAnchorB          matrix.Vec3
	FrameRotationA         matrix.Vec3
	FrameRotationB         matrix.Vec3
	ConstraintHertz        float32 `default:"60"`
	ConstraintDampingRatio float32 `default:"2"`
	ForceThreshold         float32 `default:"3.4028235e38"`
	TorqueThreshold        float32 `default:"3.4028235e38"`
	CollideConnected       bool
	LinearHertz            float32
	AngularHertz           float32
	LinearDampingRatio     float32
	AngularDampingRatio    float32
}

func (Box3DWeldJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DWeldJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultWeldJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.LinearHertz = d.LinearHertz
	def.AngularHertz = d.AngularHertz
	def.LinearDampingRatio = d.LinearDampingRatio
	def.AngularDampingRatio = d.AngularDampingRatio
	if !def.IsValid() {
		slog.Error("invalid Box3D weld joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateWeldJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}

type Box3DWheelJoint struct {
	ConnectedEntityId          engine.EntityId
	LocalAnchorA               matrix.Vec3
	TargetAnchorB              matrix.Vec3
	FrameRotationA             matrix.Vec3
	FrameRotationB             matrix.Vec3
	ConstraintHertz            float32 `default:"60"`
	ConstraintDampingRatio     float32 `default:"2"`
	ForceThreshold             float32 `default:"3.4028235e38"`
	TorqueThreshold            float32 `default:"3.4028235e38"`
	CollideConnected           bool
	EnableSuspensionSpring     bool    `default:"true"`
	SuspensionHertz            float32 `default:"1"`
	SuspensionDampingRatio     float32 `default:"0.7"`
	EnableSuspensionLimit      bool
	LowerSuspensionLimit       float32
	UpperSuspensionLimit       float32
	EnableSpinMotor            bool
	MaxSpinTorque              float32
	SpinSpeedDegrees           float32
	EnableSteering             bool
	SteeringHertz              float32 `default:"1"`
	SteeringDampingRatio       float32 `default:"0.7"`
	TargetSteeringAngleDegrees float32
	MaxSteeringTorque          float32
	EnableSteeringLimit        bool
	LowerSteeringLimitDegrees  float32
	UpperSteeringLimitDegrees  float32
}

func (Box3DWheelJoint) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (d Box3DWheelJoint) Init(owner *engine.Entity, host *engine.Host) {
	def := box3d.DefaultWheelJointDef()
	if !jointFrames(host, owner, d.ConnectedEntityId, &def.Base, d.LocalAnchorA, d.TargetAnchorB, d.FrameRotationA, d.FrameRotationB) {
		return
	}
	def.Base.CollideConnected = d.CollideConnected
	def.Base.TorqueThreshold = d.TorqueThreshold
	def.Base.ForceThreshold = d.ForceThreshold
	def.Base.ConstraintDampingRatio = d.ConstraintDampingRatio
	def.Base.ConstraintHertz = d.ConstraintHertz
	def.EnableSuspensionSpring = d.EnableSuspensionSpring
	def.SuspensionHertz = d.SuspensionHertz
	def.SuspensionDampingRatio = d.SuspensionDampingRatio
	def.EnableSuspensionLimit = d.EnableSuspensionLimit
	def.LowerSuspensionLimit = d.LowerSuspensionLimit
	def.UpperSuspensionLimit = d.UpperSuspensionLimit
	def.EnableSpinMotor = d.EnableSpinMotor
	def.MaxSpinTorque = d.MaxSpinTorque
	def.SpinSpeed = float32(matrix.Deg2Rad(d.SpinSpeedDegrees))
	def.EnableSteering = d.EnableSteering
	def.SteeringHertz = d.SteeringHertz
	def.SteeringDampingRatio = d.SteeringDampingRatio
	def.TargetSteeringAngle = float32(matrix.Deg2Rad(d.TargetSteeringAngleDegrees))
	def.MaxSteeringTorque = d.MaxSteeringTorque
	def.EnableSteeringLimit = d.EnableSteeringLimit
	def.LowerSteeringLimit = float32(matrix.Deg2Rad(d.LowerSteeringLimitDegrees))
	def.UpperSteeringLimit = float32(matrix.Deg2Rad(d.UpperSteeringLimitDegrees))
	if !def.IsValid() {
		slog.Error("invalid Box3D wheel joint settings", "entity", owner.Name())
		return
	}
	id := box3d.CreateWheelJoint(host.Physics().World(), &def)
	host.Physics().TrackJoint(owner, id)
}
