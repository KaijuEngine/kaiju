// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
)

const (
	b3SnapFNVInit  uint64 = 14695981039346656037
	b3SnapFNVPrime uint64 = 1099511628211

	b3RecMagic        uint32 = 0x43523342 // 'B3RC'
	b3RecVersionMajor uint16 = 7
	b3RecVersionMinor uint16 = 11
	b3RecHeaderSize   int    = 48

	b3MaxQueryNameLength = 64
)

type b3RecHeader struct {
	magic             uint32
	versionMajor      uint16
	versionMinor      uint16
	pointerWidth      uint8
	bigEndian         uint8
	validationEnabled uint8
	reserved          uint8
	lengthScale       float32
	reserved2         uint32
	reserved3         uint32
	snapshotSize      uint64
	registryOffset    uint64
	registryByteCount uint64
}

func b3PackRecHeader(h b3RecHeader) [b3RecHeaderSize]byte {
	var b [b3RecHeaderSize]byte
	le := binary.LittleEndian
	le.PutUint32(b[0:4], h.magic)
	le.PutUint16(b[4:6], h.versionMajor)
	le.PutUint16(b[6:8], h.versionMinor)
	b[8] = h.pointerWidth
	b[9] = h.bigEndian
	b[10] = h.validationEnabled
	b[11] = h.reserved
	le.PutUint32(b[12:16], math.Float32bits(h.lengthScale))
	le.PutUint32(b[16:20], h.reserved2)
	le.PutUint32(b[20:24], h.reserved3)
	le.PutUint64(b[24:32], h.snapshotSize)
	le.PutUint64(b[32:40], h.registryOffset)
	le.PutUint64(b[40:48], h.registryByteCount)
	return b
}

func b3UnpackRecHeader(b []byte) b3RecHeader {
	le := binary.LittleEndian
	return b3RecHeader{
		magic:             le.Uint32(b[0:4]),
		versionMajor:      le.Uint16(b[4:6]),
		versionMinor:      le.Uint16(b[6:8]),
		pointerWidth:      b[8],
		bigEndian:         b[9],
		validationEnabled: b[10],
		reserved:          b[11],
		lengthScale:       math.Float32frombits(le.Uint32(b[12:16])),
		reserved2:         le.Uint32(b[16:20]),
		reserved3:         le.Uint32(b[20:24]),
		snapshotSize:      le.Uint64(b[24:32]),
		registryOffset:    le.Uint64(b[32:40]),
		registryByteCount: le.Uint64(b[40:48]),
	}
}

func b3FnvMixPosition(hash uint64, p Pos) uint64 {
	bx := uint64(math.Float32bits(p.X))
	by := uint64(math.Float32bits(p.Y))
	bz := uint64(math.Float32bits(p.Z))
	hash = (hash ^ bx) * b3SnapFNVPrime
	hash = (hash ^ by) * b3SnapFNVPrime
	hash = (hash ^ bz) * b3SnapFNVPrime
	return hash
}

// ---- Buffer helpers ----

func b3RecBufAppend(buf *b3RecBuffer, data []byte) {
	size := len(data)
	if size <= 0 {
		return
	}
	if buf.countOnly {
		buf.size += size
		return
	}
	if buf.size+size > cap(buf.data) {
		newCap := cap(buf.data) * 2
		if newCap < buf.size+size+64 {
			newCap = buf.size + size + 64
		}
		grown := make([]byte, buf.size, newCap)
		copy(grown, buf.data[:buf.size])
		buf.data = grown
	}
	buf.data = append(buf.data[:buf.size], data...)
	buf.size += size
}

func b3RecBufFree(buf *b3RecBuffer) {
	buf.data = nil
	buf.size = 0
}

// ---- Write primitives ----

func b3RecW_U8(buf *b3RecBuffer, v uint8) {
	var b [1]byte
	b[0] = v
	b3RecBufAppend(buf, b[:])
}

func b3RecW_U16(buf *b3RecBuffer, v uint16) {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	b3RecBufAppend(buf, b[:])
}

func b3RecW_U32(buf *b3RecBuffer, v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	b3RecBufAppend(buf, b[:])
}

func b3RecW_U64(buf *b3RecBuffer, v uint64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	b3RecBufAppend(buf, b[:])
}

func b3RecW_I32(buf *b3RecBuffer, v int32) {
	b3RecW_U32(buf, uint32(v))
}

func b3RecW_F32(buf *b3RecBuffer, v float32) {
	b3RecW_U32(buf, math.Float32bits(v))
}

func b3RecW_F64(buf *b3RecBuffer, v float64) {
	b3RecW_U64(buf, math.Float64bits(v))
}

func b3RecW_BOOL(buf *b3RecBuffer, v bool) {
	if v {
		b3RecW_U8(buf, 1)
	} else {
		b3RecW_U8(buf, 0)
	}
}

func b3RecW_VEC3(buf *b3RecBuffer, v Vec3) {
	b3RecW_F32(buf, v.X)
	b3RecW_F32(buf, v.Y)
	b3RecW_F32(buf, v.Z)
}

func b3RecW_QUAT(buf *b3RecBuffer, v Quat) {
	b3RecW_F32(buf, v.V.X)
	b3RecW_F32(buf, v.V.Y)
	b3RecW_F32(buf, v.V.Z)
	b3RecW_F32(buf, v.S)
}

func b3RecW_TRANSFORM(buf *b3RecBuffer, v Transform) {
	b3RecW_VEC3(buf, v.P)
	b3RecW_QUAT(buf, v.Q)
}

func b3RecW_POSITION(buf *b3RecBuffer, v Pos) {
	b3RecW_F32(buf, v.X)
	b3RecW_F32(buf, v.Y)
	b3RecW_F32(buf, v.Z)
}

func b3RecW_WORLDXF(buf *b3RecBuffer, v WorldTransform) {
	b3RecW_POSITION(buf, v.P)
	b3RecW_QUAT(buf, v.Q)
}

func b3RecW_MATRIX3(buf *b3RecBuffer, v Matrix3) {
	b3RecW_VEC3(buf, v.CX)
	b3RecW_VEC3(buf, v.CY)
	b3RecW_VEC3(buf, v.CZ)
}

func b3RecW_AABB(buf *b3RecBuffer, v AABB) {
	b3RecW_VEC3(buf, v.LowerBound)
	b3RecW_VEC3(buf, v.UpperBound)
}

func b3RecW_QUERYFILTER(buf *b3RecBuffer, v QueryFilter) {
	b3RecW_U64(buf, v.CategoryBits)
	b3RecW_U64(buf, v.MaskBits)
}

func b3RecW_SHAPEPROXY(buf *b3RecBuffer, v ShapeProxy) {
	count := len(v.Points)
	if count > MaxShapeCastPoints {
		count = MaxShapeCastPoints
	}
	b3RecW_I32(buf, int32(count))
	for i := 0; i < count; i++ {
		b3RecW_VEC3(buf, v.Points[i])
	}
	b3RecW_F32(buf, v.Radius)
}

func b3RecW_TREESTATS(buf *b3RecBuffer, v TreeStats) {
	b3RecW_I32(buf, int32(v.NodeVisits))
	b3RecW_I32(buf, int32(v.LeafVisits))
}

func b3RecW_RAYRESULT(buf *b3RecBuffer, v RayResult) {
	b3RecW_SHAPEID(buf, v.ShapeId)
	b3RecW_POSITION(buf, v.Point)
	b3RecW_VEC3(buf, v.Normal)
	b3RecW_U64(buf, v.UserMaterialId)
	b3RecW_F32(buf, v.Fraction)
	b3RecW_I32(buf, int32(v.TriangleIndex))
	b3RecW_I32(buf, int32(v.ChildIndex))
	b3RecW_BOOL(buf, v.Hit)
}

