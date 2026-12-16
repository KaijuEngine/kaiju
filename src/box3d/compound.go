// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"math"
)

// Binary layout sizes matching C17 struct sizes in src/compound.c and include/box3d/types.h.
const (
	b3CompoundHeaderSize    = 96 // uint64 + AABB(24) + 16*int32
	b3TreeNodeByteSize      = 32 // AABB(24) + uint32 + int32
	b3SurfaceMatByteSize    = 40 // 3*f32 + Vec3(12) + uint64 + uint32 + uint32
	b3CompoundCapByteSize   = 32 // Capsule(28) + uint16 + uint16
	b3HullInstanceByteSize  = 36 // Transform(28) + uint32 + uint16 + uint16
	b3MeshInstanceByteSize  = 52 // Transform(28) + Vec3(12) + 3*uint32
	b3CompoundSphByteSize   = 20 // Sphere(16) + uint16 + uint16
	b3HullDataHeaderSize    = 152
)

type b3SharedHull struct {
	hull       *HullData
	hullOffset int
	bytes      []byte
}

type b3SharedMesh struct {
	meshData   *MeshData
	meshOffset int
	bytes      []byte
}

type b3HullInstance struct {
	transform     Transform
	hullOffset    uint32
	materialIndex uint16
}

type b3MeshInstance struct {
	transform      Transform
	scale          Vec3
	meshOffset     uint32
	materialOffset uint32
	materialCount  uint32
}

// b3GetCompoundTreeView returns a read-only tree view over a compound's baked BVH nodes.
func b3GetCompoundTreeView(compound *CompoundData) b3TreeView {
	return b3TreeView{
		nodes:   compound.Nodes,
		proxies: nil,
	}
}

// GetCompoundMaterials returns the shared surface material table of a compound.
func GetCompoundMaterials(compound *CompoundData) []SurfaceMaterial {
	if compound == nil || len(compound.Materials) == 0 {
		return nil
	}
	return compound.Materials
}

// GetCompoundCapsule returns the capsule child at index.
func GetCompoundCapsule(compound *CompoundData, index int) CompoundCapsule {
	b3Assert(0 <= index && index < compound.CapsuleCount && len(compound.Capsules) > 0, "capsule index in range")
	if len(compound.Capsules) == 0 {
		return CompoundCapsule{}
	}
	return compound.Capsules[index]
}

// GetCompoundHull returns the hull child at index.
func GetCompoundHull(compound *CompoundData, index int) CompoundHull {
	b3Assert(0 <= index && index < compound.HullCount && len(compound.Hulls) > 0, "hull index in range")
	if len(compound.Hulls) == 0 {
		return CompoundHull{}
	}
	return compound.Hulls[index]
}

// GetCompoundMesh returns the mesh child at index.
func GetCompoundMesh(compound *CompoundData, index int) CompoundMesh {
	b3Assert(0 <= index && index < compound.MeshCount && len(compound.Meshes) > 0, "mesh index in range")
	if len(compound.Meshes) == 0 {
		return CompoundMesh{}
	}
	return compound.Meshes[index]
}

// GetCompoundSphere returns the sphere child at index.
func GetCompoundSphere(compound *CompoundData, index int) CompoundSphere {
	b3Assert(0 <= index && index < compound.SphereCount && len(compound.Spheres) > 0, "sphere index in range")
	if len(compound.Spheres) == 0 {
		return CompoundSphere{}
	}
	return compound.Spheres[index]
}

// GetCompoundChild resolves childIndex (capsules -> hulls -> meshes -> spheres) into a ChildShape.
func GetCompoundChild(compound *CompoundData, childIndex int) ChildShape {
	return b3CompoundChild(compound, childIndex, nil)
}

func b3ChildMaterial(storage *[1]uint16, index uint16) []uint16 {
	if storage == nil {
		return []uint16{index}
	}
	storage[0] = index
	return storage[:]
}

// Internal visitors can lend storage for the one-element material table.
func b3CompoundChild(compound *CompoundData, childIndex int, material *[1]uint16) ChildShape {
	// Capsule?
	if 0 <= childIndex && childIndex < compound.CapsuleCount {
		b3Assert(len(compound.Capsules) > 0, "capsule array present")
		c := &compound.Capsules[childIndex]
		return ChildShape{
			Capsule:         c.Capsule,
			Transform:       TransformIdentity,
			MaterialIndices: b3ChildMaterial(material, c.MaterialIndex),
			Type:            CapsuleShape,
		}
	}
	childIndex -= compound.CapsuleCount

	// Hull?
	if 0 <= childIndex && childIndex < compound.HullCount {
		b3Assert(len(compound.Hulls) > 0, "hull array present")
		h := &compound.Hulls[childIndex]
		return ChildShape{
			Hull:            h.Hull,
			Transform:       h.Transform,
			MaterialIndices: b3ChildMaterial(material, h.MaterialIndex),
			Type:            HullShape,
		}
	}
	childIndex -= compound.HullCount

	// Mesh?
	if 0 <= childIndex && childIndex < compound.MeshCount {
		compoundMesh := GetCompoundMesh(compound, childIndex)
		return ChildShape{
			Mesh: Mesh{
				Data:  compoundMesh.MeshData,
				Scale: compoundMesh.Scale,
			},
			Transform:       compoundMesh.Transform,
			MaterialIndices: compoundMesh.MaterialIndices,
			Type:            MeshShape,
		}
	}
	childIndex -= compound.MeshCount

	b3Assert(0 <= childIndex && childIndex < compound.SphereCount, "sphere childIndex in range")

	// Sphere?
	b3Assert(len(compound.Spheres) > 0, "sphere array present")
	s := &compound.Spheres[childIndex]
	return ChildShape{
		Sphere:          s.Sphere,
		Transform:       TransformIdentity,
		MaterialIndices: b3ChildMaterial(material, s.MaterialIndex),
		Type:            SphereShape,
	}
}

type b3MaterialKey struct {
	friction          uint32
	restitution       uint32
	rollingResistance uint32
	tvX               uint32
	tvY               uint32
	tvZ               uint32
	userMaterialId    uint64
	customColor       uint32
	padding           uint32
}

func b3MakeMaterialKey(m SurfaceMaterial) b3MaterialKey {
	b3Assert(m.Padding == 0, "material.Padding == 0")
	return b3MaterialKey{
		friction:          math.Float32bits(m.Friction),
		restitution:       math.Float32bits(m.Restitution),
		rollingResistance: math.Float32bits(m.RollingResistance),
		tvX:               math.Float32bits(m.TangentVelocity.X),
		tvY:               math.Float32bits(m.TangentVelocity.Y),
		tvZ:               math.Float32bits(m.TangentVelocity.Z),
		userMaterialId:    m.UserMaterialId,
		customColor:       m.CustomColor,
		padding:           m.Padding,
	}
}

