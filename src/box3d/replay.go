// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"fmt"
	"math"
)

// ---- Public replay types (from include/box3d/box3d.h) ----

// RecPlayerInfo summarizes a recording read once at open so a viewer can frame and label it.
type RecPlayerInfo struct {
	FrameCount   int
	WorkerCount  int
	TimeStep     float32
	SubStepCount int
	LengthScale  float32
	Bounds       AABB
}

// RecQueryType identifies the kind of a recorded spatial query, matching the public query and cast functions.
type RecQueryType int

const (
	RecQueryOverlapAABB RecQueryType = iota
	RecQueryOverlapShape
	RecQueryCastRay
	RecQueryCastShape
	RecQueryCastRayClosest
	RecQueryCastMover
	RecQueryCollideMover
)

// RecQueryInfo describes a spatial query recorded during a replayed frame, exposed for inspection.
type RecQueryInfo struct {
	Type        RecQueryType
	Filter      QueryFilter
	AABB        AABB
	Origin      Pos
	Translation Vec3
	HitCount    int
	Key         uint64
	Id          uint64
	Name        string
}

// RecQueryHit is one result of a recorded spatial query.
type RecQueryHit struct {
	Shape    ShapeId
	Point    Pos
	Normal   Vec3
	Fraction float32
}

// ---- Internal replay types (from src/replay.h) ----

const (
	b3MaxNameLength              = 256
	b3RecKeyframeIntervalDefault = 16
	b3RecKeyframeBudgetDefault   = 512 * 1024 * 1024
)

type b3RecQueryKind = RecQueryType

const (
	b3RecQOverlapAABB    b3RecQueryKind = RecQueryOverlapAABB
	b3RecQOverlapShape   b3RecQueryKind = RecQueryOverlapShape
	b3RecQCastRay        b3RecQueryKind = RecQueryCastRay
	b3RecQCastShape      b3RecQueryKind = RecQueryCastShape
	b3RecQCastRayClosest b3RecQueryKind = RecQueryCastRayClosest
	b3RecQCastMover      b3RecQueryKind = RecQueryCastMover
	b3RecQCollideMover   b3RecQueryKind = RecQueryCollideMover
)

// b3RecRecordedHit is a single recorded callback hit, used both as reader scratch during query
// replay and as the per-frame draw store.
type b3RecRecordedHit struct {
	id             ShapeId
	point          Pos
	normal         Vec3
	fraction       float32
	userMaterialId uint64
	triangleIndex  int
	childIndex     int
	plane          PlaneResult
	planeCount     int
	userReturnF    float32
	userReturnB    bool
}

// b3RecDrawQuery is the per-frame draw record for one query call.
type b3RecDrawQuery struct {
	kind         b3RecQueryKind
	key          uint64
	filter       QueryFilter
	aabb         AABB
	proxyPoints  [MaxShapeCastPoints]Vec3
	proxyCount   int
	proxyRadius  float32
	mover        Capsule
	origin       Pos
	translation  Vec3
	castFraction float32
	rayResult    RayResult
	shape        ShapeId
	hitStart     int
	hitCount     int
}

// b3RegistrySlot is one slot in the preloaded geometry registry.
type b3RegistrySlot struct {
	kind        b3GeometryKind
	byteCount   int
	bytes       []byte
	hull        *HullData
	mesh        *MeshData
	heightField *HeightFieldData
	compound    *CompoundData
}

// b3RecReader holds reader state threaded through the replay loop and all dispatch functions.
type b3RecReader struct {
	data          []byte
	size          int
	cursor        int
	replayWorldId WorldId
	ok            bool
	diverged      bool

	owner *RecPlayer

	matScratch []SurfaceMaterial

	slots []b3RegistrySlot

	tags   []b3RecTag
	tagMap map[uint64]int

	pendingQueryKey uint64

	hits         []b3RecRecordedHit
	proxyScratch []Vec3
}

// b3RecKeyframe is a stored snapshot for fast backward seek.
type b3RecKeyframe struct {
	image        []byte
	frame        int
	cursor       int
	divergeFrame int
	diverged     bool
	bodyIds      []BodyId
}

// RecPlayer is an opaque incremental replay player with a keyframe ring for O(interval) backward seek.
type RecPlayer struct {
	data                 []byte
	size                 int
	headerEnd            int
	registryEnd          int
	lengthScale          float32
	previousLengthScale  float32
	frame                int
	frameCount           int
	recordedDt           float32
	recordedSubStepCount int
	recordedWorkerCount  int
	bounds               AABB
	atEnd                bool
	atPreStep            bool
	divergeFrame         int

	bodyIds       []BodyId
	frame0BodyIds []BodyId

	frameQueries []b3RecDrawQuery
	frameHits    []b3RecRecordedHit

	createDebugShape  CreateDebugShapeCallback
	destroyDebugShape DestroyDebugShapeCallback
	debugShapeContext any

	rdr b3RecReader

	frame0Image []byte

	keyframes           []b3RecKeyframe
	keyframeBudget      int
	keyframeBytes       int
	keyframeMinInterval int
	keyframeInterval    int
	lastKeyframeFrame   int

	keyframeRec *Recording
}

// ---- Read primitives ----

func b3RecRdrCheck(rdr *b3RecReader, size int) {
	if size < 0 || int64(rdr.cursor)+int64(size) > int64(rdr.size) {
		rdr.ok = false
	}
}

func b3RecR_U8(rdr *b3RecReader) uint8 {
	b3RecRdrCheck(rdr, 1)
	if !rdr.ok {
		return 0
	}
	v := rdr.data[rdr.cursor]
	rdr.cursor++
	return v
}

func b3RecR_U16(rdr *b3RecReader) uint16 {
	b3RecRdrCheck(rdr, 2)
	if !rdr.ok {
		return 0
	}
	v := binary.LittleEndian.Uint16(rdr.data[rdr.cursor : rdr.cursor+2])
	rdr.cursor += 2
	return v
}

func b3RecR_U24(rdr *b3RecReader) uint32 {
	b3RecRdrCheck(rdr, 3)
	if !rdr.ok {
		return 0
	}
	v := uint32(rdr.data[rdr.cursor]) | (uint32(rdr.data[rdr.cursor+1]) << 8) | (uint32(rdr.data[rdr.cursor+2]) << 16)
	rdr.cursor += 3
	return v
}

func b3RecR_U32(rdr *b3RecReader) uint32 {
	b3RecRdrCheck(rdr, 4)
	if !rdr.ok {
		return 0
	}
	v := binary.LittleEndian.Uint32(rdr.data[rdr.cursor : rdr.cursor+4])
	rdr.cursor += 4
	return v
}

func b3RecR_U64(rdr *b3RecReader) uint64 {
	b3RecRdrCheck(rdr, 8)
	if !rdr.ok {
		return 0
	}
	v := binary.LittleEndian.Uint64(rdr.data[rdr.cursor : rdr.cursor+8])
	rdr.cursor += 8
	return v
}

func b3RecR_I32(rdr *b3RecReader) int32 {
	return int32(b3RecR_U32(rdr))
}

func b3RecR_F32(rdr *b3RecReader) float32 {
	return math.Float32frombits(b3RecR_U32(rdr))
}

func b3RecR_F64(rdr *b3RecReader) float64 {
	return math.Float64frombits(b3RecR_U64(rdr))
}

func b3RecR_BOOL(rdr *b3RecReader) bool {
	return b3RecR_U8(rdr) != 0
}

func b3RecR_VEC3(rdr *b3RecReader) Vec3 {
	return Vec3{X: b3RecR_F32(rdr), Y: b3RecR_F32(rdr), Z: b3RecR_F32(rdr)}
}

func b3RecR_QUAT(rdr *b3RecReader) Quat {
	vx := b3RecR_F32(rdr)
	vy := b3RecR_F32(rdr)
	vz := b3RecR_F32(rdr)
	s := b3RecR_F32(rdr)
	return Quat{V: Vec3{X: vx, Y: vy, Z: vz}, S: s}
}

func b3RecR_TRANSFORM(rdr *b3RecReader) Transform {
	return Transform{P: b3RecR_VEC3(rdr), Q: b3RecR_QUAT(rdr)}
}

func b3RecR_POSITION(rdr *b3RecReader) Pos {
	return Pos{X: b3RecR_F32(rdr), Y: b3RecR_F32(rdr), Z: b3RecR_F32(rdr)}
}

func b3RecR_WORLDXF(rdr *b3RecReader) WorldTransform {
	return WorldTransform{P: b3RecR_POSITION(rdr), Q: b3RecR_QUAT(rdr)}
}

func b3RecR_MATRIX3(rdr *b3RecReader) Matrix3 {
	return Matrix3{CX: b3RecR_VEC3(rdr), CY: b3RecR_VEC3(rdr), CZ: b3RecR_VEC3(rdr)}
}

func b3RecR_AABB(rdr *b3RecReader) AABB {
	return AABB{LowerBound: b3RecR_VEC3(rdr), UpperBound: b3RecR_VEC3(rdr)}
}

func b3RecR_QUERYFILTER(rdr *b3RecReader) QueryFilter {
	f := DefaultQueryFilter()
	f.CategoryBits = b3RecR_U64(rdr)
	f.MaskBits = b3RecR_U64(rdr)
	return f
}

func b3RecCheckReserve(rdr *b3RecReader, need int) bool {
	remaining := rdr.size - rdr.cursor
	if need < 0 || remaining < 0 || need > remaining {
		rdr.ok = false
		return false
	}
	return true
}

func b3RecR_SHAPEPROXY(rdr *b3RecReader) ShapeProxy {
	var p ShapeProxy
	count := int(b3RecR_I32(rdr))
	if count < 0 {
		count = 0
	}
	if count > MaxShapeCastPoints {
		count = MaxShapeCastPoints
	}
	if count > 0 && b3RecCheckReserve(rdr, count) {
		if cap(rdr.proxyScratch) < count {
			rdr.proxyScratch = make([]Vec3, count)
		} else {
			rdr.proxyScratch = rdr.proxyScratch[:count]
		}
		for i := 0; i < count; i++ {
			rdr.proxyScratch[i] = b3RecR_VEC3(rdr)
		}
		p.Points = rdr.proxyScratch[:count]
	}
	p.Radius = b3RecR_F32(rdr)
	return p
}

func b3RecR_TREESTATS(rdr *b3RecReader) TreeStats {
	return TreeStats{
		NodeVisits: int(b3RecR_I32(rdr)),
		LeafVisits: int(b3RecR_I32(rdr)),
	}
}

func b3RecR_RAYRESULT(rdr *b3RecReader) RayResult {
	return RayResult{
		ShapeId:        b3RecR_SHAPEID(rdr),
		Point:          b3RecR_POSITION(rdr),
		Normal:         b3RecR_VEC3(rdr),
		UserMaterialId: b3RecR_U64(rdr),
		Fraction:       b3RecR_F32(rdr),
		TriangleIndex:  int(b3RecR_I32(rdr)),
		ChildIndex:     int(b3RecR_I32(rdr)),
		Hit:            b3RecR_BOOL(rdr),
	}
}

func b3RecR_PLANERESULT(rdr *b3RecReader) PlaneResult {
	return PlaneResult{
		Plane: Plane{
			Normal: b3RecR_VEC3(rdr),
			Offset: b3RecR_F32(rdr),
		},
		Point:         b3RecR_VEC3(rdr),
		TriangleIndex: int(b3RecR_I32(rdr)),
		ChildIndex:    int(b3RecR_I32(rdr)),
		MaterialIndex: int(b3RecR_I32(rdr)),
	}
}

func b3RecR_WORLDID(rdr *b3RecReader) WorldId { return LoadWorldId(b3RecR_U32(rdr)) }
func b3RecR_BODYID(rdr *b3RecReader) BodyId   { return LoadBodyId(b3RecR_U64(rdr)) }
func b3RecR_SHAPEID(rdr *b3RecReader) ShapeId { return LoadShapeId(b3RecR_U64(rdr)) }
func b3RecR_JOINTID(rdr *b3RecReader) JointId { return LoadJointId(b3RecR_U64(rdr)) }

func b3RecR_SPHERE(rdr *b3RecReader) Sphere {
	return Sphere{Center: b3RecR_VEC3(rdr), Radius: b3RecR_F32(rdr)}
}

func b3RecR_CAPSULE(rdr *b3RecReader) Capsule {
	return Capsule{Center1: b3RecR_VEC3(rdr), Center2: b3RecR_VEC3(rdr), Radius: b3RecR_F32(rdr)}
}

func b3RecR_GEOMID(rdr *b3RecReader) uint32 { return b3RecR_U32(rdr) }

func b3RecR_FILTER(rdr *b3RecReader) Filter {
	return Filter{
		CategoryBits: b3RecR_U64(rdr),
		MaskBits:     b3RecR_U64(rdr),
		GroupIndex:   int(b3RecR_I32(rdr)),
	}
}

func b3RecR_MATERIAL(rdr *b3RecReader) SurfaceMaterial {
	m := DefaultSurfaceMaterial()
	m.Friction = b3RecR_F32(rdr)
	m.Restitution = b3RecR_F32(rdr)
	m.RollingResistance = b3RecR_F32(rdr)
	m.TangentVelocity = b3RecR_VEC3(rdr)
	m.UserMaterialId = b3RecR_U64(rdr)
	m.CustomColor = b3RecR_U32(rdr)
	return m
}

func b3RecR_MASSDATA(rdr *b3RecReader) MassData {
	return MassData{
		Mass:    b3RecR_F32(rdr),
		Center:  b3RecR_VEC3(rdr),
		Inertia: b3RecR_MATRIX3(rdr),
	}
}

func b3RecR_STR(rdr *b3RecReader) string {
	length := b3RecR_U16(rdr)
	if length == 0xFFFF {
		return ""
	}
	n := int(length)
	if n > b3MaxNameLength {
		n = b3MaxNameLength
	}
	b3RecRdrCheck(rdr, int(length))
	if !rdr.ok {
		return ""
	}
	s := ""
	if n > 0 {
		s = string(rdr.data[rdr.cursor : rdr.cursor+n])
	}
	rdr.cursor += int(length)
	return s
}

// ---- Def readers ----

func b3RecR_EXPLOSIONDEF(rdr *b3RecReader) ExplosionDef {
	def := DefaultExplosionDef()
	def.MaskBits = b3RecR_U64(rdr)
	def.Position = b3RecR_POSITION(rdr)
	def.Radius = b3RecR_F32(rdr)
	def.Falloff = b3RecR_F32(rdr)
	def.ImpulsePerArea = b3RecR_F32(rdr)
	return def
}

func b3RecR_BODYDEF(rdr *b3RecReader) BodyDef {
	def := DefaultBodyDef()
	def.Type = BodyType(b3RecR_I32(rdr))
	def.Position = b3RecR_POSITION(rdr)
	def.Rotation = b3RecR_QUAT(rdr)
	def.LinearVelocity = b3RecR_VEC3(rdr)
	def.AngularVelocity = b3RecR_VEC3(rdr)
	def.LinearDamping = b3RecR_F32(rdr)
	def.AngularDamping = b3RecR_F32(rdr)
	def.GravityScale = b3RecR_F32(rdr)
	def.SleepThreshold = b3RecR_F32(rdr)
	def.SafetyFactor = b3RecR_F32(rdr)
	def.Name = b3RecR_STR(rdr)
	_ = b3RecR_U64(rdr) // userData placeholder
	def.FixedRotation = b3RecR_BOOL(rdr)
	def.EnableSleep = b3RecR_BOOL(rdr)
	def.IsAwake = b3RecR_BOOL(rdr)
	def.IsBullet = b3RecR_BOOL(rdr)
	def.IsEnabled = b3RecR_BOOL(rdr)
	def.AllowFastRotation = b3RecR_BOOL(rdr)
	def.EnableContactRecycling = b3RecR_BOOL(rdr)
	def.UserData = nil
	return def
}

