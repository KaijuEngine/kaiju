// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Snapshot image magic 'BNS3' and version.
const (
	b3SnapMagic               uint32 = 0x33534E42
	b3SnapVersion             uint32 = 12 // body motion lock removal
	b3SnapFlagValidation      uint32 = 0x1
	b3SnapFlagDoublePrecision uint32 = 0x2
	b3SnapHeaderSize          int    = 16
	b3SnapGoLayoutVersion     uint32 = 1
)

// Layout hash over key constants and format version so incompatible snapshot images are caught early.
func b3ComputeLayoutHash() uint32 {
	h := uint32(2166136261)
	mix := func(x uint32) {
		h ^= x
		h *= 16777619
	}
	mix(b3SnapGoLayoutVersion)
	mix(uint32(HullVersion & 0xFFFFFFFF))
	mix(uint32(HullVersion >> 32))
	mix(uint32(MeshVersion & 0xFFFFFFFF))
	mix(uint32(MeshVersion >> 32))
	mix(uint32(HeightFieldVersion & 0xFFFFFFFF))
	mix(uint32(HeightFieldVersion >> 32))
	mix(uint32(CompoundVersion & 0xFFFFFFFF))
	mix(uint32(CompoundVersion >> 32))
	mix(uint32(GraphColorCount))
	mix(uint32(BodyTypeCount))
	mix(uint32(MaxManifolds))
	mix(uint32(MaxManifoldPoints))
	return h
}

type b3SnapHeader struct {
	magic      uint32
	version    uint32
	layoutHash uint32
	flags      uint32
}

// Bounds-checked read cursor.
type b3SnapReader struct {
	data   []byte
	cursor int
	size   int
	ok     bool
}

func b3SnapRCheck(r *b3SnapReader, need int) {
	if need < 0 || int64(r.cursor)+int64(need) > int64(r.size) {
		r.ok = false
	}
}

func b3SnapR_Bytes(r *b3SnapReader, n int) []byte {
	b3SnapRCheck(r, n)
	if !r.ok || n == 0 {
		return nil
	}
	out := r.data[r.cursor : r.cursor+n]
	r.cursor += n
	return out
}

func b3SnapR_U8(r *b3SnapReader) uint8 {
	b3SnapRCheck(r, 1)
	if !r.ok {
		return 0
	}
	v := r.data[r.cursor]
	r.cursor++
	return v
}

func b3SnapR_U16(r *b3SnapReader) uint16 {
	b := b3SnapR_Bytes(r, 2)
	if !r.ok {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}

func b3SnapR_U32(r *b3SnapReader) uint32 {
	b := b3SnapR_Bytes(r, 4)
	if !r.ok {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func b3SnapR_U64(r *b3SnapReader) uint64 {
	b := b3SnapR_Bytes(r, 8)
	if !r.ok {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

func b3SnapR_I32(r *b3SnapReader) int {
	return int(int32(b3SnapR_U32(r)))
}

func b3SnapR_F32(r *b3SnapReader) float32 {
	return math.Float32frombits(b3SnapR_U32(r))
}

func b3SnapR_Bool(r *b3SnapReader) bool {
	return b3SnapR_U8(r) != 0
}

func b3SnapR_Vec2(r *b3SnapReader) Vec2 {
	return Vec2{X: b3SnapR_F32(r), Y: b3SnapR_F32(r)}
}

func b3SnapR_Vec3(r *b3SnapReader) Vec3 {
	return Vec3{X: b3SnapR_F32(r), Y: b3SnapR_F32(r), Z: b3SnapR_F32(r)}
}

func b3SnapR_Pos(r *b3SnapReader) Pos {
	return Pos{X: b3SnapR_F32(r), Y: b3SnapR_F32(r), Z: b3SnapR_F32(r)}
}

func b3SnapR_Quat(r *b3SnapReader) Quat {
	return Quat{V: b3SnapR_Vec3(r), S: b3SnapR_F32(r)}
}

func b3SnapR_Transform(r *b3SnapReader) Transform {
	return Transform{P: b3SnapR_Vec3(r), Q: b3SnapR_Quat(r)}
}

func b3SnapR_WorldTransform(r *b3SnapReader) WorldTransform {
	return WorldTransform{P: b3SnapR_Pos(r), Q: b3SnapR_Quat(r)}
}

func b3SnapR_Matrix3(r *b3SnapReader) Matrix3 {
	return Matrix3{CX: b3SnapR_Vec3(r), CY: b3SnapR_Vec3(r), CZ: b3SnapR_Vec3(r)}
}

func b3SnapR_AABB(r *b3SnapReader) AABB {
	return AABB{LowerBound: b3SnapR_Vec3(r), UpperBound: b3SnapR_Vec3(r)}
}

func b3SnapR_Softness(r *b3SnapReader) b3Softness {
	return b3Softness{
		biasRate:     b3SnapR_F32(r),
		massScale:    b3SnapR_F32(r),
		impulseScale: b3SnapR_F32(r),
	}
}

func b3SnapR_SurfaceMaterial(r *b3SnapReader) SurfaceMaterial {
	return SurfaceMaterial{
		Friction:          b3SnapR_F32(r),
		Restitution:       b3SnapR_F32(r),
		RollingResistance: b3SnapR_F32(r),
		TangentVelocity:   b3SnapR_Vec3(r),
		UserMaterialId:    b3SnapR_U64(r),
		CustomColor:       b3SnapR_U32(r),
		Padding:           b3SnapR_U32(r),
	}
}

func b3SnapR_Filter(r *b3SnapReader) Filter {
	return Filter{
		CategoryBits: b3SnapR_U64(r),
		MaskBits:     b3SnapR_U64(r),
		GroupIndex:   b3SnapR_I32(r),
	}
}

func b3SnapR_Sphere(r *b3SnapReader) Sphere {
	return Sphere{Center: b3SnapR_Vec3(r), Radius: b3SnapR_F32(r)}
}

func b3SnapR_Capsule(r *b3SnapReader) Capsule {
	return Capsule{Center1: b3SnapR_Vec3(r), Center2: b3SnapR_Vec3(r), Radius: b3SnapR_F32(r)}
}

func b3SnapW_U8(buf *b3RecBuffer, v uint8)     { b3RecW_U8(buf, v) }
func b3SnapW_U16(buf *b3RecBuffer, v uint16)   { b3RecW_U16(buf, v) }
func b3SnapW_U32(buf *b3RecBuffer, v uint32)   { b3RecW_U32(buf, v) }
func b3SnapW_U64(buf *b3RecBuffer, v uint64)   { b3RecW_U64(buf, v) }
func b3SnapW_I32(buf *b3RecBuffer, v int)      { b3RecW_I32(buf, int32(v)) }
func b3SnapW_F32(buf *b3RecBuffer, v float32)  { b3RecW_F32(buf, v) }
func b3SnapW_Bool(buf *b3RecBuffer, v bool)    { b3RecW_BOOL(buf, v) }
func b3SnapW_Bytes(buf *b3RecBuffer, b []byte) { b3RecBufAppend(buf, b) }

func b3SnapW_Vec2(buf *b3RecBuffer, v Vec2) {
	b3SnapW_F32(buf, v.X)
	b3SnapW_F32(buf, v.Y)
}

func b3SnapW_Vec3(buf *b3RecBuffer, v Vec3)                     { b3RecW_VEC3(buf, v) }
func b3SnapW_Pos(buf *b3RecBuffer, v Pos)                       { b3RecW_POSITION(buf, v) }
func b3SnapW_Quat(buf *b3RecBuffer, v Quat)                     { b3RecW_QUAT(buf, v) }
func b3SnapW_Transform(buf *b3RecBuffer, v Transform)           { b3RecW_TRANSFORM(buf, v) }
func b3SnapW_WorldTransform(buf *b3RecBuffer, v WorldTransform) { b3RecW_WORLDXF(buf, v) }
func b3SnapW_Matrix3(buf *b3RecBuffer, v Matrix3)               { b3RecW_MATRIX3(buf, v) }
func b3SnapW_AABB(buf *b3RecBuffer, v AABB)                     { b3RecW_AABB(buf, v) }

func b3SnapW_Softness(buf *b3RecBuffer, s b3Softness) {
	b3SnapW_F32(buf, s.biasRate)
	b3SnapW_F32(buf, s.massScale)
	b3SnapW_F32(buf, s.impulseScale)
}

func b3SnapW_SurfaceMaterial(buf *b3RecBuffer, m SurfaceMaterial) {
	b3SnapW_F32(buf, m.Friction)
	b3SnapW_F32(buf, m.Restitution)
	b3SnapW_F32(buf, m.RollingResistance)
	b3SnapW_Vec3(buf, m.TangentVelocity)
	b3SnapW_U64(buf, m.UserMaterialId)
	b3SnapW_U32(buf, m.CustomColor)
	b3SnapW_U32(buf, m.Padding)
}

func b3SnapW_Filter(buf *b3RecBuffer, f Filter) {
	b3SnapW_U64(buf, f.CategoryBits)
	b3SnapW_U64(buf, f.MaskBits)
	b3SnapW_I32(buf, f.GroupIndex)
}

func b3SnapW_Sphere(buf *b3RecBuffer, s Sphere)   { b3RecW_SPHERE(buf, s) }
func b3SnapW_Capsule(buf *b3RecBuffer, c Capsule) { b3RecW_CAPSULE(buf, c) }

// Bounds check before allocating from image.
func b3SnapCheckCount(r *b3SnapReader, count, memSize, minStreamBytes int) bool {
	if count < 0 || memSize < 0 || minStreamBytes < 0 {
		return false
	}
	if memSize > 0 && count > 0x7FFFFFFF/memSize {
		return false
	}
	remaining := int64(r.size) - int64(r.cursor)
	return int64(count)*int64(minStreamBytes) <= remaining
}

// ---- Primitive / container serializers ----

func b3SerIntArray(buf *b3RecBuffer, arr *b3Array[int]) {
	cnt := arr.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		b3SnapW_I32(buf, arr.data[i])
	}
}

func b3DesIntArray(r *b3SnapReader, arr *b3Array[int]) {
	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 4, 4) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		arr.resize(cnt)
		for i := 0; i < cnt; i++ {
			arr.data[i] = b3SnapR_I32(r)
		}
	} else if r.ok {
		arr.clear()
	}
}

func b3SerAABBArray(buf *b3RecBuffer, arr *b3Array[AABB]) {
	cnt := arr.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		b3SnapW_AABB(buf, arr.data[i])
	}
}

func b3DesAABBArray(r *b3SnapReader, arr *b3Array[AABB]) {
	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 24, 24) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		arr.resize(cnt)
		for i := 0; i < cnt; i++ {
			arr.data[i] = b3SnapR_AABB(r)
		}
	} else if r.ok {
		arr.clear()
	}
}

// Id pool: nextIndex + freeArray.
func b3SerIdPool(buf *b3RecBuffer, pool *b3IdPool) {
	b3SnapW_I32(buf, pool.nextIndex)
	b3SerIntArray(buf, &pool.freeArray)
}

func b3DesIdPool(r *b3SnapReader, pool *b3IdPool) {
	pool.nextIndex = b3SnapR_I32(r)
	b3DesIntArray(r, &pool.freeArray)
}

// BitSet: blockCount + raw words.
func b3SerBitSet(buf *b3RecBuffer, bs *b3BitSet) {
	b3SnapW_U32(buf, bs.blockCount)
	for i := uint32(0); i < bs.blockCount; i++ {
		b3SnapW_U64(buf, bs.bits[i])
	}
}

func b3DesBitSet(r *b3SnapReader, bs *b3BitSet) {
	blockCount := b3SnapR_U32(r)
	if r.ok && !b3SnapCheckCount(r, int(blockCount), 8, 8) {
		r.ok = false
	}
	b3DestroyBitSet(bs)
	if !r.ok {
		return
	}
	blockCapacity := blockCount
	if blockCapacity == 0 {
		blockCapacity = 1
	}
	bs.bits = make([]uint64, blockCapacity)
	bs.blockCapacity = blockCapacity
	bs.blockCount = blockCount
	for i := uint32(0); i < blockCount; i++ {
		bs.bits[i] = b3SnapR_U64(r)
	}
}

// HashSet: capacity + count + raw items (probe order depends on layout).
func b3SerHashSet(buf *b3RecBuffer, hs *b3HashSet) {
	b3SnapW_U32(buf, hs.capacity)
	b3SnapW_U32(buf, hs.count)
	for i := uint32(0); i < hs.capacity; i++ {
		b3SnapW_U64(buf, hs.items[i].key)
		b3SnapW_U32(buf, hs.items[i].hash)
	}
}