func b3RecW_PLANERESULT(buf *b3RecBuffer, v PlaneResult) {
	b3RecW_VEC3(buf, v.Plane.Normal)
	b3RecW_F32(buf, v.Plane.Offset)
	b3RecW_VEC3(buf, v.Point)
	b3RecW_I32(buf, int32(v.TriangleIndex))
	b3RecW_I32(buf, int32(v.ChildIndex))
	b3RecW_I32(buf, int32(v.MaterialIndex))
}

func b3RecW_WORLDID(buf *b3RecBuffer, v WorldId) {
	b3RecW_U32(buf, StoreWorldId(v))
}

func b3RecW_BODYID(buf *b3RecBuffer, v BodyId) {
	b3RecW_U64(buf, StoreBodyId(v))
}

func b3RecW_SHAPEID(buf *b3RecBuffer, v ShapeId) {
	b3RecW_U64(buf, StoreShapeId(v))
}

func b3RecW_JOINTID(buf *b3RecBuffer, v JointId) {
	b3RecW_U64(buf, StoreJointId(v))
}

func b3RecW_SPHERE(buf *b3RecBuffer, v Sphere) {
	b3RecW_VEC3(buf, v.Center)
	b3RecW_F32(buf, v.Radius)
}

func b3RecW_CAPSULE(buf *b3RecBuffer, v Capsule) {
	b3RecW_VEC3(buf, v.Center1)
	b3RecW_VEC3(buf, v.Center2)
	b3RecW_F32(buf, v.Radius)
}

func b3RecW_GEOMID(buf *b3RecBuffer, v uint32) {
	b3RecW_U32(buf, v)
}

func b3RecW_FILTER(buf *b3RecBuffer, v Filter) {
	b3RecW_U64(buf, v.CategoryBits)
	b3RecW_U64(buf, v.MaskBits)
	b3RecW_I32(buf, int32(v.GroupIndex))
}

func b3RecW_MATERIAL(buf *b3RecBuffer, v SurfaceMaterial) {
	b3RecW_F32(buf, v.Friction)
	b3RecW_F32(buf, v.Restitution)
	b3RecW_F32(buf, v.RollingResistance)
	b3RecW_VEC3(buf, v.TangentVelocity)
	b3RecW_U64(buf, v.UserMaterialId)
	b3RecW_U32(buf, v.CustomColor)
}

func b3RecW_MASSDATA(buf *b3RecBuffer, v MassData) {
	b3RecW_F32(buf, v.Mass)
	b3RecW_VEC3(buf, v.Center)
	b3RecW_MATRIX3(buf, v.Inertia)
}

func b3RecW_STR(buf *b3RecBuffer, s string) {
	n := len(s)
	if n > 65534 {
		n = 65534
	}
	b3RecW_U16(buf, uint16(n))
	if n > 0 {
		b3RecBufAppend(buf, []byte(s[:n]))
	}
}

func b3RecW_EXPLOSIONDEF(buf *b3RecBuffer, v ExplosionDef) {
	b3RecW_U64(buf, v.MaskBits)
	b3RecW_POSITION(buf, v.Position)
	b3RecW_F32(buf, v.Radius)
	b3RecW_F32(buf, v.Falloff)
	b3RecW_F32(buf, v.ImpulsePerArea)
}

func b3RecW_BODYDEF(buf *b3RecBuffer, v BodyDef) {
	b3RecW_I32(buf, int32(v.Type))
	b3RecW_POSITION(buf, v.Position)
	b3RecW_QUAT(buf, v.Rotation)
	b3RecW_VEC3(buf, v.LinearVelocity)
	b3RecW_VEC3(buf, v.AngularVelocity)
	b3RecW_F32(buf, v.LinearDamping)
	b3RecW_F32(buf, v.AngularDamping)
	b3RecW_F32(buf, v.GravityScale)
	b3RecW_F32(buf, v.SleepThreshold)
	b3RecW_F32(buf, v.SafetyFactor)
	b3RecW_STR(buf, v.Name)
	b3RecW_U64(buf, 0)
	b3RecW_BOOL(buf, v.FixedRotation)
	b3RecW_BOOL(buf, v.EnableSleep)
	b3RecW_BOOL(buf, v.IsAwake)
	b3RecW_BOOL(buf, v.IsBullet)
	b3RecW_BOOL(buf, v.IsEnabled)
	b3RecW_BOOL(buf, v.AllowFastRotation)
	b3RecW_BOOL(buf, v.EnableContactRecycling)
}

func b3RecW_SHAPEDEF(buf *b3RecBuffer, v ShapeDef) {
	b3RecW_STR(buf, v.Name)
	b3RecW_U64(buf, 0)
	matCount := len(v.Materials)
	b3RecW_I32(buf, int32(matCount))
	for i := 0; i < matCount; i++ {
		b3RecW_MATERIAL(buf, v.Materials[i])
	}
	b3RecW_MATERIAL(buf, v.BaseMaterial)
	b3RecW_F32(buf, v.Density)
	b3RecW_F32(buf, v.ExplosionScale)
	b3RecW_FILTER(buf, v.Filter)
	b3RecW_BOOL(buf, v.EnableCustomFiltering)
	b3RecW_BOOL(buf, v.IsSensor)
	b3RecW_BOOL(buf, v.EnableSensorEvents)
	b3RecW_BOOL(buf, v.EnableContactEvents)
	b3RecW_BOOL(buf, v.EnableHitEvents)
	b3RecW_BOOL(buf, v.EnablePreSolveEvents)
	b3RecW_BOOL(buf, v.InvokeContactCreation)
	b3RecW_BOOL(buf, v.UpdateBodyMass)
	b3RecW_BOOL(buf, v.EnableSpeculativeContact)
}

func b3RecW_JointBase(buf *b3RecBuffer, base *JointDef) {
	b3RecW_U64(buf, 0)
	b3RecW_BODYID(buf, base.BodyIdA)
	b3RecW_BODYID(buf, base.BodyIdB)
	b3RecW_TRANSFORM(buf, base.LocalFrameA)
	b3RecW_TRANSFORM(buf, base.LocalFrameB)
	b3RecW_F32(buf, base.ForceThreshold)
	b3RecW_F32(buf, base.TorqueThreshold)
	b3RecW_F32(buf, base.ConstraintHertz)
	b3RecW_F32(buf, base.ConstraintDampingRatio)
	b3RecW_F32(buf, base.DrawScale)
	b3RecW_BOOL(buf, base.CollideConnected)
}

func b3RecW_PARALLELJOINTDEF(buf *b3RecBuffer, v ParallelJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_F32(buf, v.Hertz)
	b3RecW_F32(buf, v.DampingRatio)
	b3RecW_F32(buf, v.MaxTorque)
}

func b3RecW_MOTIONLOCKJOINTDEF(buf *b3RecBuffer, v MotionLockJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_BOOL(buf, v.LockLinearX)
	b3RecW_BOOL(buf, v.LockLinearY)
	b3RecW_BOOL(buf, v.LockLinearZ)
	b3RecW_BOOL(buf, v.LockAngularXY)
}

func b3RecW_DISTANCEJOINTDEF(buf *b3RecBuffer, v DistanceJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_F32(buf, v.Length)
	b3RecW_BOOL(buf, v.EnableSpring)
	b3RecW_F32(buf, v.LowerSpringForce)
	b3RecW_F32(buf, v.UpperSpringForce)
	b3RecW_F32(buf, v.Hertz)
	b3RecW_F32(buf, v.DampingRatio)
	b3RecW_BOOL(buf, v.EnableLimit)
	b3RecW_F32(buf, v.MinLength)
	b3RecW_F32(buf, v.MaxLength)
	b3RecW_BOOL(buf, v.EnableMotor)
	b3RecW_F32(buf, v.MaxMotorForce)
	b3RecW_F32(buf, v.MotorSpeed)
}