func b3RecR_SHAPEDEF(rdr *b3RecReader) ShapeDef {
	def := DefaultShapeDef()
	def.Name = b3RecR_STR(rdr)
	_ = b3RecR_U64(rdr) // userData placeholder

	matCount := int(b3RecR_I32(rdr))
	if matCount < 0 {
		matCount = 0
	}
	if matCount > 0 && b3RecCheckReserve(rdr, matCount) {
		if cap(rdr.matScratch) < matCount {
			rdr.matScratch = make([]SurfaceMaterial, matCount)
		} else {
			rdr.matScratch = rdr.matScratch[:matCount]
		}
		for i := 0; i < matCount; i++ {
			rdr.matScratch[i] = b3RecR_MATERIAL(rdr)
		}
		def.Materials = rdr.matScratch[:matCount]
	} else {
		for i := 0; i < matCount; i++ {
			_ = b3RecR_MATERIAL(rdr)
		}
		def.Materials = nil
	}

	def.BaseMaterial = b3RecR_MATERIAL(rdr)
	def.Density = b3RecR_F32(rdr)
	def.ExplosionScale = b3RecR_F32(rdr)
	def.Filter = b3RecR_FILTER(rdr)
	def.EnableCustomFiltering = b3RecR_BOOL(rdr)
	def.IsSensor = b3RecR_BOOL(rdr)
	def.EnableSensorEvents = b3RecR_BOOL(rdr)
	def.EnableContactEvents = b3RecR_BOOL(rdr)
	def.EnableHitEvents = b3RecR_BOOL(rdr)
	def.EnablePreSolveEvents = b3RecR_BOOL(rdr)
	def.InvokeContactCreation = b3RecR_BOOL(rdr)
	def.UpdateBodyMass = b3RecR_BOOL(rdr)
	def.EnableSpeculativeContact = b3RecR_BOOL(rdr)
	def.UserData = nil
	return def
}

func b3RecR_JointBase(rdr *b3RecReader, base *JointDef) {
	_ = b3RecR_U64(rdr) // userData
	base.BodyIdA = b3RecR_BODYID(rdr)
	base.BodyIdB = b3RecR_BODYID(rdr)
	base.LocalFrameA = b3RecR_TRANSFORM(rdr)
	base.LocalFrameB = b3RecR_TRANSFORM(rdr)
	base.ForceThreshold = b3RecR_F32(rdr)
	base.TorqueThreshold = b3RecR_F32(rdr)
	base.ConstraintHertz = b3RecR_F32(rdr)
	base.ConstraintDampingRatio = b3RecR_F32(rdr)
	base.DrawScale = b3RecR_F32(rdr)
	base.CollideConnected = b3RecR_BOOL(rdr)
	base.UserData = nil
}

func b3RecR_PARALLELJOINTDEF(rdr *b3RecReader) ParallelJointDef {
	def := DefaultParallelJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.Hertz = b3RecR_F32(rdr)
	def.DampingRatio = b3RecR_F32(rdr)
	def.MaxTorque = b3RecR_F32(rdr)
	return def
}

func b3RecR_MOTIONLOCKJOINTDEF(rdr *b3RecReader) MotionLockJointDef {
	def := DefaultMotionLockJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.LockLinearX = b3RecR_BOOL(rdr)
	def.LockLinearY = b3RecR_BOOL(rdr)
	def.LockLinearZ = b3RecR_BOOL(rdr)
	def.LockAngularXY = b3RecR_BOOL(rdr)
	return def
}

func b3RecR_DISTANCEJOINTDEF(rdr *b3RecReader) DistanceJointDef {
	def := DefaultDistanceJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.Length = b3RecR_F32(rdr)
	def.EnableSpring = b3RecR_BOOL(rdr)
	def.LowerSpringForce = b3RecR_F32(rdr)
	def.UpperSpringForce = b3RecR_F32(rdr)
	def.Hertz = b3RecR_F32(rdr)
	def.DampingRatio = b3RecR_F32(rdr)
	def.EnableLimit = b3RecR_BOOL(rdr)
	def.MinLength = b3RecR_F32(rdr)
	def.MaxLength = b3RecR_F32(rdr)
	def.EnableMotor = b3RecR_BOOL(rdr)
	def.MaxMotorForce = b3RecR_F32(rdr)
	def.MotorSpeed = b3RecR_F32(rdr)
	return def
}

func b3RecR_FILTERJOINTDEF(rdr *b3RecReader) FilterJointDef {
	def := DefaultFilterJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	return def
}

func b3RecR_MOTORJOINTDEF(rdr *b3RecReader) MotorJointDef {
	def := DefaultMotorJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.LinearVelocity = b3RecR_VEC3(rdr)
	def.MaxVelocityForce = b3RecR_F32(rdr)
	def.AngularVelocity = b3RecR_VEC3(rdr)
	def.MaxVelocityTorque = b3RecR_F32(rdr)
	def.LinearHertz = b3RecR_F32(rdr)
	def.LinearDampingRatio = b3RecR_F32(rdr)
	def.MaxSpringForce = b3RecR_F32(rdr)
	def.AngularHertz = b3RecR_F32(rdr)
	def.AngularDampingRatio = b3RecR_F32(rdr)
	def.MaxSpringTorque = b3RecR_F32(rdr)
	return def
}

func b3RecR_PRISMATICJOINTDEF(rdr *b3RecReader) PrismaticJointDef {
	def := DefaultPrismaticJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.EnableSpring = b3RecR_BOOL(rdr)
	def.Hertz = b3RecR_F32(rdr)
	def.DampingRatio = b3RecR_F32(rdr)
	def.TargetTranslation = b3RecR_F32(rdr)
	def.EnableLimit = b3RecR_BOOL(rdr)
	def.LowerTranslation = b3RecR_F32(rdr)
	def.UpperTranslation = b3RecR_F32(rdr)
	def.EnableMotor = b3RecR_BOOL(rdr)
	def.MaxMotorForce = b3RecR_F32(rdr)
	def.MotorSpeed = b3RecR_F32(rdr)
	return def
}

func b3RecR_REVOLUTEJOINTDEF(rdr *b3RecReader) RevoluteJointDef {
	def := DefaultRevoluteJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.TargetAngle = b3RecR_F32(rdr)
	def.EnableSpring = b3RecR_BOOL(rdr)
	def.Hertz = b3RecR_F32(rdr)
	def.DampingRatio = b3RecR_F32(rdr)
	def.EnableLimit = b3RecR_BOOL(rdr)
	def.LowerAngle = b3RecR_F32(rdr)
	def.UpperAngle = b3RecR_F32(rdr)
	def.EnableMotor = b3RecR_BOOL(rdr)
	def.MaxMotorTorque = b3RecR_F32(rdr)
	def.MotorSpeed = b3RecR_F32(rdr)
	return def
}

func b3RecR_SPHERICALJOINTDEF(rdr *b3RecReader) SphericalJointDef {
	def := DefaultSphericalJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.EnableSpring = b3RecR_BOOL(rdr)
	def.Hertz = b3RecR_F32(rdr)
	def.DampingRatio = b3RecR_F32(rdr)
	def.TargetRotation = b3RecR_QUAT(rdr)
	def.EnableConeLimit = b3RecR_BOOL(rdr)
	def.ConeAngle = b3RecR_F32(rdr)
	def.EnableTwistLimit = b3RecR_BOOL(rdr)
	def.LowerTwistAngle = b3RecR_F32(rdr)
	def.UpperTwistAngle = b3RecR_F32(rdr)
	def.EnableMotor = b3RecR_BOOL(rdr)
	def.MaxMotorTorque = b3RecR_F32(rdr)
	def.MotorVelocity = b3RecR_VEC3(rdr)
	return def
}

func b3RecR_WELDJOINTDEF(rdr *b3RecReader) WeldJointDef {
	def := DefaultWeldJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.LinearHertz = b3RecR_F32(rdr)
	def.AngularHertz = b3RecR_F32(rdr)
	def.LinearDampingRatio = b3RecR_F32(rdr)
	def.AngularDampingRatio = b3RecR_F32(rdr)
	return def
}

func b3RecR_WHEELJOINTDEF(rdr *b3RecReader) WheelJointDef {
	def := DefaultWheelJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.EnableSuspensionSpring = b3RecR_BOOL(rdr)
	def.SuspensionHertz = b3RecR_F32(rdr)
	def.SuspensionDampingRatio = b3RecR_F32(rdr)
	def.EnableSuspensionLimit = b3RecR_BOOL(rdr)
	def.LowerSuspensionLimit = b3RecR_F32(rdr)
	def.UpperSuspensionLimit = b3RecR_F32(rdr)
	def.EnableSpinMotor = b3RecR_BOOL(rdr)
	def.MaxSpinTorque = b3RecR_F32(rdr)
	def.SpinSpeed = b3RecR_F32(rdr)
	def.EnableSteering = b3RecR_BOOL(rdr)
	def.SteeringHertz = b3RecR_F32(rdr)
	def.SteeringDampingRatio = b3RecR_F32(rdr)
	def.TargetSteeringAngle = b3RecR_F32(rdr)
	def.MaxSteeringTorque = b3RecR_F32(rdr)
	def.EnableSteeringLimit = b3RecR_BOOL(rdr)
	def.LowerSteeringLimit = b3RecR_F32(rdr)
	def.UpperSteeringLimit = b3RecR_F32(rdr)
	return def
}

func b3RecR_MOVERJOINTDEF(rdr *b3RecReader) MoverJointDef {
	def := DefaultMoverJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.LinearVelocity = b3RecR_VEC3(rdr)
	def.MaxForce = b3RecR_F32(rdr)
	return def
}

func b3RecR_POGOJOINTDEF(rdr *b3RecReader) PogoJointDef {
	def := DefaultPogoJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.Normal = b3RecR_VEC3(rdr)
	def.Hertz = b3RecR_F32(rdr)
	def.DampingRatio = b3RecR_F32(rdr)
	def.RestLength = b3RecR_F32(rdr)
	def.MaxTensionForce = b3RecR_F32(rdr)
	def.MaxCompressionForce = b3RecR_F32(rdr)
	def.Impulse = b3RecR_F32(rdr)
	def.Velocity = b3RecR_F32(rdr)
	return def
}

func b3RecR_TIREJOINTDEF(rdr *b3RecReader) TireJointDef {
	def := DefaultTireJointDef()
	b3RecR_JointBase(rdr, &def.Base)
	def.Normal = b3RecR_VEC3(rdr)
	def.Radius = b3RecR_F32(rdr)
	def.HalfWidth = b3RecR_F32(rdr)
	def.MaxSuspensionLength = b3RecR_F32(rdr)
	def.RestLength = b3RecR_F32(rdr)
	def.SuspensionHertz = b3RecR_F32(rdr)
	def.SuspensionDampingRatio = b3RecR_F32(rdr)
	def.BumpDampingRatio = b3RecR_F32(rdr)
	def.MaxSuspensionForce = b3RecR_F32(rdr)
	def.BumpStopHertz = b3RecR_F32(rdr)
	def.BumpStopDampingRatio = b3RecR_F32(rdr)
	def.LateralFriction = b3RecR_F32(rdr)
	def.RollingFriction = b3RecR_F32(rdr)
	def.RollingResistance = b3RecR_F32(rdr)
	def.BrakeForce = b3RecR_F32(rdr)
	def.TireForceHeight = b3RecR_F32(rdr)
	def.SuspensionImpulse = b3RecR_F32(rdr)
	def.StopImpulse = b3RecR_F32(rdr)
	def.LateralImpulse = b3RecR_F32(rdr)
	def.RollingImpulse = b3RecR_F32(rdr)
	return def
}

// ---- ID retargeting & validation ----

func b3RecMakeBodyId(rdr *b3RecReader, recorded BodyId) BodyId {
	return BodyId{
		Index1:     recorded.Index1,
		World0:     rdr.replayWorldId.Index1 - 1,
		Generation: recorded.Generation,
	}
}

func b3RecMakeShapeId(rdr *b3RecReader, recorded ShapeId) ShapeId {
	return ShapeId{
		Index1:     recorded.Index1,
		World0:     rdr.replayWorldId.Index1 - 1,
		Generation: recorded.Generation,
	}
}

func b3RecMakeJointId(rdr *b3RecReader, recorded JointId) JointId {
	return JointId{
		Index1:     recorded.Index1,
		World0:     rdr.replayWorldId.Index1 - 1,
		Generation: recorded.Generation,
	}
}

func b3RecCheckId(rdr *b3RecReader, kind string, gotIndex int32, gotGen uint16, recIndex int32, recGen uint16) {
	if gotIndex != recIndex || gotGen != recGen {
		fmt.Printf("b3ReplayFile: %s id mismatch (rec index1=%d gen=%d, got index1=%d gen=%d)\n",
			kind, recIndex, recGen, gotIndex, gotGen)
		rdr.ok = false
	}
}

func b3RecCheckBodyId(rdr *b3RecReader, got, rec BodyId) {
	b3RecCheckId(rdr, "body", got.Index1, got.Generation, rec.Index1, rec.Generation)
}

func b3RecCheckShapeId(rdr *b3RecReader, got, rec ShapeId) {
	b3RecCheckId(rdr, "shape", got.Index1, got.Generation, rec.Index1, rec.Generation)
}

func b3RecCheckJointId(rdr *b3RecReader, got, rec JointId) {
	b3RecCheckId(rdr, "joint", got.Index1, got.Generation, rec.Index1, rec.Generation)
}

// b3RecGetSlot returns a geometry slot with kind validation.
func b3RecGetSlot(rdr *b3RecReader, id uint32, kind b3GeometryKind) *b3RegistrySlot {
	if rdr == nil || int(id) >= len(rdr.slots) || rdr.slots[id].kind != kind {
		return nil
	}
	return &rdr.slots[id]
}

// ---- Query replay helpers ----

func b3RecEnsureHits(rdr *b3RecReader, n int) {
	if !b3RecCheckReserve(rdr, n) {
		return
	}
	if cap(rdr.hits) < n {
		newCap := n + 8
		grown := make([]b3RecRecordedHit, n, newCap)
		copy(grown, rdr.hits)
		rdr.hits = grown
	} else {
		rdr.hits = rdr.hits[:n]
	}
}

func b3RecF32Differs(a, b float32) bool {
	return math.Float32bits(a) != math.Float32bits(b)
}

func b3RecVec3Differs(a, b Vec3) bool {
	return b3RecF32Differs(a.X, b.X) || b3RecF32Differs(a.Y, b.Y) || b3RecF32Differs(a.Z, b.Z)
}

type b3RecReplayQueryCtx struct {
	rdr    *b3RecReader
	hits   []b3RecRecordedHit
	count  int
	cursor int
}

func b3RecReplayOverlapTrampoline(id ShapeId, ctx any) bool {
	rc := ctx.(*b3RecReplayQueryCtx)
	if rc.cursor >= rc.count {
		rc.rdr.diverged = true
		return false
	}
	h := &rc.hits[rc.cursor]
	rc.cursor++
	if id.Index1 != h.id.Index1 || id.Generation != h.id.Generation {
		rc.rdr.diverged = true
	}
	return h.userReturnB
}

func b3RecReplayMoverFilterTrampoline(id ShapeId, ctx any) bool {
	return b3RecReplayOverlapTrampoline(id, ctx)
}