func b3SerializeMeshBytes(mesh *MeshData) []byte {
	nodeCount := int(mesh.NodeCount)
	vertexCount := int(mesh.VertexCount)
	triangleCount := int(mesh.TriangleCount)

	byteCount := b3AlignUp8(b3MeshDataHeaderSize)
	nodeOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(nodeCount) * 32)
	vertexOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(vertexCount) * 12)
	triangleOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(triangleCount) * 12)
	materialOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(triangleCount))
	flagsOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(triangleCount))
	var edgeAngleOffset, vertexFlagOffset, vertexRingOffset int32
	if len(mesh.EdgeAngles) > 0 {
		edgeAngleOffset = int32(byteCount)
		byteCount += b3AlignUp8(uint64(3 * triangleCount))
		vertexFlagOffset = int32(byteCount)
		byteCount += b3AlignUp8(uint64(vertexCount))
	}
	if len(mesh.VertexRing) > 0 {
		vertexRingOffset = int32(byteCount)
		byteCount += uint64(len(mesh.VertexRing))
	}

	buf := make([]byte, byteCount)
	le := binary.LittleEndian

	le.PutUint64(buf[0:], mesh.Version)
	le.PutUint64(buf[8:], mesh.Hash)
	le.PutUint32(buf[16:], uint32(int32(byteCount)))
	le.PutUint32(buf[20:], math.Float32bits(mesh.Bounds.LowerBound.X))
	le.PutUint32(buf[24:], math.Float32bits(mesh.Bounds.LowerBound.Y))
	le.PutUint32(buf[28:], math.Float32bits(mesh.Bounds.LowerBound.Z))
	le.PutUint32(buf[32:], math.Float32bits(mesh.Bounds.UpperBound.X))
	le.PutUint32(buf[36:], math.Float32bits(mesh.Bounds.UpperBound.Y))
	le.PutUint32(buf[40:], math.Float32bits(mesh.Bounds.UpperBound.Z))
	le.PutUint32(buf[44:], math.Float32bits(mesh.SurfaceArea))
	le.PutUint32(buf[48:], uint32(mesh.TreeHeight))
	le.PutUint32(buf[52:], uint32(mesh.DegenerateCount))
	le.PutUint32(buf[56:], uint32(nodeOffset))
	le.PutUint32(buf[60:], uint32(mesh.NodeCount))
	le.PutUint32(buf[64:], uint32(vertexOffset))
	le.PutUint32(buf[68:], uint32(mesh.VertexCount))
	le.PutUint32(buf[72:], uint32(triangleOffset))
	le.PutUint32(buf[76:], uint32(mesh.TriangleCount))
	le.PutUint32(buf[80:], uint32(materialOffset))
	le.PutUint32(buf[84:], uint32(mesh.MaterialCount))
	le.PutUint32(buf[88:], uint32(flagsOffset))
	le.PutUint32(buf[92:], uint32(edgeAngleOffset))
	le.PutUint32(buf[96:], uint32(vertexFlagOffset))
	le.PutUint32(buf[100:], uint32(vertexRingOffset))

	off := int(nodeOffset)
	for i := 0; i < nodeCount; i++ {
		n := mesh.Nodes[i]
		le.PutUint32(buf[off+0:], math.Float32bits(n.LowerBound.X))
		le.PutUint32(buf[off+4:], math.Float32bits(n.LowerBound.Y))
		le.PutUint32(buf[off+8:], math.Float32bits(n.LowerBound.Z))
		le.PutUint32(buf[off+12:], n.Data)
		le.PutUint32(buf[off+16:], math.Float32bits(n.UpperBound.X))
		le.PutUint32(buf[off+20:], math.Float32bits(n.UpperBound.Y))
		le.PutUint32(buf[off+24:], math.Float32bits(n.UpperBound.Z))
		le.PutUint32(buf[off+28:], n.TriangleOffset)
		off += 32
	}

	off = int(vertexOffset)
	for i := 0; i < vertexCount; i++ {
		v := mesh.Vertices[i]
		le.PutUint32(buf[off+0:], math.Float32bits(v.X))
		le.PutUint32(buf[off+4:], math.Float32bits(v.Y))
		le.PutUint32(buf[off+8:], math.Float32bits(v.Z))
		off += 12
	}

	off = int(triangleOffset)
	for i := 0; i < triangleCount; i++ {
		t := mesh.Triangles[i]
		le.PutUint32(buf[off+0:], uint32(t.Index1))
		le.PutUint32(buf[off+4:], uint32(t.Index2))
		le.PutUint32(buf[off+8:], uint32(t.Index3))
		off += 12
	}

	copy(buf[materialOffset:], mesh.MaterialIndices[:triangleCount])
	copy(buf[flagsOffset:], mesh.Flags[:triangleCount])

	if edgeAngleOffset != 0 {
		off = int(edgeAngleOffset)
		for i := 0; i < 3*triangleCount; i++ {
			buf[off+i] = byte(mesh.EdgeAngles[i])
		}
		copy(buf[vertexFlagOffset:], mesh.VertexFlags[:vertexCount])
	}
	if vertexRingOffset != 0 {
		copy(buf[vertexRingOffset:], mesh.VertexRing)
	}

	return buf
}

func b3DeserializeMeshBytes(buf []byte) (*MeshData, bool) {
	if len(buf) < b3MeshDataHeaderSize {
		return nil, false
	}

	le := binary.LittleEndian
	version := le.Uint64(buf[0:])
	if version != MeshVersion {
		return nil, false
	}
	hash := le.Uint64(buf[8:])
	byteCount := int(int32(le.Uint32(buf[16:])))
	if byteCount < b3MeshDataHeaderSize || byteCount > len(buf) {
		return nil, false
	}

	readF32 := func(off int) float32 {
		return math.Float32frombits(le.Uint32(buf[off:]))
	}
	readVec3 := func(off int) Vec3 {
		return Vec3{X: readF32(off), Y: readF32(off + 4), Z: readF32(off + 8)}
	}

	nodeOffset := int(int32(le.Uint32(buf[56:])))
	nodeCount := int(int32(le.Uint32(buf[60:])))
	vertexOffset := int(int32(le.Uint32(buf[64:])))
	vertexCount := int(int32(le.Uint32(buf[68:])))
	triangleOffset := int(int32(le.Uint32(buf[72:])))
	triangleCount := int(int32(le.Uint32(buf[76:])))
	materialOffset := int(int32(le.Uint32(buf[80:])))
	materialCount := int(int32(le.Uint32(buf[84:])))
	flagsOffset := int(int32(le.Uint32(buf[88:])))
	edgeAngleOffset := int(int32(le.Uint32(buf[92:])))
	vertexFlagOffset := int(int32(le.Uint32(buf[96:])))
	vertexRingOffset := int(int32(le.Uint32(buf[100:])))

	if nodeCount < 0 || vertexCount < 0 || triangleCount < 0 || materialCount < 0 {
		return nil, false
	}
	if nodeOffset < b3MeshDataHeaderSize || int64(nodeOffset)+int64(nodeCount)*32 > int64(byteCount) {
		return nil, false
	}
	if vertexOffset < b3MeshDataHeaderSize || int64(vertexOffset)+int64(vertexCount)*12 > int64(byteCount) {
		return nil, false
	}
	if triangleOffset < b3MeshDataHeaderSize || int64(triangleOffset)+int64(triangleCount)*12 > int64(byteCount) {
		return nil, false
	}
	if materialOffset < b3MeshDataHeaderSize || int64(materialOffset)+int64(triangleCount) > int64(byteCount) {
		return nil, false
	}
	if flagsOffset < b3MeshDataHeaderSize || int64(flagsOffset)+int64(triangleCount) > int64(byteCount) {
		return nil, false
	}

	mesh := &MeshData{
		Version:         version,
		Hash:            hash,
		ByteCount:       int32(byteCount),
		Bounds:          AABB{LowerBound: readVec3(20), UpperBound: readVec3(32)},
		SurfaceArea:     readF32(44),
		TreeHeight:      int32(le.Uint32(buf[48:])),
		DegenerateCount: int32(le.Uint32(buf[52:])),
		NodeCount:       int32(nodeCount),
		VertexCount:     int32(vertexCount),
		TriangleCount:   int32(triangleCount),
		MaterialCount:   int32(materialCount),
		Nodes:           make([]MeshNode, nodeCount),
		Vertices:        make([]Vec3, vertexCount),
		Triangles:       make([]MeshTriangle, triangleCount),
		MaterialIndices: make([]uint8, triangleCount),
		Flags:           make([]uint8, triangleCount),
	}

	off := nodeOffset
	for i := 0; i < nodeCount; i++ {
		mesh.Nodes[i] = MeshNode{
			LowerBound:     readVec3(off),
			Data:           le.Uint32(buf[off+12:]),
			UpperBound:     readVec3(off + 16),
			TriangleOffset: le.Uint32(buf[off+28:]),
		}
		off += 32
	}

	off = vertexOffset
	for i := 0; i < vertexCount; i++ {
		mesh.Vertices[i] = readVec3(off)
		off += 12
	}

	off = triangleOffset
	for i := 0; i < triangleCount; i++ {
		mesh.Triangles[i] = MeshTriangle{
			Index1: int32(le.Uint32(buf[off+0:])),
			Index2: int32(le.Uint32(buf[off+4:])),
			Index3: int32(le.Uint32(buf[off+8:])),
		}
		off += 12
	}

	copy(mesh.MaterialIndices, buf[materialOffset:materialOffset+triangleCount])
	copy(mesh.Flags, buf[flagsOffset:flagsOffset+triangleCount])

	if edgeAngleOffset != 0 {
		if edgeAngleOffset < b3MeshDataHeaderSize || int64(edgeAngleOffset)+int64(3*triangleCount) > int64(byteCount) {
			return nil, false
		}
		if vertexFlagOffset < b3MeshDataHeaderSize || int64(vertexFlagOffset)+int64(vertexCount) > int64(byteCount) {
			return nil, false
		}
		mesh.EdgeAngles = make([]int8, 3*triangleCount)
		for i := 0; i < 3*triangleCount; i++ {
			mesh.EdgeAngles[i] = int8(buf[edgeAngleOffset+i])
		}
		mesh.VertexFlags = make([]uint8, vertexCount)
		copy(mesh.VertexFlags, buf[vertexFlagOffset:vertexFlagOffset+vertexCount])
	}

	if vertexRingOffset != 0 {
		if vertexRingOffset < b3MeshDataHeaderSize || vertexRingOffset > byteCount {
			return nil, false
		}
		ringBlobLen := byteCount - vertexRingOffset
		if int64(ringBlobLen) < int64(vertexCount+1)*4 {
			return nil, false
		}
		ringBlob := make([]byte, ringBlobLen)
		copy(ringBlob, buf[vertexRingOffset:byteCount])
		ringHdrs := make([]b3MeshVertexRing, vertexCount)
		for i := 0; i < vertexCount; i++ {
			start := int(le.Uint32(ringBlob[4*i:]))
			end := int(le.Uint32(ringBlob[4*(i+1):]))
			if end == start {
				continue
			}
			rel := start - vertexRingOffset
			relEnd := end - vertexRingOffset
			if rel < 0 || relEnd > ringBlobLen || relEnd < rel+2 || ((relEnd-rel-2)&1) != 0 {
				return nil, false
			}
			cliffCount := le.Uint16(ringBlob[rel:])
			entryCount := (relEnd - rel - 2) / 2
			ringHdrs[i] = b3MeshVertexRing{
				Start: uint32(rel + 2),
				Count: uint16(entryCount),
				Flags: cliffCount,
			}
		}
		mesh.VertexRing = ringBlob
		mesh.VertexRingHdrs = ringHdrs
	}

	return mesh, true
}