func b3RecW_FILTERJOINTDEF(buf *b3RecBuffer, v FilterJointDef) {
	b3RecW_JointBase(buf, &v.Base)
}

func b3RecW_MOTORJOINTDEF(buf *b3RecBuffer, v MotorJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_VEC3(buf, v.LinearVelocity)
	b3RecW_F32(buf, v.MaxVelocityForce)
	b3RecW_VEC3(buf, v.AngularVelocity)
	b3RecW_F32(buf, v.MaxVelocityTorque)
	b3RecW_F32(buf, v.LinearHertz)
	b3RecW_F32(buf, v.LinearDampingRatio)
	b3RecW_F32(buf, v.MaxSpringForce)
	b3RecW_F32(buf, v.AngularHertz)
	b3RecW_F32(buf, v.AngularDampingRatio)
	b3RecW_F32(buf, v.MaxSpringTorque)
}

func b3RecW_PRISMATICJOINTDEF(buf *b3RecBuffer, v PrismaticJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_BOOL(buf, v.EnableSpring)
	b3RecW_F32(buf, v.Hertz)
	b3RecW_F32(buf, v.DampingRatio)
	b3RecW_F32(buf, v.TargetTranslation)
	b3RecW_BOOL(buf, v.EnableLimit)
	b3RecW_F32(buf, v.LowerTranslation)
	b3RecW_F32(buf, v.UpperTranslation)
	b3RecW_BOOL(buf, v.EnableMotor)
	b3RecW_F32(buf, v.MaxMotorForce)
	b3RecW_F32(buf, v.MotorSpeed)
}

func b3RecW_REVOLUTEJOINTDEF(buf *b3RecBuffer, v RevoluteJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_F32(buf, v.TargetAngle)
	b3RecW_BOOL(buf, v.EnableSpring)
	b3RecW_F32(buf, v.Hertz)
	b3RecW_F32(buf, v.DampingRatio)
	b3RecW_BOOL(buf, v.EnableLimit)
	b3RecW_F32(buf, v.LowerAngle)
	b3RecW_F32(buf, v.UpperAngle)
	b3RecW_BOOL(buf, v.EnableMotor)
	b3RecW_F32(buf, v.MaxMotorTorque)
	b3RecW_F32(buf, v.MotorSpeed)
}

func b3RecW_SPHERICALJOINTDEF(buf *b3RecBuffer, v SphericalJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_BOOL(buf, v.EnableSpring)
	b3RecW_F32(buf, v.Hertz)
	b3RecW_F32(buf, v.DampingRatio)
	b3RecW_QUAT(buf, v.TargetRotation)
	b3RecW_BOOL(buf, v.EnableConeLimit)
	b3RecW_F32(buf, v.ConeAngle)
	b3RecW_BOOL(buf, v.EnableTwistLimit)
	b3RecW_F32(buf, v.LowerTwistAngle)
	b3RecW_F32(buf, v.UpperTwistAngle)
	b3RecW_BOOL(buf, v.EnableMotor)
	b3RecW_F32(buf, v.MaxMotorTorque)
	b3RecW_VEC3(buf, v.MotorVelocity)
}

func b3RecW_WELDJOINTDEF(buf *b3RecBuffer, v WeldJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_F32(buf, v.LinearHertz)
	b3RecW_F32(buf, v.AngularHertz)
	b3RecW_F32(buf, v.LinearDampingRatio)
	b3RecW_F32(buf, v.AngularDampingRatio)
}

func b3RecW_WHEELJOINTDEF(buf *b3RecBuffer, v WheelJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_BOOL(buf, v.EnableSuspensionSpring)
	b3RecW_F32(buf, v.SuspensionHertz)
	b3RecW_F32(buf, v.SuspensionDampingRatio)
	b3RecW_BOOL(buf, v.EnableSuspensionLimit)
	b3RecW_F32(buf, v.LowerSuspensionLimit)
	b3RecW_F32(buf, v.UpperSuspensionLimit)
	b3RecW_BOOL(buf, v.EnableSpinMotor)
	b3RecW_F32(buf, v.MaxSpinTorque)
	b3RecW_F32(buf, v.SpinSpeed)
	b3RecW_BOOL(buf, v.EnableSteering)
	b3RecW_F32(buf, v.SteeringHertz)
	b3RecW_F32(buf, v.SteeringDampingRatio)
	b3RecW_F32(buf, v.TargetSteeringAngle)
	b3RecW_F32(buf, v.MaxSteeringTorque)
	b3RecW_BOOL(buf, v.EnableSteeringLimit)
	b3RecW_F32(buf, v.LowerSteeringLimit)
	b3RecW_F32(buf, v.UpperSteeringLimit)
}

func b3RecW_MOVERJOINTDEF(buf *b3RecBuffer, v MoverJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_VEC3(buf, v.LinearVelocity)
	b3RecW_F32(buf, v.MaxForce)
}

func b3RecW_POGOJOINTDEF(buf *b3RecBuffer, v PogoJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_VEC3(buf, v.Normal)
	b3RecW_F32(buf, v.Hertz)
	b3RecW_F32(buf, v.DampingRatio)
	b3RecW_F32(buf, v.RestLength)
	b3RecW_F32(buf, v.MaxTensionForce)
	b3RecW_F32(buf, v.MaxCompressionForce)
	b3RecW_F32(buf, v.Impulse)
	b3RecW_F32(buf, v.Velocity)
}

func b3RecW_TIREJOINTDEF(buf *b3RecBuffer, v TireJointDef) {
	b3RecW_JointBase(buf, &v.Base)
	b3RecW_VEC3(buf, v.Normal)
	b3RecW_F32(buf, v.Radius)
	b3RecW_F32(buf, v.HalfWidth)
	b3RecW_F32(buf, v.MaxSuspensionLength)
	b3RecW_F32(buf, v.RestLength)
	b3RecW_F32(buf, v.SuspensionHertz)
	b3RecW_F32(buf, v.SuspensionDampingRatio)
	b3RecW_F32(buf, v.BumpDampingRatio)
	b3RecW_F32(buf, v.MaxSuspensionForce)
	b3RecW_F32(buf, v.BumpStopHertz)
	b3RecW_F32(buf, v.BumpStopDampingRatio)
	b3RecW_F32(buf, v.LateralFriction)
	b3RecW_F32(buf, v.RollingFriction)
	b3RecW_F32(buf, v.RollingResistance)
	b3RecW_F32(buf, v.BrakeForce)
	b3RecW_F32(buf, v.TireForceHeight)
	b3RecW_F32(buf, v.SuspensionImpulse)
	b3RecW_F32(buf, v.StopImpulse)
	b3RecW_F32(buf, v.LateralImpulse)
	b3RecW_F32(buf, v.RollingImpulse)
}

// ---- Query recording ----

type b3RecQueryWriter struct {
	overlapFcn     OverlapResultFcn
	castFcn        CastResultFcn
	planeFcn       PlaneResultFcn
	moverFilterFcn MoverFilterFcn
	userContext    any
	buf            b3RecBuffer
	countOffset    int
	hitCount       uint32
	tagId          uint64
	tagName        string
}

func b3RecReserveU32(buf *b3RecBuffer) int {
	offset := buf.size
	var zero [4]byte
	b3RecBufAppend(buf, zero[:])
	return offset
}