func b3DesHashSet(r *b3SnapReader, hs *b3HashSet) {
	capVal := b3SnapR_U32(r)
	cnt := b3SnapR_U32(r)
	valid := b3SnapCheckCount(r, int(capVal), 16, 12) &&
		(capVal&(capVal-1)) == 0 && cnt <= capVal
	if r.ok && !valid && (capVal != 0 || cnt != 0) {
		r.ok = false
	}
	b3DestroySet(hs)
	if !r.ok {
		return
	}
	if capVal > 0 {
		hs.items = make([]b3SetItem, capVal)
		hs.capacity = capVal
		hs.count = cnt
		for i := uint32(0); i < capVal; i++ {
			hs.items[i].key = b3SnapR_U64(r)
			hs.items[i].hash = b3SnapR_U32(r)
		}
	} else {
		hs.items = nil
		hs.capacity = 0
		hs.count = 0
	}
}

// DynamicTree: version, scalars, then nodes and parents to nodeEnd and proxies at capacity.
func b3SerTree(buf *b3RecBuffer, tree *DynamicTree) {
	b3SnapW_U64(buf, tree.Version)
	b3SnapW_I32(buf, int(tree.NodeEnd))
	b3SnapW_I32(buf, int(tree.PairFreeList))
	b3SnapW_I32(buf, int(tree.ProxyCount))
	b3SnapW_I32(buf, int(tree.ProxyCapacity))
	b3SnapW_I32(buf, int(tree.ProxyFreeList))
	if tree.DFSOrdered {
		b3SnapW_I32(buf, 1)
	} else {
		b3SnapW_I32(buf, 0)
	}
	for i := int32(0); i < tree.NodeEnd; i++ {
		n := tree.Nodes[i]
		b3SnapW_AABB(buf, n.AABB)
		b3SnapW_U32(buf, n.FlagIndex)
		b3SnapW_I32(buf, int(n.Height))
	}
	for i := int32(0); i < tree.NodeEnd; i++ {
		b3SnapW_I32(buf, int(tree.Parents[i]))
	}
	for i := int32(0); i < tree.ProxyCapacity; i++ {
		p := tree.Proxies[i]
		b3SnapW_U64(buf, p.UserData)
		b3SnapW_U64(buf, p.CategoryBits)
		b3SnapW_I32(buf, int(p.Node))
		b3SnapW_I32(buf, int(p.Next))
	}
}

func b3DesTree(r *b3SnapReader, tree *DynamicTree) {
	version := b3SnapR_U64(r)
	nodeEnd := b3SnapR_I32(r)
	pairFreeList := b3SnapR_I32(r)
	proxyCount := b3SnapR_I32(r)
	proxyCapacity := b3SnapR_I32(r)
	proxyFreeList := b3SnapR_I32(r)
	dfsOrdered := b3SnapR_I32(r) != 0

	if r.ok && !b3SnapCheckCount(r, nodeEnd, 36, 36) {
		r.ok = false
	}
	if r.ok && !b3SnapCheckCount(r, proxyCapacity, 24, 24) {
		r.ok = false
	}
	if r.ok && (nodeEnd < 2 || (nodeEnd&1) != 0 || proxyCapacity < 1) {
		r.ok = false
	}

	// Reset existing allocations including spare array and rebuild scratch.
	*tree = DynamicTree{}

	if !r.ok {
		return
	}

	tree.Version = version
	tree.NodeEnd = int32(nodeEnd)
	tree.NodeCapacity = int32(nodeEnd)
	tree.PairFreeList = int32(pairFreeList)
	tree.ProxyCount = int32(proxyCount)
	tree.ProxyCapacity = int32(proxyCapacity)
	tree.ProxyFreeList = int32(proxyFreeList)
	tree.DFSOrdered = dfsOrdered

	tree.Nodes = make([]TreeNode, nodeEnd)
	tree.Parents = make([]int32, nodeEnd)
	for i := 0; i < nodeEnd; i++ {
		tree.Nodes[i] = TreeNode{
			AABB:      b3SnapR_AABB(r),
			FlagIndex: b3SnapR_U32(r),
			Height:    int32(b3SnapR_I32(r)),
		}
	}
	for i := 0; i < nodeEnd; i++ {
		tree.Parents[i] = int32(b3SnapR_I32(r))
	}

	tree.Proxies = make([]TreeProxy, proxyCapacity)
	for i := 0; i < proxyCapacity; i++ {
		tree.Proxies[i] = TreeProxy{
			UserData:     b3SnapR_U64(r),
			CategoryBits: b3SnapR_U64(r),
			Node:         int32(b3SnapR_I32(r)),
			Next:         int32(b3SnapR_I32(r)),
		}
	}
}

// ---- BodySim, BodyState, JointSim, ContactSpec, IslandSim serializers ----

func b3SerBodySim(buf *b3RecBuffer, s *b3BodySim) {
	b3SnapW_WorldTransform(buf, s.transform)
	b3SnapW_Pos(buf, s.center)
	b3SnapW_U32(buf, s.flags)
	b3SnapW_F32(buf, s.minExtent)
	b3SnapW_Vec3(buf, s.maxExtent)
	b3SnapW_Quat(buf, s.rotation0)
	b3SnapW_Pos(buf, s.center0)
	b3SnapW_Vec3(buf, s.localCenter)
	b3SnapW_Vec3(buf, s.force)
	b3SnapW_Vec3(buf, s.torque)
	b3SnapW_F32(buf, s.invMass)
	b3SnapW_Matrix3(buf, s.inertia)
	b3SnapW_Matrix3(buf, s.invInertiaLocal)
	b3SnapW_Matrix3(buf, s.invInertiaWorld)
	b3SnapW_F32(buf, s.linearDamping)
	b3SnapW_F32(buf, s.angularDamping)
	b3SnapW_F32(buf, s.gravityScale)
	b3SnapW_I32(buf, s.bodyId)
}

func b3DesBodySim(r *b3SnapReader) b3BodySim {
	return b3BodySim{
		transform:       b3SnapR_WorldTransform(r),
		center:          b3SnapR_Pos(r),
		flags:           b3SnapR_U32(r),
		minExtent:       b3SnapR_F32(r),
		maxExtent:       b3SnapR_Vec3(r),
		rotation0:       b3SnapR_Quat(r),
		center0:         b3SnapR_Pos(r),
		localCenter:     b3SnapR_Vec3(r),
		force:           b3SnapR_Vec3(r),
		torque:          b3SnapR_Vec3(r),
		invMass:         b3SnapR_F32(r),
		inertia:         b3SnapR_Matrix3(r),
		invInertiaLocal: b3SnapR_Matrix3(r),
		invInertiaWorld: b3SnapR_Matrix3(r),
		linearDamping:   b3SnapR_F32(r),
		angularDamping:  b3SnapR_F32(r),
		gravityScale:    b3SnapR_F32(r),
		bodyId:          b3SnapR_I32(r),
	}
}

func b3SerBodyState(buf *b3RecBuffer, s *b3BodyState) {
	b3SnapW_Vec3(buf, s.linearVelocity)
	b3SnapW_Vec3(buf, s.angularVelocity)
	b3SnapW_Vec3(buf, s.deltaPosition)
	b3SnapW_U32(buf, s.flags)
	b3SnapW_Quat(buf, s.deltaRotation)
}

func b3DesBodyState(r *b3SnapReader) b3BodyState {
	return b3BodyState{
		linearVelocity:  b3SnapR_Vec3(r),
		angularVelocity: b3SnapR_Vec3(r),
		deltaPosition:   b3SnapR_Vec3(r),
		flags:           b3SnapR_U32(r),
		deltaRotation:   b3SnapR_Quat(r),
	}
}