func b3DeserializeHullBytes(buf []byte) (*HullData, bool) {
	if len(buf) < b3HullDataHeaderSize {
		return nil, false
	}

	le := binary.LittleEndian
	version := le.Uint64(buf[0:])
	if version != HullVersion {
		return nil, false
	}

	readF32 := func(off int) float32 {
		return math.Float32frombits(le.Uint32(buf[off:]))
	}
	readVec3 := func(off int) Vec3 {
		return Vec3{X: readF32(off), Y: readF32(off + 4), Z: readF32(off + 8)}
	}

	vc := int(int32(le.Uint32(buf[100:])))
	vertexOffset := int(int32(le.Uint32(buf[104:])))
	pointOffset := int(int32(le.Uint32(buf[108:])))
	ec := int(int32(le.Uint32(buf[112:])))
	edgeOffset := int(int32(le.Uint32(buf[116:])))
	fc := int(int32(le.Uint32(buf[120:])))
	planeOffset := int(int32(le.Uint32(buf[124:])))
	faceOffset := int(int32(le.Uint32(buf[128:])))
	soaVertexOffset := int(int32(le.Uint32(buf[132:])))
	soaNormalOffset := int(int32(le.Uint32(buf[136:])))
	edgeCosineOffset := int(int32(le.Uint32(buf[140:])))
	byteCount := int(int32(le.Uint32(buf[144:])))

	if byteCount < b3HullDataHeaderSize || byteCount > len(buf) || vc < 0 || ec < 0 || fc < 0 {
		return nil, false
	}

	soaVertexLen := 3 * b3GetHullSoaStride(vc)
	soaNormalLen := 3 * b3GetHullSoaStride(fc)
	cosineCount := ec / 2

	if vertexOffset < b3HullDataHeaderSize || int64(vertexOffset)+int64(vc) > int64(byteCount) ||
		pointOffset < b3HullDataHeaderSize || int64(pointOffset)+int64(vc)*12 > int64(byteCount) ||
		edgeOffset < b3HullDataHeaderSize || int64(edgeOffset)+int64(ec)*4 > int64(byteCount) ||
		planeOffset < b3HullDataHeaderSize || int64(planeOffset)+int64(fc)*16 > int64(byteCount) ||
		faceOffset < b3HullDataHeaderSize || int64(faceOffset)+int64(fc) > int64(byteCount) ||
		soaVertexOffset < b3HullDataHeaderSize || int64(soaVertexOffset)+int64(soaVertexLen)*4 > int64(byteCount) ||
		soaNormalOffset < b3HullDataHeaderSize || int64(soaNormalOffset)+int64(soaNormalLen)*4 > int64(byteCount) ||
		edgeCosineOffset < b3HullDataHeaderSize || int64(edgeCosineOffset)+int64(cosineCount)*4 > int64(byteCount) {
		return nil, false
	}

	hull := &HullData{
		Version:     version,
		Hash:        le.Uint64(buf[8:]),
		AABB:        AABB{LowerBound: readVec3(16), UpperBound: readVec3(28)},
		SurfaceArea: readF32(40),
		Volume:      readF32(44),
		InnerRadius: readF32(48),
		Center:      readVec3(52),
		CentralInertia: Matrix3{
			CX: readVec3(64),
			CY: readVec3(76),
			CZ: readVec3(88),
		},
		VertexCount: int32(vc),
		EdgeCount:   int32(ec),
		FaceCount:   int32(fc),
		ByteCount:   int32(byteCount),
		Vertices:    make([]HullVertex, vc),
		Points:      make([]Vec3, vc),
		Edges:       make([]HullHalfEdge, ec),
		Planes:      make([]Plane, fc),
		Faces:       make([]HullFace, fc),
		SoaVertices: make([]float32, soaVertexLen),
		SoaNormals:  make([]float32, soaNormalLen),
		EdgeCosines: make([]float32, cosineCount),
	}

	for i := 0; i < vc; i++ {
		hull.Vertices[i].Edge = buf[vertexOffset+i]
		hull.Points[i] = readVec3(pointOffset + i*12)
	}
	for i := 0; i < ec; i++ {
		off := edgeOffset + i*4
		hull.Edges[i] = HullHalfEdge{
			Next:   buf[off+0],
			Twin:   buf[off+1],
			Origin: buf[off+2],
			Face:   buf[off+3],
		}
	}
	for i := 0; i < fc; i++ {
		off := planeOffset + i*16
		hull.Planes[i] = Plane{
			Normal: readVec3(off),
			Offset: readF32(off + 12),
		}
		hull.Faces[i].Edge = buf[faceOffset+i]
	}
	for i := 0; i < soaVertexLen; i++ {
		hull.SoaVertices[i] = readF32(soaVertexOffset + i*4)
	}
	for i := 0; i < soaNormalLen; i++ {
		hull.SoaNormals[i] = readF32(soaNormalOffset + i*4)
	}
	for i := 0; i < cosineCount; i++ {
		hull.EdgeCosines[i] = readF32(edgeCosineOffset + i*4)
	}

	return hull, true
}