func b3RecPatchU32(buf *b3RecBuffer, offset int, v uint32) {
	b3Assert(offset >= 0 && offset+4 <= buf.size, "valid patch offset")
	binary.LittleEndian.PutUint32(buf.data[offset:offset+4], v)
}

func b3RecCommitRecordLocked(rec *Recording, opcode uint8, payload []byte) {
	payloadSize := len(payload)
	b3Assert(payloadSize >= 0 && payloadSize < (1<<24), "valid payloadSize")
	b3RecW_U8(&rec.buffer, opcode)
	sz := [3]byte{byte(payloadSize), byte(payloadSize >> 8), byte(payloadSize >> 16)}
	b3RecBufAppend(&rec.buffer, sz[:])
	b3RecBufAppend(&rec.buffer, payload)
}

func b3RecCommitRecord(rec *Recording, opcode uint8, payload []byte) {
	b3LockMutex(rec.lock)
	b3RecCommitRecordLocked(rec, opcode, payload)
	b3UnlockMutex(rec.lock)
}

func b3RecQueryBegin(w *b3RecQueryWriter, context any, tagId uint64, tagName string) {
	*w = b3RecQueryWriter{
		userContext: context,
		tagId:       tagId,
		tagName:     tagName,
	}
}

func b3RecQueryCommit(rec *Recording, opcode uint8, w *b3RecQueryWriter) {
	b3LockMutex(rec.lock)
	tagged := w.tagId != 0 || w.tagName != ""
	if tagged {
		key := b3HashQueryTag(w.tagId, w.tagName)
		b3RecInternTag(rec, key, w.tagId, w.tagName)
		var tagBuf b3RecBuffer
		b3RecW_U64(&tagBuf, key)
		b3RecCommitRecordLocked(rec, b3RecOpQueryTag, tagBuf.data[:tagBuf.size])
		b3RecBufFree(&tagBuf)
	}
	b3RecCommitRecordLocked(rec, opcode, w.buf.data[:w.buf.size])
	b3UnlockMutex(rec.lock)
	b3RecBufFree(&w.buf)
}

func b3RecOverlapTrampoline(id ShapeId, ctx any) bool {
	w := ctx.(*b3RecQueryWriter)
	ret := true
	if w.overlapFcn != nil {
		ret = w.overlapFcn(id, w.userContext)
	} else if w.moverFilterFcn != nil {
		ret = w.moverFilterFcn(id, w.userContext)
	}
	b3RecW_SHAPEID(&w.buf, id)
	b3RecW_BOOL(&w.buf, ret)
	w.hitCount++
	return ret
}

func b3RecCastTrampoline(id ShapeId, point Pos, normal Vec3, fraction float32, userMaterialId uint64, triangleIndex int, childIndex int, ctx any) float32 {
	w := ctx.(*b3RecQueryWriter)
	ret := w.castFcn(id, point, normal, fraction, userMaterialId, triangleIndex, childIndex, w.userContext)
	b3RecW_SHAPEID(&w.buf, id)
	b3RecW_POSITION(&w.buf, point)
	b3RecW_VEC3(&w.buf, normal)
	b3RecW_F32(&w.buf, fraction)
	b3RecW_U64(&w.buf, userMaterialId)
	b3RecW_I32(&w.buf, int32(triangleIndex))
	b3RecW_I32(&w.buf, int32(childIndex))
	b3RecW_F32(&w.buf, ret)
	w.hitCount++
	return ret
}

func b3RecPlaneTrampoline(id ShapeId, planes []PlaneResult, ctx any) bool {
	w := ctx.(*b3RecQueryWriter)
	ret := w.planeFcn(id, planes, w.userContext)
	b3RecW_SHAPEID(&w.buf, id)
	b3RecW_I32(&w.buf, int32(len(planes)))
	for i := range planes {
		b3RecW_PLANERESULT(&w.buf, planes[i])
	}
	b3RecW_BOOL(&w.buf, ret)
	w.hitCount++
	return ret
}

// ---- Record framing ----

func b3RecBeginRecord(rec *Recording, opcode uint8) {
	b3RecW_U8(&rec.buffer, opcode)
	rec.recordStart = rec.buffer.size
	var zero [3]byte
	b3RecBufAppend(&rec.buffer, zero[:])
}

func b3RecEndRecord(rec *Recording) {
	payloadSize := rec.buffer.size - rec.recordStart - 3
	b3Assert(payloadSize >= 0 && payloadSize < (1<<24), "valid payloadSize")
	p := rec.buffer.data[rec.recordStart : rec.recordStart+3]
	p[0] = byte(payloadSize)
	p[1] = byte(payloadSize >> 8)
	p[2] = byte(payloadSize >> 16)
}

// ---- Geometry registry ----

func b3RegistryPush(reg *b3GeometryRegistry, kind b3GeometryKind, contentHash uint64, data []byte) uint32 {
	b3Assert(len(data) > 0, "len(data) > 0")
	blobCopy := make([]byte, len(data))
	copy(blobCopy, data)

	if reg.dedupMap == nil {
		reg.dedupMap = make(map[uint64]int)
	}

	id := uint32(len(reg.entries))
	prevHead, exists := reg.dedupMap[contentHash]
	hashNext := NullIndex
	if exists {
		hashNext = prevHead
	}

	reg.entries = append(reg.entries, b3GeometryEntry{
		contentHash: contentHash,
		id:          id,
		kind:        kind,
		byteCount:   len(blobCopy),
		bytes:       blobCopy,
		hashNext:    hashNext,
	})
	reg.dedupMap[contentHash] = int(id)
	return id
}

func b3InternGeometry(reg *b3GeometryRegistry, kind b3GeometryKind, contentHash uint64, data []byte) uint32 {
	if reg.dedupMap != nil {
		if head, ok := reg.dedupMap[contentHash]; ok {
			for index := head; index != NullIndex; index = reg.entries[index].hashNext {
				e := &reg.entries[index]
				if e.byteCount == len(data) && bytes.Equal(e.bytes, data) {
					return e.id
				}
			}
		}
	}
	return b3RegistryPush(reg, kind, contentHash, data)
}

func b3AppendGeometry(reg *b3GeometryRegistry, kind b3GeometryKind, contentHash uint64, data []byte) uint32 {
	return b3RegistryPush(reg, kind, contentHash, data)
}

func b3FreeRegistry(reg *b3GeometryRegistry) {
	reg.entries = nil
	reg.dedupMap = nil
}

func b3HashQueryTag(id uint64, name string) uint64 {
	h := b3SnapFNVInit
	for i := 0; i < 8; i++ {
		h = (h ^ ((id >> uint(8*i)) & 0xFF)) * b3SnapFNVPrime
	}
	for i := 0; i < len(name); i++ {
		h = (h ^ uint64(name[i])) * b3SnapFNVPrime
	}
	if h != 0 {
		return h
	}
	return 1
}

func b3RecInternTag(rec *Recording, key, id uint64, name string) {
	if rec.tagMap == nil {
		rec.tagMap = make(map[uint64]int)
	}
	if _, exists := rec.tagMap[key]; exists {
		return
	}
	if len(name) > b3MaxQueryNameLength {
		name = name[:b3MaxQueryNameLength]
	}
	idx := len(rec.tags)
	rec.tags = append(rec.tags, b3RecTag{
		key:       key,
		id:        id,
		queryName: name,
	})
	rec.tagMap[key] = idx
}