func b3SerJointSim(buf *b3RecBuffer, j *b3JointSim) {
	b3SnapW_I32(buf, j.jointId)
	b3SnapW_I32(buf, j.bodyIdA)
	b3SnapW_I32(buf, j.bodyIdB)
	b3SnapW_I32(buf, int(j.jointType))
	b3SnapW_Transform(buf, j.localFrameA)
	b3SnapW_Transform(buf, j.localFrameB)
	b3SnapW_F32(buf, j.invMassA)
	b3SnapW_F32(buf, j.invMassB)
	b3SnapW_Matrix3(buf, j.invIA)
	b3SnapW_Matrix3(buf, j.invIB)
	b3SnapW_F32(buf, j.constraintHertz)
	b3SnapW_F32(buf, j.constraintDampingRatio)
	b3SnapW_Softness(buf, j.constraintSoftness)
	b3SnapW_F32(buf, j.forceThreshold)
	b3SnapW_F32(buf, j.torqueThreshold)
	b3SnapW_Bool(buf, j.fixedRotation)

	switch j.jointType {
	case DistanceJoint:
		d := &j.distanceJoint
		b3SnapW_F32(buf, d.length)
		b3SnapW_F32(buf, d.hertz)
		b3SnapW_F32(buf, d.dampingRatio)
		b3SnapW_F32(buf, d.lowerSpringForce)
		b3SnapW_F32(buf, d.upperSpringForce)
		b3SnapW_F32(buf, d.minLength)
		b3SnapW_F32(buf, d.maxLength)
		b3SnapW_F32(buf, d.maxMotorForce)
		b3SnapW_F32(buf, d.motorSpeed)
		b3SnapW_F32(buf, d.impulse)
		b3SnapW_F32(buf, d.lowerImpulse)
		b3SnapW_F32(buf, d.upperImpulse)
		b3SnapW_F32(buf, d.motorImpulse)
		b3SnapW_I32(buf, d.indexA)
		b3SnapW_I32(buf, d.indexB)
		b3SnapW_Vec3(buf, d.anchorA)
		b3SnapW_Vec3(buf, d.anchorB)
		b3SnapW_Vec3(buf, d.deltaCenter)
		b3SnapW_Softness(buf, d.distanceSoftness)
		b3SnapW_F32(buf, d.axialMass)
		b3SnapW_Bool(buf, d.enableSpring)
		b3SnapW_Bool(buf, d.enableLimit)
		b3SnapW_Bool(buf, d.enableMotor)
	case MotorJoint:
		m := &j.motorJoint
		b3SnapW_Vec3(buf, m.linearVelocity)
		b3SnapW_Vec3(buf, m.angularVelocity)
		b3SnapW_F32(buf, m.maxVelocityForce)
		b3SnapW_F32(buf, m.maxVelocityTorque)
		b3SnapW_F32(buf, m.linearHertz)
		b3SnapW_F32(buf, m.linearDampingRatio)
		b3SnapW_F32(buf, m.maxSpringForce)
		b3SnapW_F32(buf, m.angularHertz)
		b3SnapW_F32(buf, m.angularDampingRatio)
		b3SnapW_F32(buf, m.maxSpringTorque)
		b3SnapW_Vec3(buf, m.linearVelocityImpulse)
		b3SnapW_Vec3(buf, m.angularVelocityImpulse)
		b3SnapW_Vec3(buf, m.linearSpringImpulse)
		b3SnapW_Vec3(buf, m.angularSpringImpulse)
		b3SnapW_Softness(buf, m.linearSpring)
		b3SnapW_Softness(buf, m.angularSpring)
		b3SnapW_I32(buf, m.indexA)
		b3SnapW_I32(buf, m.indexB)
		b3SnapW_Transform(buf, m.frameA)
		b3SnapW_Transform(buf, m.frameB)
		b3SnapW_Vec3(buf, m.deltaCenter)
		b3SnapW_Matrix3(buf, m.angularMass)
	case MoverJoint:
		m := &j.moverJoint
		b3SnapW_Vec3(buf, m.linearVelocity)
		b3SnapW_F32(buf, m.maxForce)
		b3SnapW_Vec3(buf, m.axisX)
		b3SnapW_Vec3(buf, m.axisZ)
		b3SnapW_Vec2(buf, m.impulse)
		b3SnapW_I32(buf, m.indexA)
		b3SnapW_I32(buf, m.indexB)
		b3SnapW_F32(buf, m.linearMass)
	case MotionLockJoint:
		m := &j.motionLockJoint
		b3SnapW_Transform(buf, m.frameA)
		b3SnapW_Transform(buf, m.frameB)
		b3SnapW_Vec3(buf, m.separation)
		b3SnapW_Vec3(buf, m.linearImpulse)
		b3SnapW_Vec2(buf, m.angularImpulse)
		b3SnapW_Vec3(buf, m.perpAxisX)
		b3SnapW_Vec3(buf, m.perpAxisY)
		b3SnapW_I32(buf, m.indexA)
		b3SnapW_I32(buf, m.indexB)
		b3SnapW_Bool(buf, m.lockLinear[0])
		b3SnapW_Bool(buf, m.lockLinear[1])
		b3SnapW_Bool(buf, m.lockLinear[2])
		b3SnapW_Bool(buf, m.lockRotationXY)
		b3SnapW_Bool(buf, m.diagonal)
	case ParallelJoint:
		p := &j.parallelJoint
		b3SnapW_F32(buf, p.hertz)
		b3SnapW_F32(buf, p.dampingRatio)
		b3SnapW_F32(buf, p.maxTorque)
		b3SnapW_Vec2(buf, p.perpImpulse)
		b3SnapW_Vec3(buf, p.perpAxisX)
		b3SnapW_Vec3(buf, p.perpAxisY)
		b3SnapW_Quat(buf, p.quatA)
		b3SnapW_Quat(buf, p.quatB)
		b3SnapW_I32(buf, p.indexA)
		b3SnapW_I32(buf, p.indexB)
		b3SnapW_Softness(buf, p.softness)
	case PogoJoint:
		p := &j.pogoJoint
		b3SnapW_Vec3(buf, p.normal)
		b3SnapW_F32(buf, p.restLength)
		b3SnapW_F32(buf, p.hertz)
		b3SnapW_F32(buf, p.dampingRatio)
		b3SnapW_F32(buf, p.maxTensionForce)
		b3SnapW_F32(buf, p.maxCompressionForce)
		b3SnapW_F32(buf, p.impulse)
		b3SnapW_I32(buf, p.indexA)
		b3SnapW_I32(buf, p.indexB)
		b3SnapW_Transform(buf, p.frameA)
		b3SnapW_Transform(buf, p.frameB)
		b3SnapW_Vec3(buf, p.deltaCenter)
		b3SnapW_F32(buf, p.linearMass)
		b3SnapW_F32(buf, p.velocity)
	case PrismaticJoint:
		p := &j.prismaticJoint
		b3SnapW_Vec2(buf, p.perpImpulse)
		b3SnapW_Vec3(buf, p.angularImpulse)
		b3SnapW_F32(buf, p.springImpulse)
		b3SnapW_F32(buf, p.motorImpulse)
		b3SnapW_F32(buf, p.lowerImpulse)
		b3SnapW_F32(buf, p.upperImpulse)
		b3SnapW_F32(buf, p.hertz)
		b3SnapW_F32(buf, p.dampingRatio)
		b3SnapW_F32(buf, p.maxMotorForce)
		b3SnapW_F32(buf, p.motorSpeed)
		b3SnapW_F32(buf, p.targetTranslation)
		b3SnapW_F32(buf, p.lowerTranslation)
		b3SnapW_F32(buf, p.upperTranslation)
		b3SnapW_I32(buf, p.indexA)
		b3SnapW_I32(buf, p.indexB)
		b3SnapW_Transform(buf, p.frameA)
		b3SnapW_Transform(buf, p.frameB)
		b3SnapW_Vec3(buf, p.jointAxis)
		b3SnapW_Vec3(buf, p.perpAxisY)
		b3SnapW_Vec3(buf, p.perpAxisZ)
		b3SnapW_Vec3(buf, p.deltaCenter)
		b3SnapW_F32(buf, p.deltaAngle)
		b3SnapW_Matrix3(buf, p.rotationMass)
		b3SnapW_Softness(buf, p.springSoftness)
		b3SnapW_Bool(buf, p.enableSpring)
		b3SnapW_Bool(buf, p.enableLimit)
		b3SnapW_Bool(buf, p.enableMotor)
	case RevoluteJoint:
		rev := &j.revoluteJoint
		b3SnapW_Vec3(buf, rev.linearImpulse)
		b3SnapW_Vec2(buf, rev.perpImpulse)
		b3SnapW_F32(buf, rev.springImpulse)
		b3SnapW_F32(buf, rev.motorImpulse)
		b3SnapW_F32(buf, rev.lowerImpulse)
		b3SnapW_F32(buf, rev.upperImpulse)
		b3SnapW_F32(buf, rev.hertz)
		b3SnapW_F32(buf, rev.dampingRatio)
		b3SnapW_F32(buf, rev.maxMotorTorque)
		b3SnapW_F32(buf, rev.motorSpeed)
		b3SnapW_F32(buf, rev.targetAngle)
		b3SnapW_F32(buf, rev.lowerAngle)
		b3SnapW_F32(buf, rev.upperAngle)
		b3SnapW_I32(buf, rev.indexA)
		b3SnapW_I32(buf, rev.indexB)
		b3SnapW_Transform(buf, rev.frameA)
		b3SnapW_Transform(buf, rev.frameB)
		b3SnapW_Vec3(buf, rev.rotationAxisZ)
		b3SnapW_Vec3(buf, rev.perpAxisX)
		b3SnapW_Vec3(buf, rev.perpAxisY)
		b3SnapW_Vec3(buf, rev.deltaCenter)
		b3SnapW_F32(buf, rev.deltaAngle)
		b3SnapW_F32(buf, rev.axialMass)
		b3SnapW_Softness(buf, rev.springSoftness)
		b3SnapW_Bool(buf, rev.enableSpring)
		b3SnapW_Bool(buf, rev.enableMotor)
		b3SnapW_Bool(buf, rev.enableLimit)
	case SphericalJoint:
		s := &j.sphericalJoint
		b3SnapW_Vec3(buf, s.linearImpulse)
		b3SnapW_Vec3(buf, s.springImpulse)
		b3SnapW_Vec3(buf, s.motorImpulse)
		b3SnapW_F32(buf, s.lowerTwistImpulse)
		b3SnapW_F32(buf, s.upperTwistImpulse)
		b3SnapW_F32(buf, s.swingImpulse)
		b3SnapW_F32(buf, s.hertz)
		b3SnapW_F32(buf, s.dampingRatio)
		b3SnapW_F32(buf, s.maxMotorTorque)
		b3SnapW_Vec3(buf, s.motorVelocity)
		b3SnapW_F32(buf, s.lowerTwistAngle)
		b3SnapW_F32(buf, s.upperTwistAngle)
		b3SnapW_F32(buf, s.coneAngle)
		b3SnapW_Quat(buf, s.targetRotation)
		b3SnapW_I32(buf, s.indexA)
		b3SnapW_I32(buf, s.indexB)
		b3SnapW_Transform(buf, s.frameA)
		b3SnapW_Transform(buf, s.frameB)
		b3SnapW_Vec3(buf, s.deltaCenter)
		b3SnapW_Vec3(buf, s.swingAxis)
		b3SnapW_Vec3(buf, s.twistJacobian)
		b3SnapW_Matrix3(buf, s.rotationMass)
		b3SnapW_F32(buf, s.swingMass)
		b3SnapW_F32(buf, s.twistMass)
		b3SnapW_Softness(buf, s.springSoftness)
		b3SnapW_Bool(buf, s.enableSpring)
		b3SnapW_Bool(buf, s.enableMotor)
		b3SnapW_Bool(buf, s.enableConeLimit)
		b3SnapW_Bool(buf, s.enableTwistLimit)
	case TireJoint:
		t := &j.tireJoint
		b3SnapW_Vec3(buf, t.localNormal)
		b3SnapW_F32(buf, t.radius)
		b3SnapW_F32(buf, t.halfWidth)
		b3SnapW_F32(buf, t.maxLength)
		b3SnapW_F32(buf, t.restLength)
		b3SnapW_F32(buf, t.hertz)
		b3SnapW_F32(buf, t.dampingRatio)
		b3SnapW_F32(buf, t.bumpDampingRatio)
		b3SnapW_F32(buf, t.maxSuspensionForce)
		b3SnapW_F32(buf, t.stopHertz)
		b3SnapW_F32(buf, t.stopDampingRatio)
		b3SnapW_F32(buf, t.lateralFriction)
		b3SnapW_F32(buf, t.rollingFriction)
		b3SnapW_F32(buf, t.rollingResistance)
		b3SnapW_F32(buf, t.brakeForce)
		b3SnapW_F32(buf, t.forceHeight)
		b3SnapW_F32(buf, t.suspensionImpulse)
		b3SnapW_F32(buf, t.stopImpulse)
		b3SnapW_F32(buf, t.lateralImpulse)
		b3SnapW_F32(buf, t.rollingImpulse)
		b3SnapW_I32(buf, t.indexA)
		b3SnapW_I32(buf, t.indexB)
		b3SnapW_Vec3(buf, t.originA)
		b3SnapW_Vec3(buf, t.mountB)
		b3SnapW_Vec3(buf, t.axis)
		b3SnapW_Vec3(buf, t.deltaCenter)
		b3SnapW_Vec3(buf, t.normal)
		b3SnapW_Vec3(buf, t.lateralAxis)
		b3SnapW_Vec3(buf, t.rollingAxis)
		b3SnapW_Vec3(buf, t.anchorA)
		b3SnapW_Vec3(buf, t.anchorB)
		b3SnapW_Vec3(buf, t.frictionAnchorB)
		b3SnapW_F32(buf, t.normalMass)
		b3SnapW_F32(buf, t.lateralMass)
		b3SnapW_F32(buf, t.rollingMass)
		b3SnapW_F32(buf, t.cosine)
		b3SnapW_F32(buf, t.contactRadius)
		b3SnapW_Softness(buf, t.springSoftness)
		b3SnapW_Softness(buf, t.bumpSoftness)
		b3SnapW_Softness(buf, t.stopSoftness)
		b3SnapW_Bool(buf, t.saturated)
	case WeldJoint:
		w := &j.weldJoint
		b3SnapW_F32(buf, w.linearHertz)
		b3SnapW_F32(buf, w.linearDampingRatio)
		b3SnapW_F32(buf, w.angularHertz)
		b3SnapW_F32(buf, w.angularDampingRatio)
		b3SnapW_Softness(buf, w.linearSpring)
		b3SnapW_Softness(buf, w.angularSpring)
		b3SnapW_Vec3(buf, w.linearImpulse)
		b3SnapW_Vec3(buf, w.angularImpulse)
		b3SnapW_I32(buf, w.indexA)
		b3SnapW_I32(buf, w.indexB)
		b3SnapW_Transform(buf, w.frameA)
		b3SnapW_Transform(buf, w.frameB)
		b3SnapW_Vec3(buf, w.deltaCenter)
		b3SnapW_Matrix3(buf, w.angularMass)
	case WheelJoint:
		w := &j.wheelJoint
		b3SnapW_Vec2(buf, w.linearImpulse)
		b3SnapW_Vec2(buf, w.angularImpulse)
		b3SnapW_F32(buf, w.spinImpulse)
		b3SnapW_F32(buf, w.maxSpinTorque)
		b3SnapW_F32(buf, w.spinSpeed)
		b3SnapW_F32(buf, w.suspensionSpringImpulse)
		b3SnapW_F32(buf, w.lowerSuspensionImpulse)
		b3SnapW_F32(buf, w.upperSuspensionImpulse)
		b3SnapW_F32(buf, w.lowerSuspensionLimit)
		b3SnapW_F32(buf, w.upperSuspensionLimit)
		b3SnapW_F32(buf, w.suspensionHertz)
		b3SnapW_F32(buf, w.suspensionDampingRatio)
		b3SnapW_F32(buf, w.steeringSpringImpulse)
		b3SnapW_F32(buf, w.lowerSteeringImpulse)
		b3SnapW_F32(buf, w.upperSteeringImpulse)
		b3SnapW_F32(buf, w.lowerSteeringLimit)
		b3SnapW_F32(buf, w.upperSteeringLimit)
		b3SnapW_F32(buf, w.targetSteeringAngle)
		b3SnapW_F32(buf, w.maxSteeringTorque)
		b3SnapW_F32(buf, w.steeringHertz)
		b3SnapW_F32(buf, w.steeringDampingRatio)
		b3SnapW_I32(buf, w.indexA)
		b3SnapW_I32(buf, w.indexB)
		b3SnapW_Transform(buf, w.frameA)
		b3SnapW_Transform(buf, w.frameB)
		b3SnapW_Vec3(buf, w.deltaCenter)
		b3SnapW_F32(buf, w.spinMass)
		b3SnapW_F32(buf, w.suspensionMass)
		b3SnapW_F32(buf, w.steeringMass)
		b3SnapW_Softness(buf, w.suspensionSoftness)
		b3SnapW_Softness(buf, w.steeringSoftness)
		b3SnapW_Bool(buf, w.enableSpinMotor)
		b3SnapW_Bool(buf, w.enableSuspensionSpring)
		b3SnapW_Bool(buf, w.enableSuspensionLimit)
		b3SnapW_Bool(buf, w.enableSteering)
		b3SnapW_Bool(buf, w.enableSteeringLimit)
		b3SnapW_Bool(buf, w.enableSteeringMotor)
	case FilterJoint:
		// No extra payload.
	}
}