func b3CloneMeshData(src *MeshData) *MeshData {
	if src == nil {
		return nil
	}
	dst := *src
	dst.Nodes = append([]MeshNode(nil), src.Nodes...)
	dst.Vertices = append([]Vec3(nil), src.Vertices...)
	dst.Triangles = append([]MeshTriangle(nil), src.Triangles...)
	dst.MaterialIndices = append([]uint8(nil), src.MaterialIndices...)
	dst.Flags = append([]uint8(nil), src.Flags...)
	dst.EdgeAngles = append([]int8(nil), src.EdgeAngles...)
	dst.VertexFlags = append([]uint8(nil), src.VertexFlags...)
	dst.VertexRing = append([]byte(nil), src.VertexRing...)
	dst.VertexRingHdrs = append([]b3MeshVertexRing(nil), src.VertexRingHdrs...)
	dst.VertexRingData = append([]int8(nil), src.VertexRingData...)
	return &dst
}

// CreateCompound bakes capsules, hulls, meshes, and spheres into a single immutable CompoundData.
func CreateCompound(def *CompoundDef) *CompoundData {
	capsuleCount := len(def.Capsules)
	hullCount := len(def.Hulls)
	meshCount := len(def.Meshes)
	sphereCount := len(def.Spheres)

	convexCount := capsuleCount + hullCount + sphereCount
	shapeCount := convexCount + meshCount

	if shapeCount >= MaxChildShapes {
		b3Assert(false, "shapeCount < MaxChildShapes")
		return nil
	}

	tree := DynamicTreeCreate(shapeCount)
	defer DynamicTreeDestroy(&tree)

	childIndex := 0

	// Instances.
	capsuleInstances := make([]CompoundCapsule, capsuleCount)
	hullInstances := make([]b3HullInstance, hullCount)
	meshInstances := make([]b3MeshInstance, meshCount)
	sphereInstances := make([]CompoundSphere, sphereCount)

	// Determine material capacity.
	materialCapacity := convexCount
	for i := 0; i < meshCount; i++ {
		b3Assert(len(def.Meshes[i].Materials) > 0, "mesh materialCount > 0")
		materialCapacity += len(def.Meshes[i].Materials)
	}

	// Material map for material sharing.
	materialMap := make(map[b3MaterialKey]int, materialCapacity)
	materials := make([]SurfaceMaterial, 0, materialCapacity)

	getOrAddMaterial := func(mat SurfaceMaterial) uint16 {
		key := b3MakeMaterialKey(mat)
		if idx, ok := materialMap[key]; ok {
			return uint16(idx)
		}
		idx := len(materials)
		materialMap[key] = idx
		materials = append(materials, mat)
		return uint16(idx)
	}

	meshMaterialTotal := materialCapacity - convexCount
	meshMaterialStaging := make([]uint16, 0, meshMaterialTotal)

	// Capsules.
	for i := 0; i < capsuleCount; i++ {
		capsuleDef := &def.Capsules[i]
		capsuleInstances[i].Capsule = capsuleDef.Capsule
		capsuleInstances[i].MaterialIndex = getOrAddMaterial(capsuleDef.Material)

		aabb := ComputeCapsuleAABB(&capsuleDef.Capsule, TransformIdentity)
		DynamicTreeCreateProxy(&tree, aabb, ^uint64(0), uint64(childIndex))
		childIndex++
	}

	// Hulls.
	sharedHulls := make([]b3SharedHull, 0, hullCount)
	if hullCount > 0 {
		var hullMap b3HullMap
		b3HullMapInit(&hullMap)
		b3HullMapReserve(&hullMap, hullCount)

		for i := 0; i < hullCount; i++ {
			hullDef := &def.Hulls[i]
			hull := hullDef.Hull
			aabb := ComputeHullAABB(hull, hullDef.Transform)
			DynamicTreeCreateProxy(&tree, aabb, ^uint64(0), uint64(childIndex))
			childIndex++

			hullInstances[i].materialIndex = getOrAddMaterial(hullDef.Material)
			hullInstances[i].transform = hullDef.Transform

			// Look for an existing matching hull.
			entry := b3HullMapGetOrInsert(&hullMap, hull, len(sharedHulls))
			sharedHullIndex := entry.Val

			// The byte offset isn't known yet, so store the index of the shared hull.
			hullInstances[i].hullOffset = uint32(sharedHullIndex)

			if sharedHullIndex == len(sharedHulls) {
				sharedHulls = append(sharedHulls, b3SharedHull{
					hull:       hull,
					hullOffset: NullIndex,
				})
			}
		}

		b3HullMapCleanup(&hullMap)
	}

	// Meshes.
	sharedMeshes := make([]b3SharedMesh, 0, meshCount)
	if meshCount > 0 {
		meshBuckets := make(map[uint64][]int, meshCount)

		for i := 0; i < meshCount; i++ {
			meshDef := &def.Meshes[i]
			meshData := meshDef.MeshData
			aabb := ComputeMeshAABB(meshData, meshDef.Transform, meshDef.Scale)
			DynamicTreeCreateProxy(&tree, aabb, ^uint64(0), uint64(childIndex))
			childIndex++

			b3Assert(int(meshData.MaterialCount) == len(meshDef.Materials), "meshData.MaterialCount == len(meshDef.Materials)")

			meshMaterialStart := len(meshMaterialStaging)
			for j := 0; j < len(meshDef.Materials); j++ {
				meshMaterialStaging = append(meshMaterialStaging, getOrAddMaterial(meshDef.Materials[j]))
			}

			// Look for an existing matching mesh by hash + structural equality.
			h := b3HashMeshData(meshData)
			sharedMeshIndex := NullIndex
			for _, candidate := range meshBuckets[h] {
				if b3CompareMeshData(sharedMeshes[candidate].meshData, meshData) {
					sharedMeshIndex = candidate
					break
				}
			}
			if sharedMeshIndex == NullIndex {
				sharedMeshIndex = len(sharedMeshes)
				sharedMeshes = append(sharedMeshes, b3SharedMesh{
					meshData:   meshData,
					meshOffset: NullIndex,
				})
				meshBuckets[h] = append(meshBuckets[h], sharedMeshIndex)
			}

			meshInstances[i].transform = meshDef.Transform
			meshInstances[i].scale = meshDef.Scale
			meshInstances[i].materialOffset = uint32(meshMaterialStart)
			meshInstances[i].materialCount = uint32(len(meshDef.Materials))
			meshInstances[i].meshOffset = uint32(sharedMeshIndex)
		}
	}

	// Spheres.
	for i := 0; i < sphereCount; i++ {
		sphereDef := &def.Spheres[i]
		sphereInstances[i].Sphere = sphereDef.Sphere
		sphereInstances[i].MaterialIndex = getOrAddMaterial(sphereDef.Material)

		aabb := ComputeSphereAABB(&sphereDef.Sphere, TransformIdentity)
		DynamicTreeCreateProxy(&tree, aabb, ^uint64(0), uint64(childIndex))
		childIndex++
	}

	materialCount := len(materials)
	sharedHullCount := len(sharedHulls)
	sharedMeshCount := len(sharedMeshes)

	b3Assert(materialCount <= materialCapacity, "materialCount <= materialCapacity")
	b3Assert(materialCount <= math.MaxUint16, "materialCount <= MaxUint16")
	b3Assert(tree.ProxyCount > 0, "tree.ProxyCount > 0")

	DynamicTreeRebuild(&tree, true)

	// Compute C17-identical byte offsets for Serialized blob.
	nodeCount := int(tree.NodeEnd)
	byteCount := b3AlignUp8(b3CompoundHeaderSize)
	nodeOffset := int(byteCount)
	byteCount += b3AlignUp8(uint64(nodeCount) * b3TreeNodeByteSize)
	materialOffset := int(byteCount)
	byteCount += b3AlignUp8(uint64(materialCount) * b3SurfaceMatByteSize)
	capsuleOffset := int(byteCount)
	byteCount += b3AlignUp8(uint64(capsuleCount) * b3CompoundCapByteSize)

	hullArrayOffset := int(byteCount)
	byteCount += b3AlignUp8(uint64(hullCount) * b3HullInstanceByteSize)

	for i := 0; i < sharedHullCount; i++ {
		sharedHulls[i].hullOffset = int(byteCount)
		sharedHulls[i].bytes = b3SerializeHullBytes(sharedHulls[i].hull, true)
		byteCount += b3AlignUp8(uint64(len(sharedHulls[i].bytes)))
	}

	meshArrayOffset := int(byteCount)
	byteCount += b3AlignUp8(uint64(meshCount) * b3MeshInstanceByteSize)

	meshMaterialMapOffset := int(byteCount)
	byteCount += b3AlignUp8(uint64(len(meshMaterialStaging)) * 2)

	for i := 0; i < sharedMeshCount; i++ {
		sharedMeshes[i].meshOffset = int(byteCount)
		sharedMeshes[i].bytes = b3SerializeMeshBytes(sharedMeshes[i].meshData)
		byteCount += b3AlignUp8(uint64(len(sharedMeshes[i].bytes)))
	}

	sphereOffset := int(byteCount)
	byteCount += b3AlignUp8(uint64(sphereCount) * b3CompoundSphByteSize)

	// Serialize binary blob matching C17 b3CompoundData layout.
	buf := make([]byte, byteCount)
	le := binary.LittleEndian

	putF32 := func(off int, v float32) {
		le.PutUint32(buf[off:], math.Float32bits(v))
	}
	putVec3 := func(off int, v Vec3) {
		putF32(off+0, v.X)
		putF32(off+4, v.Y)
		putF32(off+8, v.Z)
	}
	putQuat := func(off int, q Quat) {
		putVec3(off+0, q.V)
		putF32(off+12, q.S)
	}
	putTransform := func(off int, xf Transform) {
		putVec3(off+0, xf.P)
		putQuat(off+12, xf.Q)
	}

	bounds := DynamicTreeGetRootBounds(&tree)
	treeHeight := DynamicTreeGetHeight(&tree)

	// Header (96 bytes).
	le.PutUint64(buf[0:], CompoundVersion)
	le.PutUint32(buf[8:], uint32(int32(byteCount)))
	putVec3(12, bounds.LowerBound)
	putVec3(24, bounds.UpperBound)
	le.PutUint32(buf[36:], uint32(int32(treeHeight)))
	le.PutUint32(buf[40:], uint32(int32(nodeOffset)))
	le.PutUint32(buf[44:], uint32(int32(nodeCount)))
	le.PutUint32(buf[48:], uint32(int32(materialOffset)))
	le.PutUint32(buf[52:], uint32(int32(materialCount)))
	le.PutUint32(buf[56:], uint32(int32(capsuleOffset)))
	le.PutUint32(buf[60:], uint32(int32(capsuleCount)))
	le.PutUint32(buf[64:], uint32(int32(hullArrayOffset)))
	le.PutUint32(buf[68:], uint32(int32(hullCount)))
	le.PutUint32(buf[72:], uint32(int32(sharedHullCount)))
	le.PutUint32(buf[76:], uint32(int32(meshArrayOffset)))
	le.PutUint32(buf[80:], uint32(int32(meshCount)))
	le.PutUint32(buf[84:], uint32(int32(sharedMeshCount)))
	le.PutUint32(buf[88:], uint32(int32(sphereOffset)))
	le.PutUint32(buf[92:], uint32(int32(sphereCount)))

	// Tree nodes.
	nodes := make([]TreeNode, nodeCount)
	copy(nodes, tree.Nodes[:nodeCount])
	for i := 0; i < nodeCount; i++ {
		off := nodeOffset + i*b3TreeNodeByteSize
		n := nodes[i]
		putVec3(off+0, n.AABB.LowerBound)
		putVec3(off+12, n.AABB.UpperBound)
		le.PutUint32(buf[off+24:], n.FlagIndex)
		le.PutUint32(buf[off+28:], uint32(n.Height))
	}

	// Materials.
	b3Assert(materialCount > 0, "materialCount > 0")
	for i := 0; i < materialCount; i++ {
		off := materialOffset + i*b3SurfaceMatByteSize
		m := materials[i]
		putF32(off+0, m.Friction)
		putF32(off+4, m.Restitution)
		putF32(off+8, m.RollingResistance)
		putVec3(off+12, m.TangentVelocity)
		le.PutUint64(buf[off+24:], m.UserMaterialId)
		le.PutUint32(buf[off+32:], m.CustomColor)
		le.PutUint32(buf[off+36:], m.Padding)
	}

	// Capsules.
	for i := 0; i < capsuleCount; i++ {
		off := capsuleOffset + i*b3CompoundCapByteSize
		c := capsuleInstances[i]
		putVec3(off+0, c.Capsule.Center1)
		putVec3(off+12, c.Capsule.Center2)
		putF32(off+24, c.Capsule.Radius)
		le.PutUint16(buf[off+28:], c.MaterialIndex)
	}

	// Hulls (deep-copy shared hulls so compound is self-contained without double-tracking allocations).
	clonedSharedHulls := make([]*HullData, sharedHullCount)
	for i := 0; i < sharedHullCount; i++ {
		h, ok := b3DeserializeHullBytes(sharedHulls[i].bytes)
		b3Assert(ok, "b3DeserializeHullBytes succeeded")
		clonedSharedHulls[i] = h
		copy(buf[sharedHulls[i].hullOffset:], sharedHulls[i].bytes)
	}

	compoundHulls := make([]CompoundHull, hullCount)
	for i := 0; i < hullCount; i++ {
		sharedIndex := int(hullInstances[i].hullOffset)
		b3Assert(0 <= sharedIndex && sharedIndex < sharedHullCount, "sharedHullIndex in range")
		hullInstances[i].hullOffset = uint32(sharedHulls[sharedIndex].hullOffset)

		compoundHulls[i] = CompoundHull{
			Hull:          clonedSharedHulls[sharedIndex],
			Transform:     hullInstances[i].transform,
			MaterialIndex: hullInstances[i].materialIndex,
		}

		off := hullArrayOffset + i*b3HullInstanceByteSize
		putTransform(off+0, hullInstances[i].transform)
		le.PutUint32(buf[off+28:], hullInstances[i].hullOffset)
		le.PutUint16(buf[off+32:], hullInstances[i].materialIndex)
	}

	// Meshes (clone shared meshes so compound is self-contained).
	clonedSharedMeshes := make([]*MeshData, sharedMeshCount)
	for i := 0; i < sharedMeshCount; i++ {
		clonedSharedMeshes[i] = b3CloneMeshData(sharedMeshes[i].meshData)
		copy(buf[sharedMeshes[i].meshOffset:], sharedMeshes[i].bytes)
	}

	meshMaterialCopy := append([]uint16(nil), meshMaterialStaging...)
	for i := 0; i < len(meshMaterialCopy); i++ {
		le.PutUint16(buf[meshMaterialMapOffset+i*2:], meshMaterialCopy[i])
	}

	compoundMeshes := make([]CompoundMesh, meshCount)
	for i := 0; i < meshCount; i++ {
		sharedIndex := int(meshInstances[i].meshOffset)
		b3Assert(0 <= sharedIndex && sharedIndex < sharedMeshCount, "sharedMeshIndex in range")
		meshInstances[i].meshOffset = uint32(sharedMeshes[sharedIndex].meshOffset)

		materialStart := int(meshInstances[i].materialOffset)
		matCount := int(meshInstances[i].materialCount)
		meshInstances[i].materialOffset = uint32(meshMaterialMapOffset) + uint32(materialStart)*2

		compoundMeshes[i] = CompoundMesh{
			MeshData:        clonedSharedMeshes[sharedIndex],
			Transform:       meshInstances[i].transform,
			Scale:           meshInstances[i].scale,
			MaterialIndices: meshMaterialCopy[materialStart : materialStart+matCount],
		}

		off := meshArrayOffset + i*b3MeshInstanceByteSize
		putTransform(off+0, meshInstances[i].transform)
		putVec3(off+28, meshInstances[i].scale)
		le.PutUint32(buf[off+40:], meshInstances[i].meshOffset)
		le.PutUint32(buf[off+44:], meshInstances[i].materialOffset)
		le.PutUint32(buf[off+48:], meshInstances[i].materialCount)
	}

	// Spheres.
	for i := 0; i < sphereCount; i++ {
		off := sphereOffset + i*b3CompoundSphByteSize
		s := sphereInstances[i]
		putVec3(off+0, s.Sphere.Center)
		putF32(off+12, s.Sphere.Radius)
		le.PutUint16(buf[off+16:], s.MaterialIndex)
	}

	compound := &CompoundData{
		Version:         CompoundVersion,
		ByteCount:       int(byteCount),
		Bounds:          bounds,
		TreeHeight:      treeHeight,
		NodeCount:       nodeCount,
		MaterialCount:   materialCount,
		CapsuleCount:    capsuleCount,
		HullCount:       hullCount,
		SharedHullCount: sharedHullCount,
		MeshCount:       meshCount,
		SharedMeshCount: sharedMeshCount,
		SphereCount:     sphereCount,
		Nodes:           nodes,
		Materials:       materials,
		Capsules:        capsuleInstances,
		Hulls:           compoundHulls,
		SharedHulls:     clonedSharedHulls,
		Meshes:          compoundMeshes,
		SharedMeshes:    clonedSharedMeshes,
		Spheres:         sphereInstances,
		Serialized:      buf,
	}

	b3TrackAlloc(int64(compound.ByteCount))
	return compound
}