func b3RecReplayCastTrampoline(id ShapeId, point Pos, normal Vec3, fraction float32, userMaterialId uint64,
	triangleIndex int, childIndex int, ctx any) float32 {
	rc := ctx.(*b3RecReplayQueryCtx)
	if rc.cursor >= rc.count {
		rc.rdr.diverged = true
		return 0.0
	}
	h := &rc.hits[rc.cursor]
	rc.cursor++
	if id.Index1 != h.id.Index1 || id.Generation != h.id.Generation ||
		b3RecVec3Differs(SubPos(point, h.point), Vec3Zero) || b3RecVec3Differs(normal, h.normal) ||
		b3RecF32Differs(fraction, h.fraction) || userMaterialId != h.userMaterialId ||
		triangleIndex != h.triangleIndex || childIndex != h.childIndex {
		rc.rdr.diverged = true
	}
	return h.userReturnF
}

func b3RecReplayPlaneTrampoline(id ShapeId, planes []PlaneResult, ctx any) bool {
	rc := ctx.(*b3RecReplayQueryCtx)
	if rc.cursor >= rc.count {
		rc.rdr.diverged = true
		return true
	}
	head := &rc.hits[rc.cursor]
	recordedCount := head.planeCount
	ret := head.userReturnB
	planeCount := len(planes)
	if id.Index1 != head.id.Index1 || id.Generation != head.id.Generation || recordedCount != planeCount {
		rc.rdr.diverged = true
	}
	n := recordedCount
	if planeCount < n {
		n = planeCount
	}
	for i := 0; i < n; i++ {
		h := &rc.hits[rc.cursor+i]
		if b3RecVec3Differs(h.plane.Plane.Normal, planes[i].Plane.Normal) ||
			b3RecF32Differs(h.plane.Plane.Offset, planes[i].Plane.Offset) ||
			b3RecVec3Differs(h.plane.Point, planes[i].Point) ||
			h.plane.TriangleIndex != planes[i].TriangleIndex ||
			h.plane.ChildIndex != planes[i].ChildIndex ||
			h.plane.MaterialIndex != planes[i].MaterialIndex {
			rc.rdr.diverged = true
		}
	}
	rc.cursor += recordedCount
	return ret
}

func b3RecStashProxy(q *b3RecDrawQuery, proxy *ShapeProxy) {
	count := len(proxy.Points)
	if count > MaxShapeCastPoints {
		count = MaxShapeCastPoints
	}
	q.proxyCount = count
	q.proxyRadius = proxy.Radius
	for i := 0; i < count; i++ {
		q.proxyPoints[i] = proxy.Points[i]
	}
}

func b3RecComputeQueryBounds(q *b3RecDrawQuery) {
	if q.kind == b3RecQOverlapAABB {
		return
	}

	var local [MaxShapeCastPoints]Vec3
	count := 0
	var radius float32
	switch q.kind {
	case b3RecQCastMover, b3RecQCollideMover:
		local[0] = q.mover.Center1
		local[1] = q.mover.Center2
		count = 2
		radius = q.mover.Radius
	case b3RecQOverlapShape, b3RecQCastShape:
		count = q.proxyCount
		for i := 0; i < count; i++ {
			local[i] = q.proxyPoints[i]
		}
		radius = q.proxyRadius
	}
	if count == 0 {
		local[0] = Vec3Zero
		count = 1
	}

	end := OffsetPos(q.origin, q.translation)
	var world [2 * MaxShapeCastPoints]Vec3
	n := 0
	for i := 0; i < count; i++ {
		world[n] = ToVec3(OffsetPos(q.origin, local[i]))
		n++
		world[n] = ToVec3(OffsetPos(end, local[i]))
		n++
	}
	q.aabb = MakeAABB(world[:n], radius)
}

func b3RecStashQueryBegin(player *RecPlayer, kind b3RecQueryKind, hits []b3RecRecordedHit) *b3RecDrawQuery {
	q := b3RecDrawQuery{
		kind:     kind,
		key:      player.rdr.pendingQueryKey,
		hitStart: len(player.frameHits),
		hitCount: len(hits),
	}
	player.rdr.pendingQueryKey = 0
	if len(hits) > 0 {
		player.frameHits = append(player.frameHits, hits...)
	}
	player.frameQueries = append(player.frameQueries, q)
	return &player.frameQueries[len(player.frameQueries)-1]
}

// ---- Outliner body tracking ----

func b3RecTrackBodyCreate(player *RecPlayer, id BodyId) {
	player.bodyIds = append(player.bodyIds, id)
}

func b3RecTrackBodyDestroy(player *RecPlayer, id BodyId) {
	for i := range player.bodyIds {
		if player.bodyIds[i] == id {
			player.bodyIds[i] = NullBodyId
			return
		}
	}
}

func b3RecSeedBodyIds(player *RecPlayer) {
	world := b3GetWorldFromId(player.rdr.replayWorldId)
	player.bodyIds = player.bodyIds[:0]
	count := world.bodies.count()
	for i := 0; i < count; i++ {
		if world.bodies.data[i].id != i {
			continue
		}
		b3RecTrackBodyCreate(player, b3MakeBodyId(world, i))
	}
}

func b3RecSeedFrame0BodyIds(player *RecPlayer) {
	b3RecSeedBodyIds(player)
	if len(player.bodyIds) > 0 {
		player.frame0BodyIds = make([]BodyId, len(player.bodyIds))
		copy(player.frame0BodyIds, player.bodyIds)
	} else {
		player.frame0BodyIds = nil
	}
}

// ---- Op dispatcher ----