func b3DesJointSim(r *b3SnapReader) b3JointSim {
	var j b3JointSim
	j.jointId = b3SnapR_I32(r)
	j.bodyIdA = b3SnapR_I32(r)
	j.bodyIdB = b3SnapR_I32(r)
	j.jointType = JointType(b3SnapR_I32(r))
	j.localFrameA = b3SnapR_Transform(r)
	j.localFrameB = b3SnapR_Transform(r)
	j.invMassA = b3SnapR_F32(r)
	j.invMassB = b3SnapR_F32(r)
	j.invIA = b3SnapR_Matrix3(r)
	j.invIB = b3SnapR_Matrix3(r)
	j.constraintHertz = b3SnapR_F32(r)
	j.constraintDampingRatio = b3SnapR_F32(r)
	j.constraintSoftness = b3SnapR_Softness(r)
	j.forceThreshold = b3SnapR_F32(r)
	j.torqueThreshold = b3SnapR_F32(r)
	j.fixedRotation = b3SnapR_Bool(r)

	switch j.jointType {
	case DistanceJoint:
		d := &j.distanceJoint
		d.length = b3SnapR_F32(r)
		d.hertz = b3SnapR_F32(r)
		d.dampingRatio = b3SnapR_F32(r)
		d.lowerSpringForce = b3SnapR_F32(r)
		d.upperSpringForce = b3SnapR_F32(r)
		d.minLength = b3SnapR_F32(r)
		d.maxLength = b3SnapR_F32(r)
		d.maxMotorForce = b3SnapR_F32(r)
		d.motorSpeed = b3SnapR_F32(r)
		d.impulse = b3SnapR_F32(r)
		d.lowerImpulse = b3SnapR_F32(r)
		d.upperImpulse = b3SnapR_F32(r)
		d.motorImpulse = b3SnapR_F32(r)
		d.indexA = b3SnapR_I32(r)
		d.indexB = b3SnapR_I32(r)
		d.anchorA = b3SnapR_Vec3(r)
		d.anchorB = b3SnapR_Vec3(r)
		d.deltaCenter = b3SnapR_Vec3(r)
		d.distanceSoftness = b3SnapR_Softness(r)
		d.axialMass = b3SnapR_F32(r)
		d.enableSpring = b3SnapR_Bool(r)
		d.enableLimit = b3SnapR_Bool(r)
		d.enableMotor = b3SnapR_Bool(r)
	case MotorJoint:
		m := &j.motorJoint
		m.linearVelocity = b3SnapR_Vec3(r)
		m.angularVelocity = b3SnapR_Vec3(r)
		m.maxVelocityForce = b3SnapR_F32(r)
		m.maxVelocityTorque = b3SnapR_F32(r)
		m.linearHertz = b3SnapR_F32(r)
		m.linearDampingRatio = b3SnapR_F32(r)
		m.maxSpringForce = b3SnapR_F32(r)
		m.angularHertz = b3SnapR_F32(r)
		m.angularDampingRatio = b3SnapR_F32(r)
		m.maxSpringTorque = b3SnapR_F32(r)
		m.linearVelocityImpulse = b3SnapR_Vec3(r)
		m.angularVelocityImpulse = b3SnapR_Vec3(r)
		m.linearSpringImpulse = b3SnapR_Vec3(r)
		m.angularSpringImpulse = b3SnapR_Vec3(r)
		m.linearSpring = b3SnapR_Softness(r)
		m.angularSpring = b3SnapR_Softness(r)
		m.indexA = b3SnapR_I32(r)
		m.indexB = b3SnapR_I32(r)
		m.frameA = b3SnapR_Transform(r)
		m.frameB = b3SnapR_Transform(r)
		m.deltaCenter = b3SnapR_Vec3(r)
		m.angularMass = b3SnapR_Matrix3(r)
	case MoverJoint:
		m := &j.moverJoint
		m.linearVelocity = b3SnapR_Vec3(r)
		m.maxForce = b3SnapR_F32(r)
		m.axisX = b3SnapR_Vec3(r)
		m.axisZ = b3SnapR_Vec3(r)
		m.impulse = b3SnapR_Vec2(r)
		m.indexA = b3SnapR_I32(r)
		m.indexB = b3SnapR_I32(r)
		m.linearMass = b3SnapR_F32(r)
	case MotionLockJoint:
		m := &j.motionLockJoint
		m.frameA = b3SnapR_Transform(r)
		m.frameB = b3SnapR_Transform(r)
		m.separation = b3SnapR_Vec3(r)
		m.linearImpulse = b3SnapR_Vec3(r)
		m.angularImpulse = b3SnapR_Vec2(r)
		m.perpAxisX = b3SnapR_Vec3(r)
		m.perpAxisY = b3SnapR_Vec3(r)
		m.indexA = b3SnapR_I32(r)
		m.indexB = b3SnapR_I32(r)
		m.lockLinear[0] = b3SnapR_Bool(r)
		m.lockLinear[1] = b3SnapR_Bool(r)
		m.lockLinear[2] = b3SnapR_Bool(r)
		m.lockRotationXY = b3SnapR_Bool(r)
		m.diagonal = b3SnapR_Bool(r)
	case ParallelJoint:
		p := &j.parallelJoint
		p.hertz = b3SnapR_F32(r)
		p.dampingRatio = b3SnapR_F32(r)
		p.maxTorque = b3SnapR_F32(r)
		p.perpImpulse = b3SnapR_Vec2(r)
		p.perpAxisX = b3SnapR_Vec3(r)
		p.perpAxisY = b3SnapR_Vec3(r)
		p.quatA = b3SnapR_Quat(r)
		p.quatB = b3SnapR_Quat(r)
		p.indexA = b3SnapR_I32(r)
		p.indexB = b3SnapR_I32(r)
		p.softness = b3SnapR_Softness(r)
	case PogoJoint:
		p := &j.pogoJoint
		p.normal = b3SnapR_Vec3(r)
		p.restLength = b3SnapR_F32(r)
		p.hertz = b3SnapR_F32(r)
		p.dampingRatio = b3SnapR_F32(r)
		p.maxTensionForce = b3SnapR_F32(r)
		p.maxCompressionForce = b3SnapR_F32(r)
		p.impulse = b3SnapR_F32(r)
		p.indexA = b3SnapR_I32(r)
		p.indexB = b3SnapR_I32(r)
		p.frameA = b3SnapR_Transform(r)
		p.frameB = b3SnapR_Transform(r)
		p.deltaCenter = b3SnapR_Vec3(r)
		p.linearMass = b3SnapR_F32(r)
		p.velocity = b3SnapR_F32(r)
	case PrismaticJoint:
		p := &j.prismaticJoint
		p.perpImpulse = b3SnapR_Vec2(r)
		p.angularImpulse = b3SnapR_Vec3(r)
		p.springImpulse = b3SnapR_F32(r)
		p.motorImpulse = b3SnapR_F32(r)
		p.lowerImpulse = b3SnapR_F32(r)
		p.upperImpulse = b3SnapR_F32(r)
		p.hertz = b3SnapR_F32(r)
		p.dampingRatio = b3SnapR_F32(r)
		p.maxMotorForce = b3SnapR_F32(r)
		p.motorSpeed = b3SnapR_F32(r)
		p.targetTranslation = b3SnapR_F32(r)
		p.lowerTranslation = b3SnapR_F32(r)
		p.upperTranslation = b3SnapR_F32(r)
		p.indexA = b3SnapR_I32(r)
		p.indexB = b3SnapR_I32(r)
		p.frameA = b3SnapR_Transform(r)
		p.frameB = b3SnapR_Transform(r)
		p.jointAxis = b3SnapR_Vec3(r)
		p.perpAxisY = b3SnapR_Vec3(r)
		p.perpAxisZ = b3SnapR_Vec3(r)
		p.deltaCenter = b3SnapR_Vec3(r)
		p.deltaAngle = b3SnapR_F32(r)
		p.rotationMass = b3SnapR_Matrix3(r)
		p.springSoftness = b3SnapR_Softness(r)
		p.enableSpring = b3SnapR_Bool(r)
		p.enableLimit = b3SnapR_Bool(r)
		p.enableMotor = b3SnapR_Bool(r)
	case RevoluteJoint:
		rev := &j.revoluteJoint
		rev.linearImpulse = b3SnapR_Vec3(r)
		rev.perpImpulse = b3SnapR_Vec2(r)
		rev.springImpulse = b3SnapR_F32(r)
		rev.motorImpulse = b3SnapR_F32(r)
		rev.lowerImpulse = b3SnapR_F32(r)
		rev.upperImpulse = b3SnapR_F32(r)
		rev.hertz = b3SnapR_F32(r)
		rev.dampingRatio = b3SnapR_F32(r)
		rev.maxMotorTorque = b3SnapR_F32(r)
		rev.motorSpeed = b3SnapR_F32(r)
		rev.targetAngle = b3SnapR_F32(r)
		rev.lowerAngle = b3SnapR_F32(r)
		rev.upperAngle = b3SnapR_F32(r)
		rev.indexA = b3SnapR_I32(r)
		rev.indexB = b3SnapR_I32(r)
		rev.frameA = b3SnapR_Transform(r)
		rev.frameB = b3SnapR_Transform(r)
		rev.rotationAxisZ = b3SnapR_Vec3(r)
		rev.perpAxisX = b3SnapR_Vec3(r)
		rev.perpAxisY = b3SnapR_Vec3(r)
		rev.deltaCenter = b3SnapR_Vec3(r)
		rev.deltaAngle = b3SnapR_F32(r)
		rev.axialMass = b3SnapR_F32(r)
		rev.springSoftness = b3SnapR_Softness(r)
		rev.enableSpring = b3SnapR_Bool(r)
		rev.enableMotor = b3SnapR_Bool(r)
		rev.enableLimit = b3SnapR_Bool(r)
	case SphericalJoint:
		s := &j.sphericalJoint
		s.linearImpulse = b3SnapR_Vec3(r)
		s.springImpulse = b3SnapR_Vec3(r)
		s.motorImpulse = b3SnapR_Vec3(r)
		s.lowerTwistImpulse = b3SnapR_F32(r)
		s.upperTwistImpulse = b3SnapR_F32(r)
		s.swingImpulse = b3SnapR_F32(r)
		s.hertz = b3SnapR_F32(r)
		s.dampingRatio = b3SnapR_F32(r)
		s.maxMotorTorque = b3SnapR_F32(r)
		s.motorVelocity = b3SnapR_Vec3(r)
		s.lowerTwistAngle = b3SnapR_F32(r)
		s.upperTwistAngle = b3SnapR_F32(r)
		s.coneAngle = b3SnapR_F32(r)
		s.targetRotation = b3SnapR_Quat(r)
		s.indexA = b3SnapR_I32(r)
		s.indexB = b3SnapR_I32(r)
		s.frameA = b3SnapR_Transform(r)
		s.frameB = b3SnapR_Transform(r)
		s.deltaCenter = b3SnapR_Vec3(r)
		s.swingAxis = b3SnapR_Vec3(r)
		s.twistJacobian = b3SnapR_Vec3(r)
		s.rotationMass = b3SnapR_Matrix3(r)
		s.swingMass = b3SnapR_F32(r)
		s.twistMass = b3SnapR_F32(r)
		s.springSoftness = b3SnapR_Softness(r)
		s.enableSpring = b3SnapR_Bool(r)
		s.enableMotor = b3SnapR_Bool(r)
		s.enableConeLimit = b3SnapR_Bool(r)
		s.enableTwistLimit = b3SnapR_Bool(r)
	case TireJoint:
		t := &j.tireJoint
		t.localNormal = b3SnapR_Vec3(r)
		t.radius = b3SnapR_F32(r)
		t.halfWidth = b3SnapR_F32(r)
		t.maxLength = b3SnapR_F32(r)
		t.restLength = b3SnapR_F32(r)
		t.hertz = b3SnapR_F32(r)
		t.dampingRatio = b3SnapR_F32(r)
		t.bumpDampingRatio = b3SnapR_F32(r)
		t.maxSuspensionForce = b3SnapR_F32(r)
		t.stopHertz = b3SnapR_F32(r)
		t.stopDampingRatio = b3SnapR_F32(r)
		t.lateralFriction = b3SnapR_F32(r)
		t.rollingFriction = b3SnapR_F32(r)
		t.rollingResistance = b3SnapR_F32(r)
		t.brakeForce = b3SnapR_F32(r)
		t.forceHeight = b3SnapR_F32(r)
		t.suspensionImpulse = b3SnapR_F32(r)
		t.stopImpulse = b3SnapR_F32(r)
		t.lateralImpulse = b3SnapR_F32(r)
		t.rollingImpulse = b3SnapR_F32(r)
		t.indexA = b3SnapR_I32(r)
		t.indexB = b3SnapR_I32(r)
		t.originA = b3SnapR_Vec3(r)
		t.mountB = b3SnapR_Vec3(r)
		t.axis = b3SnapR_Vec3(r)
		t.deltaCenter = b3SnapR_Vec3(r)
		t.normal = b3SnapR_Vec3(r)
		t.lateralAxis = b3SnapR_Vec3(r)
		t.rollingAxis = b3SnapR_Vec3(r)
		t.anchorA = b3SnapR_Vec3(r)
		t.anchorB = b3SnapR_Vec3(r)
		t.frictionAnchorB = b3SnapR_Vec3(r)
		t.normalMass = b3SnapR_F32(r)
		t.lateralMass = b3SnapR_F32(r)
		t.rollingMass = b3SnapR_F32(r)
		t.cosine = b3SnapR_F32(r)
		t.contactRadius = b3SnapR_F32(r)
		t.springSoftness = b3SnapR_Softness(r)
		t.bumpSoftness = b3SnapR_Softness(r)
		t.stopSoftness = b3SnapR_Softness(r)
		t.saturated = b3SnapR_Bool(r)
	case WeldJoint:
		w := &j.weldJoint
		w.linearHertz = b3SnapR_F32(r)
		w.linearDampingRatio = b3SnapR_F32(r)
		w.angularHertz = b3SnapR_F32(r)
		w.angularDampingRatio = b3SnapR_F32(r)
		w.linearSpring = b3SnapR_Softness(r)
		w.angularSpring = b3SnapR_Softness(r)
		w.linearImpulse = b3SnapR_Vec3(r)
		w.angularImpulse = b3SnapR_Vec3(r)
		w.indexA = b3SnapR_I32(r)
		w.indexB = b3SnapR_I32(r)
		w.frameA = b3SnapR_Transform(r)
		w.frameB = b3SnapR_Transform(r)
		w.deltaCenter = b3SnapR_Vec3(r)
		w.angularMass = b3SnapR_Matrix3(r)
	case WheelJoint:
		w := &j.wheelJoint
		w.linearImpulse = b3SnapR_Vec2(r)
		w.angularImpulse = b3SnapR_Vec2(r)
		w.spinImpulse = b3SnapR_F32(r)
		w.maxSpinTorque = b3SnapR_F32(r)
		w.spinSpeed = b3SnapR_F32(r)
		w.suspensionSpringImpulse = b3SnapR_F32(r)
		w.lowerSuspensionImpulse = b3SnapR_F32(r)
		w.upperSuspensionImpulse = b3SnapR_F32(r)
		w.lowerSuspensionLimit = b3SnapR_F32(r)
		w.upperSuspensionLimit = b3SnapR_F32(r)
		w.suspensionHertz = b3SnapR_F32(r)
		w.suspensionDampingRatio = b3SnapR_F32(r)
		w.steeringSpringImpulse = b3SnapR_F32(r)
		w.lowerSteeringImpulse = b3SnapR_F32(r)
		w.upperSteeringImpulse = b3SnapR_F32(r)
		w.lowerSteeringLimit = b3SnapR_F32(r)
		w.upperSteeringLimit = b3SnapR_F32(r)
		w.targetSteeringAngle = b3SnapR_F32(r)
		w.maxSteeringTorque = b3SnapR_F32(r)
		w.steeringHertz = b3SnapR_F32(r)
		w.steeringDampingRatio = b3SnapR_F32(r)
		w.indexA = b3SnapR_I32(r)
		w.indexB = b3SnapR_I32(r)
		w.frameA = b3SnapR_Transform(r)
		w.frameB = b3SnapR_Transform(r)
		w.deltaCenter = b3SnapR_Vec3(r)
		w.spinMass = b3SnapR_F32(r)
		w.suspensionMass = b3SnapR_F32(r)
		w.steeringMass = b3SnapR_F32(r)
		w.suspensionSoftness = b3SnapR_Softness(r)
		w.steeringSoftness = b3SnapR_Softness(r)
		w.enableSpinMotor = b3SnapR_Bool(r)
		w.enableSuspensionSpring = b3SnapR_Bool(r)
		w.enableSuspensionLimit = b3SnapR_Bool(r)
		w.enableSteering = b3SnapR_Bool(r)
		w.enableSteeringLimit = b3SnapR_Bool(r)
		w.enableSteeringMotor = b3SnapR_Bool(r)
	case FilterJoint:
		// No extra payload.
	}
	return j
}