// DestroyCompound releases allocation accounting for a CompoundData.
func DestroyCompound(compound *CompoundData) {
	if compound == nil {
		return
	}
	b3TrackFree(int64(compound.ByteCount))
}

// ValidateCompound validates a serialized CompoundData buffer without modifying it and
// returns a reconstructed CompoundData on success, or nil if invalid or corrupted.
func ValidateCompound(bytes []byte) *CompoundData {
	byteCount := len(bytes)
	if bytes == nil || byteCount < b3CompoundHeaderSize {
		return nil
	}

	le := binary.LittleEndian

	version := le.Uint64(bytes[0:])
	if version != CompoundVersion {
		return nil
	}

	declaredByteCount := int(int32(le.Uint32(bytes[8:])))
	if declaredByteCount != byteCount {
		return nil
	}

	readF32 := func(off int) float32 {
		return math.Float32frombits(le.Uint32(bytes[off:]))
	}
	readVec3 := func(off int) Vec3 {
		return Vec3{X: readF32(off), Y: readF32(off + 4), Z: readF32(off + 8)}
	}
	readQuat := func(off int) Quat {
		return Quat{V: readVec3(off), S: readF32(off + 12)}
	}
	readTransform := func(off int) Transform {
		return Transform{P: readVec3(off), Q: readQuat(off + 12)}
	}

	bounds := AABB{LowerBound: readVec3(12), UpperBound: readVec3(24)}
	treeHeight := int(int32(le.Uint32(bytes[36:])))
	nodeOffset := int(int32(le.Uint32(bytes[40:])))
	nodeCount := int(int32(le.Uint32(bytes[44:])))
	materialOffset := int(int32(le.Uint32(bytes[48:])))
	materialCount := int(int32(le.Uint32(bytes[52:])))
	capsuleOffset := int(int32(le.Uint32(bytes[56:])))
	capsuleCount := int(int32(le.Uint32(bytes[60:])))
	hullOffset := int(int32(le.Uint32(bytes[64:])))
	hullCount := int(int32(le.Uint32(bytes[68:])))
	sharedHullCount := int(int32(le.Uint32(bytes[72:])))
	meshOffset := int(int32(le.Uint32(bytes[76:])))
	meshCount := int(int32(le.Uint32(bytes[80:])))
	sharedMeshCount := int(int32(le.Uint32(bytes[84:])))
	sphereOffset := int(int32(le.Uint32(bytes[88:])))
	sphereCount := int(int32(le.Uint32(bytes[92:])))

	if nodeOffset < b3CompoundHeaderSize || (nodeOffset&7) != 0 {
		return nil
	}
	if nodeCount < 2 {
		return nil
	}
	nodeEnd := int64(nodeOffset) + int64(nodeCount)*b3TreeNodeByteSize
	if nodeEnd > int64(byteCount) {
		return nil
	}

	if materialCount < 0 || capsuleCount < 0 || hullCount < 0 || sharedHullCount < 0 ||
		meshCount < 0 || sharedMeshCount < 0 || sphereCount < 0 {
		return nil
	}
	if materialCount > 0 && (materialOffset < b3CompoundHeaderSize || int64(materialOffset)+int64(materialCount)*b3SurfaceMatByteSize > int64(byteCount)) {
		return nil
	}
	if capsuleCount > 0 && (capsuleOffset < b3CompoundHeaderSize || int64(capsuleOffset)+int64(capsuleCount)*b3CompoundCapByteSize > int64(byteCount)) {
		return nil
	}
	if hullCount > 0 && (hullOffset < b3CompoundHeaderSize || int64(hullOffset)+int64(hullCount)*b3HullInstanceByteSize > int64(byteCount)) {
		return nil
	}
	if meshCount > 0 && (meshOffset < b3CompoundHeaderSize || int64(meshOffset)+int64(meshCount)*b3MeshInstanceByteSize > int64(byteCount)) {
		return nil
	}
	if sphereCount > 0 && (sphereOffset < b3CompoundHeaderSize || int64(sphereOffset)+int64(sphereCount)*b3CompoundSphByteSize > int64(byteCount)) {
		return nil
	}

	// Reconstruct nodes.
	nodes := make([]TreeNode, nodeCount)
	for i := 0; i < nodeCount; i++ {
		off := nodeOffset + i*b3TreeNodeByteSize
		nodes[i] = TreeNode{
			AABB:      AABB{LowerBound: readVec3(off), UpperBound: readVec3(off + 12)},
			FlagIndex: le.Uint32(bytes[off+24:]),
			Height:    int32(le.Uint32(bytes[off+28:])),
		}
	}

	// Reconstruct materials.
	materials := make([]SurfaceMaterial, materialCount)
	for i := 0; i < materialCount; i++ {
		off := materialOffset + i*b3SurfaceMatByteSize
		materials[i] = SurfaceMaterial{
			Friction:          readF32(off + 0),
			Restitution:       readF32(off + 4),
			RollingResistance: readF32(off + 8),
			TangentVelocity:   readVec3(off + 12),
			UserMaterialId:    le.Uint64(bytes[off+24:]),
			CustomColor:       le.Uint32(bytes[off+32:]),
			Padding:           le.Uint32(bytes[off+36:]),
		}
	}

	// Reconstruct capsules.
	capsules := make([]CompoundCapsule, capsuleCount)
	for i := 0; i < capsuleCount; i++ {
		off := capsuleOffset + i*b3CompoundCapByteSize
		capsules[i] = CompoundCapsule{
			Capsule: Capsule{
				Center1: readVec3(off + 0),
				Center2: readVec3(off + 12),
				Radius:  readF32(off + 24),
			},
			MaterialIndex: le.Uint16(bytes[off+28:]),
		}
	}

	// Reconstruct hulls & deduplicated shared hulls by offset.
	hulls := make([]CompoundHull, hullCount)
	sharedHullByOffset := make(map[uint32]*HullData, sharedHullCount)
	sharedHulls := make([]*HullData, 0, sharedHullCount)
	minHullDataOffset := int64(hullOffset) + int64(hullCount)*b3HullInstanceByteSize
	for i := 0; i < hullCount; i++ {
		off := hullOffset + i*b3HullInstanceByteSize
		xf := readTransform(off + 0)
		hOff := le.Uint32(bytes[off+28:])
		matIdx := le.Uint16(bytes[off+32:])

		if int64(hOff) < minHullDataOffset || int64(hOff) >= int64(byteCount) {
			return nil
		}
		h, ok := sharedHullByOffset[hOff]
		if !ok {
			var valid bool
			h, valid = b3DeserializeHullBytes(bytes[hOff:])
			if !valid {
				return nil
			}
			sharedHullByOffset[hOff] = h
			sharedHulls = append(sharedHulls, h)
		}
		hulls[i] = CompoundHull{
			Hull:          h,
			Transform:     xf,
			MaterialIndex: matIdx,
		}
	}

	// Reconstruct meshes & deduplicated shared meshes by offset.
	meshes := make([]CompoundMesh, meshCount)
	sharedMeshByOffset := make(map[uint32]*MeshData, sharedMeshCount)
	sharedMeshes := make([]*MeshData, 0, sharedMeshCount)
	minMeshDataOffset := int64(meshOffset) + int64(meshCount)*b3MeshInstanceByteSize
	for i := 0; i < meshCount; i++ {
		off := meshOffset + i*b3MeshInstanceByteSize
		xf := readTransform(off + 0)
		scale := readVec3(off + 28)
		mOff := le.Uint32(bytes[off+40:])
		matOff := le.Uint32(bytes[off+44:])
		matCount := le.Uint32(bytes[off+48:])

		if int64(mOff) < minMeshDataOffset || int64(mOff) >= int64(byteCount) {
			return nil
		}
		if int64(matOff) < minMeshDataOffset || int64(matOff)+int64(matCount)*2 > int64(byteCount) {
			return nil
		}

		m, ok := sharedMeshByOffset[mOff]
		if !ok {
			var valid bool
			m, valid = b3DeserializeMeshBytes(bytes[mOff:])
			if !valid {
				return nil
			}
			sharedMeshByOffset[mOff] = m
			sharedMeshes = append(sharedMeshes, m)
		}

		matIndices := make([]uint16, matCount)
		for j := 0; j < int(matCount); j++ {
			matIndices[j] = le.Uint16(bytes[int(matOff)+j*2:])
		}
		meshes[i] = CompoundMesh{
			MeshData:        m,
			Transform:       xf,
			Scale:           scale,
			MaterialIndices: matIndices,
		}
	}

	// Reconstruct spheres.
	spheres := make([]CompoundSphere, sphereCount)
	for i := 0; i < sphereCount; i++ {
		off := sphereOffset + i*b3CompoundSphByteSize
		spheres[i] = CompoundSphere{
			Sphere: Sphere{
				Center: readVec3(off + 0),
				Radius: readF32(off + 12),
			},
			MaterialIndex: le.Uint16(bytes[off+16:]),
		}
	}

	return &CompoundData{
		Version:         version,
		ByteCount:       byteCount,
		Bounds:          bounds,
		TreeHeight:      treeHeight,
		NodeCount:       nodeCount,
		MaterialCount:   materialCount,
		CapsuleCount:    capsuleCount,
		HullCount:       hullCount,
		SharedHullCount: sharedHullCount,
		MeshCount:       meshCount,
		SharedMeshCount: sharedMeshCount,
		SphereCount:     sphereCount,
		Nodes:           nodes,
		Materials:       materials,
		Capsules:        capsules,
		Hulls:           hulls,
		SharedHulls:     sharedHulls,
		Meshes:          meshes,
		SharedMeshes:    sharedMeshes,
		Spheres:         spheres,
		Serialized:      bytes,
	}
}