func b3RecWriteRegistry(rec *Recording) {
	b3RecW_U32(&rec.buffer, uint32(len(rec.registry.entries)))
	for i := range rec.registry.entries {
		e := &rec.registry.entries[i]
		b3RecW_U8(&rec.buffer, uint8(e.kind))
		b3RecW_U32(&rec.buffer, uint32(e.byteCount))
		b3RecBufAppend(&rec.buffer, e.bytes)
	}

	b3RecW_U32(&rec.buffer, uint32(len(rec.tags)))
	for i := range rec.tags {
		b3RecW_U64(&rec.buffer, rec.tags[i].key)
		b3RecW_U64(&rec.buffer, rec.tags[i].id)
		b3RecW_STR(&rec.buffer, rec.tags[i].queryName)
	}
}

// ---- Lifecycle ----

func CreateRecording(byteCapacity int) *Recording {
	initCap := byteCapacity
	if initCap <= 0 {
		initCap = 65536
	}
	rec := &Recording{
		lock: b3CreateMutex(),
	}
	rec.buffer.data = make([]byte, 0, initCap)
	return rec
}

func DestroyRecording(recording *Recording) {
	if recording == nil {
		return
	}
	b3RecBufFree(&recording.buffer)
	b3FreeRegistry(&recording.registry)
	recording.tags = nil
	recording.tagMap = nil
	b3DestroyMutex(recording.lock)
}

func RecordingGetData(recording *Recording) []byte {
	if recording == nil {
		return nil
	}
	return recording.buffer.data[:recording.buffer.size]
}

func RecordingGetSize(recording *Recording) int {
	if recording == nil {
		return 0
	}
	return recording.buffer.size
}

func b3RecAccumulateBounds(rec *Recording, bounds AABB) {
	if rec.haveBounds {
		rec.accumulatedBounds = AABBUnion(rec.accumulatedBounds, bounds)
	} else {
		rec.accumulatedBounds = bounds
	}
	rec.haveBounds = true
}

func b3StartRecordingIntoBuffer(world *b3World, recording *Recording) {
	recording.buffer.size = 0
	if recording.buffer.data != nil {
		recording.buffer.data = recording.buffer.data[:0]
	}
	recording.recordStart = 0
	recording.haveBounds = false
	b3FreeRegistry(&recording.registry)
	recording.tags = nil
	recording.tagMap = nil

	var validationFlag uint8
	if b3ValidationEnabled {
		validationFlag = 1
	}

	hdr := b3RecHeader{
		magic:             b3RecMagic,
		versionMajor:      b3RecVersionMajor,
		versionMinor:      b3RecVersionMinor,
		pointerWidth:      8,
		bigEndian:         0,
		validationEnabled: validationFlag,
		lengthScale:       GetLengthUnitsPerMeter(),
	}

	world.recording = recording

	var snapBuf b3RecBuffer
	b3SerializeWorld(world, &snapBuf, recording)
	hdr.snapshotSize = uint64(snapBuf.size)

	packedHdr := b3PackRecHeader(hdr)
	b3RecBufAppend(&recording.buffer, packedHdr[:])
	b3RecBufAppend(&recording.buffer, snapBuf.data[:snapBuf.size])
	b3RecBufFree(&snapBuf)

	worldId := WorldId{Index1: world.worldId + 1, Generation: world.generation}
	stateHash := b3RecArgs_StateHash{world: worldId, hash: b3HashWorldState(world)}
	b3RecWrite_StateHash(recording, &stateHash)
}

func b3StopRecordingInternal(world *b3World) {
	if world.recording == nil {
		return
	}

	rec := world.recording
	world.recording = nil

	var rb b3RecArgs_RecordingBounds
	if rec.haveBounds {
		rb.bounds = rec.accumulatedBounds
	}
	b3RecWrite_RecordingBounds(rec, &rb)

	wid := WorldId{Index1: world.worldId + 1, Generation: world.generation}
	a := b3RecArgs_DestroyWorld{world: wid}
	b3RecWrite_DestroyWorld(rec, &a)

	registryOffset := rec.buffer.size
	b3RecWriteRegistry(rec)
	registryByteCount := rec.buffer.size - registryOffset

	// Backpatch registryOffset (offset 32) and registryByteCount (offset 40) into the 48-byte header.
	binary.LittleEndian.PutUint64(rec.buffer.data[32:40], uint64(registryOffset))
	binary.LittleEndian.PutUint64(rec.buffer.data[40:48], uint64(registryByteCount))
}

func SaveRecordingToFile(recording *Recording, path string) bool {
	if recording == nil || path == "" {
		return false
	}
	return os.WriteFile(path, recording.buffer.data[:recording.buffer.size], 0o644) == nil
}

func LoadRecordingFromFile(path string) *Recording {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) < b3RecHeaderSize {
		return nil
	}
	hdr := b3UnpackRecHeader(data[:b3RecHeaderSize])
	if hdr.magic != b3RecMagic {
		return nil
	}
	rec := CreateRecording(len(data))
	rec.buffer.data = data
	rec.buffer.size = len(data)
	return rec
}

// ---- Geometry serialization/deserialization for recording & replay ----

type b3BlobReader struct {
	data []byte
	pos  int
	ok   bool
}

func (r *b3BlobReader) readU8() uint8 {
	if !r.ok || r.pos+1 > len(r.data) {
		r.ok = false
		return 0
	}
	v := r.data[r.pos]
	r.pos++
	return v
}

func (r *b3BlobReader) readU16() uint16 {
	if !r.ok || r.pos+2 > len(r.data) {
		r.ok = false
		return 0
	}
	v := binary.LittleEndian.Uint16(r.data[r.pos : r.pos+2])
	r.pos += 2
	return v
}

func (r *b3BlobReader) readU32() uint32 {
	if !r.ok || r.pos+4 > len(r.data) {
		r.ok = false
		return 0
	}
	v := binary.LittleEndian.Uint32(r.data[r.pos : r.pos+4])
	r.pos += 4
	return v
}

func (r *b3BlobReader) readU64() uint64 {
	if !r.ok || r.pos+8 > len(r.data) {
		r.ok = false
		return 0
	}
	v := binary.LittleEndian.Uint64(r.data[r.pos : r.pos+8])
	r.pos += 8
	return v
}

func (r *b3BlobReader) readI32() int32   { return int32(r.readU32()) }
func (r *b3BlobReader) readF32() float32 { return math.Float32frombits(r.readU32()) }
func (r *b3BlobReader) readVec3() Vec3   { return Vec3{X: r.readF32(), Y: r.readF32(), Z: r.readF32()} }
func (r *b3BlobReader) readQuat() Quat {
	vx := r.readF32()
	vy := r.readF32()
	vz := r.readF32()
	s := r.readF32()
	return Quat{V: Vec3{X: vx, Y: vy, Z: vz}, S: s}
}
func (r *b3BlobReader) readTransform() Transform { return Transform{P: r.readVec3(), Q: r.readQuat()} }
func (r *b3BlobReader) readAABB() AABB           { return AABB{LowerBound: r.readVec3(), UpperBound: r.readVec3()} }
func (r *b3BlobReader) readMatrix3() Matrix3 {
	return Matrix3{CX: r.readVec3(), CY: r.readVec3(), CZ: r.readVec3()}
}
func (r *b3BlobReader) readMaterial() SurfaceMaterial {
	return SurfaceMaterial{
		Friction:          r.readF32(),
		Restitution:       r.readF32(),
		RollingResistance: r.readF32(),
		TangentVelocity:   r.readVec3(),
		UserMaterialId:    r.readU64(),
		CustomColor:       r.readU32(),
	}
}