func b3RecDispatchOne(rdr *b3RecReader) int {
	if rdr.cursor >= rdr.size || !rdr.ok {
		return -1
	}
	opcode := b3RecR_U8(rdr)
	payloadSize := b3RecR_U24(rdr)
	if !rdr.ok {
		return -1
	}

	payloadStart := rdr.cursor

	switch opcode {
	case b3RecOpDestroyWorld:
		_ = b3RecR_WORLDID(rdr)

	case b3RecOpStep:
		_ = b3RecR_WORLDID(rdr)
		dt := b3RecR_F32(rdr)
		subStepCount := b3RecR_I32(rdr)
		if rdr.ok {
			WorldStep(rdr.replayWorldId, dt, int(subStepCount))
		}

	case b3RecOpWorldEnableSleeping:
		_ = b3RecR_WORLDID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WorldEnableSleeping(rdr.replayWorldId, flag)
		}

	case b3RecOpWorldEnableContinuous:
		_ = b3RecR_WORLDID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WorldEnableContinuous(rdr.replayWorldId, flag)
		}

	case b3RecOpWorldSetRestitutionThreshold:
		_ = b3RecR_WORLDID(rdr)
		value := b3RecR_F32(rdr)
		if rdr.ok {
			WorldSetRestitutionThreshold(rdr.replayWorldId, value)
		}

	case b3RecOpWorldSetHitEventThreshold:
		_ = b3RecR_WORLDID(rdr)
		value := b3RecR_F32(rdr)
		if rdr.ok {
			WorldSetHitEventThreshold(rdr.replayWorldId, value)
		}

	case b3RecOpWorldSetGravity:
		_ = b3RecR_WORLDID(rdr)
		gravity := b3RecR_VEC3(rdr)
		if rdr.ok {
			WorldSetGravity(rdr.replayWorldId, gravity)
		}

	case b3RecOpWorldExplode:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_EXPLOSIONDEF(rdr)
		if rdr.ok {
			WorldExplode(rdr.replayWorldId, &def)
		}

	case b3RecOpWorldSetContactTuning:
		_ = b3RecR_WORLDID(rdr)
		hertz := b3RecR_F32(rdr)
		dampingRatio := b3RecR_F32(rdr)
		contactSpeed := b3RecR_F32(rdr)
		if rdr.ok {
			WorldSetContactTuning(rdr.replayWorldId, hertz, dampingRatio, contactSpeed)
		}

	case b3RecOpWorldSetContactRecycleDistance:
		_ = b3RecR_WORLDID(rdr)
		recycleDistance := b3RecR_F32(rdr)
		if rdr.ok {
			WorldSetContactRecycleDistance(rdr.replayWorldId, recycleDistance)
		}

	case b3RecOpWorldSetMaximumLinearSpeed:
		_ = b3RecR_WORLDID(rdr)
		maximumLinearSpeed := b3RecR_F32(rdr)
		if rdr.ok {
			WorldSetMaximumLinearSpeed(rdr.replayWorldId, maximumLinearSpeed)
		}

	case b3RecOpWorldEnableWarmStarting:
		_ = b3RecR_WORLDID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WorldEnableWarmStarting(rdr.replayWorldId, flag)
		}

	case b3RecOpWorldRebuildStaticTree:
		_ = b3RecR_WORLDID(rdr)
		if rdr.ok {
			WorldRebuildStaticTree(rdr.replayWorldId)
		}

	case b3RecOpWorldEnableSpeculative:
		_ = b3RecR_WORLDID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WorldEnableSpeculative(rdr.replayWorldId, flag)
		}

	case b3RecOpWorldSetRestitutionIterations:
		_ = b3RecR_WORLDID(rdr)
		iterations := b3RecR_I32(rdr)
		if rdr.ok {
			WorldSetRestitutionIterations(rdr.replayWorldId, int(iterations))
		}

	case b3RecOpWorldEnableRestitutionPropagation:
		_ = b3RecR_WORLDID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WorldEnableRestitutionPropagation(rdr.replayWorldId, flag)
		}

	case b3RecOpWorldSetIsotropicInertiaTolerance:
		_ = b3RecR_WORLDID(rdr)
		tolerance := b3RecR_F32(rdr)
		if rdr.ok {
			WorldSetIsotropicInertiaTolerance(rdr.replayWorldId, tolerance)
		}

	// ---- Body ops ----

	case b3RecOpCreateBody:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_BODYDEF(rdr)
		if rdr.ok {
			recId := b3RecR_BODYID(rdr)
			gotId := CreateBody(rdr.replayWorldId, &def)
			b3RecCheckBodyId(rdr, gotId, recId)
			if rdr.owner != nil {
				b3RecTrackBodyCreate(rdr.owner, gotId)
			}
		}

	case b3RecOpDestroyBody:
		body := b3RecR_BODYID(rdr)
		if rdr.ok {
			id := b3RecMakeBodyId(rdr, body)
			if rdr.owner != nil {
				b3RecTrackBodyDestroy(rdr.owner, id)
			}
			DestroyBody(id)
		}

	case b3RecOpBodySetTransform:
		body := b3RecR_BODYID(rdr)
		position := b3RecR_POSITION(rdr)
		rotation := b3RecR_QUAT(rdr)
		if rdr.ok {
			BodySetTransform(b3RecMakeBodyId(rdr, body), position, rotation)
		}

	case b3RecOpBodySetLinearVelocity:
		body := b3RecR_BODYID(rdr)
		v := b3RecR_VEC3(rdr)
		if rdr.ok {
			BodySetLinearVelocity(b3RecMakeBodyId(rdr, body), v)
		}

	case b3RecOpBodySetType:
		body := b3RecR_BODYID(rdr)
		bodyType := b3RecR_I32(rdr)
		if rdr.ok {
			BodySetType(b3RecMakeBodyId(rdr, body), BodyType(bodyType))
		}

	case b3RecOpBodySetName:
		body := b3RecR_BODYID(rdr)
		name := b3RecR_STR(rdr)
		if rdr.ok {
			BodySetName(b3RecMakeBodyId(rdr, body), name)
		}

	case b3RecOpBodySetAngularVelocity:
		body := b3RecR_BODYID(rdr)
		w := b3RecR_VEC3(rdr)
		if rdr.ok {
			BodySetAngularVelocity(b3RecMakeBodyId(rdr, body), w)
		}

	case b3RecOpBodySetTargetTransform:
		body := b3RecR_BODYID(rdr)
		target := b3RecR_WORLDXF(rdr)
		timeStep := b3RecR_F32(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodySetTargetTransform(b3RecMakeBodyId(rdr, body), target, timeStep, wake)
		}

	case b3RecOpBodyApplyForce:
		body := b3RecR_BODYID(rdr)
		force := b3RecR_VEC3(rdr)
		point := b3RecR_POSITION(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyApplyForce(b3RecMakeBodyId(rdr, body), force, point, wake)
		}

	case b3RecOpBodyApplyForceToCenter:
		body := b3RecR_BODYID(rdr)
		force := b3RecR_VEC3(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyApplyForceToCenter(b3RecMakeBodyId(rdr, body), force, wake)
		}

	case b3RecOpBodyApplyTorque:
		body := b3RecR_BODYID(rdr)
		torque := b3RecR_VEC3(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyApplyTorque(b3RecMakeBodyId(rdr, body), torque, wake)
		}

	case b3RecOpBodyApplyLinearImpulse:
		body := b3RecR_BODYID(rdr)
		impulse := b3RecR_VEC3(rdr)
		point := b3RecR_POSITION(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyApplyLinearImpulse(b3RecMakeBodyId(rdr, body), impulse, point, wake)
		}

	case b3RecOpBodyApplyLinearImpulseToCenter:
		body := b3RecR_BODYID(rdr)
		impulse := b3RecR_VEC3(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyApplyLinearImpulseToCenter(b3RecMakeBodyId(rdr, body), impulse, wake)
		}

	case b3RecOpBodyApplyAngularImpulse:
		body := b3RecR_BODYID(rdr)
		impulse := b3RecR_VEC3(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyApplyAngularImpulse(b3RecMakeBodyId(rdr, body), impulse, wake)
		}

	case b3RecOpBodySetMassData:
		body := b3RecR_BODYID(rdr)
		massData := b3RecR_MASSDATA(rdr)
		if rdr.ok {
			BodySetMassData(b3RecMakeBodyId(rdr, body), massData)
		}

	case b3RecOpBodyApplyMassFromShapes:
		body := b3RecR_BODYID(rdr)
		if rdr.ok {
			BodyApplyMassFromShapes(b3RecMakeBodyId(rdr, body))
		}

	case b3RecOpBodySetLinearDamping:
		body := b3RecR_BODYID(rdr)
		damping := b3RecR_F32(rdr)
		if rdr.ok {
			BodySetLinearDamping(b3RecMakeBodyId(rdr, body), damping)
		}

	case b3RecOpBodySetAngularDamping:
		body := b3RecR_BODYID(rdr)
		damping := b3RecR_F32(rdr)
		if rdr.ok {
			BodySetAngularDamping(b3RecMakeBodyId(rdr, body), damping)
		}

	case b3RecOpBodySetGravityScale:
		body := b3RecR_BODYID(rdr)
		scale := b3RecR_F32(rdr)
		if rdr.ok {
			BodySetGravityScale(b3RecMakeBodyId(rdr, body), scale)
		}

	case b3RecOpBodySetAwake:
		body := b3RecR_BODYID(rdr)
		awake := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodySetAwake(b3RecMakeBodyId(rdr, body), awake)
		}

	case b3RecOpBodyEnableSleep:
		body := b3RecR_BODYID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyEnableSleep(b3RecMakeBodyId(rdr, body), flag)
		}

	case b3RecOpBodySetSleepThreshold:
		body := b3RecR_BODYID(rdr)
		threshold := b3RecR_F32(rdr)
		if rdr.ok {
			BodySetSleepThreshold(b3RecMakeBodyId(rdr, body), threshold)
		}

	case b3RecOpBodyDisable:
		body := b3RecR_BODYID(rdr)
		if rdr.ok {
			BodyDisable(b3RecMakeBodyId(rdr, body))
		}

	case b3RecOpBodyEnable:
		body := b3RecR_BODYID(rdr)
		if rdr.ok {
			BodyEnable(b3RecMakeBodyId(rdr, body))
		}

	case b3RecOpBodySetFixedRotation:
		body := b3RecR_BODYID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodySetFixedRotation(b3RecMakeBodyId(rdr, body), flag)
		}

	case b3RecOpBodySetBullet:
		body := b3RecR_BODYID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodySetBullet(b3RecMakeBodyId(rdr, body), flag)
		}

	case b3RecOpBodyEnableContactRecycling:
		body := b3RecR_BODYID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyEnableContactRecycling(b3RecMakeBodyId(rdr, body), flag)
		}

	case b3RecOpBodyEnableHitEvents:
		body := b3RecR_BODYID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyEnableHitEvents(b3RecMakeBodyId(rdr, body), flag)
		}

	case b3RecOpBodyAllowFastRotation:
		body := b3RecR_BODYID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			BodyAllowFastRotation(b3RecMakeBodyId(rdr, body), flag)
		}

	case b3RecOpBodySetSafetyFactor:
		body := b3RecR_BODYID(rdr)
		value := b3RecR_F32(rdr)
		if rdr.ok {
			BodySetSafetyFactor(b3RecMakeBodyId(rdr, body), value)
		}

	// ---- Shape ops ----

	case b3RecOpCreateSphereShape:
		body := b3RecR_BODYID(rdr)
		def := b3RecR_SHAPEDEF(rdr)
		sphere := b3RecR_SPHERE(rdr)
		if rdr.ok {
			recId := b3RecR_SHAPEID(rdr)
			gotId := CreateSphereShape(b3RecMakeBodyId(rdr, body), &def, &sphere)
			b3RecCheckShapeId(rdr, gotId, recId)
		}

	case b3RecOpCreateCapsuleShape:
		body := b3RecR_BODYID(rdr)
		def := b3RecR_SHAPEDEF(rdr)
		capsule := b3RecR_CAPSULE(rdr)
		if rdr.ok {
			recId := b3RecR_SHAPEID(rdr)
			gotId := CreateCapsuleShape(b3RecMakeBodyId(rdr, body), &def, &capsule)
			b3RecCheckShapeId(rdr, gotId, recId)
		}

	case b3RecOpCreateHullShape:
		body := b3RecR_BODYID(rdr)
		def := b3RecR_SHAPEDEF(rdr)
		geomId := b3RecR_GEOMID(rdr)
		if rdr.ok {
			recId := b3RecR_SHAPEID(rdr)
			if rdr.ok {
				slot := b3RecGetSlot(rdr, geomId, b3GeometryHull)
				if slot == nil || slot.hull == nil {
					fmt.Printf("b3ReplayFile: hull geometryId %d is invalid\n", geomId)
					rdr.ok = false
					break
				}
				gotId := CreateHullShape(b3RecMakeBodyId(rdr, body), &def, slot.hull)
				b3RecCheckShapeId(rdr, gotId, recId)
			}
		}

	case b3RecOpCreateMeshShape:
		body := b3RecR_BODYID(rdr)
		def := b3RecR_SHAPEDEF(rdr)
		geomId := b3RecR_GEOMID(rdr)
		scale := b3RecR_VEC3(rdr)
		if rdr.ok {
			recId := b3RecR_SHAPEID(rdr)
			if rdr.ok {
				slot := b3RecGetSlot(rdr, geomId, b3GeometryMesh)
				if slot == nil || slot.mesh == nil {
					fmt.Printf("b3ReplayFile: mesh geometryId %d is invalid\n", geomId)
					rdr.ok = false
					break
				}
				gotId := CreateMeshShape(b3RecMakeBodyId(rdr, body), &def, slot.mesh, scale)
				b3RecCheckShapeId(rdr, gotId, recId)
			}
		}

	case b3RecOpCreateHeightFieldShape:
		body := b3RecR_BODYID(rdr)
		def := b3RecR_SHAPEDEF(rdr)
		geomId := b3RecR_GEOMID(rdr)
		if rdr.ok {
			recId := b3RecR_SHAPEID(rdr)
			if rdr.ok {
				slot := b3RecGetSlot(rdr, geomId, b3GeometryHeightField)
				if slot == nil || slot.heightField == nil {
					fmt.Printf("b3ReplayFile: heightfield geometryId %d is invalid\n", geomId)
					rdr.ok = false
					break
				}
				gotId := CreateHeightFieldShape(b3RecMakeBodyId(rdr, body), &def, slot.heightField)
				b3RecCheckShapeId(rdr, gotId, recId)
			}
		}

	case b3RecOpCreateCompoundShape:
		body := b3RecR_BODYID(rdr)
		def := b3RecR_SHAPEDEF(rdr)
		geomId := b3RecR_GEOMID(rdr)
		if rdr.ok {
			recId := b3RecR_SHAPEID(rdr)
			if rdr.ok {
				slot := b3RecGetSlot(rdr, geomId, b3GeometryCompound)
				if slot == nil || slot.compound == nil {
					fmt.Printf("b3ReplayFile: compound geometryId %d is invalid\n", geomId)
					rdr.ok = false
					break
				}
				gotId := CreateBakedCompoundShape(b3RecMakeBodyId(rdr, body), &def, slot.compound)
				b3RecCheckShapeId(rdr, gotId, recId)
			}
		}

	case b3RecOpDestroyShape:
		shape := b3RecR_SHAPEID(rdr)
		updateBodyMass := b3RecR_BOOL(rdr)
		if rdr.ok {
			DestroyShape(b3RecMakeShapeId(rdr, shape), updateBodyMass)
		}

	case b3RecOpShapeSetDensity:
		shape := b3RecR_SHAPEID(rdr)
		density := b3RecR_F32(rdr)
		updateBodyMass := b3RecR_BOOL(rdr)
		if rdr.ok {
			ShapeSetDensity(b3RecMakeShapeId(rdr, shape), density, updateBodyMass)
		}

	case b3RecOpShapeSetFriction:
		shape := b3RecR_SHAPEID(rdr)
		friction := b3RecR_F32(rdr)
		if rdr.ok {
			ShapeSetFriction(b3RecMakeShapeId(rdr, shape), friction)
		}

	case b3RecOpShapeSetRestitution:
		shape := b3RecR_SHAPEID(rdr)
		restitution := b3RecR_F32(rdr)
		if rdr.ok {
			ShapeSetRestitution(b3RecMakeShapeId(rdr, shape), restitution)
		}

	case b3RecOpShapeSetSurfaceMaterial:
		shape := b3RecR_SHAPEID(rdr)
		material := b3RecR_MATERIAL(rdr)
		if rdr.ok {
			ShapeSetSurfaceMaterial(b3RecMakeShapeId(rdr, shape), material)
		}

	case b3RecOpShapeSetFilter:
		shape := b3RecR_SHAPEID(rdr)
		filter := b3RecR_FILTER(rdr)
		invokeContacts := b3RecR_BOOL(rdr)
		if rdr.ok {
			ShapeSetFilter(b3RecMakeShapeId(rdr, shape), filter, invokeContacts)
		}

	case b3RecOpShapeEnableSensorEvents:
		shape := b3RecR_SHAPEID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			ShapeEnableSensorEvents(b3RecMakeShapeId(rdr, shape), flag)
		}

	case b3RecOpShapeEnableContactEvents:
		shape := b3RecR_SHAPEID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			ShapeEnableContactEvents(b3RecMakeShapeId(rdr, shape), flag)
		}

	case b3RecOpShapeEnablePreSolveEvents:
		shape := b3RecR_SHAPEID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			ShapeEnablePreSolveEvents(b3RecMakeShapeId(rdr, shape), flag)
		}

	case b3RecOpShapeEnableHitEvents:
		shape := b3RecR_SHAPEID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			ShapeEnableHitEvents(b3RecMakeShapeId(rdr, shape), flag)
		}

	case b3RecOpShapeSetSphere:
		shape := b3RecR_SHAPEID(rdr)
		sphere := b3RecR_SPHERE(rdr)
		if rdr.ok {
			ShapeSetSphere(b3RecMakeShapeId(rdr, shape), &sphere)
		}

	case b3RecOpShapeSetCapsule:
		shape := b3RecR_SHAPEID(rdr)
		capsule := b3RecR_CAPSULE(rdr)
		if rdr.ok {
			ShapeSetCapsule(b3RecMakeShapeId(rdr, shape), &capsule)
		}

	case b3RecOpShapeApplyWind:
		shape := b3RecR_SHAPEID(rdr)
		wind := b3RecR_VEC3(rdr)
		drag := b3RecR_F32(rdr)
		lift := b3RecR_F32(rdr)
		maxSpeed := b3RecR_F32(rdr)
		wake := b3RecR_BOOL(rdr)
		if rdr.ok {
			ShapeApplyWind(b3RecMakeShapeId(rdr, shape), wind, drag, lift, maxSpeed, wake)
		}

	case b3RecOpShapeSetName:
		shape := b3RecR_SHAPEID(rdr)
		name := b3RecR_STR(rdr)
		if rdr.ok {
			ShapeSetName(b3RecMakeShapeId(rdr, shape), name)
		}

	case b3RecOpShapeSetMeshMaterial:
		shape := b3RecR_SHAPEID(rdr)
		material := b3RecR_MATERIAL(rdr)
		index := b3RecR_I32(rdr)
		if rdr.ok {
			ShapeSetMeshMaterial(b3RecMakeShapeId(rdr, shape), material, int(index))
		}

	case b3RecOpShapeSetHull:
		shape := b3RecR_SHAPEID(rdr)
		geomId := b3RecR_GEOMID(rdr)
		if rdr.ok {
			slot := b3RecGetSlot(rdr, geomId, b3GeometryHull)
			if slot == nil || slot.hull == nil {
				fmt.Printf("b3ReplayFile: hull geometryId %d is invalid\n", geomId)
				rdr.ok = false
				break
			}
			ShapeSetHull(b3RecMakeShapeId(rdr, shape), slot.hull)
		}

	case b3RecOpShapeSetMesh:
		shape := b3RecR_SHAPEID(rdr)
		geomId := b3RecR_GEOMID(rdr)
		scale := b3RecR_VEC3(rdr)
		if rdr.ok {
			slot := b3RecGetSlot(rdr, geomId, b3GeometryMesh)
			if slot == nil || slot.mesh == nil {
				fmt.Printf("b3ReplayFile: mesh geometryId %d is invalid\n", geomId)
				rdr.ok = false
				break
			}
			ShapeSetMesh(b3RecMakeShapeId(rdr, shape), slot.mesh, scale)
		}

	// ---- Joint create & destroy ops ----

	case b3RecOpCreateParallelJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_PARALLELJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateParallelJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateDistanceJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_DISTANCEJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateDistanceJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateFilterJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_FILTERJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateFilterJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateMotorJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_MOTORJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateMotorJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreatePrismaticJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_PRISMATICJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreatePrismaticJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateRevoluteJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_REVOLUTEJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateRevoluteJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateSphericalJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_SPHERICALJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateSphericalJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateWeldJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_WELDJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateWeldJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateWheelJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_WHEELJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateWheelJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateMoverJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_MOVERJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateMoverJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreatePogoJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_POGOJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreatePogoJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateMotionLockJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_MOTIONLOCKJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateMotionLockJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpCreateTireJoint:
		_ = b3RecR_WORLDID(rdr)
		def := b3RecR_TIREJOINTDEF(rdr)
		if rdr.ok {
			recId := b3RecR_JOINTID(rdr)
			def.Base.BodyIdA = b3RecMakeBodyId(rdr, def.Base.BodyIdA)
			def.Base.BodyIdB = b3RecMakeBodyId(rdr, def.Base.BodyIdB)
			b3RecCheckJointId(rdr, CreateTireJoint(rdr.replayWorldId, &def), recId)
		}

	case b3RecOpDestroyJoint:
		joint := b3RecR_JOINTID(rdr)
		wakeAttached := b3RecR_BOOL(rdr)
		if rdr.ok {
			DestroyJoint(b3RecMakeJointId(rdr, joint), wakeAttached)
		}

	// ---- Generic joint mutators ----

	case b3RecOpJointSetLocalFrameA:
		joint := b3RecR_JOINTID(rdr)
		localFrame := b3RecR_TRANSFORM(rdr)
		if rdr.ok {
			JointSetLocalFrameA(b3RecMakeJointId(rdr, joint), localFrame)
		}

	case b3RecOpJointSetLocalFrameB:
		joint := b3RecR_JOINTID(rdr)
		localFrame := b3RecR_TRANSFORM(rdr)
		if rdr.ok {
			JointSetLocalFrameB(b3RecMakeJointId(rdr, joint), localFrame)
		}

	case b3RecOpJointSetCollideConnected:
		joint := b3RecR_JOINTID(rdr)
		shouldCollide := b3RecR_BOOL(rdr)
		if rdr.ok {
			JointSetCollideConnected(b3RecMakeJointId(rdr, joint), shouldCollide)
		}

	case b3RecOpJointWakeBodies:
		joint := b3RecR_JOINTID(rdr)
		if rdr.ok {
			JointWakeBodies(b3RecMakeJointId(rdr, joint))
		}

	case b3RecOpJointSetConstraintTuning:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			JointSetConstraintTuning(b3RecMakeJointId(rdr, joint), hertz, dampingRatio)
		}

	case b3RecOpJointSetForceThreshold:
		joint := b3RecR_JOINTID(rdr)
		threshold := b3RecR_F32(rdr)
		if rdr.ok {
			JointSetForceThreshold(b3RecMakeJointId(rdr, joint), threshold)
		}

	case b3RecOpJointSetTorqueThreshold:
		joint := b3RecR_JOINTID(rdr)
		threshold := b3RecR_F32(rdr)
		if rdr.ok {
			JointSetTorqueThreshold(b3RecMakeJointId(rdr, joint), threshold)
		}

	// ---- Parallel joint ----

	case b3RecOpParallelJointSetSpringHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			ParallelJointSetSpringHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpParallelJointSetSpringDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			ParallelJointSetSpringDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpParallelJointSetMaxTorque:
		joint := b3RecR_JOINTID(rdr)
		maxTorque := b3RecR_F32(rdr)
		if rdr.ok {
			ParallelJointSetMaxTorque(b3RecMakeJointId(rdr, joint), maxTorque)
		}

	// ---- Distance joint ----

	case b3RecOpDistanceJointSetLength:
		joint := b3RecR_JOINTID(rdr)
		length := b3RecR_F32(rdr)
		if rdr.ok {
			DistanceJointSetLength(b3RecMakeJointId(rdr, joint), length)
		}

	case b3RecOpDistanceJointEnableSpring:
		joint := b3RecR_JOINTID(rdr)
		enableSpring := b3RecR_BOOL(rdr)
		if rdr.ok {
			DistanceJointEnableSpring(b3RecMakeJointId(rdr, joint), enableSpring)
		}

	case b3RecOpDistanceJointSetSpringForceRange:
		joint := b3RecR_JOINTID(rdr)
		lowerForce := b3RecR_F32(rdr)
		upperForce := b3RecR_F32(rdr)
		if rdr.ok {
			DistanceJointSetSpringForceRange(b3RecMakeJointId(rdr, joint), lowerForce, upperForce)
		}

	case b3RecOpDistanceJointSetSpringHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			DistanceJointSetSpringHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpDistanceJointSetSpringDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			DistanceJointSetSpringDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpDistanceJointEnableLimit:
		joint := b3RecR_JOINTID(rdr)
		enableLimit := b3RecR_BOOL(rdr)
		if rdr.ok {
			DistanceJointEnableLimit(b3RecMakeJointId(rdr, joint), enableLimit)
		}

	case b3RecOpDistanceJointSetLengthRange:
		joint := b3RecR_JOINTID(rdr)
		minLength := b3RecR_F32(rdr)
		maxLength := b3RecR_F32(rdr)
		if rdr.ok {
			DistanceJointSetLengthRange(b3RecMakeJointId(rdr, joint), minLength, maxLength)
		}

	case b3RecOpDistanceJointEnableMotor:
		joint := b3RecR_JOINTID(rdr)
		enableMotor := b3RecR_BOOL(rdr)
		if rdr.ok {
			DistanceJointEnableMotor(b3RecMakeJointId(rdr, joint), enableMotor)
		}

	case b3RecOpDistanceJointSetMotorSpeed:
		joint := b3RecR_JOINTID(rdr)
		motorSpeed := b3RecR_F32(rdr)
		if rdr.ok {
			DistanceJointSetMotorSpeed(b3RecMakeJointId(rdr, joint), motorSpeed)
		}

	case b3RecOpDistanceJointSetMaxMotorForce:
		joint := b3RecR_JOINTID(rdr)
		force := b3RecR_F32(rdr)
		if rdr.ok {
			DistanceJointSetMaxMotorForce(b3RecMakeJointId(rdr, joint), force)
		}

	// ---- Motor joint ----

	case b3RecOpMotorJointSetLinearVelocity:
		joint := b3RecR_JOINTID(rdr)
		velocity := b3RecR_VEC3(rdr)
		if rdr.ok {
			MotorJointSetLinearVelocity(b3RecMakeJointId(rdr, joint), velocity)
		}

	case b3RecOpMotorJointSetAngularVelocity:
		joint := b3RecR_JOINTID(rdr)
		velocity := b3RecR_VEC3(rdr)
		if rdr.ok {
			MotorJointSetAngularVelocity(b3RecMakeJointId(rdr, joint), velocity)
		}

	case b3RecOpMotorJointSetMaxVelocityForce:
		joint := b3RecR_JOINTID(rdr)
		maxForce := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetMaxVelocityForce(b3RecMakeJointId(rdr, joint), maxForce)
		}

	case b3RecOpMotorJointSetMaxVelocityTorque:
		joint := b3RecR_JOINTID(rdr)
		maxTorque := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetMaxVelocityTorque(b3RecMakeJointId(rdr, joint), maxTorque)
		}

	case b3RecOpMotorJointSetLinearHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetLinearHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpMotorJointSetLinearDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		damping := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetLinearDampingRatio(b3RecMakeJointId(rdr, joint), damping)
		}

	case b3RecOpMotorJointSetAngularHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetAngularHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpMotorJointSetAngularDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		damping := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetAngularDampingRatio(b3RecMakeJointId(rdr, joint), damping)
		}

	case b3RecOpMotorJointSetMaxSpringForce:
		joint := b3RecR_JOINTID(rdr)
		maxForce := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetMaxSpringForce(b3RecMakeJointId(rdr, joint), maxForce)
		}

	case b3RecOpMotorJointSetMaxSpringTorque:
		joint := b3RecR_JOINTID(rdr)
		maxTorque := b3RecR_F32(rdr)
		if rdr.ok {
			MotorJointSetMaxSpringTorque(b3RecMakeJointId(rdr, joint), maxTorque)
		}

	// ---- Prismatic joint ----

	case b3RecOpPrismaticJointEnableSpring:
		joint := b3RecR_JOINTID(rdr)
		enableSpring := b3RecR_BOOL(rdr)
		if rdr.ok {
			PrismaticJointEnableSpring(b3RecMakeJointId(rdr, joint), enableSpring)
		}

	case b3RecOpPrismaticJointSetSpringHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			PrismaticJointSetSpringHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpPrismaticJointSetSpringDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			PrismaticJointSetSpringDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpPrismaticJointSetTargetTranslation:
		joint := b3RecR_JOINTID(rdr)
		translation := b3RecR_F32(rdr)
		if rdr.ok {
			PrismaticJointSetTargetTranslation(b3RecMakeJointId(rdr, joint), translation)
		}

	case b3RecOpPrismaticJointEnableLimit:
		joint := b3RecR_JOINTID(rdr)
		enableLimit := b3RecR_BOOL(rdr)
		if rdr.ok {
			PrismaticJointEnableLimit(b3RecMakeJointId(rdr, joint), enableLimit)
		}

	case b3RecOpPrismaticJointSetLimits:
		joint := b3RecR_JOINTID(rdr)
		lower := b3RecR_F32(rdr)
		upper := b3RecR_F32(rdr)
		if rdr.ok {
			PrismaticJointSetLimits(b3RecMakeJointId(rdr, joint), lower, upper)
		}

	case b3RecOpPrismaticJointEnableMotor:
		joint := b3RecR_JOINTID(rdr)
		enableMotor := b3RecR_BOOL(rdr)
		if rdr.ok {
			PrismaticJointEnableMotor(b3RecMakeJointId(rdr, joint), enableMotor)
		}

	case b3RecOpPrismaticJointSetMotorSpeed:
		joint := b3RecR_JOINTID(rdr)
		motorSpeed := b3RecR_F32(rdr)
		if rdr.ok {
			PrismaticJointSetMotorSpeed(b3RecMakeJointId(rdr, joint), motorSpeed)
		}

	case b3RecOpPrismaticJointSetMaxMotorForce:
		joint := b3RecR_JOINTID(rdr)
		force := b3RecR_F32(rdr)
		if rdr.ok {
			PrismaticJointSetMaxMotorForce(b3RecMakeJointId(rdr, joint), force)
		}

	// ---- Revolute joint ----

	case b3RecOpRevoluteJointEnableSpring:
		joint := b3RecR_JOINTID(rdr)
		enableSpring := b3RecR_BOOL(rdr)
		if rdr.ok {
			RevoluteJointEnableSpring(b3RecMakeJointId(rdr, joint), enableSpring)
		}

	case b3RecOpRevoluteJointSetSpringHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			RevoluteJointSetSpringHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpRevoluteJointSetSpringDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			RevoluteJointSetSpringDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpRevoluteJointSetTargetAngle:
		joint := b3RecR_JOINTID(rdr)
		angle := b3RecR_F32(rdr)
		if rdr.ok {
			RevoluteJointSetTargetAngle(b3RecMakeJointId(rdr, joint), angle)
		}

	case b3RecOpRevoluteJointEnableLimit:
		joint := b3RecR_JOINTID(rdr)
		enableLimit := b3RecR_BOOL(rdr)
		if rdr.ok {
			RevoluteJointEnableLimit(b3RecMakeJointId(rdr, joint), enableLimit)
		}

	case b3RecOpRevoluteJointSetLimits:
		joint := b3RecR_JOINTID(rdr)
		lower := b3RecR_F32(rdr)
		upper := b3RecR_F32(rdr)
		if rdr.ok {
			RevoluteJointSetLimits(b3RecMakeJointId(rdr, joint), lower, upper)
		}

	case b3RecOpRevoluteJointEnableMotor:
		joint := b3RecR_JOINTID(rdr)
		enableMotor := b3RecR_BOOL(rdr)
		if rdr.ok {
			RevoluteJointEnableMotor(b3RecMakeJointId(rdr, joint), enableMotor)
		}

	case b3RecOpRevoluteJointSetMotorSpeed:
		joint := b3RecR_JOINTID(rdr)
		motorSpeed := b3RecR_F32(rdr)
		if rdr.ok {
			RevoluteJointSetMotorSpeed(b3RecMakeJointId(rdr, joint), motorSpeed)
		}

	case b3RecOpRevoluteJointSetMaxMotorTorque:
		joint := b3RecR_JOINTID(rdr)
		torque := b3RecR_F32(rdr)
		if rdr.ok {
			RevoluteJointSetMaxMotorTorque(b3RecMakeJointId(rdr, joint), torque)
		}

	// ---- Spherical joint ----

	case b3RecOpSphericalJointEnableConeLimit:
		joint := b3RecR_JOINTID(rdr)
		enableLimit := b3RecR_BOOL(rdr)
		if rdr.ok {
			SphericalJointEnableConeLimit(b3RecMakeJointId(rdr, joint), enableLimit)
		}

	case b3RecOpSphericalJointSetConeLimit:
		joint := b3RecR_JOINTID(rdr)
		angleRadians := b3RecR_F32(rdr)
		if rdr.ok {
			SphericalJointSetConeLimit(b3RecMakeJointId(rdr, joint), angleRadians)
		}

	case b3RecOpSphericalJointEnableTwistLimit:
		joint := b3RecR_JOINTID(rdr)
		enableLimit := b3RecR_BOOL(rdr)
		if rdr.ok {
			SphericalJointEnableTwistLimit(b3RecMakeJointId(rdr, joint), enableLimit)
		}

	case b3RecOpSphericalJointSetTwistLimits:
		joint := b3RecR_JOINTID(rdr)
		lower := b3RecR_F32(rdr)
		upper := b3RecR_F32(rdr)
		if rdr.ok {
			SphericalJointSetTwistLimits(b3RecMakeJointId(rdr, joint), lower, upper)
		}

	case b3RecOpSphericalJointEnableSpring:
		joint := b3RecR_JOINTID(rdr)
		enableSpring := b3RecR_BOOL(rdr)
		if rdr.ok {
			SphericalJointEnableSpring(b3RecMakeJointId(rdr, joint), enableSpring)
		}

	case b3RecOpSphericalJointSetSpringHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			SphericalJointSetSpringHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpSphericalJointSetSpringDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			SphericalJointSetSpringDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpSphericalJointSetTargetRotation:
		joint := b3RecR_JOINTID(rdr)
		targetRotation := b3RecR_QUAT(rdr)
		if rdr.ok {
			SphericalJointSetTargetRotation(b3RecMakeJointId(rdr, joint), targetRotation)
		}

	case b3RecOpSphericalJointEnableMotor:
		joint := b3RecR_JOINTID(rdr)
		enableMotor := b3RecR_BOOL(rdr)
		if rdr.ok {
			SphericalJointEnableMotor(b3RecMakeJointId(rdr, joint), enableMotor)
		}

	case b3RecOpSphericalJointSetMotorVelocity:
		joint := b3RecR_JOINTID(rdr)
		motorVelocity := b3RecR_VEC3(rdr)
		if rdr.ok {
			SphericalJointSetMotorVelocity(b3RecMakeJointId(rdr, joint), motorVelocity)
		}

	case b3RecOpSphericalJointSetMaxMotorTorque:
		joint := b3RecR_JOINTID(rdr)
		torque := b3RecR_F32(rdr)
		if rdr.ok {
			SphericalJointSetMaxMotorTorque(b3RecMakeJointId(rdr, joint), torque)
		}

	// ---- Weld joint ----

	case b3RecOpWeldJointSetLinearHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			WeldJointSetLinearHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpWeldJointSetLinearDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			WeldJointSetLinearDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpWeldJointSetAngularHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			WeldJointSetAngularHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpWeldJointSetAngularDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			WeldJointSetAngularDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	// ---- Wheel joint ----

	case b3RecOpWheelJointEnableSuspension:
		joint := b3RecR_JOINTID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WheelJointEnableSuspension(b3RecMakeJointId(rdr, joint), flag)
		}

	case b3RecOpWheelJointSetSuspensionHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetSuspensionHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpWheelJointSetSuspensionDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetSuspensionDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpWheelJointEnableSuspensionLimit:
		joint := b3RecR_JOINTID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WheelJointEnableSuspensionLimit(b3RecMakeJointId(rdr, joint), flag)
		}

	case b3RecOpWheelJointSetSuspensionLimits:
		joint := b3RecR_JOINTID(rdr)
		lower := b3RecR_F32(rdr)
		upper := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetSuspensionLimits(b3RecMakeJointId(rdr, joint), lower, upper)
		}

	case b3RecOpWheelJointEnableSpinMotor:
		joint := b3RecR_JOINTID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WheelJointEnableSpinMotor(b3RecMakeJointId(rdr, joint), flag)
		}

	case b3RecOpWheelJointSetSpinMotorSpeed:
		joint := b3RecR_JOINTID(rdr)
		speed := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetSpinMotorSpeed(b3RecMakeJointId(rdr, joint), speed)
		}

	case b3RecOpWheelJointSetMaxSpinTorque:
		joint := b3RecR_JOINTID(rdr)
		torque := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetMaxSpinTorque(b3RecMakeJointId(rdr, joint), torque)
		}

	case b3RecOpWheelJointEnableSteering:
		joint := b3RecR_JOINTID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WheelJointEnableSteering(b3RecMakeJointId(rdr, joint), flag)
		}

	case b3RecOpWheelJointSetSteeringHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetSteeringHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpWheelJointSetSteeringDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetSteeringDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpWheelJointSetMaxSteeringTorque:
		joint := b3RecR_JOINTID(rdr)
		torque := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetMaxSteeringTorque(b3RecMakeJointId(rdr, joint), torque)
		}

	case b3RecOpWheelJointEnableSteeringLimit:
		joint := b3RecR_JOINTID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			WheelJointEnableSteeringLimit(b3RecMakeJointId(rdr, joint), flag)
		}

	case b3RecOpWheelJointSetSteeringLimits:
		joint := b3RecR_JOINTID(rdr)
		lower := b3RecR_F32(rdr)
		upper := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetSteeringLimits(b3RecMakeJointId(rdr, joint), lower, upper)
		}

	case b3RecOpWheelJointSetTargetSteeringAngle:
		joint := b3RecR_JOINTID(rdr)
		radians := b3RecR_F32(rdr)
		if rdr.ok {
			WheelJointSetTargetSteeringAngle(b3RecMakeJointId(rdr, joint), radians)
		}

	// ---- Mover / Pogo / MotionLock / Tire joints ----

	case b3RecOpMoverJointSetLinearVelocity:
		joint := b3RecR_JOINTID(rdr)
		velocity := b3RecR_VEC3(rdr)
		if rdr.ok {
			MoverJointSetLinearVelocity(b3RecMakeJointId(rdr, joint), velocity)
		}

	case b3RecOpMoverJointSetMaxVelocityForce:
		joint := b3RecR_JOINTID(rdr)
		maxForce := b3RecR_F32(rdr)
		if rdr.ok {
			MoverJointSetMaxVelocityForce(b3RecMakeJointId(rdr, joint), maxForce)
		}

	case b3RecOpPogoJointSetRestLength:
		joint := b3RecR_JOINTID(rdr)
		length := b3RecR_F32(rdr)
		if rdr.ok {
			PogoJointSetRestLength(b3RecMakeJointId(rdr, joint), length)
		}

	case b3RecOpPogoJointSetSpringHertz:
		joint := b3RecR_JOINTID(rdr)
		hertz := b3RecR_F32(rdr)
		if rdr.ok {
			PogoJointSetSpringHertz(b3RecMakeJointId(rdr, joint), hertz)
		}

	case b3RecOpPogoJointSetSpringDampingRatio:
		joint := b3RecR_JOINTID(rdr)
		dampingRatio := b3RecR_F32(rdr)
		if rdr.ok {
			PogoJointSetSpringDampingRatio(b3RecMakeJointId(rdr, joint), dampingRatio)
		}

	case b3RecOpPogoJointSetMaxTensionForce:
		joint := b3RecR_JOINTID(rdr)
		force := b3RecR_F32(rdr)
		if rdr.ok {
			PogoJointSetMaxTensionForce(b3RecMakeJointId(rdr, joint), force)
		}

	case b3RecOpPogoJointSetMaxCompressionForce:
		joint := b3RecR_JOINTID(rdr)
		force := b3RecR_F32(rdr)
		if rdr.ok {
			PogoJointSetMaxCompressionForce(b3RecMakeJointId(rdr, joint), force)
		}

	case b3RecOpPogoJointSetNormal:
		joint := b3RecR_JOINTID(rdr)
		normal := b3RecR_VEC3(rdr)
		if rdr.ok {
			PogoJointSetNormal(b3RecMakeJointId(rdr, joint), normal)
		}

	case b3RecOpMotionLockJointEnableLinearLock:
		joint := b3RecR_JOINTID(rdr)
		axis := b3RecR_I32(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			MotionLockJointEnableLinearLock(b3RecMakeJointId(rdr, joint), int(axis), flag)
		}

	case b3RecOpMotionLockJointEnableAngularLock:
		joint := b3RecR_JOINTID(rdr)
		flag := b3RecR_BOOL(rdr)
		if rdr.ok {
			MotionLockJointEnableAngularLock(b3RecMakeJointId(rdr, joint), flag)
		}

	case b3RecOpTireJointSetContact:
		joint := b3RecR_JOINTID(rdr)
		localPoint := b3RecR_VEC3(rdr)
		normal := b3RecR_VEC3(rdr)
		if rdr.ok {
			TireJointSetContact(b3RecMakeJointId(rdr, joint), localPoint, normal)
		}

	case b3RecOpTireJointSetBrakeForce:
		joint := b3RecR_JOINTID(rdr)
		force := b3RecR_F32(rdr)
		if rdr.ok {
			TireJointSetBrakeForce(b3RecMakeJointId(rdr, joint), force)
		}

	// ---- Spatial queries ----

	case b3RecOpQueryOverlapAABB:
		_ = b3RecR_WORLDID(rdr)
		aabb := b3RecR_AABB(rdr)
		filter := b3RecR_QUERYFILTER(rdr)
		if rdr.ok {
			n := int(b3RecR_U32(rdr))
			b3RecEnsureHits(rdr, n)
			if !rdr.ok {
				break
			}
			for i := 0; i < n; i++ {
				rdr.hits[i] = b3RecRecordedHit{
					id:          b3RecMakeShapeId(rdr, b3RecR_SHAPEID(rdr)),
					userReturnB: b3RecR_BOOL(rdr),
				}
			}
			_ = b3RecR_TREESTATS(rdr)
			if !rdr.ok {
				break
			}
			rc := b3RecReplayQueryCtx{rdr: rdr, hits: rdr.hits[:n], count: n}
			WorldOverlapAABB(rdr.replayWorldId, aabb, filter, b3RecReplayOverlapTrampoline, &rc)
			if rc.cursor != n {
				rdr.diverged = true
			}
			if rdr.owner != nil {
				q := b3RecStashQueryBegin(rdr.owner, b3RecQOverlapAABB, rdr.hits[:n])
				q.filter = filter
				q.aabb = aabb
				b3RecComputeQueryBounds(q)
			}
		}

	case b3RecOpQueryOverlapShape:
		_ = b3RecR_WORLDID(rdr)
		origin := b3RecR_POSITION(rdr)
		proxy := b3RecR_SHAPEPROXY(rdr)
		filter := b3RecR_QUERYFILTER(rdr)
		if rdr.ok {
			n := int(b3RecR_U32(rdr))
			b3RecEnsureHits(rdr, n)
			if !rdr.ok {
				break
			}
			for i := 0; i < n; i++ {
				rdr.hits[i] = b3RecRecordedHit{
					id:          b3RecMakeShapeId(rdr, b3RecR_SHAPEID(rdr)),
					userReturnB: b3RecR_BOOL(rdr),
				}
			}
			_ = b3RecR_TREESTATS(rdr)
			if !rdr.ok {
				break
			}
			rc := b3RecReplayQueryCtx{rdr: rdr, hits: rdr.hits[:n], count: n}
			WorldOverlapShape(rdr.replayWorldId, origin, &proxy, filter, b3RecReplayOverlapTrampoline, &rc)
			if rc.cursor != n {
				rdr.diverged = true
			}
			if rdr.owner != nil {
				q := b3RecStashQueryBegin(rdr.owner, b3RecQOverlapShape, rdr.hits[:n])
				q.filter = filter
				q.origin = origin
				b3RecStashProxy(q, &proxy)
				b3RecComputeQueryBounds(q)
			}
		}

	case b3RecOpQueryCastRay:
		_ = b3RecR_WORLDID(rdr)
		origin := b3RecR_POSITION(rdr)
		translation := b3RecR_VEC3(rdr)
		filter := b3RecR_QUERYFILTER(rdr)
		if rdr.ok {
			n := int(b3RecR_U32(rdr))
			b3RecEnsureHits(rdr, n)
			if !rdr.ok {
				break
			}
			for i := 0; i < n; i++ {
				rdr.hits[i] = b3RecRecordedHit{
					id:             b3RecMakeShapeId(rdr, b3RecR_SHAPEID(rdr)),
					point:          b3RecR_POSITION(rdr),
					normal:         b3RecR_VEC3(rdr),
					fraction:       b3RecR_F32(rdr),
					userMaterialId: b3RecR_U64(rdr),
					triangleIndex:  int(b3RecR_I32(rdr)),
					childIndex:     int(b3RecR_I32(rdr)),
					userReturnF:    b3RecR_F32(rdr),
				}
			}
			_ = b3RecR_TREESTATS(rdr)
			if !rdr.ok {
				break
			}
			rc := b3RecReplayQueryCtx{rdr: rdr, hits: rdr.hits[:n], count: n}
			WorldCastRay(rdr.replayWorldId, origin, translation, filter, b3RecReplayCastTrampoline, &rc)
			if rc.cursor != n {
				rdr.diverged = true
			}
			if rdr.owner != nil {
				q := b3RecStashQueryBegin(rdr.owner, b3RecQCastRay, rdr.hits[:n])
				q.filter = filter
				q.origin = origin
				q.translation = translation
				b3RecComputeQueryBounds(q)
			}
		}

	case b3RecOpQueryCastShape:
		_ = b3RecR_WORLDID(rdr)
		origin := b3RecR_POSITION(rdr)
		proxy := b3RecR_SHAPEPROXY(rdr)
		translation := b3RecR_VEC3(rdr)
		filter := b3RecR_QUERYFILTER(rdr)
		if rdr.ok {
			n := int(b3RecR_U32(rdr))
			b3RecEnsureHits(rdr, n)
			if !rdr.ok {
				break
			}
			for i := 0; i < n; i++ {
				rdr.hits[i] = b3RecRecordedHit{
					id:             b3RecMakeShapeId(rdr, b3RecR_SHAPEID(rdr)),
					point:          b3RecR_POSITION(rdr),
					normal:         b3RecR_VEC3(rdr),
					fraction:       b3RecR_F32(rdr),
					userMaterialId: b3RecR_U64(rdr),
					triangleIndex:  int(b3RecR_I32(rdr)),
					childIndex:     int(b3RecR_I32(rdr)),
					userReturnF:    b3RecR_F32(rdr),
				}
			}
			_ = b3RecR_TREESTATS(rdr)
			if !rdr.ok {
				break
			}
			rc := b3RecReplayQueryCtx{rdr: rdr, hits: rdr.hits[:n], count: n}
			WorldCastShape(rdr.replayWorldId, origin, &proxy, translation, filter, b3RecReplayCastTrampoline, &rc)
			if rc.cursor != n {
				rdr.diverged = true
			}
			if rdr.owner != nil {
				q := b3RecStashQueryBegin(rdr.owner, b3RecQCastShape, rdr.hits[:n])
				q.filter = filter
				q.origin = origin
				q.translation = translation
				b3RecStashProxy(q, &proxy)
				b3RecComputeQueryBounds(q)
			}
		}

	case b3RecOpQueryCastRayClosest:
		_ = b3RecR_WORLDID(rdr)
		origin := b3RecR_POSITION(rdr)
		translation := b3RecR_VEC3(rdr)
		filter := b3RecR_QUERYFILTER(rdr)
		if rdr.ok {
			rec := b3RecR_RAYRESULT(rdr)
			if !rdr.ok {
				break
			}
			got := WorldCastRayClosest(rdr.replayWorldId, origin, translation, filter)
			recId := b3RecMakeShapeId(rdr, rec.ShapeId)
			if got.Hit != rec.Hit ||
				(got.Hit &&
					(got.ShapeId.Index1 != recId.Index1 || got.ShapeId.Generation != recId.Generation ||
						b3RecVec3Differs(SubPos(got.Point, rec.Point), Vec3Zero) || b3RecVec3Differs(got.Normal, rec.Normal) ||
						b3RecF32Differs(got.Fraction, rec.Fraction) || got.UserMaterialId != rec.UserMaterialId)) {
				rdr.diverged = true
			}
			if rdr.owner != nil {
				var hits []b3RecRecordedHit
				if rec.Hit {
					hits = []b3RecRecordedHit{{
						id:       recId,
						point:    rec.Point,
						normal:   rec.Normal,
						fraction: rec.Fraction,
					}}
				}
				q := b3RecStashQueryBegin(rdr.owner, b3RecQCastRayClosest, hits)
				q.filter = filter
				q.origin = origin
				q.translation = translation
				q.rayResult = rec
				b3RecComputeQueryBounds(q)
			}
		}

	case b3RecOpQueryCastMover:
		_ = b3RecR_WORLDID(rdr)
		origin := b3RecR_POSITION(rdr)
		mover := b3RecR_CAPSULE(rdr)
		translation := b3RecR_VEC3(rdr)
		filter := b3RecR_QUERYFILTER(rdr)
		if rdr.ok {
			n := int(b3RecR_U32(rdr))
			b3RecEnsureHits(rdr, n)
			if !rdr.ok {
				break
			}
			for i := 0; i < n; i++ {
				rdr.hits[i] = b3RecRecordedHit{
					id:          b3RecMakeShapeId(rdr, b3RecR_SHAPEID(rdr)),
					userReturnB: b3RecR_BOOL(rdr),
				}
			}
			recFraction := b3RecR_F32(rdr)
			if !rdr.ok {
				break
			}
			rc := b3RecReplayQueryCtx{rdr: rdr, hits: rdr.hits[:n], count: n}
			got := WorldCastMover(rdr.replayWorldId, origin, &mover, translation, filter, b3RecReplayMoverFilterTrampoline, &rc)
			if rc.cursor != n || b3RecF32Differs(got, recFraction) {
				rdr.diverged = true
			}
			if rdr.owner != nil {
				q := b3RecStashQueryBegin(rdr.owner, b3RecQCastMover, nil)
				q.filter = filter
				q.origin = origin
				q.mover = mover
				q.translation = translation
				q.castFraction = recFraction
				b3RecComputeQueryBounds(q)
			}
		}

	case b3RecOpQueryCollideMover:
		_ = b3RecR_WORLDID(rdr)
		origin := b3RecR_POSITION(rdr)
		mover := b3RecR_CAPSULE(rdr)
		filter := b3RecR_QUERYFILTER(rdr)
		if rdr.ok {
			shapeCount := b3RecR_U32(rdr)
			total := 0
			for s := uint32(0); s < shapeCount; s++ {
				id := b3RecMakeShapeId(rdr, b3RecR_SHAPEID(rdr))
				planeCount := int(b3RecR_I32(rdr))
				if planeCount < 0 {
					planeCount = 0
				}
				b3RecEnsureHits(rdr, total+planeCount)
				if !rdr.ok {
					break
				}
				for i := 0; i < planeCount; i++ {
					rdr.hits[total+i].plane = b3RecR_PLANERESULT(rdr)
				}
				ret := b3RecR_BOOL(rdr)
				for i := 0; i < planeCount; i++ {
					rdr.hits[total+i].id = id
					rdr.hits[total+i].planeCount = planeCount
					rdr.hits[total+i].userReturnB = ret
				}
				total += planeCount
			}
			if !rdr.ok {
				break
			}
			rc := b3RecReplayQueryCtx{rdr: rdr, hits: rdr.hits[:total], count: total}
			WorldCollideMover(rdr.replayWorldId, origin, &mover, filter, b3RecReplayPlaneTrampoline, &rc)
			if rc.cursor != total {
				rdr.diverged = true
			}
			if rdr.owner != nil {
				q := b3RecStashQueryBegin(rdr.owner, b3RecQCollideMover, rdr.hits[:total])
				q.filter = filter
				q.origin = origin
				q.mover = mover
				b3RecComputeQueryBounds(q)
			}
		}

	case b3RecOpQueryTag:
		key := b3RecR_U64(rdr)
		if rdr.ok {
			rdr.pendingQueryKey = key
		}

	case b3RecOpStateHash:
		_ = b3RecR_WORLDID(rdr)
		hash := b3RecR_U64(rdr)
		if rdr.ok {
			world := b3GetWorldFromId(rdr.replayWorldId)
			computed := b3HashWorldState(world)
			if computed != hash {
				fmt.Printf("b3ReplayFile: StateHash mismatch (recorded=0x%x, computed=0x%x)\n", hash, computed)
				rdr.diverged = true
			}
		}

	case b3RecOpRecordingBounds:
		bounds := b3RecR_AABB(rdr)
		if rdr.ok && rdr.owner != nil {
			rdr.owner.bounds = bounds
		}

	default:
		fmt.Printf("b3ReplayFile: unknown opcode 0x%02X, skipping %d bytes\n", opcode, payloadSize)
		if payloadSize > uint32(rdr.size-payloadStart) {
			rdr.ok = false
		} else {
			rdr.cursor = payloadStart + int(payloadSize)
		}
	}

	return int(opcode)
}