func b3SerJointSimArray(buf *b3RecBuffer, arr *b3Array[b3JointSim]) {
	cnt := arr.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		b3SerJointSim(buf, &arr.data[i])
	}
}

func b3DesJointSimArray(r *b3SnapReader, arr *b3Array[b3JointSim]) {
	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 128, 128) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		arr.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			arr.data[i] = b3DesJointSim(r)
		}
	} else if r.ok {
		arr.clear()
	}
}

// Solver set: setIndex + 5 arrays.
func b3SerSolverSet(buf *b3RecBuffer, set *b3SolverSet) {
	b3SnapW_I32(buf, set.setIndex)

	cnt := set.bodySims.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		b3SerBodySim(buf, &set.bodySims.data[i])
	}

	cnt = set.bodyStates.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		b3SerBodyState(buf, &set.bodyStates.data[i])
	}

	b3SerJointSimArray(buf, &set.jointSims)
	b3SerIntArray(buf, &set.contactIndices)

	cnt = set.islandSims.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		b3SnapW_I32(buf, set.islandSims.data[i].islandId)
	}
}

func b3DesSolverSet(r *b3SnapReader, set *b3SolverSet) {
	set.setIndex = b3SnapR_I32(r)

	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 256, 200) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		set.bodySims.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			set.bodySims.data[i] = b3DesBodySim(r)
		}
	} else if r.ok {
		set.bodySims.clear()
	}

	cnt = b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 56, 56) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		set.bodyStates.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			set.bodyStates.data[i] = b3DesBodyState(r)
		}
	} else if r.ok {
		set.bodyStates.clear()
	}

	b3DesJointSimArray(r, &set.jointSims)
	b3DesIntArray(r, &set.contactIndices)

	cnt = b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 4, 4) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		set.islandSims.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			set.islandSims.data[i].islandId = b3SnapR_I32(r)
		}
	} else if r.ok {
		set.islandSims.clear()
	}
}

func b3SerNames(buf *b3RecBuffer, cache *b3NameCache) {
	count := len(cache.entries)
	b3SnapW_I32(buf, count)
	for i := 0; i < count; i++ {
		entry := &cache.entries[i]
		b3SnapW_U32(buf, entry.hash)
		b3SnapW_I32(buf, len(entry.name))
		b3RecBufAppend(buf, []byte(entry.name))
	}
}

func b3DesNames(r *b3SnapReader, cache *b3NameCache) {
	count := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, count, 16, 8) {
		r.ok = false
	}
	if !r.ok {
		return
	}
	*cache = b3CreateNameCache()
	for i := 0; i < count; i++ {
		hash := b3SnapR_U32(r)
		length := b3SnapR_I32(r)
		if !r.ok || length < 0 || length > r.size-r.cursor {
			r.ok = false
			return
		}
		nameBytes := b3SnapR_Bytes(r, length)
		b3LoadName(cache, hash, string(nameBytes))
	}
}

// Graph color: bodySet (non-overflow only) + jointSims + convexContacts + contacts.
func b3SerGraphColor(buf *b3RecBuffer, color *b3GraphColor, isOverflow bool) {
	if !isOverflow {
		b3SerBitSet(buf, &color.bodySet)
	}
	b3SerJointSimArray(buf, &color.jointSims)
	b3SerIntArray(buf, &color.convexContacts)

	cnt := color.contacts.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		spec := color.contacts.data[i]
		b3SnapW_I32(buf, spec.contactId)
		b3SnapW_I32(buf, spec.manifoldStart)
		b3SnapW_U16(buf, spec.manifoldCount)
	}
	// wideConstraints / manifoldConstraints / contactConstraints are transient, not serialized.
}

func b3DesGraphColor(r *b3SnapReader, color *b3GraphColor, isOverflow bool) {
	if !isOverflow {
		b3DesBitSet(r, &color.bodySet)
	}
	b3DesJointSimArray(r, &color.jointSims)
	b3DesIntArray(r, &color.convexContacts)

	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 10, 10) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		color.contacts.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			color.contacts.data[i] = b3ContactSpec{
				contactId:     b3SnapR_I32(r),
				manifoldStart: b3SnapR_I32(r),
				manifoldCount: b3SnapR_U16(r),
			}
		}
	} else if r.ok {
		color.contacts.clear()
	}

	// Clear transient solver scratch.
	color.wideConstraints = nil
	color.wideConstraintCount = 0
	color.wideMeshConstraints = nil
	color.wideMeshManifolds = nil
	color.wideMeshManifoldStarts = nil
	color.wideMeshConstraintCount = 0
	color.manifoldConstraints = nil
	color.contactConstraints = nil
}

// World simulation scalars (never host/callback/worker state).
func b3SerWorldConfig(buf *b3RecBuffer, world *b3World) {
	b3SnapW_Vec3(buf, world.gravity)
	b3SnapW_F32(buf, world.hitEventThreshold)
	b3SnapW_F32(buf, world.restitutionThreshold)
	b3SnapW_I32(buf, world.restitutionIterations)
	b3SnapW_F32(buf, world.maxLinearSpeed)
	b3SnapW_F32(buf, world.isotropicInertiaTolerance)
	b3SnapW_F32(buf, world.contactSpeed)
	b3SnapW_F32(buf, world.contactHertz)
	b3SnapW_F32(buf, world.contactDampingRatio)
	b3SnapW_F32(buf, world.contactRecycleDistance)
	b3SnapW_U64(buf, world.stepIndex)
	b3SnapW_I32(buf, world.splitIslandId)
	b3SnapW_F32(buf, world.invH)
	b3SnapW_F32(buf, world.invDt)
	b3SnapW_I32(buf, world.endEventArrayIndex)
	b3SnapW_I32(buf, world.compoundShapeCount)
	b3SnapW_I32(buf, world.maxCapacity.StaticShapeCount)
	b3SnapW_I32(buf, world.maxCapacity.DynamicShapeCount)
	b3SnapW_I32(buf, world.maxCapacity.StaticBodyCount)
	b3SnapW_I32(buf, world.maxCapacity.DynamicBodyCount)
	b3SnapW_I32(buf, world.maxCapacity.ContactCount)

	var flags uint8
	if world.enableSleep {
		flags |= 0x01
	}
	if world.enableWarmStarting {
		flags |= 0x02
	}
	if world.enableContinuous {
		flags |= 0x04
	}
	if world.enableSpeculative {
		flags |= 0x08
	}
	if world.enableRestitutionPropagation {
		flags |= 0x10
	}
	b3SnapW_U8(buf, flags)
}