// ComputeCompoundAABB computes the world-space AABB of a transformed compound.
func ComputeCompoundAABB(shape *CompoundData, transform Transform) AABB {
	return AABBTransform(transform, shape.Bounds)
}

type b3CompoundOverlapContext struct {
	compound *CompoundData
	// proxy in the compound frame
	proxy   ShapeProxy
	overlap bool
}

func b3CompoundOverlapCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId
	childIndex := int(userData)
	overlapContext := context.(*b3CompoundOverlapContext)
	child := GetCompoundChild(overlapContext.compound, childIndex)

	overlap := false
	switch child.Type {
	case CapsuleShape:
		overlap = OverlapCapsule(&child.Capsule, child.Transform, &overlapContext.proxy)
	case HullShape:
		overlap = OverlapHull(child.Hull, child.Transform, &overlapContext.proxy)
	case MeshShape:
		overlap = OverlapMesh(&child.Mesh, child.Transform, &overlapContext.proxy)
	case SphereShape:
		overlap = OverlapSphere(&child.Sphere, child.Transform, &overlapContext.proxy)
	default:
		b3Assert(false, "unsupported child shape type in OverlapCompound")
	}

	if overlap {
		// Done.
		overlapContext.overlap = true
		return false
	}

	// Continue the query if there is no overlap.
	return true
}