// ---- Registry & tag loading ----

func b3RecLoadTags(rdr *b3RecReader, data []byte) {
	sub := b3RecReader{
		data: data,
		size: len(data),
		ok:   true,
	}

	count := b3RecR_U32(&sub)
	if !sub.ok || count == 0 {
		return
	}

	if uint64(count) > uint64(sub.size-sub.cursor)/18 {
		return
	}

	tags := make([]b3RecTag, 0, count)
	tagMap := make(map[uint64]int, count)

	for i := uint32(0); i < count; i++ {
		key := b3RecR_U64(&sub)
		id := b3RecR_U64(&sub)
		length := b3RecR_U16(&sub)
		if !sub.ok {
			break
		}
		if length == 0xFFFF {
			length = 0
		}
		if int64(sub.cursor)+int64(length) > int64(sub.size) {
			break
		}
		n := int(length)
		if n > b3MaxQueryNameLength {
			n = b3MaxQueryNameLength
		}
		qName := ""
		if n > 0 {
			qName = string(sub.data[sub.cursor : sub.cursor+n])
		}
		sub.cursor += int(length)

		loadedIdx := len(tags)
		tags = append(tags, b3RecTag{
			key:       key,
			id:        id,
			queryName: qName,
		})
		tagMap[key] = loadedIdx
	}

	rdr.tags = tags
	rdr.tagMap = tagMap
}