func b3EncodeHullBlob(hull *HullData) []byte {
	var buf b3RecBuffer
	b3RecW_U64(&buf, hull.Version)
	b3RecW_U64(&buf, hull.Hash)
	b3RecW_AABB(&buf, hull.AABB)
	b3RecW_F32(&buf, hull.SurfaceArea)
	b3RecW_F32(&buf, hull.Volume)
	b3RecW_F32(&buf, hull.InnerRadius)
	b3RecW_VEC3(&buf, hull.Center)
	b3RecW_MATRIX3(&buf, hull.CentralInertia)
	b3RecW_I32(&buf, hull.VertexCount)
	b3RecW_I32(&buf, hull.EdgeCount)
	b3RecW_I32(&buf, hull.FaceCount)
	b3RecW_I32(&buf, hull.ByteCount)

	b3RecW_I32(&buf, int32(len(hull.Vertices)))
	for _, v := range hull.Vertices {
		b3RecW_U8(&buf, v.Edge)
	}
	b3RecW_I32(&buf, int32(len(hull.Points)))
	for _, p := range hull.Points {
		b3RecW_VEC3(&buf, p)
	}
	b3RecW_I32(&buf, int32(len(hull.Edges)))
	for _, e := range hull.Edges {
		b3RecW_U8(&buf, e.Next)
		b3RecW_U8(&buf, e.Twin)
		b3RecW_U8(&buf, e.Origin)
		b3RecW_U8(&buf, e.Face)
	}
	b3RecW_I32(&buf, int32(len(hull.Planes)))
	for _, pl := range hull.Planes {
		b3RecW_VEC3(&buf, pl.Normal)
		b3RecW_F32(&buf, pl.Offset)
	}
	b3RecW_I32(&buf, int32(len(hull.Faces)))
	for _, f := range hull.Faces {
		b3RecW_U8(&buf, f.Edge)
	}
	b3RecW_I32(&buf, int32(len(hull.SoaVertices)))
	for _, v := range hull.SoaVertices {
		b3RecW_F32(&buf, v)
	}
	b3RecW_I32(&buf, int32(len(hull.SoaNormals)))
	for _, v := range hull.SoaNormals {
		b3RecW_F32(&buf, v)
	}
	b3RecW_I32(&buf, int32(len(hull.EdgeCosines)))
	for _, v := range hull.EdgeCosines {
		b3RecW_F32(&buf, v)
	}
	return buf.data[:buf.size]
}