// OverlapCompound tests whether a shape proxy overlaps a transformed compound.
func OverlapCompound(shape *CompoundData, shapeTransform Transform, proxy *ShapeProxy) bool {
	b3Assert(0 < len(proxy.Points) && len(proxy.Points) <= MaxShapeCastPoints, "0 < proxy.count <= MaxShapeCastPoints")

	// Use local proxy.
	var buffer [MaxShapeCastPoints]Vec3
	context := b3CompoundOverlapContext{
		compound: shape,
		proxy:    b3MakeLocalProxyBuf(proxy, shapeTransform, buffer[:]),
		overlap:  false,
	}

	aabb := b3ComputeLocalProxyAABB(&context.proxy)

	// This query must be in the compound frame.
	view := b3GetCompoundTreeView(shape)
	b3TreeViewQuery(&view, aabb, ^uint64(0), false, b3CompoundOverlapCallback, &context)

	return context.overlap
}

type b3CompoundCastContext struct {
	compound *CompoundData
	output   *CastOutput
	// origin of the shape cast, the box cast callback only carries the advancing fraction
	shapeInput *ShapeCastInput
}

func b3CompoundRayCastCallback(input *RayCastInput, proxyId int, userData uint64, context any) float32 {
	_ = proxyId
	castContext := context.(*b3CompoundCastContext)
	compound := castContext.compound

	childIndex := int(userData)
	var material [1]uint16
	child := b3CompoundChild(compound, childIndex, &material)

	// Get the input in child local space.
	localInput := *input
	localInput.Origin = InvTransformPoint(child.Transform, input.Origin)
	localInput.Translation = InvRotateVector(child.Transform.Q, input.Translation)

	var output CastOutput

	switch child.Type {
	case CapsuleShape:
		output = RayCastCapsule(&child.Capsule, &localInput)
		output.MaterialIndex = int(child.MaterialIndices[0])

	case HullShape:
		output = RayCastHull(child.Hull, &localInput)
		output.MaterialIndex = int(child.MaterialIndices[0])

	case MeshShape:
		output = RayCastMesh(&child.Mesh, &localInput)
		b3Assert(0 <= output.MaterialIndex && output.MaterialIndex < len(child.MaterialIndices), "mesh materialIndex in range")
		output.MaterialIndex = int(child.MaterialIndices[output.MaterialIndex])

	case SphereShape:
		output = RayCastSphere(&child.Sphere, &localInput)
		output.MaterialIndex = int(child.MaterialIndices[0])

	default:
		b3Assert(false, "unsupported child shape type in RayCastCompound")
	}

	if output.Hit {
		output.Point = TransformPoint(child.Transform, output.Point)
		output.Normal = RotateVector(child.Transform.Q, output.Normal)
		output.ChildIndex = childIndex
		*castContext.output = output
		return output.Fraction
	}

	return input.MaxFraction
}

// RayCastCompound performs a ray cast against a compound in its local frame.
func RayCastCompound(shape *CompoundData, input *RayCastInput) CastOutput {
	var scratch b3CompoundRayScratch
	return scratch.cast(shape, input)
}