func b3RecLoadSlots(rdr *b3RecReader, data []byte, registryOffset, registryByteCount uint64) bool {
	if registryOffset == 0 || registryByteCount == 0 {
		rdr.slots = nil
		return true
	}

	regStart := int(registryOffset)
	regEnd := regStart + int(registryByteCount)
	if regStart < 0 || regEnd < regStart || regEnd > len(data) {
		fmt.Printf("b3ReplayFile: registry block out of bounds\n")
		return false
	}
	if regStart+4 > len(data) {
		fmt.Printf("b3ReplayFile: registry too small\n")
		return false
	}

	regSlice := data[regStart:regEnd]
	rp := 0
	count := binary.LittleEndian.Uint32(regSlice[rp : rp+4])
	rp += 4

	if count == 0 {
		rdr.slots = nil
		b3RecLoadTags(rdr, regSlice[rp:])
		return true
	}

	if uint64(count) > uint64(len(regSlice)-rp)/5 {
		fmt.Printf("b3ReplayFile: registry count out of range\n")
		return false
	}

	slots := make([]b3RegistrySlot, count)
	for i := uint32(0); i < count; i++ {
		if rp+5 > len(regSlice) {
			fmt.Printf("b3ReplayFile: registry truncated at entry %d\n", i)
			return false
		}
		kind := b3GeometryKind(regSlice[rp])
		byteCount := binary.LittleEndian.Uint32(regSlice[rp+1 : rp+5])
		rp += 5

		var errMsg string
		if byteCount == 0 || byteCount > math.MaxInt32 {
			errMsg = "has an invalid byte count"
		} else if int(byteCount) > len(regSlice)-rp {
			errMsg = "bytes out of bounds"
		} else {
			blob := make([]byte, byteCount)
			copy(blob, regSlice[rp:rp+int(byteCount)])
			slot := b3RegistrySlot{
				kind:      kind,
				byteCount: int(byteCount),
				bytes:     blob,
			}

			switch kind {
			case b3GeometryHull:
				slot.hull = b3DecodeHullBlob(blob)
			case b3GeometryMesh:
				slot.mesh = b3DecodeMeshBlob(blob)
			case b3GeometryHeightField:
				slot.heightField = b3DecodeHeightFieldBlob(blob)
			case b3GeometryCompound:
				c := b3DecodeCompoundBlob(blob)
				if c == nil || c.Version != CompoundVersion {
					errMsg = "is not a valid compound"
				} else if len(c.Serialized) > 0 && ValidateCompound(c.Serialized) == nil {
					errMsg = "is not a valid compound"
				} else {
					slot.compound = c
				}
			}

			slots[i] = slot
		}

		if errMsg != "" {
			fmt.Printf("b3ReplayFile: registry entry %d %s\n", i, errMsg)
			return false
		}
		rp += int(byteCount)
	}

	rdr.slots = slots
	b3RecLoadTags(rdr, regSlice[rp:])
	return true
}