func b3DesWorldConfig(r *b3SnapReader, world *b3World) {
	world.gravity = b3SnapR_Vec3(r)
	world.hitEventThreshold = b3SnapR_F32(r)
	world.restitutionThreshold = b3SnapR_F32(r)
	world.restitutionIterations = b3SnapR_I32(r)
	world.maxLinearSpeed = b3SnapR_F32(r)
	world.isotropicInertiaTolerance = b3SnapR_F32(r)
	world.contactSpeed = b3SnapR_F32(r)
	world.contactHertz = b3SnapR_F32(r)
	world.contactDampingRatio = b3SnapR_F32(r)
	world.contactRecycleDistance = b3SnapR_F32(r)
	world.stepIndex = b3SnapR_U64(r)
	world.splitIslandId = b3SnapR_I32(r)
	world.invH = b3SnapR_F32(r)
	world.invDt = b3SnapR_F32(r)
	world.endEventArrayIndex = b3SnapR_I32(r)
	world.compoundShapeCount = b3SnapR_I32(r)
	world.maxCapacity = Capacity{
		StaticShapeCount:  b3SnapR_I32(r),
		DynamicShapeCount: b3SnapR_I32(r),
		StaticBodyCount:   b3SnapR_I32(r),
		DynamicBodyCount:  b3SnapR_I32(r),
		ContactCount:      b3SnapR_I32(r),
	}
	flags := b3SnapR_U8(r)
	world.enableSleep = (flags & 0x01) != 0
	world.enableWarmStarting = (flags & 0x02) != 0
	world.enableContinuous = (flags & 0x04) != 0
	world.enableSpeculative = (flags & 0x08) != 0
	world.enableRestitutionPropagation = (flags & 0x10) != 0
}

func b3SerBody(buf *b3RecBuffer, b *b3Body) {
	b3SnapW_I32(buf, b.setIndex)
	b3SnapW_I32(buf, b.localIndex)
	b3SnapW_I32(buf, b.headContactKey)
	b3SnapW_I32(buf, b.contactCount)
	b3SnapW_I32(buf, b.headShapeId)
	b3SnapW_I32(buf, b.shapeCount)
	b3SnapW_I32(buf, b.headChainId)
	b3SnapW_I32(buf, b.headJointKey)
	b3SnapW_I32(buf, b.jointCount)
	b3SnapW_I32(buf, b.islandId)
	b3SnapW_I32(buf, b.islandIndex)
	b3SnapW_F32(buf, b.sleepThreshold)
	b3SnapW_F32(buf, b.sleepTime)
	b3SnapW_F32(buf, b.sleepVelocity)
	b3SnapW_F32(buf, b.safetyFactor)
	b3SnapW_F32(buf, b.mass)
	b3SnapW_I32(buf, b.bodyMoveIndex)
	b3SnapW_I32(buf, b.id)
	b3SnapW_U32(buf, b.flags)
	b3SnapW_U32(buf, b.nameId)
	b3SnapW_I32(buf, int(b.bodyType))
	b3SnapW_U16(buf, b.generation)
}

func b3DesBody(r *b3SnapReader) b3Body {
	return b3Body{
		userData:       nil,
		setIndex:       b3SnapR_I32(r),
		localIndex:     b3SnapR_I32(r),
		headContactKey: b3SnapR_I32(r),
		contactCount:   b3SnapR_I32(r),
		headShapeId:    b3SnapR_I32(r),
		shapeCount:     b3SnapR_I32(r),
		headChainId:    b3SnapR_I32(r),
		headJointKey:   b3SnapR_I32(r),
		jointCount:     b3SnapR_I32(r),
		islandId:       b3SnapR_I32(r),
		islandIndex:    b3SnapR_I32(r),
		sleepThreshold: b3SnapR_F32(r),
		sleepTime:      b3SnapR_F32(r),
		sleepVelocity:  b3SnapR_F32(r),
		safetyFactor:   b3SnapR_F32(r),
		mass:           b3SnapR_F32(r),
		bodyMoveIndex:  b3SnapR_I32(r),
		id:             b3SnapR_I32(r),
		flags:          b3SnapR_U32(r),
		nameId:         b3SnapR_U32(r),
		bodyType:       BodyType(b3SnapR_I32(r)),
		generation:     b3SnapR_U16(r),
	}
}

func b3SerShapeScalars(buf *b3RecBuffer, s *b3Shape) {
	b3SnapW_I32(buf, s.id)
	b3SnapW_I32(buf, s.bodyId)
	b3SnapW_I32(buf, s.prevShapeId)
	b3SnapW_I32(buf, s.nextShapeId)
	b3SnapW_I32(buf, s.sensorIndex)
	b3SnapW_I32(buf, s.proxyKey)
	b3SnapW_I32(buf, int(s.shapeType))
	b3SnapW_F32(buf, s.density)
	b3SnapW_F32(buf, s.explosionScale)
	b3SnapW_F32(buf, s.aabbMargin)
	b3SnapW_AABB(buf, s.aabb)
	b3SnapW_Vec3(buf, s.localCentroid)
	b3SnapW_I32(buf, s.materialCount)
	b3SnapW_SurfaceMaterial(buf, s.material)
	b3SnapW_Filter(buf, s.filter)
	b3SnapW_U32(buf, s.nameId)
	b3SnapW_U16(buf, s.generation)
	b3SnapW_U8(buf, s.flags)
}

func b3DesShapeScalars(r *b3SnapReader, dst *b3Shape) {
	*dst = b3Shape{
		id:             b3SnapR_I32(r),
		bodyId:         b3SnapR_I32(r),
		prevShapeId:    b3SnapR_I32(r),
		nextShapeId:    b3SnapR_I32(r),
		sensorIndex:    b3SnapR_I32(r),
		proxyKey:       b3SnapR_I32(r),
		shapeType:      ShapeType(b3SnapR_I32(r)),
		density:        b3SnapR_F32(r),
		explosionScale: b3SnapR_F32(r),
		aabbMargin:     b3SnapR_F32(r),
		aabb:           b3SnapR_AABB(r),
		localCentroid:  b3SnapR_Vec3(r),
		materialCount:  b3SnapR_I32(r),
		material:       b3SnapR_SurfaceMaterial(r),
		filter:         b3SnapR_Filter(r),
		nameId:         b3SnapR_U32(r),
		generation:     b3SnapR_U16(r),
		flags:          b3SnapR_U8(r),
	}
}

// Shapes carry reference fields: materials, userData, userShape, and the tagged geometry payload.
// Hull/mesh/heightField/compound are interned into the recording registry; sphere/capsule inline.
func b3SerShapes(buf *b3RecBuffer, world *b3World, rec *Recording) {
	count := world.shapes.count()
	b3SnapW_I32(buf, count)

	for i := 0; i < count; i++ {
		src := &world.shapes.data[i]
		isLive := src.id == i

		b3SerShapeScalars(buf, src)

		if !isLive {
			// Free slot: no materials or geometry.
			b3SnapW_I32(buf, 0)  // materialCount
			b3SnapW_I32(buf, -1) // geometry kind sentinel
			continue
		}

		// Owned material array. Only multi-material meshes and compounds have one.
		if src.materials != nil {
			matCount := src.materialCount
			if matCount > len(src.materials) {
				matCount = len(src.materials)
			}
			b3SnapW_I32(buf, matCount)
			for m := 0; m < matCount; m++ {
				b3SnapW_SurfaceMaterial(buf, src.materials[m])
			}
		} else {
			b3SnapW_I32(buf, 0)
		}

		// Geometry.
		switch src.shapeType {
		case SphereShape:
			b3SnapW_I32(buf, int(SphereShape))
			b3SnapW_Sphere(buf, src.sphere)
		case CapsuleShape:
			b3SnapW_I32(buf, int(CapsuleShape))
			b3SnapW_Capsule(buf, src.capsule)
		case HullShape:
			b3SnapW_I32(buf, int(HullShape))
			gid := b3RecInternHull(rec, src.hull)
			b3SnapW_U32(buf, gid)
		case MeshShape:
			b3SnapW_I32(buf, int(MeshShape))
			gid := b3RecInternMesh(rec, src.mesh.Data)
			b3SnapW_U32(buf, gid)
			b3SnapW_Vec3(buf, src.mesh.Scale)
		case HeightShape:
			b3SnapW_I32(buf, int(HeightShape))
			gid := b3RecInternHeightField(rec, src.heightField)
			b3SnapW_U32(buf, gid)
		case CompoundShape:
			b3SnapW_I32(buf, int(CompoundShape))
			gid := b3RecInternCompound(rec, src.compound)
			b3SnapW_U32(buf, gid)
		default:
			b3Assert(false, "live shape must have known geometry type")
			b3SnapW_I32(buf, -1)
		}
	}
}

func b3DesShapes(r *b3SnapReader, world *b3World, rdr *b3RecReader) {
	count := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, count, 128, 128) {
		r.ok = false
	}
	if !r.ok {
		return
	}

	// Save renderer handles before the array is wiped so persistent shapes keep their GPU handle across seeks.
	oldShapeCount := world.shapes.count()
	var savedUserShape []any
	var savedGeneration []uint16
	if oldShapeCount > 0 {
		savedUserShape = make([]any, oldShapeCount)
		savedGeneration = make([]uint16, oldShapeCount)
		for i := 0; i < oldShapeCount; i++ {
			old := &world.shapes.data[i]
			if old.id == i {
				savedUserShape[i] = old.userShape
			}
			savedGeneration[i] = old.generation
		}
	}

	world.shapes.resize(count)
	for i := 0; i < count; i++ {
		world.shapes.data[i] = b3Shape{}
	}

	for i := 0; i < count && r.ok; i++ {
		dst := &world.shapes.data[i]
		b3DesShapeScalars(r, dst)

		isLive := dst.id == i

		// Carry renderer handle over when the same shape still occupies this slot.
		if isLive && i < oldShapeCount && savedUserShape != nil && savedUserShape[i] != nil &&
			savedGeneration[i] == dst.generation {
			dst.userShape = savedUserShape[i]
			savedUserShape[i] = nil
		}

		matCount := b3SnapR_I32(r)
		if !r.ok {
			break
		}

		if !isLive {
			_ = b3SnapR_I32(r) // consume geoKind sentinel
			continue
		}

		if matCount > 0 {
			if !b3SnapCheckCount(r, matCount, 40, 40) {
				r.ok = false
				break
			}
			dst.materialCount = matCount
			dst.materials = make([]SurfaceMaterial, matCount)
			for m := 0; m < matCount; m++ {
				dst.materials[m] = b3SnapR_SurfaceMaterial(r)
			}
		} else {
			dst.materials = nil
		}

		geoKind := ShapeType(b3SnapR_I32(r))
		switch geoKind {
		case SphereShape:
			dst.sphere = b3SnapR_Sphere(r)
		case CapsuleShape:
			dst.capsule = b3SnapR_Capsule(r)
		case HullShape:
			gid := b3SnapR_U32(r)
			if !r.ok {
				break
			}
			slot := b3RecGetSlot(rdr, gid, b3GeometryHull)
			if slot == nil || slot.hull == nil {
				r.ok = false
				break
			}
			dst.hull = b3AddHullToDatabase(world, slot.hull)
		case MeshShape:
			gid := b3SnapR_U32(r)
			scale := b3SnapR_Vec3(r)
			if !r.ok {
				break
			}
			slot := b3RecGetSlot(rdr, gid, b3GeometryMesh)
			if slot == nil || slot.mesh == nil {
				r.ok = false
				break
			}
			dst.mesh.Data = slot.mesh
			dst.mesh.Scale = scale
		case HeightShape:
			gid := b3SnapR_U32(r)
			if !r.ok {
				break
			}
			slot := b3RecGetSlot(rdr, gid, b3GeometryHeightField)
			if slot == nil || slot.heightField == nil {
				r.ok = false
				break
			}
			dst.heightField = slot.heightField
		case CompoundShape:
			gid := b3SnapR_U32(r)
			if !r.ok {
				break
			}
			slot := b3RecGetSlot(rdr, gid, b3GeometryCompound)
			if slot == nil || slot.compound == nil {
				r.ok = false
				break
			}
			dst.compound = slot.compound
		default:
			r.ok = false
		}
	}

	// Release handles for shapes that are gone or were replaced on this restore.
	if savedUserShape != nil {
		for i := 0; i < oldShapeCount; i++ {
			if savedUserShape[i] != nil && world.destroyDebugShape != nil {
				world.destroyDebugShape(savedUserShape[i], world.userDebugShapeContext)
			}
		}
	}
}

// ---- Contact & Manifold serializers ----

func b3SerContactCache(buf *b3RecBuffer, c *b3ContactCache) {
	b3SnapW_F32(buf, c.satCache.Separation)
	b3SnapW_U8(buf, c.satCache.Type)
	b3SnapW_U8(buf, c.satCache.IndexA)
	b3SnapW_U8(buf, c.satCache.IndexB)
	b3SnapW_U8(buf, c.satCache.Hit)

	b3SnapW_F32(buf, c.simplexCache.Metric)
	b3SnapW_U16(buf, c.simplexCache.Count)
	b3SnapW_Bytes(buf, c.simplexCache.IndexA[:])
	b3SnapW_Bytes(buf, c.simplexCache.IndexB[:])
}