func b3DecodeHullBlob(data []byte) *HullData {
	r := b3BlobReader{data: data, ok: true}
	h := &HullData{
		Version:        r.readU64(),
		Hash:           r.readU64(),
		AABB:           r.readAABB(),
		SurfaceArea:    r.readF32(),
		Volume:         r.readF32(),
		InnerRadius:    r.readF32(),
		Center:         r.readVec3(),
		CentralInertia: r.readMatrix3(),
		VertexCount:    r.readI32(),
		EdgeCount:      r.readI32(),
		FaceCount:      r.readI32(),
		ByteCount:      r.readI32(),
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.Vertices = make([]HullVertex, n)
		for i := 0; i < n; i++ {
			h.Vertices[i].Edge = r.readU8()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.Points = make([]Vec3, n)
		for i := 0; i < n; i++ {
			h.Points[i] = r.readVec3()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.Edges = make([]HullHalfEdge, n)
		for i := 0; i < n; i++ {
			h.Edges[i] = HullHalfEdge{
				Next:   r.readU8(),
				Twin:   r.readU8(),
				Origin: r.readU8(),
				Face:   r.readU8(),
			}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.Planes = make([]Plane, n)
		for i := 0; i < n; i++ {
			h.Planes[i] = Plane{Normal: r.readVec3(), Offset: r.readF32()}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.Faces = make([]HullFace, n)
		for i := 0; i < n; i++ {
			h.Faces[i].Edge = r.readU8()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.SoaVertices = make([]float32, n)
		for i := 0; i < n; i++ {
			h.SoaVertices[i] = r.readF32()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.SoaNormals = make([]float32, n)
		for i := 0; i < n; i++ {
			h.SoaNormals[i] = r.readF32()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		h.EdgeCosines = make([]float32, n)
		for i := 0; i < n; i++ {
			h.EdgeCosines[i] = r.readF32()
		}
	}
	if !r.ok {
		return nil
	}
	return h
}

func b3EncodeMeshBlob(mesh *MeshData) []byte {
	var buf b3RecBuffer
	b3RecW_U64(&buf, mesh.Version)
	b3RecW_U64(&buf, mesh.Hash)
	b3RecW_I32(&buf, mesh.ByteCount)
	b3RecW_AABB(&buf, mesh.Bounds)
	b3RecW_F32(&buf, mesh.SurfaceArea)
	b3RecW_I32(&buf, mesh.TreeHeight)
	b3RecW_I32(&buf, mesh.DegenerateCount)
	b3RecW_I32(&buf, mesh.NodeCount)
	b3RecW_I32(&buf, mesh.VertexCount)
	b3RecW_I32(&buf, mesh.TriangleCount)
	b3RecW_I32(&buf, mesh.MaterialCount)

	b3RecW_I32(&buf, int32(len(mesh.Nodes)))
	for _, n := range mesh.Nodes {
		b3RecW_VEC3(&buf, n.LowerBound)
		b3RecW_U32(&buf, n.Data)
		b3RecW_VEC3(&buf, n.UpperBound)
		b3RecW_U32(&buf, n.TriangleOffset)
	}
	b3RecW_I32(&buf, int32(len(mesh.Vertices)))
	for _, v := range mesh.Vertices {
		b3RecW_VEC3(&buf, v)
	}
	b3RecW_I32(&buf, int32(len(mesh.Triangles)))
	for _, t := range mesh.Triangles {
		b3RecW_I32(&buf, t.Index1)
		b3RecW_I32(&buf, t.Index2)
		b3RecW_I32(&buf, t.Index3)
	}
	b3RecW_I32(&buf, int32(len(mesh.MaterialIndices)))
	b3RecBufAppend(&buf, mesh.MaterialIndices)
	b3RecW_I32(&buf, int32(len(mesh.Flags)))
	b3RecBufAppend(&buf, mesh.Flags)
	b3RecW_I32(&buf, int32(len(mesh.EdgeAngles)))
	for _, a := range mesh.EdgeAngles {
		b3RecW_U8(&buf, uint8(a))
	}
	b3RecW_I32(&buf, int32(len(mesh.VertexFlags)))
	b3RecBufAppend(&buf, mesh.VertexFlags)
	b3RecW_I32(&buf, int32(len(mesh.VertexRing)))
	b3RecBufAppend(&buf, mesh.VertexRing)
	b3RecW_I32(&buf, int32(len(mesh.VertexRingHdrs)))
	for _, h := range mesh.VertexRingHdrs {
		b3RecW_U32(&buf, h.Start)
		b3RecW_U16(&buf, h.Count)
		b3RecW_U16(&buf, h.Flags)
	}
	b3RecW_I32(&buf, int32(len(mesh.VertexRingData)))
	for _, d := range mesh.VertexRingData {
		b3RecW_U8(&buf, uint8(d))
	}
	return buf.data[:buf.size]
}

func b3DecodeMeshBlob(data []byte) *MeshData {
	r := b3BlobReader{data: data, ok: true}
	m := &MeshData{
		Version:         r.readU64(),
		Hash:            r.readU64(),
		ByteCount:       r.readI32(),
		Bounds:          r.readAABB(),
		SurfaceArea:     r.readF32(),
		TreeHeight:      r.readI32(),
		DegenerateCount: r.readI32(),
		NodeCount:       r.readI32(),
		VertexCount:     r.readI32(),
		TriangleCount:   r.readI32(),
		MaterialCount:   r.readI32(),
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		m.Nodes = make([]MeshNode, n)
		for i := 0; i < n; i++ {
			m.Nodes[i] = MeshNode{
				LowerBound:     r.readVec3(),
				Data:           r.readU32(),
				UpperBound:     r.readVec3(),
				TriangleOffset: r.readU32(),
			}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		m.Vertices = make([]Vec3, n)
		for i := 0; i < n; i++ {
			m.Vertices[i] = r.readVec3()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		m.Triangles = make([]MeshTriangle, n)
		for i := 0; i < n; i++ {
			m.Triangles[i] = MeshTriangle{Index1: r.readI32(), Index2: r.readI32(), Index3: r.readI32()}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		if r.pos+n > len(r.data) {
			return nil
		}
		m.MaterialIndices = append([]uint8(nil), r.data[r.pos:r.pos+n]...)
		r.pos += n
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		if r.pos+n > len(r.data) {
			return nil
		}
		m.Flags = append([]uint8(nil), r.data[r.pos:r.pos+n]...)
		r.pos += n
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		m.EdgeAngles = make([]int8, n)
		for i := 0; i < n; i++ {
			m.EdgeAngles[i] = int8(r.readU8())
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		if r.pos+n > len(r.data) {
			return nil
		}
		m.VertexFlags = append([]uint8(nil), r.data[r.pos:r.pos+n]...)
		r.pos += n
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		if r.pos+n > len(r.data) {
			return nil
		}
		m.VertexRing = append([]byte(nil), r.data[r.pos:r.pos+n]...)
		r.pos += n
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		m.VertexRingHdrs = make([]b3MeshVertexRing, n)
		for i := 0; i < n; i++ {
			m.VertexRingHdrs[i] = b3MeshVertexRing{Start: r.readU32(), Count: r.readU16(), Flags: r.readU16()}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		m.VertexRingData = make([]int8, n)
		for i := 0; i < n; i++ {
			m.VertexRingData[i] = int8(r.readU8())
		}
	}
	if !r.ok {
		return nil
	}
	return m
}

func b3EncodeHeightFieldBlob(hf *HeightFieldData) []byte {
	var buf b3RecBuffer
	b3RecW_U64(&buf, hf.Version)
	b3RecW_U64(&buf, hf.Hash)
	b3RecW_I32(&buf, int32(hf.ByteCount))
	b3RecW_AABB(&buf, hf.AABB)
	b3RecW_F32(&buf, hf.MinHeight)
	b3RecW_F32(&buf, hf.MaxHeight)
	b3RecW_F32(&buf, hf.HeightScale)
	b3RecW_VEC3(&buf, hf.Scale)
	b3RecW_I32(&buf, hf.ColumnCount)
	b3RecW_I32(&buf, hf.RowCount)
	b3RecW_U8(&buf, hf.Clockwise)

	b3RecW_I32(&buf, int32(len(hf.CompressedHeights)))
	for _, h := range hf.CompressedHeights {
		b3RecW_U16(&buf, h)
	}
	b3RecW_I32(&buf, int32(len(hf.MaterialIndices)))
	b3RecBufAppend(&buf, hf.MaterialIndices)
	b3RecW_I32(&buf, int32(len(hf.Flags)))
	b3RecBufAppend(&buf, hf.Flags)
	b3RecW_I32(&buf, int32(len(hf.VertexFlags)))
	for _, vf := range hf.VertexFlags {
		b3RecW_U64(&buf, vf)
	}
	return buf.data[:buf.size]
}

func b3DecodeHeightFieldBlob(data []byte) *HeightFieldData {
	r := b3BlobReader{data: data, ok: true}
	hf := &HeightFieldData{
		Version:     r.readU64(),
		Hash:        r.readU64(),
		ByteCount:   int(r.readI32()),
		AABB:        r.readAABB(),
		MinHeight:   r.readF32(),
		MaxHeight:   r.readF32(),
		HeightScale: r.readF32(),
		Scale:       r.readVec3(),
		ColumnCount: r.readI32(),
		RowCount:    r.readI32(),
		Clockwise:   r.readU8(),
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		hf.CompressedHeights = make([]uint16, n)
		for i := 0; i < n; i++ {
			hf.CompressedHeights[i] = r.readU16()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		if r.pos+n > len(r.data) {
			return nil
		}
		hf.MaterialIndices = append([]uint8(nil), r.data[r.pos:r.pos+n]...)
		r.pos += n
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		if r.pos+n > len(r.data) {
			return nil
		}
		hf.Flags = append([]uint8(nil), r.data[r.pos:r.pos+n]...)
		r.pos += n
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		hf.VertexFlags = make([]uint64, n)
		for i := 0; i < n; i++ {
			hf.VertexFlags[i] = r.readU64()
		}
	}
	if !r.ok {
		return nil
	}
	return hf
}

func b3EncodeCompoundBlob(c *CompoundData) []byte {
	var buf b3RecBuffer
	b3RecW_U64(&buf, c.Version)
	b3RecW_I32(&buf, int32(c.ByteCount))
	b3RecW_AABB(&buf, c.Bounds)
	b3RecW_I32(&buf, int32(c.TreeHeight))
	b3RecW_I32(&buf, int32(c.NodeCount))
	b3RecW_I32(&buf, int32(c.MaterialCount))
	b3RecW_I32(&buf, int32(c.CapsuleCount))
	b3RecW_I32(&buf, int32(c.HullCount))
	b3RecW_I32(&buf, int32(c.SharedHullCount))
	b3RecW_I32(&buf, int32(c.MeshCount))
	b3RecW_I32(&buf, int32(c.SharedMeshCount))
	b3RecW_I32(&buf, int32(c.SphereCount))

	b3RecW_I32(&buf, int32(len(c.Nodes)))
	for _, n := range c.Nodes {
		b3RecW_AABB(&buf, n.AABB)
		b3RecW_U32(&buf, n.FlagIndex)
		b3RecW_I32(&buf, n.Height)
	}
	b3RecW_I32(&buf, int32(len(c.Materials)))
	for _, m := range c.Materials {
		b3RecW_MATERIAL(&buf, m)
	}
	b3RecW_I32(&buf, int32(len(c.Capsules)))
	for _, capItem := range c.Capsules {
		b3RecW_CAPSULE(&buf, capItem.Capsule)
		b3RecW_U16(&buf, capItem.MaterialIndex)
	}
	b3RecW_I32(&buf, int32(len(c.SharedHulls)))
	hullIndex := make(map[*HullData]int32, len(c.SharedHulls))
	for i, sh := range c.SharedHulls {
		hullIndex[sh] = int32(i)
		hb := b3EncodeHullBlob(sh)
		b3RecW_I32(&buf, int32(len(hb)))
		b3RecBufAppend(&buf, hb)
	}
	b3RecW_I32(&buf, int32(len(c.Hulls)))
	for _, ch := range c.Hulls {
		idx, ok := hullIndex[ch.Hull]
		if !ok {
			idx = -1
		}
		b3RecW_I32(&buf, idx)
		if idx < 0 && ch.Hull != nil {
			hb := b3EncodeHullBlob(ch.Hull)
			b3RecW_I32(&buf, int32(len(hb)))
			b3RecBufAppend(&buf, hb)
		}
		b3RecW_TRANSFORM(&buf, ch.Transform)
		b3RecW_U16(&buf, ch.MaterialIndex)
	}
	b3RecW_I32(&buf, int32(len(c.SharedMeshes)))
	meshIndex := make(map[*MeshData]int32, len(c.SharedMeshes))
	for i, sm := range c.SharedMeshes {
		meshIndex[sm] = int32(i)
		mb := b3EncodeMeshBlob(sm)
		b3RecW_I32(&buf, int32(len(mb)))
		b3RecBufAppend(&buf, mb)
	}
	b3RecW_I32(&buf, int32(len(c.Meshes)))
	for _, cm := range c.Meshes {
		idx, ok := meshIndex[cm.MeshData]
		if !ok {
			idx = -1
		}
		b3RecW_I32(&buf, idx)
		if idx < 0 && cm.MeshData != nil {
			mb := b3EncodeMeshBlob(cm.MeshData)
			b3RecW_I32(&buf, int32(len(mb)))
			b3RecBufAppend(&buf, mb)
		}
		b3RecW_TRANSFORM(&buf, cm.Transform)
		b3RecW_VEC3(&buf, cm.Scale)
		b3RecW_I32(&buf, int32(len(cm.MaterialIndices)))
		for _, mi := range cm.MaterialIndices {
			b3RecW_U16(&buf, mi)
		}
	}
	b3RecW_I32(&buf, int32(len(c.Spheres)))
	for _, sp := range c.Spheres {
		b3RecW_SPHERE(&buf, sp.Sphere)
		b3RecW_U16(&buf, sp.MaterialIndex)
	}
	b3RecW_I32(&buf, int32(len(c.Serialized)))
	b3RecBufAppend(&buf, c.Serialized)
	return buf.data[:buf.size]
}

func b3DecodeCompoundBlob(data []byte) *CompoundData {
	r := b3BlobReader{data: data, ok: true}
	c := &CompoundData{
		Version:         r.readU64(),
		ByteCount:       int(r.readI32()),
		Bounds:          r.readAABB(),
		TreeHeight:      int(r.readI32()),
		NodeCount:       int(r.readI32()),
		MaterialCount:   int(r.readI32()),
		CapsuleCount:    int(r.readI32()),
		HullCount:       int(r.readI32()),
		SharedHullCount: int(r.readI32()),
		MeshCount:       int(r.readI32()),
		SharedMeshCount: int(r.readI32()),
		SphereCount:     int(r.readI32()),
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.Nodes = make([]TreeNode, n)
		for i := 0; i < n; i++ {
			c.Nodes[i] = TreeNode{AABB: r.readAABB(), FlagIndex: r.readU32(), Height: r.readI32()}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.Materials = make([]SurfaceMaterial, n)
		for i := 0; i < n; i++ {
			c.Materials[i] = r.readMaterial()
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.Capsules = make([]CompoundCapsule, n)
		for i := 0; i < n; i++ {
			c.Capsules[i] = CompoundCapsule{
				Capsule:       Capsule{Center1: r.readVec3(), Center2: r.readVec3(), Radius: r.readF32()},
				MaterialIndex: r.readU16(),
			}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.SharedHulls = make([]*HullData, n)
		for i := 0; i < n; i++ {
			sz := int(r.readI32())
			if !r.ok || sz < 0 || r.pos+sz > len(r.data) {
				return nil
			}
			c.SharedHulls[i] = b3DecodeHullBlob(r.data[r.pos : r.pos+sz])
			r.pos += sz
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.Hulls = make([]CompoundHull, n)
		for i := 0; i < n; i++ {
			idx := int(r.readI32())
			var h *HullData
			if idx >= 0 && idx < len(c.SharedHulls) {
				h = c.SharedHulls[idx]
			} else if idx < 0 {
				sz := int(r.readI32())
				if !r.ok || sz < 0 || r.pos+sz > len(r.data) {
					return nil
				}
				h = b3DecodeHullBlob(r.data[r.pos : r.pos+sz])
				r.pos += sz
			}
			c.Hulls[i] = CompoundHull{
				Hull:          h,
				Transform:     r.readTransform(),
				MaterialIndex: r.readU16(),
			}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.SharedMeshes = make([]*MeshData, n)
		for i := 0; i < n; i++ {
			sz := int(r.readI32())
			if !r.ok || sz < 0 || r.pos+sz > len(r.data) {
				return nil
			}
			c.SharedMeshes[i] = b3DecodeMeshBlob(r.data[r.pos : r.pos+sz])
			r.pos += sz
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.Meshes = make([]CompoundMesh, n)
		for i := 0; i < n; i++ {
			idx := int(r.readI32())
			var m *MeshData
			if idx >= 0 && idx < len(c.SharedMeshes) {
				m = c.SharedMeshes[idx]
			} else if idx < 0 {
				sz := int(r.readI32())
				if !r.ok || sz < 0 || r.pos+sz > len(r.data) {
					return nil
				}
				m = b3DecodeMeshBlob(r.data[r.pos : r.pos+sz])
				r.pos += sz
			}
			xf := r.readTransform()
			sc := r.readVec3()
			mc := int(r.readI32())
			var mis []uint16
			if mc > 0 && r.ok {
				mis = make([]uint16, mc)
				for j := 0; j < mc; j++ {
					mis[j] = r.readU16()
				}
			}
			c.Meshes[i] = CompoundMesh{
				MeshData:        m,
				Transform:       xf,
				Scale:           sc,
				MaterialIndices: mis,
			}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		c.Spheres = make([]CompoundSphere, n)
		for i := 0; i < n; i++ {
			c.Spheres[i] = CompoundSphere{
				Sphere:        Sphere{Center: r.readVec3(), Radius: r.readF32()},
				MaterialIndex: r.readU16(),
			}
		}
	}
	if n := int(r.readI32()); n > 0 && r.ok {
		if r.pos+n > len(r.data) {
			return nil
		}
		c.Serialized = append([]byte(nil), r.data[r.pos:r.pos+n]...)
		r.pos += n
	}
	if !r.ok {
		return nil
	}
	return c
}

// ---- Geometry interning helpers ----

func b3RecInternBlob(rec *Recording, kind b3GeometryKind, data []byte) uint32 {
	h := b3Hash64NonZero(data)
	return b3InternGeometry(&rec.registry, kind, h, data)
}

func b3RecInternHull(rec *Recording, hull *HullData) uint32 {
	return b3RecInternBlob(rec, b3GeometryHull, b3EncodeHullBlob(hull))
}

func b3RecInternMesh(rec *Recording, mesh *MeshData) uint32 {
	return b3RecInternBlob(rec, b3GeometryMesh, b3EncodeMeshBlob(mesh))
}

func b3RecInternHeightField(rec *Recording, hf *HeightFieldData) uint32 {
	return b3RecInternBlob(rec, b3GeometryHeightField, b3EncodeHeightFieldBlob(hf))
}

func b3RecInternCompound(rec *Recording, compound *CompoundData) uint32 {
	return b3RecInternBlob(rec, b3GeometryCompound, b3EncodeCompoundBlob(compound))
}

// ---- World state hash ----

func b3HashWorldState(world *b3World) uint64 {
	hash := b3SnapFNVInit
	prime := b3SnapFNVPrime

	mixF32 := func(f float32) {
		hash = (hash ^ uint64(math.Float32bits(f))) * prime
	}

	bodyCount := world.bodies.count()
	for i := 0; i < bodyCount; i++ {
		body := &world.bodies.data[i]
		if body.id != i {
			continue
		}

		sim := b3GetBodySim(world, body)

		hash = b3FnvMixPosition(hash, sim.transform.P)
		mixF32(sim.transform.Q.V.X)
		mixF32(sim.transform.Q.V.Y)
		mixF32(sim.transform.Q.V.Z)
		mixF32(sim.transform.Q.S)

		state := b3GetBodyState(world, body)
		if state != nil {
			mixF32(state.linearVelocity.X)
			mixF32(state.linearVelocity.Y)
			mixF32(state.linearVelocity.Z)
			mixF32(state.angularVelocity.X)
			mixF32(state.angularVelocity.Y)
			mixF32(state.angularVelocity.Z)
		}
	}

	return hash
}