// Walk the op stream once without dispatching: count Step ops and grab the first step's tuning.
func b3RecScanFile(player *RecPlayer) {
	data := player.data
	size := player.registryEnd
	cursor := player.headerEnd
	frameCount := 0
	gotStep := false

	for cursor+4 <= size {
		opcode := data[cursor]
		payloadSize := uint32(data[cursor+1]) | (uint32(data[cursor+2]) << 8) | (uint32(data[cursor+3]) << 16)
		payloadStart := cursor + 4
		if payloadStart+int(payloadSize) > size {
			break
		}
		if opcode == b3RecOpStep {
			frameCount++
			if !gotStep && payloadSize >= 12 {
				dtBits := binary.LittleEndian.Uint32(data[payloadStart+4 : payloadStart+8])
				player.recordedDt = math.Float32frombits(dtBits)
				player.recordedSubStepCount = int(int32(binary.LittleEndian.Uint32(data[payloadStart+8 : payloadStart+12])))
				gotStep = true
			}
		} else if opcode == b3RecOpRecordingBounds && payloadSize >= 24 {
			le := binary.LittleEndian
			player.bounds = AABB{
				LowerBound: Vec3{
					X: math.Float32frombits(le.Uint32(data[payloadStart+0 : payloadStart+4])),
					Y: math.Float32frombits(le.Uint32(data[payloadStart+4 : payloadStart+8])),
					Z: math.Float32frombits(le.Uint32(data[payloadStart+8 : payloadStart+12])),
				},
				UpperBound: Vec3{
					X: math.Float32frombits(le.Uint32(data[payloadStart+12 : payloadStart+16])),
					Y: math.Float32frombits(le.Uint32(data[payloadStart+16 : payloadStart+20])),
					Z: math.Float32frombits(le.Uint32(data[payloadStart+20 : payloadStart+24])),
				},
			}
		}
		cursor = payloadStart + int(payloadSize)
	}
	player.frameCount = frameCount
}

// ---- Keyframe management ----

func b3RecSeedKeyframeRegistry(player *RecPlayer) {
	reg := &player.keyframeRec.registry
	for i := range player.rdr.slots {
		slot := &player.rdr.slots[i]
		h := b3Hash64NonZero(slot.bytes)
		id := b3AppendGeometry(reg, slot.kind, h, slot.bytes)
		b3Assert(id == uint32(i), "seeded keyframe geometry id matches slot index")
	}
}

func b3RecCaptureKeyframe(player *RecPlayer) {
	world := b3GetWorldFromId(player.rdr.replayWorldId)
	var buf b3RecBuffer

	regCountBefore := len(player.keyframeRec.registry.entries)
	b3SerializeWorld(world, &buf, player.keyframeRec)
	b3Assert(len(player.keyframeRec.registry.entries) == regCountBefore, "keyframe capture must not grow registry")

	bodyBytes := len(player.bodyIds) * 8
	newBytes := cap(buf.data) + bodyBytes

	// Make room under the budget by doubling the spacing and evicting off-grid keyframes.
	for len(player.keyframes) > 0 && player.keyframeBytes+newBytes > player.keyframeBudget {
		player.keyframeInterval *= 2
		kept := player.keyframes[:0]
		keptBytes := 0
		for i := range player.keyframes {
			kf := &player.keyframes[i]
			if kf.frame%player.keyframeInterval == 0 {
				kept = append(kept, *kf)
				keptBytes += cap(kf.image) + len(kf.bodyIds)*8
			}
		}
		progress := len(kept) < len(player.keyframes)
		player.keyframes = kept
		player.keyframeBytes = keptBytes
		if !progress {
			break
		}
	}

	var bodyCopy []BodyId
	if len(player.bodyIds) > 0 {
		bodyCopy = make([]BodyId, len(player.bodyIds))
		copy(bodyCopy, player.bodyIds)
	}

	player.keyframes = append(player.keyframes, b3RecKeyframe{
		image:        buf.data[:buf.size],
		frame:        player.frame,
		cursor:       player.rdr.cursor,
		divergeFrame: player.divergeFrame,
		diverged:     player.rdr.diverged,
		bodyIds:      bodyCopy,
	})
	player.keyframeBytes += newBytes
	player.lastKeyframeFrame = player.frame
}

func b3RecPlayerRestoreKeyframe(player *RecPlayer, kf *b3RecKeyframe) {
	world := b3GetWorldFromId(player.rdr.replayWorldId)
	if !b3DeserializeIntoShell(kf.image, world, &player.rdr) {
		player.rdr.ok = false
		return
	}
	player.rdr.cursor = kf.cursor
	player.rdr.ok = true
	player.rdr.diverged = kf.diverged
	player.frame = kf.frame
	player.divergeFrame = kf.divergeFrame
	player.atEnd = false
	player.atPreStep = false

	if len(kf.bodyIds) > 0 {
		player.bodyIds = make([]BodyId, len(kf.bodyIds))
		copy(player.bodyIds, kf.bodyIds)
	} else {
		player.bodyIds = player.bodyIds[:0]
	}
}

func b3RecPlayerCreateWorld(player *RecPlayer) WorldId {
	worldDef := DefaultWorldDef()
	worldDef.CreateDebugShape = player.createDebugShape
	worldDef.DestroyDebugShape = player.destroyDebugShape
	worldDef.UserDebugShapeContext = player.debugShapeContext
	worldDef.WorkerCount = uint32(MaxInt(1, player.recordedWorkerCount))
	return CreateWorld(&worldDef)
}

// ---- Public Replay & Player API ----

// ValidateReplay replays a recording from memory and verifies it reproduces the same world-state hashes.
func ValidateReplay(data []byte, workerCount int) bool {
	player := CreatePlayer(data, workerCount)
	if player == nil {
		return false
	}

	for RecPlayerStepFrame(player) {
		if player.rdr.diverged {
			break
		}
	}

	ok := player.rdr.ok && !player.rdr.diverged
	DestroyPlayer(player)
	return ok
}

// CreatePlayer creates an incremental replay player over a recording (owning a private copy of the bytes).
func CreatePlayer(data []byte, workerCount int) *RecPlayer {
	size := len(data)
	if data == nil || size < b3RecHeaderSize {
		fmt.Printf("b3RecPlayer_Create: recording too small\n")
		return nil
	}

	hdr := b3UnpackRecHeader(data[:b3RecHeaderSize])

	if hdr.magic != b3RecMagic {
		fmt.Printf("b3RecPlayer_Create: bad magic 0x%08X\n", hdr.magic)
		return nil
	}
	if hdr.versionMajor != b3RecVersionMajor {
		fmt.Printf("b3RecPlayer_Create: version mismatch %d.%d vs %d.%d\n",
			hdr.versionMajor, hdr.versionMinor, b3RecVersionMajor, b3RecVersionMinor)
		return nil
	}
	if hdr.pointerWidth != 8 {
		fmt.Printf("b3RecPlayer_Create: pointer width mismatch %d vs 8\n", hdr.pointerWidth)
		return nil
	}
	if hdr.bigEndian != 0 {
		fmt.Printf("b3RecPlayer_Create: big-endian recording not supported\n")
		return nil
	}
	if hdr.snapshotSize == 0 {
		fmt.Printf("b3RecPlayer_Create: missing snapshot seed\n")
		return nil
	}

	headerEnd64 := uint64(b3RecHeaderSize) + hdr.snapshotSize
	registryEnd64 := uint64(size)
	if hdr.registryOffset != 0 {
		registryEnd64 = hdr.registryOffset
	}

	if headerEnd64 < uint64(b3RecHeaderSize) || headerEnd64 > registryEnd64 || registryEnd64 > uint64(size) {
		fmt.Printf("b3RecPlayer_Create: corrupt offsets\n")
		return nil
	}

	headerEnd := int(headerEnd64)
	registryEnd := int(registryEnd64)

	copyBytes := make([]byte, size)
	copy(copyBytes, data)

	player := &RecPlayer{
		data:                copyBytes,
		size:                size,
		headerEnd:           headerEnd,
		registryEnd:         registryEnd,
		lengthScale:         hdr.lengthScale,
		previousLengthScale: GetLengthUnitsPerMeter(),
		recordedWorkerCount: workerCount,
		divergeFrame:        -1,
		keyframeMinInterval: b3RecKeyframeIntervalDefault,
		keyframeInterval:    b3RecKeyframeIntervalDefault,
		keyframeBudget:      b3RecKeyframeBudgetDefault,
	}

	if hdr.lengthScale > 0.0 {
		SetLengthUnitsPerMeter(hdr.lengthScale)
	}

	b3RecScanFile(player)

	worldId := b3RecPlayerCreateWorld(player)

	player.rdr = b3RecReader{
		data:          copyBytes,
		size:          size,
		cursor:        headerEnd,
		replayWorldId: worldId,
		ok:            true,
		owner:         player,
	}

	if !b3RecLoadSlots(&player.rdr, copyBytes, hdr.registryOffset, hdr.registryByteCount) {
		DestroyWorld(worldId)
		SetLengthUnitsPerMeter(player.previousLengthScale)
		return nil
	}

	snapStart := b3RecHeaderSize
	snapSize := int(hdr.snapshotSize)
	replayWorld := b3GetWorldFromId(worldId)
	if !b3DeserializeIntoShell(copyBytes[snapStart:snapStart+snapSize], replayWorld, &player.rdr) {
		fmt.Printf("b3RecPlayer_Create: snapshot deserialization failed\n")
		DestroyWorld(worldId)
		SetLengthUnitsPerMeter(player.previousLengthScale)
		return nil
	}
	player.rdr.cursor = headerEnd
	player.frame0Image = copyBytes[snapStart : snapStart+snapSize]

	b3RecSeedFrame0BodyIds(player)

	player.keyframeRec = CreateRecording(0)
	b3RecSeedKeyframeRegistry(player)

	return player
}

// DestroyPlayer destroys the player and restores the previous global length scale.
func DestroyPlayer(player *RecPlayer) {
	if player == nil {
		return
	}

	if WorldIsValid(player.rdr.replayWorldId) {
		DestroyWorld(player.rdr.replayWorldId)
	}

	if player.keyframeRec != nil {
		DestroyRecording(player.keyframeRec)
		player.keyframeRec = nil
	}

	SetLengthUnitsPerMeter(player.previousLengthScale)

	player.rdr = b3RecReader{}
	player.frameQueries = nil
	player.frameHits = nil
	player.keyframes = nil
	player.bodyIds = nil
	player.frame0BodyIds = nil
	player.frame0Image = nil
	player.data = nil
}

// RecPlayerStepFrame advances one frame, dispatching ops until the next Step completes.
func RecPlayerStepFrame(player *RecPlayer) bool {
	player.atPreStep = false

	if player.atEnd {
		return false
	}

	player.frameQueries = player.frameQueries[:0]
	player.frameHits = player.frameHits[:0]

	stepped := false
	for {
		if player.rdr.cursor >= player.registryEnd || !player.rdr.ok {
			player.atEnd = true
			return stepped
		}

		if stepped && player.rdr.data[player.rdr.cursor] != b3RecOpStateHash {
			if player.frame > player.lastKeyframeFrame && player.frame%player.keyframeInterval == 0 {
				b3RecCaptureKeyframe(player)
			}
			return true
		}

		op := b3RecDispatchOne(&player.rdr)
		if op < 0 {
			player.atEnd = true
			return stepped
		}
		if uint8(op) == b3RecOpDestroyWorld {
			player.atEnd = true
			return stepped
		}
		if uint8(op) == b3RecOpStep {
			player.frame++
			stepped = true
		} else if uint8(op) == b3RecOpStateHash {
			if player.divergeFrame < 0 && player.rdr.diverged {
				player.divergeFrame = player.frame
			}
		}
	}
}

// RecPlayerSubStepFrame advances one sub-step, pausing right before Step after body creation ops.
func RecPlayerSubStepFrame(player *RecPlayer) {
	if player.atEnd {
		return
	}

	if !player.atPreStep {
		player.frameQueries = player.frameQueries[:0]
		player.frameHits = player.frameHits[:0]
	}

	stepped := false
	haveCreateBodyOp := false
	for {
		if player.rdr.cursor >= player.registryEnd || !player.rdr.ok {
			player.atEnd = true
			player.atPreStep = false
			return
		}

		currentOpCode := player.rdr.data[player.rdr.cursor]
		if stepped && currentOpCode != b3RecOpStateHash {
			if player.frame > player.lastKeyframeFrame && player.frame%player.keyframeInterval == 0 {
				b3RecCaptureKeyframe(player)
			}
			return
		}

		if !player.atPreStep && haveCreateBodyOp && currentOpCode == b3RecOpStep {
			player.atPreStep = true
			return
		}

		op := b3RecDispatchOne(&player.rdr)
		if op < 0 {
			player.atEnd = true
			player.atPreStep = false
			return
		}
		if uint8(op) == b3RecOpDestroyWorld {
			player.atEnd = true
			player.atPreStep = false
			return
		}

		if uint8(op) == b3RecOpCreateBody {
			b3Assert(!player.atPreStep, "!player.atPreStep")
			haveCreateBodyOp = true
		}

		if uint8(op) == b3RecOpStep {
			player.atPreStep = false
			player.frame++
			stepped = true
		} else if uint8(op) == b3RecOpStateHash {
			if player.divergeFrame < 0 && player.rdr.diverged {
				player.divergeFrame = player.frame
			}
		}
	}
}

// RecPlayerRestart rewinds to frame 0 in place so the replay world id stays stable.
func RecPlayerRestart(player *RecPlayer) {
	world := b3GetWorldFromId(player.rdr.replayWorldId)
	if !b3DeserializeIntoShell(player.frame0Image, world, &player.rdr) {
		player.rdr.ok = false
		return
	}
	player.rdr.cursor = player.headerEnd
	player.rdr.ok = true
	player.rdr.diverged = false
	player.frame = 0
	player.divergeFrame = -1
	player.atEnd = false
	player.atPreStep = false

	player.frameQueries = player.frameQueries[:0]
	player.frameHits = player.frameHits[:0]

	if len(player.frame0BodyIds) > 0 {
		player.bodyIds = make([]BodyId, len(player.frame0BodyIds))
		copy(player.bodyIds, player.frame0BodyIds)
	} else {
		player.bodyIds = player.bodyIds[:0]
	}
}