func b3DesContactCache(r *b3SnapReader) b3ContactCache {
	var c b3ContactCache
	c.satCache.Separation = b3SnapR_F32(r)
	c.satCache.Type = b3SnapR_U8(r)
	c.satCache.IndexA = b3SnapR_U8(r)
	c.satCache.IndexB = b3SnapR_U8(r)
	c.satCache.Hit = b3SnapR_U8(r)

	c.simplexCache.Metric = b3SnapR_F32(r)
	c.simplexCache.Count = b3SnapR_U16(r)
	if b := b3SnapR_Bytes(r, 4); b != nil {
		copy(c.simplexCache.IndexA[:], b)
	}
	if b := b3SnapR_Bytes(r, 4); b != nil {
		copy(c.simplexCache.IndexB[:], b)
	}
	return c
}

func b3SerManifold(buf *b3RecBuffer, m *Manifold) {
	for i := 0; i < MaxManifoldPoints; i++ {
		p := &m.Points[i]
		b3SnapW_Vec3(buf, p.AnchorA)
		b3SnapW_Vec3(buf, p.AnchorB)
		b3SnapW_F32(buf, p.Separation)
		b3SnapW_F32(buf, p.NormalImpulse)
		b3SnapW_F32(buf, p.TotalNormalImpulse)
		b3SnapW_F32(buf, p.NormalVelocity)
		b3SnapW_F32(buf, p.BaseSeparation)
		b3SnapW_U32(buf, p.FeatureId)
		b3SnapW_I32(buf, p.TriangleIndex)
		b3SnapW_Bool(buf, p.Persisted)
		b3SnapW_U8(buf, p.TriangleFeature)
		b3SnapW_U8(buf, p.MeshFlags)
	}
	b3SnapW_Vec3(buf, m.Normal)
	b3SnapW_F32(buf, m.TwistImpulse)
	b3SnapW_Vec3(buf, m.FrictionImpulse)
	b3SnapW_Vec3(buf, m.RollingImpulse)
	b3SnapW_I32(buf, m.PointCount)
}

func b3DesManifold(r *b3SnapReader) Manifold {
	var m Manifold
	for i := 0; i < MaxManifoldPoints; i++ {
		m.Points[i] = ManifoldPoint{
			AnchorA:            b3SnapR_Vec3(r),
			AnchorB:            b3SnapR_Vec3(r),
			Separation:         b3SnapR_F32(r),
			NormalImpulse:      b3SnapR_F32(r),
			TotalNormalImpulse: b3SnapR_F32(r),
			NormalVelocity:     b3SnapR_F32(r),
			BaseSeparation:     b3SnapR_F32(r),
			FeatureId:          b3SnapR_U32(r),
			TriangleIndex:      b3SnapR_I32(r),
			Persisted:          b3SnapR_Bool(r),
			TriangleFeature:    b3SnapR_U8(r),
			MeshFlags:          b3SnapR_U8(r),
		}
	}
	m.Normal = b3SnapR_Vec3(r)
	m.TwistImpulse = b3SnapR_F32(r)
	m.FrictionImpulse = b3SnapR_Vec3(r)
	m.RollingImpulse = b3SnapR_Vec3(r)
	m.PointCount = b3SnapR_I32(r)
	return m
}

func b3SerContactScalars(buf *b3RecBuffer, c *b3Contact) {
	b3SnapW_I32(buf, c.setIndex)
	b3SnapW_I32(buf, c.colorIndex)
	b3SnapW_I32(buf, c.localIndex)
	for e := 0; e < 2; e++ {
		b3SnapW_I32(buf, c.edges[e].bodyId)
		b3SnapW_I32(buf, c.edges[e].prevKey)
		b3SnapW_I32(buf, c.edges[e].nextKey)
	}
	b3SnapW_I32(buf, c.shapeIdA)
	b3SnapW_I32(buf, c.shapeIdB)
	b3SnapW_I32(buf, c.childIndex)
	b3SnapW_I32(buf, c.islandId)
	b3SnapW_I32(buf, c.islandIndex)
	b3SnapW_I32(buf, c.contactId)
	b3SnapW_I32(buf, c.encodedBodySimA)
	b3SnapW_I32(buf, c.encodedBodySimB)
	b3SnapW_U32(buf, c.flags)
	b3SnapW_I32(buf, c.manifoldCount)
	b3SnapW_Quat(buf, c.cachedRotationA)
	b3SnapW_Quat(buf, c.cachedRotationB)
	b3SnapW_Transform(buf, c.cachedRelativePose)
	b3SnapW_F32(buf, c.friction)
	b3SerContactCache(buf, &c.convexContact.cache)
	b3SnapW_AABB(buf, c.meshContact.queryBounds)
	b3SnapW_F32(buf, c.restitution)
	b3SnapW_F32(buf, c.rollingResistance)
	b3SnapW_Vec3(buf, c.tangentVelocity)
	b3SnapW_U32(buf, c.generation)
}

func b3DesContactScalars(r *b3SnapReader, dst *b3Contact) {
	*dst = b3Contact{
		setIndex:   b3SnapR_I32(r),
		colorIndex: b3SnapR_I32(r),
		localIndex: b3SnapR_I32(r),
		edges: [2]b3ContactEdge{
			{bodyId: b3SnapR_I32(r), prevKey: b3SnapR_I32(r), nextKey: b3SnapR_I32(r)},
			{bodyId: b3SnapR_I32(r), prevKey: b3SnapR_I32(r), nextKey: b3SnapR_I32(r)},
		},
		shapeIdA:           b3SnapR_I32(r),
		shapeIdB:           b3SnapR_I32(r),
		childIndex:         b3SnapR_I32(r),
		islandId:           b3SnapR_I32(r),
		islandIndex:        b3SnapR_I32(r),
		contactId:          b3SnapR_I32(r),
		encodedBodySimA:    b3SnapR_I32(r),
		encodedBodySimB:    b3SnapR_I32(r),
		flags:              b3SnapR_U32(r),
		manifoldCount:      b3SnapR_I32(r),
		cachedRotationA:    b3SnapR_Quat(r),
		cachedRotationB:    b3SnapR_Quat(r),
		cachedRelativePose: b3SnapR_Transform(r),
		friction:           b3SnapR_F32(r),
		convexContact:      b3ConvexContact{cache: b3DesContactCache(r)},
		meshContact:        b3MeshContact{queryBounds: b3SnapR_AABB(r)},
		restitution:        b3SnapR_F32(r),
		rollingResistance:  b3SnapR_F32(r),
		tangentVelocity:    b3SnapR_Vec3(r),
		generation:         b3SnapR_U32(r),
	}
}

func b3SerContacts(buf *b3RecBuffer, world *b3World) {
	count := world.contacts.count()
	b3SnapW_I32(buf, count)

	for i := 0; i < count; i++ {
		c := &world.contacts.data[i]
		isLive := c.contactId == i

		b3SerContactScalars(buf, c)

		if !isLive {
			b3SnapW_I32(buf, 0) // manifoldCount
			continue
		}

		// Manifolds.
		b3SnapW_I32(buf, c.manifoldCount)
		if c.manifoldCount > 0 && c.manifolds != nil {
			for m := 0; m < c.manifoldCount; m++ {
				b3SerManifold(buf, &c.manifolds[m])
			}
		}

		// Mesh triangleCache.
		if (c.flags & b3SimMeshContact) != 0 {
			cacheCount := c.meshContact.triangleCache.count()
			b3SnapW_I32(buf, cacheCount)
			for t := 0; t < cacheCount; t++ {
				tc := &c.meshContact.triangleCache.data[t]
				b3SnapW_I32(buf, tc.triangleIndex)
				b3SerContactCache(buf, &tc.cache)
			}
		}
	}
}

func b3DesContacts(r *b3SnapReader, world *b3World) {
	count := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, count, 180, 180) {
		r.ok = false
	}
	if !r.ok {
		return
	}

	world.contacts.resize(count)
	for i := 0; i < count; i++ {
		world.contacts.data[i] = b3Contact{}
	}

	for i := 0; i < count && r.ok; i++ {
		dst := &world.contacts.data[i]
		b3DesContactScalars(r, dst)

		isLive := dst.contactId == i
		manifoldCount := b3SnapR_I32(r)
		if !r.ok {
			break
		}

		if isLive && manifoldCount > 0 {
			if manifoldCount > MaxManifolds || !b3SnapCheckCount(r, manifoldCount, 240, 200) {
				r.ok = false
				break
			}
			dst.manifolds = b3AllocateManifolds(world, manifoldCount)
			dst.manifoldCount = manifoldCount
			for m := 0; m < manifoldCount && r.ok; m++ {
				dst.manifolds[m] = b3DesManifold(r)
			}
		} else {
			dst.manifolds = nil
			dst.manifoldCount = 0
		}

		// Mesh triangleCache.
		if isLive && (dst.flags&b3SimMeshContact) != 0 {
			cacheCount := b3SnapR_I32(r)
			if !r.ok {
				break
			}
			if cacheCount > 0 {
				if !b3SnapCheckCount(r, cacheCount, 26, 26) {
					r.ok = false
					break
				}
				dst.meshContact.triangleCache.resize(cacheCount)
				for t := 0; t < cacheCount && r.ok; t++ {
					dst.meshContact.triangleCache.data[t] = b3TriangleCache{
						triangleIndex: b3SnapR_I32(r),
						cache:         b3DesContactCache(r),
					}
				}
			}
		}
	}
}

func b3SerJoint(buf *b3RecBuffer, j *b3Joint) {
	b3SnapW_I32(buf, j.setIndex)
	b3SnapW_I32(buf, j.colorIndex)
	b3SnapW_I32(buf, j.localIndex)
	for e := 0; e < 2; e++ {
		b3SnapW_I32(buf, j.edges[e].bodyId)
		b3SnapW_I32(buf, j.edges[e].prevKey)
		b3SnapW_I32(buf, j.edges[e].nextKey)
	}
	b3SnapW_I32(buf, j.jointId)
	b3SnapW_I32(buf, j.islandId)
	b3SnapW_I32(buf, j.islandIndex)
	b3SnapW_F32(buf, j.drawScale)
	b3SnapW_I32(buf, int(j.jointType))
	b3SnapW_U16(buf, j.generation)
	b3SnapW_Bool(buf, j.collideConnected)
}

func b3DesJoint(r *b3SnapReader) b3Joint {
	return b3Joint{
		userData:   nil,
		setIndex:   b3SnapR_I32(r),
		colorIndex: b3SnapR_I32(r),
		localIndex: b3SnapR_I32(r),
		edges: [2]b3JointEdge{
			{bodyId: b3SnapR_I32(r), prevKey: b3SnapR_I32(r), nextKey: b3SnapR_I32(r)},
			{bodyId: b3SnapR_I32(r), prevKey: b3SnapR_I32(r), nextKey: b3SnapR_I32(r)},
		},
		jointId:          b3SnapR_I32(r),
		islandId:         b3SnapR_I32(r),
		islandIndex:      b3SnapR_I32(r),
		drawScale:        b3SnapR_F32(r),
		jointType:        JointType(b3SnapR_I32(r)),
		generation:       b3SnapR_U16(r),
		collideConnected: b3SnapR_Bool(r),
	}
}

func b3SerVisitorArray(buf *b3RecBuffer, arr *b3Array[b3Visitor]) {
	cnt := arr.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		b3SnapW_I32(buf, arr.data[i].shapeId)
		b3SnapW_U16(buf, arr.data[i].generation)
	}
}

func b3DesVisitorArray(r *b3SnapReader, arr *b3Array[b3Visitor]) {
	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 8, 6) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		arr.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			arr.data[i] = b3Visitor{
				shapeId:    b3SnapR_I32(r),
				generation: b3SnapR_U16(r),
			}
		}
	} else if r.ok {
		arr.clear()
	}
}

func b3SerContactLinkArray(buf *b3RecBuffer, arr *b3Array[b3ContactLink]) {
	cnt := arr.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		l := arr.data[i]
		b3SnapW_I32(buf, l.contactId)
		b3SnapW_I32(buf, l.bodyIdA)
		b3SnapW_I32(buf, l.bodyIdB)
	}
}

func b3DesContactLinkArray(r *b3SnapReader, arr *b3Array[b3ContactLink]) {
	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 12, 12) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		arr.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			arr.data[i] = b3ContactLink{
				contactId: b3SnapR_I32(r),
				bodyIdA:   b3SnapR_I32(r),
				bodyIdB:   b3SnapR_I32(r),
			}
		}
	} else if r.ok {
		arr.clear()
	}
}