// A compound traverses a second tree inside the world's ray callback. Its
// callback input must be distinct from the outer tree's active ray.
type b3CompoundRayScratch struct {
	context b3CompoundCastContext
	input   RayCastInput
	result  CastOutput
}

func (s *b3CompoundRayScratch) cast(shape *CompoundData, input *RayCastInput) CastOutput {
	s.result = CastOutput{}
	s.context = b3CompoundCastContext{compound: shape, output: &s.result}
	view := b3GetCompoundTreeView(shape)
	b3RayCastTreeView(&view, input, ^uint64(0), false, b3CompoundRayCastCallback, &s.context, false, false, &s.input)
	s.context = b3CompoundCastContext{}
	return s.result
}

func b3CompoundShapeCastCallback(input *BoxCastInput, proxyId int, userData uint64, context any) float32 {
	_ = proxyId
	castContext := context.(*b3CompoundCastContext)
	compound := castContext.compound
	shapeInput := castContext.shapeInput

	childIndex := int(userData)
	child := GetCompoundChild(compound, childIndex)

	// Get the input in the child local space.
	var localPoints [MaxShapeCastPoints]Vec3
	localInput := ShapeCastInput{
		Proxy:       b3MakeLocalProxyBuf(&shapeInput.Proxy, child.Transform, localPoints[:]),
		Translation: InvRotateVector(child.Transform.Q, shapeInput.Translation),
		MaxFraction: input.MaxFraction,
		CanEncroach: shapeInput.CanEncroach,
	}

	var output CastOutput

	switch child.Type {
	case CapsuleShape:
		output = ShapeCastCapsule(&child.Capsule, &localInput)
		output.MaterialIndex = int(child.MaterialIndices[0])

	case HullShape:
		output = ShapeCastHull(child.Hull, &localInput)
		output.MaterialIndex = int(child.MaterialIndices[0])

	case MeshShape:
		output = ShapeCastMesh(&child.Mesh, &localInput)
		b3Assert(0 <= output.MaterialIndex && output.MaterialIndex < len(child.MaterialIndices), "mesh materialIndex in range")
		output.MaterialIndex = int(child.MaterialIndices[output.MaterialIndex])

	case SphereShape:
		output = ShapeCastSphere(&child.Sphere, &localInput)
		output.MaterialIndex = int(child.MaterialIndices[0])

	default:
		b3Assert(false, "unsupported child shape type in ShapeCastCompound")
	}

	if output.Hit {
		output.Point = TransformPoint(child.Transform, output.Point)
		output.Normal = RotateVector(child.Transform.Q, output.Normal)
		output.ChildIndex = childIndex
		*castContext.output = output
		return output.Fraction
	}

	return input.MaxFraction
}

// ShapeCastCompound performs a linear shape cast against a compound in its local frame.
func ShapeCastCompound(shape *CompoundData, input *ShapeCastInput) CastOutput {
	var result CastOutput

	if len(input.Proxy.Points) == 0 {
		return result
	}

	context := b3CompoundCastContext{
		compound:   shape,
		output:     &result,
		shapeInput: input,
	}

	// The compound tree is in the compound local frame, so the proxy box needs no origin offset.
	box := MakeAABB(input.Proxy.Points, input.Proxy.Radius)
	treeInput := BoxCastInput{
		Box:         box,
		Translation: input.Translation,
		MaxFraction: input.MaxFraction,
	}
	view := b3GetCompoundTreeView(shape)
	b3TreeViewBoxCast(&view, &treeInput, ^uint64(0), false, b3CompoundShapeCastCallback, &context)
	return result
}

type b3CompoundQueryContext struct {
	compound    *CompoundData
	fcn         CompoundQueryFcn
	userContext any
}

func b3CompoundTreeQueryCallback(proxyId int, userData uint64, treeContext any) bool {
	_ = proxyId
	context := treeContext.(*b3CompoundQueryContext)
	return context.fcn(context.compound, int(userData), context.userContext)
}

// QueryCompound invokes fcn for every child shape overlapping aabb in the compound frame.
func QueryCompound(compound *CompoundData, aabb AABB, fcn CompoundQueryFcn, context any) {
	compoundContext := b3CompoundQueryContext{
		compound:    compound,
		fcn:         fcn,
		userContext: context,
	}

	view := b3GetCompoundTreeView(compound)
	b3TreeViewQuery(&view, aabb, DefaultMaskBits, false, b3CompoundTreeQueryCallback, &compoundContext)
}

// b3MakeCompoundChildSweep builds a static sweep for a child shape in world space: xf = xfP * xfC.
func b3MakeCompoundChildSweep(compoundTransform, childTransform Transform) Sweep {
	xf := MulTransforms(compoundTransform, childTransform)
	return Sweep{
		LocalCenter: Vec3Zero,
		C1:          xf.P,
		C2:          xf.P,
		Q1:          xf.Q,
		Q2:          xf.Q,
	}
}

type b3CompoundMoverContext struct {
	compound      *CompoundData
	planes        []PlaneResult
	planeCapacity int
	planeCount    int
	mover         Capsule
}

func b3CompoundMoverCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId
	childIndex := int(userData)
	moverContext := context.(*b3CompoundMoverContext)
	child := GetCompoundChild(moverContext.compound, childIndex)

	// Transform mover to child space.
	localMover := Capsule{
		Center1: InvTransformPoint(child.Transform, moverContext.mover.Center1),
		Center2: InvTransformPoint(child.Transform, moverContext.mover.Center2),
		Radius:  moverContext.mover.Radius,
	}

	capacity := moverContext.planeCapacity - moverContext.planeCount
	b3Assert(capacity > 0, "capacity > 0")

	planes := moverContext.planes[moverContext.planeCount:moverContext.planeCapacity]
	planeCount := 0

	switch child.Type {
	case CapsuleShape:
		planeCount = b3CollideMoverAndCapsule(&planes[0], &child.Capsule, &localMover)
	case HullShape:
		planeCount = b3CollideMoverAndHull(&planes[0], child.Hull, &localMover)
	case MeshShape:
		planeCount = b3CollideMoverAndMesh(planes, &child.Mesh, &localMover)
	case SphereShape:
		planeCount = b3CollideMoverAndSphere(&planes[0], &child.Sphere, &localMover)
	default:
		b3Assert(false, "unsupported child shape type in b3CollideMoverAndCompound")
	}

	// Transform results back to shape space.
	for i := 0; i < planeCount; i++ {
		planes[i].Plane.Normal = RotateVector(child.Transform.Q, planes[i].Plane.Normal)
		planes[i].Point = TransformPoint(child.Transform, planes[i].Point)

		planes[i].ChildIndex = childIndex
		b3Assert(0 <= planes[i].MaterialIndex && planes[i].MaterialIndex < len(child.MaterialIndices), "plane materialIndex in range")
		planes[i].MaterialIndex = int(child.MaterialIndices[planes[i].MaterialIndex])
	}

	moverContext.planeCount += planeCount

	// Continue query while there is room for more planes.
	return moverContext.planeCount < moverContext.planeCapacity
}

// b3CollideMoverAndCompound collides a capsule character mover against a compound shape.
func b3CollideMoverAndCompound(planes []PlaneResult, capacity int, shape *CompoundData, mover *Capsule) int {
	if capacity > len(planes) {
		capacity = len(planes)
	}
	if capacity <= 0 {
		return 0
	}

	context := b3CompoundMoverContext{
		compound:      shape,
		planes:        planes,
		planeCapacity: capacity,
		planeCount:    0,
		mover:         *mover,
	}

	r := Vec3{X: mover.Radius, Y: mover.Radius, Z: mover.Radius}
	aabb := AABB{
		LowerBound: Sub(Min(mover.Center1, mover.Center2), r),
		UpperBound: Add(Max(mover.Center1, mover.Center2), r),
	}

	view := b3GetCompoundTreeView(shape)
	b3TreeViewQuery(&view, aabb, ^uint64(0), false, b3CompoundMoverCallback, &context)

	return context.planeCount
}