// RecPlayerSeekFrame seeks to targetFrame using the nearest keyframe strictly before targetFrame.
func RecPlayerSeekFrame(player *RecPlayer, targetFrame int) {
	if player == nil {
		return
	}

	player.atPreStep = false

	if targetFrame < 0 {
		targetFrame = 0
	}

	var best *b3RecKeyframe
	for i := range player.keyframes {
		kf := &player.keyframes[i]
		if kf.frame < targetFrame && (best == nil || kf.frame > best.frame) {
			best = kf
		}
	}

	if targetFrame < player.frame {
		if best != nil {
			b3RecPlayerRestoreKeyframe(player, best)
		} else {
			RecPlayerRestart(player)
		}
	} else if best != nil && best.frame > player.frame {
		b3RecPlayerRestoreKeyframe(player, best)
	}

	for player.frame < targetFrame && RecPlayerStepFrame(player) {
	}
}

// RecPlayerGetWorldId returns the world currently driven by this player.
func RecPlayerGetWorldId(player *RecPlayer) WorldId {
	if player == nil {
		return NullWorldId
	}
	return player.rdr.replayWorldId
}

// RecPlayerGetFrame returns the last fully-stepped frame index (0 before any step).
func RecPlayerGetFrame(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return player.frame
}

// RecPlayerGetFrameCount returns the total number of recorded frames.
func RecPlayerGetFrameCount(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return player.frameCount
}

// RecPlayerIsAtEnd reports whether the op stream is exhausted.
func RecPlayerIsAtEnd(player *RecPlayer) bool {
	if player == nil {
		return true
	}
	return player.atEnd
}

// RecPlayerIsAtPreStep reports whether the op stream is paused between body creation and world step.
func RecPlayerIsAtPreStep(player *RecPlayer) bool {
	if player == nil {
		return false
	}
	return player.atPreStep
}

// RecPlayerHasDiverged reports whether any StateHash or query mismatch has been detected.
func RecPlayerHasDiverged(player *RecPlayer) bool {
	if player == nil {
		return false
	}
	return player.rdr.diverged
}

// RecPlayerGetInfo returns a summary of the recording read at open.
func RecPlayerGetInfo(player *RecPlayer) RecPlayerInfo {
	if player == nil {
		return RecPlayerInfo{}
	}
	return RecPlayerInfo{
		FrameCount:   player.frameCount,
		WorkerCount:  player.recordedWorkerCount,
		TimeStep:     player.recordedDt,
		SubStepCount: player.recordedSubStepCount,
		LengthScale:  player.lengthScale,
		Bounds:       player.bounds,
	}
}

// RecPlayerGetDivergeFrame returns the first frame at which replay diverged, or -1 if none.
func RecPlayerGetDivergeFrame(player *RecPlayer) int {
	if player == nil {
		return -1
	}
	return player.divergeFrame
}

// RecPlayerSetWorkerCount sets the worker count of the replay world, clamped to [1, MaxWorkers].
func RecPlayerSetWorkerCount(player *RecPlayer, count int) {
	if player == nil {
		return
	}
	player.recordedWorkerCount = ClampInt(count, 1, MaxWorkers)
	if WorldIsValid(player.rdr.replayWorldId) {
		WorldSetWorkerCount(player.rdr.replayWorldId, player.recordedWorkerCount)
	}
}

// RecPlayerSetKeyframePolicy tunes the keyframe ring budget and minimum spacing, clearing existing keyframes.
func RecPlayerSetKeyframePolicy(player *RecPlayer, budgetBytes int, minIntervalFrames int) {
	if player == nil {
		return
	}
	if budgetBytes > 0 {
		player.keyframeBudget = budgetBytes
	}
	if minIntervalFrames > 0 {
		player.keyframeMinInterval = minIntervalFrames
	}
	player.keyframes = player.keyframes[:0]
	player.keyframeBytes = 0
	player.keyframeInterval = player.keyframeMinInterval
	player.lastKeyframeFrame = 0
}

// RecPlayerGetKeyframeBudget returns the keyframe memory budget in bytes.
func RecPlayerGetKeyframeBudget(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return player.keyframeBudget
}

// RecPlayerGetKeyframeMinInterval returns the finest keyframe spacing in frames.
func RecPlayerGetKeyframeMinInterval(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return player.keyframeMinInterval
}

// RecPlayerGetKeyframeInterval returns the current keyframe spacing in frames.
func RecPlayerGetKeyframeInterval(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return player.keyframeInterval
}

// RecPlayerGetKeyframeBytes returns the memory currently held by keyframe snapshots in bytes.
func RecPlayerGetKeyframeBytes(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return player.keyframeBytes
}

// RecPlayerGetBodyCount returns the number of bodies tracked in creation order (including holes).
func RecPlayerGetBodyCount(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return len(player.bodyIds)
}

// RecPlayerGetBodyId resolves a creation ordinal to the live body id at the current frame.
func RecPlayerGetBodyId(player *RecPlayer, index int) BodyId {
	if player == nil || index < 0 || index >= len(player.bodyIds) {
		return NullBodyId
	}
	return player.bodyIds[index]
}

// ---- Query overlay drawing & inspection ----

func b3RecQuerySelColor(selected bool, base HexColor) HexColor {
	if selected {
		return ColorPlum
	}
	return base
}

func b3RecDrawHitBounds(player *RecPlayer, q *b3RecDrawQuery, draw *DebugDraw, color HexColor) {
	if draw.DrawBoundsFcn == nil {
		return
	}
	for hi := q.hitStart; hi < q.hitStart+q.hitCount; hi++ {
		id := player.frameHits[hi].id
		if !ShapeIsValid(id) {
			continue
		}
		draw.DrawBoundsFcn(ShapeGetAABB(id), color, draw.Context)
	}
}

func b3RecDrawProxy(draw *DebugDraw, basePos Pos, q *b3RecDrawQuery, color HexColor) {
	if q.proxyCount == 1 {
		p := OffsetPos(basePos, q.proxyPoints[0])
		if q.proxyRadius > 0.0 {
			if draw.DrawSphereFcn != nil {
				draw.DrawSphereFcn(p, q.proxyRadius, color, 0.5, draw.Context)
			}
		} else if draw.DrawPointFcn != nil {
			draw.DrawPointFcn(p, 10.0, color, draw.Context)
		}
	} else if q.proxyCount == 2 && q.proxyRadius > 0.0 {
		if draw.DrawCapsuleFcn != nil {
			p1 := OffsetPos(basePos, q.proxyPoints[0])
			p2 := OffsetPos(basePos, q.proxyPoints[1])
			draw.DrawCapsuleFcn(p1, p2, q.proxyRadius, color, 0.5, draw.Context)
		}
	} else if q.proxyCount >= 2 && draw.DrawPointFcn != nil {
		for i := 0; i < q.proxyCount; i++ {
			draw.DrawPointFcn(OffsetPos(basePos, q.proxyPoints[i]), 6.0, color, draw.Context)
		}
	}
}

// RecPlayerDrawFrameQueries draws the spatial queries recorded during the most recently replayed frame.
func RecPlayerDrawFrameQueries(player *RecPlayer, draw *DebugDraw, queryIndex int, selectedIndex int) {
	if player == nil || draw == nil {
		return
	}

	for qi := range player.frameQueries {
		if queryIndex >= 0 && qi != queryIndex {
			continue
		}

		q := &player.frameQueries[qi]
		selected := qi == selectedIndex

		switch q.kind {
		case b3RecQCastRay, b3RecQCastRayClosest:
			origin := q.origin
			end := OffsetPos(origin, q.translation)
			if draw.DrawSegmentFcn != nil {
				draw.DrawSegmentFcn(origin, end, b3RecQuerySelColor(selected, ColorYellow), draw.Context)
			}
			for hi := q.hitStart; hi < q.hitStart+q.hitCount; hi++ {
				h := &player.frameHits[hi]
				if draw.DrawPointFcn != nil {
					draw.DrawPointFcn(h.point, 4.0, b3RecQuerySelColor(selected, ColorYellow), draw.Context)
				}
				if draw.DrawSegmentFcn != nil {
					draw.DrawSegmentFcn(h.point, OffsetPos(h.point, MulSV(0.2, h.normal)),
						b3RecQuerySelColor(selected, ColorYellowGreen), draw.Context)
				}
			}

		case b3RecQCastShape:
			if draw.DrawSegmentFcn != nil {
				draw.DrawSegmentFcn(q.origin, OffsetPos(q.origin, q.translation),
					b3RecQuerySelColor(selected, ColorSkyBlue), draw.Context)
			}
			b3RecDrawProxy(draw, q.origin, q, b3RecQuerySelColor(selected, ColorLightGreen))
			for hi := q.hitStart; hi < q.hitStart+q.hitCount; hi++ {
				h := &player.frameHits[hi]
				if draw.DrawPointFcn != nil {
					draw.DrawPointFcn(h.point, 4.0, b3RecQuerySelColor(selected, ColorSkyBlue), draw.Context)
				}
				if draw.DrawSegmentFcn != nil {
					draw.DrawSegmentFcn(h.point, OffsetPos(h.point, MulSV(0.2, h.normal)),
						b3RecQuerySelColor(selected, ColorLightSkyBlue), draw.Context)
				}
				if draw.DrawSphereFcn != nil {
					p := OffsetPos(q.origin, MulSV(h.fraction, q.translation))
					b3RecDrawProxy(draw, p, q, b3RecQuerySelColor(selected, ColorSkyBlue))
				}
			}

		case b3RecQCastMover:
			c1 := OffsetPos(q.origin, q.mover.Center1)
			c2 := OffsetPos(q.origin, q.mover.Center2)
			c := ColorLightSkyBlue
			if draw.DrawCapsuleFcn != nil {
				draw.DrawCapsuleFcn(c1, c2, q.mover.Radius, b3RecQuerySelColor(selected, c), 0.6, draw.Context)
				if q.castFraction > 0.01 {
					d := MulSV(q.castFraction, q.translation)
					c1 = OffsetPos(c1, d)
					c2 = OffsetPos(c2, d)
					draw.DrawCapsuleFcn(c1, c2, q.mover.Radius, c, 0.3, draw.Context)
				}
			}

		case b3RecQCollideMover:
			c1 := OffsetPos(q.origin, q.mover.Center1)
			c2 := OffsetPos(q.origin, q.mover.Center2)
			c := ColorTan
			if draw.DrawCapsuleFcn != nil {
				draw.DrawCapsuleFcn(c1, c2, q.mover.Radius, b3RecQuerySelColor(selected, c), 0.6, draw.Context)
			}
			for hi := q.hitStart; hi < q.hitStart+q.hitCount; hi++ {
				h := &player.frameHits[hi]
				point := OffsetPos(q.origin, h.plane.Point)
				if draw.DrawSegmentFcn != nil {
					draw.DrawSegmentFcn(point, OffsetPos(point, MulSV(0.2, h.plane.Plane.Normal)),
						b3RecQuerySelColor(selected, ColorOrange), draw.Context)
				}
			}

		case b3RecQOverlapAABB:
			if draw.DrawBoundsFcn != nil {
				draw.DrawBoundsFcn(q.aabb, b3RecQuerySelColor(selected, ColorLimeGreen), draw.Context)
			}
			b3RecDrawHitBounds(player, q, draw, b3RecQuerySelColor(selected, ColorMagenta))

		case b3RecQOverlapShape:
			b3RecDrawProxy(draw, q.origin, q, b3RecQuerySelColor(selected, ColorLimeGreen))
			b3RecDrawHitBounds(player, q, draw, b3RecQuerySelColor(selected, ColorMagenta))
		}

		if selected && q.key != 0 && draw.DrawStringFcn != nil {
			var name string
			var id uint64
			if player.rdr.tagMap != nil {
				if idx, ok := player.rdr.tagMap[q.key]; ok {
					tag := &player.rdr.tags[idx]
					name = tag.queryName
					id = tag.id
				}
			}
			var label string
			if len(name) > 40 {
				name = name[:40]
			}
			if name != "" && id != 0 {
				label = fmt.Sprintf("%s (%d)", name, id)
			} else if name != "" {
				label = name
			} else {
				label = fmt.Sprintf("#%d", id)
			}

			labelPos := q.origin
			if q.kind == b3RecQOverlapAABB {
				labelPos = ToPos(AABBCenter(q.aabb))
			} else if q.kind == b3RecQCastMover || q.kind == b3RecQCollideMover {
				c1 := OffsetPos(q.origin, q.mover.Center1)
				c2 := OffsetPos(q.origin, q.mover.Center2)
				dir := Normalize(SubPos(c2, c1))
				labelPos = OffsetPos(c2, MulSV(1.25*q.mover.Radius, dir))
			}
			draw.DrawStringFcn(labelPos, label, ColorWhite, draw.Context)
		}
	}
}

// RecPlayerGetFrameQueryCount returns the number of spatial queries recorded for the most recently replayed frame.
func RecPlayerGetFrameQueryCount(player *RecPlayer) int {
	if player == nil {
		return 0
	}
	return len(player.frameQueries)
}

// RecPlayerGetFrameQuery returns a recorded query from the most recently replayed frame by index.
func RecPlayerGetFrameQuery(player *RecPlayer, index int) RecQueryInfo {
	if player == nil || index < 0 || index >= len(player.frameQueries) {
		return RecQueryInfo{}
	}

	q := &player.frameQueries[index]
	info := RecQueryInfo{
		Type:        q.kind,
		Filter:      q.filter,
		AABB:        q.aabb,
		Origin:      q.origin,
		Translation: q.translation,
		HitCount:    q.hitCount,
		Key:         q.key,
	}
	if q.key != 0 && player.rdr.tagMap != nil {
		if idx, ok := player.rdr.tagMap[q.key]; ok {
			tag := &player.rdr.tags[idx]
			info.Id = tag.id
			info.Name = tag.queryName
		}
	}
	return info
}

// RecPlayerGetFrameQueryHit returns one result of a recorded query from the most recently replayed frame.
func RecPlayerGetFrameQueryHit(player *RecPlayer, queryIndex int, hitIndex int) RecQueryHit {
	if player == nil || queryIndex < 0 || queryIndex >= len(player.frameQueries) {
		return RecQueryHit{}
	}
	q := &player.frameQueries[queryIndex]
	if hitIndex < 0 || hitIndex >= q.hitCount {
		return RecQueryHit{}
	}
	h := &player.frameHits[q.hitStart+hitIndex]
	return RecQueryHit{
		Shape:    h.id,
		Point:    h.point,
		Normal:   h.normal,
		Fraction: h.fraction,
	}
}

// RecPlayerSetDebugShapeCallbacks wires host debug-shape callbacks into the player's replay world
// and rebuilds frame 0 under the new wiring.
func RecPlayerSetDebugShapeCallbacks(player *RecPlayer, createDebugShape CreateDebugShapeCallback,
	destroyDebugShape DestroyDebugShapeCallback, context any) {
	if player == nil {
		return
	}

	player.createDebugShape = createDebugShape
	player.destroyDebugShape = destroyDebugShape
	player.debugShapeContext = context

	if WorldIsValid(player.rdr.replayWorldId) {
		DestroyWorld(player.rdr.replayWorldId)
	}
	player.rdr.replayWorldId = b3RecPlayerCreateWorld(player)
	player.rdr.cursor = player.headerEnd
	player.rdr.ok = true
	player.rdr.diverged = false
	player.frame = 0
	player.divergeFrame = -1
	player.atEnd = false

	world := b3GetWorldFromId(player.rdr.replayWorldId)
	if !b3DeserializeIntoShell(player.frame0Image, world, &player.rdr) {
		player.rdr.ok = false
		return
	}
	player.rdr.cursor = player.headerEnd

	b3RecSeedFrame0BodyIds(player)
}