func b3SerJointLinkArray(buf *b3RecBuffer, arr *b3Array[b3JointLink]) {
	cnt := arr.count()
	b3SnapW_I32(buf, cnt)
	for i := 0; i < cnt; i++ {
		l := arr.data[i]
		b3SnapW_I32(buf, l.jointId)
		b3SnapW_I32(buf, l.bodyIdA)
		b3SnapW_I32(buf, l.bodyIdB)
	}
}

func b3DesJointLinkArray(r *b3SnapReader, arr *b3Array[b3JointLink]) {
	cnt := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, cnt, 12, 12) {
		r.ok = false
	}
	if r.ok && cnt > 0 {
		arr.resize(cnt)
		for i := 0; i < cnt && r.ok; i++ {
			arr.data[i] = b3JointLink{
				jointId: b3SnapR_I32(r),
				bodyIdA: b3SnapR_I32(r),
				bodyIdB: b3SnapR_I32(r),
			}
		}
	} else if r.ok {
		arr.clear()
	}
}

// Release per-object references that b3DeserializeIntoShell will overwrite so restoring over a
// populated world stays reference-count neutral (especially hull DB refs).
func b3FreeLiveSimElements(world *b3World) {
	// Shape heap: materials and hull DB references.
	for i := 0; i < world.shapes.count(); i++ {
		s := &world.shapes.data[i]
		if s.id != i {
			continue
		}
		if s.materials != nil {
			s.materials = nil
			s.materialCount = 0
		}
		if s.shapeType == HullShape && s.hull != nil {
			b3RemoveHullFromDatabase(world, s.hull)
			s.hull = nil
		}
	}

	// Contact heap: manifolds + mesh triangleCache.
	for i := 0; i < world.contacts.count(); i++ {
		c := &world.contacts.data[i]
		if c.contactId == i {
			if c.manifolds != nil {
				b3FreeManifolds(world, c.manifolds, c.manifoldCount)
				c.manifolds = nil
				c.manifoldCount = 0
			}
			if (c.flags & b3SimMeshContact) != 0 {
				c.meshContact.triangleCache.destroy()
			}
		}
	}

	// Sensor heap: inner arrays.
	for i := 0; i < world.sensors.count(); i++ {
		sensor := &world.sensors.data[i]
		sensor.hits.destroy()
		sensor.overlaps1.destroy()
		sensor.overlaps2.destroy()
	}

	// Island heap: inner arrays.
	for i := 0; i < world.islands.count(); i++ {
		island := &world.islands.data[i]
		island.bodies.destroy()
		island.contacts.destroy()
		island.joints.destroy()
	}
}

// b3SerializeWorld serializes the live world into buf, interning shape geometry into rec.registry.
// Returns the number of bytes appended to buf.
func b3SerializeWorld(world *b3World, buf *b3RecBuffer, rec *Recording) int {
	startSize := buf.size

	// Snapshot header.
	var flags uint32
	if b3ValidationEnabled {
		flags |= b3SnapFlagValidation
	}
	b3SnapW_U32(buf, b3SnapMagic)
	b3SnapW_U32(buf, b3SnapVersion)
	b3SnapW_U32(buf, b3ComputeLayoutHash())
	b3SnapW_U32(buf, flags)

	// World scalars.
	b3SerWorldConfig(buf, world)

	// 6 id pools.
	b3SerIdPool(buf, &world.bodyIdPool)
	b3SerIdPool(buf, &world.shapeIdPool)
	b3SerIdPool(buf, &world.contactIdPool)
	b3SerIdPool(buf, &world.jointIdPool)
	b3SerIdPool(buf, &world.islandIdPool)
	b3SerIdPool(buf, &world.solverSetIdPool)

	// Solver sets.
	setCount := b3GetSolverSetCount(world)
	b3SnapW_I32(buf, setCount)
	for i := 0; i < setCount; i++ {
		b3SerSolverSet(buf, b3GetSolverSet(world, i))
	}

	// Sparse body array (userData scrubbed).
	bodyCount := world.bodies.count()
	b3SnapW_I32(buf, bodyCount)
	for i := 0; i < bodyCount; i++ {
		b3SerBody(buf, &world.bodies.data[i])
	}

	// Shape sparse array with geometry interning.
	b3SerShapes(buf, world, rec)

	b3SerAABBArray(buf, &world.fatAABBs)

	// Contact sparse array with manifold and mesh triangleCache.
	b3SerContacts(buf, world)

	// Joint sparse array (userData scrubbed).
	jointCount := world.joints.count()
	b3SnapW_I32(buf, jointCount)
	for i := 0; i < jointCount; i++ {
		b3SerJoint(buf, &world.joints.data[i])
	}

	// Sensors: shapeId + 3 inner arrays each.
	sensorCount := world.sensors.count()
	b3SnapW_I32(buf, sensorCount)
	for i := 0; i < sensorCount; i++ {
		s := &world.sensors.data[i]
		b3SnapW_I32(buf, s.shapeId)
		b3SerVisitorArray(buf, &s.hits)
		b3SerVisitorArray(buf, &s.overlaps1)
		b3SerVisitorArray(buf, &s.overlaps2)
	}

	// Islands: 4 scalars + 3 inner arrays each.
	islandCount := world.islands.count()
	b3SnapW_I32(buf, islandCount)
	for i := 0; i < islandCount; i++ {
		island := &world.islands.data[i]
		b3SnapW_I32(buf, island.setIndex)
		b3SnapW_I32(buf, island.localIndex)
		b3SnapW_I32(buf, island.islandId)
		b3SnapW_I32(buf, island.constraintRemoveCount)
		b3SerIntArray(buf, &island.bodies)
		b3SerContactLinkArray(buf, &island.contacts)
		b3SerJointLinkArray(buf, &island.joints)
	}

	// Broad phase.
	bp := &world.broadPhase
	for t := 0; t < int(BodyTypeCount); t++ {
		b3SerTree(buf, &bp.trees[t])
	}
	b3SerHashSet(buf, &bp.pairSet)

	// Constraint graph.
	graph := &world.constraintGraph
	for c := 0; c < GraphColorCount; c++ {
		b3SerGraphColor(buf, &graph.colors[c], c == b3OverflowIndex)
	}

	b3SerNames(buf, &world.names)

	return buf.size - startSize
}

// b3DeserializeIntoShell overwrites a world with the simulation state held in the snapshot image.
// Geometry references are resolved via the shared registry slots in rdr.
func b3DeserializeIntoShell(data []byte, world *b3World, rdr *b3RecReader) bool {
	if len(data) < b3SnapHeaderSize {
		return false
	}

	hdr := b3SnapHeader{
		magic:      binary.LittleEndian.Uint32(data[0:4]),
		version:    binary.LittleEndian.Uint32(data[4:8]),
		layoutHash: binary.LittleEndian.Uint32(data[8:12]),
		flags:      binary.LittleEndian.Uint32(data[12:16]),
	}
	if hdr.magic != b3SnapMagic || hdr.version != b3SnapVersion {
		fmt.Printf("b3DeserializeIntoShell: bad magic/version\n")
		return false
	}
	imageDouble := (hdr.flags & b3SnapFlagDoublePrecision) != 0
	if imageDouble {
		fmt.Printf("b3DeserializeIntoShell: precision mismatch\n")
		return false
	}
	if hdr.layoutHash != b3ComputeLayoutHash() {
		fmt.Printf("b3DeserializeIntoShell: layout hash mismatch\n")
		return false
	}

	r := &b3SnapReader{
		data:   data,
		cursor: b3SnapHeaderSize,
		size:   len(data),
		ok:     true,
	}

	// Free existing per-object state before overwriting.
	b3FreeLiveSimElements(world)

	// 1. World scalars.
	b3DesWorldConfig(r, world)

	// 2. 6 id pools.
	b3DesIdPool(r, &world.bodyIdPool)
	b3DesIdPool(r, &world.shapeIdPool)
	b3DesIdPool(r, &world.contactIdPool)
	b3DesIdPool(r, &world.jointIdPool)
	b3DesIdPool(r, &world.islandIdPool)
	b3DesIdPool(r, &world.solverSetIdPool)

	// 3. Solver sets.
	oldSetCount := b3GetSolverSetCount(world)
	for i := 0; i < oldSetCount; i++ {
		set := b3GetSolverSet(world, i)
		set.bodySims.destroy()
		set.bodyStates.destroy()
		set.jointSims.destroy()
		set.contactIndices.destroy()
		set.islandSims.destroy()
	}

	setCount := b3SnapR_I32(r)
	if r.ok && (setCount < b3FirstSleepingSet || !b3SnapCheckCount(r, setCount, 64, 24)) {
		r.ok = false
	}
	if r.ok {
		sleepingSetCount := setCount - b3FirstSleepingSet
		world.sleepingSets.resize(sleepingSetCount)
		world.fixedSets = [b3FirstSleepingSet]b3SolverSet{}
		for i := 0; i < sleepingSetCount; i++ {
			world.sleepingSets.data[i] = b3SolverSet{}
		}
		for i := 0; i < setCount && r.ok; i++ {
			b3DesSolverSet(r, b3GetSolverSet(world, i))
		}
	}
	if !r.ok {
		return false
	}

	// 4. Body sparse array.
	bodyCount := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, bodyCount, 86, 86) {
		r.ok = false
	}
	if r.ok {
		world.bodies.resize(bodyCount)
		for i := 0; i < bodyCount && r.ok; i++ {
			world.bodies.data[i] = b3DesBody(r)
			world.bodies.data[i].userData = nil
			world.bodies.data[i].bodyMoveIndex = NullIndex
		}
		world.bodyMoveEvents.clear()
	}
	if !r.ok {
		return false
	}

	// 5. Shape sparse array.
	b3DesShapes(r, world, rdr)
	if !r.ok {
		return false
	}

	b3DesAABBArray(r, &world.fatAABBs)
	if !r.ok {
		return false
	}

	// 6. Contact sparse array.
	b3DesContacts(r, world)
	if !r.ok {
		return false
	}

	// 7. Joint sparse array.
	jointCount := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, jointCount, 59, 59) {
		r.ok = false
	}
	if r.ok {
		world.joints.resize(jointCount)
		for i := 0; i < jointCount && r.ok; i++ {
			world.joints.data[i] = b3DesJoint(r)
			world.joints.data[i].userData = nil
		}
	}

	// 8. Sensors.
	world.sensors.destroy()
	sensorCount := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, sensorCount, 32, 16) {
		r.ok = false
	}
	if r.ok {
		world.sensors.resize(sensorCount)
		for i := 0; i < sensorCount; i++ {
			world.sensors.data[i] = b3Sensor{}
		}
		for i := 0; i < sensorCount && r.ok; i++ {
			s := &world.sensors.data[i]
			s.shapeId = b3SnapR_I32(r)
			b3DesVisitorArray(r, &s.hits)
			b3DesVisitorArray(r, &s.overlaps1)
			b3DesVisitorArray(r, &s.overlaps2)
		}
	}

	// 9. Islands.
	world.islands.destroy()
	islandCount := b3SnapR_I32(r)
	if r.ok && !b3SnapCheckCount(r, islandCount, 48, 28) {
		r.ok = false
	}
	if r.ok {
		world.islands.resize(islandCount)
		for i := 0; i < islandCount; i++ {
			world.islands.data[i] = b3Island{}
		}
		for i := 0; i < islandCount && r.ok; i++ {
			island := &world.islands.data[i]
			island.setIndex = b3SnapR_I32(r)
			island.localIndex = b3SnapR_I32(r)
			island.islandId = b3SnapR_I32(r)
			island.constraintRemoveCount = b3SnapR_I32(r)
			b3DesIntArray(r, &island.bodies)
			b3DesContactLinkArray(r, &island.contacts)
			b3DesJointLinkArray(r, &island.joints)
		}
	}

	// 10. Broad phase.
	bp := &world.broadPhase
	for t := 0; t < int(BodyTypeCount); t++ {
		b3DesTree(r, &bp.trees[t])
	}
	b3DesHashSet(r, &bp.pairSet)

	// 11. Constraint graph.
	graph := &world.constraintGraph
	for c := 0; c < GraphColorCount; c++ {
		b3DesGraphColor(r, &graph.colors[c], c == b3OverflowIndex)
	}

	b3DesNames(r, &world.names)

	return r.ok
}
