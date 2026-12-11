// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// Separates the two things a repeated hash can mean. Identical bytes repeating is normal, since
// distinct generator parameters can still bake to the same geometry. Distinct bytes sharing a hash
// is the failure this file exists to catch, so the invariant under test is that different content
// gets different digests, never that different parameters do.
//
// Zero doubles as "no collision", since the hash reserves that value. Results are read back only
// after teardown so a failing test does not also dump a leak and bury which condition broke.
type hashEntry struct {
	hash  uint64
	bytes []byte
}

type hashProbe struct {
	set        b3HashSet
	entries    []hashEntry
	count      int
	capacity   int
	collision  uint64
	duplicates int
	sawZero    bool
	overflow   bool
}

type hashResult struct {
	collision  uint64
	count      int
	duplicates int
	sawZero    bool
	overflow   bool
}

func probeBegin(capacity int) hashProbe {
	return hashProbe{
		set:      b3CreateSet(int32(capacity)),
		entries:  make([]hashEntry, capacity),
		capacity: capacity,
	}
}

// Pass nil rawBytes when the caller builds provably distinct inputs, so any repeat is a collision by
// construction and there is nothing to compare against.
func probeAdd(probe *hashProbe, hash uint64, rawBytes []byte) {
	if hash == 0 {
		probe.sawZero = true
	}

	if probe.count == probe.capacity {
		probe.overflow = true
		return
	}

	if b3AddKey(&probe.set, hash) {
		sameContent := false
		if rawBytes != nil {
			for i := 0; i < probe.count; i++ {
				if probe.entries[i].hash != hash {
					continue
				}
				sameContent = bytes.Equal(probe.entries[i].bytes, rawBytes)
				break
			}
		}

		if sameContent {
			probe.duplicates++
		} else if probe.collision == 0 {
			probe.collision = hash
		}
	}

	entry := &probe.entries[probe.count]
	entry.hash = hash
	if rawBytes != nil {
		entry.bytes = append([]byte(nil), rawBytes...)
	} else {
		entry.bytes = nil
	}

	probe.count++
}

func probeEnd(probe *hashProbe) hashResult {
	result := hashResult{
		collision:  probe.collision,
		count:      probe.count,
		duplicates: probe.duplicates,
		sawZero:    probe.sawZero,
		overflow:   probe.overflow,
	}
	probe.entries = nil
	b3DestroySet(&probe.set)
	return result
}

func serializeHeightFieldBytes(hf *HeightFieldData) []byte {
	if hf == nil {
		return nil
	}
	columnCount := int(hf.ColumnCount)
	rowCount := int(hf.RowCount)
	heightCount := columnCount * rowCount
	cellCount := (columnCount - 1) * (rowCount - 1)
	triangleCount := 2 * cellCount

	byteCount := b3AlignUp8(b3HeightFieldDataHeaderSize)
	heightsOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(heightCount) * 2)
	materialOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(cellCount))
	flagsOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(triangleCount))
	vertexFlagOffset := int32(byteCount)
	vertexBitByteCount := (heightCount + 7) / 8
	byteCount += b3AlignUp8(uint64(vertexBitByteCount))

	buf := make([]byte, byteCount)
	binary.LittleEndian.PutUint64(buf[0:], hf.Version)
	binary.LittleEndian.PutUint64(buf[8:], hf.Hash)
	binary.LittleEndian.PutUint32(buf[16:], uint32(int32(byteCount)))
	binary.LittleEndian.PutUint32(buf[20:], math.Float32bits(hf.AABB.LowerBound.X))
	binary.LittleEndian.PutUint32(buf[24:], math.Float32bits(hf.AABB.LowerBound.Y))
	binary.LittleEndian.PutUint32(buf[28:], math.Float32bits(hf.AABB.LowerBound.Z))
	binary.LittleEndian.PutUint32(buf[32:], math.Float32bits(hf.AABB.UpperBound.X))
	binary.LittleEndian.PutUint32(buf[36:], math.Float32bits(hf.AABB.UpperBound.Y))
	binary.LittleEndian.PutUint32(buf[40:], math.Float32bits(hf.AABB.UpperBound.Z))
	binary.LittleEndian.PutUint32(buf[44:], math.Float32bits(hf.MinHeight))
	binary.LittleEndian.PutUint32(buf[48:], math.Float32bits(hf.MaxHeight))
	binary.LittleEndian.PutUint32(buf[52:], math.Float32bits(hf.HeightScale))
	binary.LittleEndian.PutUint32(buf[56:], math.Float32bits(hf.Scale.X))
	binary.LittleEndian.PutUint32(buf[60:], math.Float32bits(hf.Scale.Y))
	binary.LittleEndian.PutUint32(buf[64:], math.Float32bits(hf.Scale.Z))
	binary.LittleEndian.PutUint32(buf[68:], uint32(hf.ColumnCount))
	binary.LittleEndian.PutUint32(buf[72:], uint32(hf.RowCount))
	binary.LittleEndian.PutUint32(buf[76:], uint32(heightsOffset))
	binary.LittleEndian.PutUint32(buf[80:], uint32(materialOffset))
	binary.LittleEndian.PutUint32(buf[84:], uint32(flagsOffset))
	binary.LittleEndian.PutUint32(buf[88:], uint32(vertexFlagOffset))
	buf[92] = hf.Clockwise

	off := int(heightsOffset)
	for i := 0; i < heightCount; i++ {
		binary.LittleEndian.PutUint16(buf[off+2*i:], hf.CompressedHeights[i])
	}
	copy(buf[materialOffset:], hf.MaterialIndices[:cellCount])
	copy(buf[flagsOffset:], hf.Flags[:triangleCount])
	off = int(vertexFlagOffset)
	for i := 0; i < vertexBitByteCount; i++ {
		word := hf.VertexFlags[i>>3]
		buf[off+i] = byte(word >> (uint(i&7) * 8))
	}
	return buf
}

func serializeMeshBytes(mesh *MeshData) []byte {
	if mesh == nil {
		return nil
	}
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
	binary.LittleEndian.PutUint64(buf[0:], mesh.Version)
	binary.LittleEndian.PutUint64(buf[8:], mesh.Hash)
	binary.LittleEndian.PutUint32(buf[16:], uint32(int32(byteCount)))
	binary.LittleEndian.PutUint32(buf[20:], math.Float32bits(mesh.Bounds.LowerBound.X))
	binary.LittleEndian.PutUint32(buf[24:], math.Float32bits(mesh.Bounds.LowerBound.Y))
	binary.LittleEndian.PutUint32(buf[28:], math.Float32bits(mesh.Bounds.LowerBound.Z))
	binary.LittleEndian.PutUint32(buf[32:], math.Float32bits(mesh.Bounds.UpperBound.X))
	binary.LittleEndian.PutUint32(buf[36:], math.Float32bits(mesh.Bounds.UpperBound.Y))
	binary.LittleEndian.PutUint32(buf[40:], math.Float32bits(mesh.Bounds.UpperBound.Z))
	binary.LittleEndian.PutUint32(buf[44:], math.Float32bits(mesh.SurfaceArea))
	binary.LittleEndian.PutUint32(buf[48:], uint32(mesh.TreeHeight))
	binary.LittleEndian.PutUint32(buf[52:], uint32(mesh.DegenerateCount))
	binary.LittleEndian.PutUint32(buf[56:], uint32(nodeOffset))
	binary.LittleEndian.PutUint32(buf[60:], uint32(mesh.NodeCount))
	binary.LittleEndian.PutUint32(buf[64:], uint32(vertexOffset))
	binary.LittleEndian.PutUint32(buf[68:], uint32(mesh.VertexCount))
	binary.LittleEndian.PutUint32(buf[72:], uint32(triangleOffset))
	binary.LittleEndian.PutUint32(buf[76:], uint32(mesh.TriangleCount))
	binary.LittleEndian.PutUint32(buf[80:], uint32(materialOffset))
	binary.LittleEndian.PutUint32(buf[84:], uint32(mesh.MaterialCount))
	binary.LittleEndian.PutUint32(buf[88:], uint32(flagsOffset))
	binary.LittleEndian.PutUint32(buf[92:], uint32(edgeAngleOffset))
	binary.LittleEndian.PutUint32(buf[96:], uint32(vertexFlagOffset))
	binary.LittleEndian.PutUint32(buf[100:], uint32(vertexRingOffset))

	off := int(nodeOffset)
	for i := 0; i < nodeCount; i++ {
		n := mesh.Nodes[i]
		binary.LittleEndian.PutUint32(buf[off+0:], math.Float32bits(n.LowerBound.X))
		binary.LittleEndian.PutUint32(buf[off+4:], math.Float32bits(n.LowerBound.Y))
		binary.LittleEndian.PutUint32(buf[off+8:], math.Float32bits(n.LowerBound.Z))
		binary.LittleEndian.PutUint32(buf[off+12:], n.Data)
		binary.LittleEndian.PutUint32(buf[off+16:], math.Float32bits(n.UpperBound.X))
		binary.LittleEndian.PutUint32(buf[off+20:], math.Float32bits(n.UpperBound.Y))
		binary.LittleEndian.PutUint32(buf[off+24:], math.Float32bits(n.UpperBound.Z))
		binary.LittleEndian.PutUint32(buf[off+28:], n.TriangleOffset)
		off += 32
	}

	off = int(vertexOffset)
	for i := 0; i < vertexCount; i++ {
		v := mesh.Vertices[i]
		binary.LittleEndian.PutUint32(buf[off+0:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(buf[off+4:], math.Float32bits(v.Y))
		binary.LittleEndian.PutUint32(buf[off+8:], math.Float32bits(v.Z))
		off += 12
	}

	off = int(triangleOffset)
	for i := 0; i < triangleCount; i++ {
		tr := mesh.Triangles[i]
		binary.LittleEndian.PutUint32(buf[off+0:], uint32(tr.Index1))
		binary.LittleEndian.PutUint32(buf[off+4:], uint32(tr.Index2))
		binary.LittleEndian.PutUint32(buf[off+8:], uint32(tr.Index3))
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

// Pins that the upper bytes of each 8 byte word reach the low bits of the hash. Multiply carries
// bits upward only, so a hash that keeps just the low half of its product leaves the low bits blind
// to those bytes, and blobs differing only up there collapse onto a tiny range no finalizer can
// spread back out. Varying the top byte of two words is the sharp case. A pairwise avalanche check
// cannot catch this, since a finalizer scatters any single difference across all bits no matter how
// weak the mixing behind it.
func hashWordFamily(t *testing.T) {
	const blobSize = 16
	const familySize = 256 * 256

	probe := probeBegin(familySize)

	var blob [blobSize]byte
	for i := 0; i < blobSize; i++ {
		blob[i] = byte(0x5A + i)
	}

	for a := 0; a < 256; a++ {
		for b := 0; b < 256; b++ {
			blob[7] = byte(a)
			blob[15] = byte(b)
			probeAdd(&probe, b3Hash64NonZero(blob[:]), nil)
		}
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count == familySize, "result.count == familySize")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Every input bit must move the digest, at every offset. Flipping one byte in one position is a
// weak check: a mixer can pass it while still being blind to whole regions of a longer blob.
func hashBitSweep(t *testing.T) {
	const blobSize = 32
	const bitCount = 8 * blobSize

	probe := probeBegin(bitCount + 1)

	var blob [blobSize]byte
	for i := 0; i < blobSize; i++ {
		blob[i] = byte(0xA5 ^ (i * 17))
	}

	probeAdd(&probe, b3Hash64NonZero(blob[:]), nil)

	for bit := 0; bit < bitCount; bit++ {
		mask := byte(1 << uint(bit&7))
		blob[bit>>3] ^= mask
		probeAdd(&probe, b3Hash64NonZero(blob[:]), nil)
		blob[bit>>3] ^= mask
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count == bitCount+1, "result.count == bitCount+1")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Baked blobs carry explicit padding and unused array slots, so long runs of zeros are common and
// content alone cannot separate them. Length has to reach the digest.
func hashZeroLengths(t *testing.T) {
	const maxLength = 4096

	zeros := make([]byte, maxLength)

	probe := probeBegin(maxLength)
	for n := 0; n < maxLength; n++ {
		probeAdd(&probe, b3Hash64NonZero(zeros[:n]), nil)
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count == maxLength, "result.count == maxLength")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Mirrored geometry differs from its original only in sign bits, which sit at the top of every
// float. A mixer that cannot carry high bits downward maps the whole family onto a few digests.
func hashFloatSigns(t *testing.T) {
	const floatCount = 12
	const comboCount = 1 << floatCount

	probe := probeBegin(comboCount)

	var values [floatCount]float32
	for i := 0; i < floatCount; i++ {
		values[i] = 1.0 + 0.25*float32(i)
	}

	var buf [floatCount * 4]byte
	for mask := 0; mask < comboCount; mask++ {
		for i := 0; i < floatCount; i++ {
			v := values[i]
			if (mask & (1 << uint(i))) != 0 {
				v = -v
			}
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
		}
		probeAdd(&probe, b3Hash64NonZero(buf[:]), nil)
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count == comboCount, "result.count == comboCount")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Procedurally placed vertices land one ulp apart. Those blobs differ in a single low mantissa bit
// buried in a long run of identical bytes.
func hashFloatUlp(t *testing.T) {
	const floatCount = 64

	probe := probeBegin(floatCount + 1)

	var buf [floatCount * 4]byte
	var values [floatCount]float32
	for i := 0; i < floatCount; i++ {
		values[i] = 100.0 + float32(i)
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(values[i]))
	}

	probeAdd(&probe, b3Hash64NonZero(buf[:]), nil)

	for i := 0; i < floatCount; i++ {
		saved := values[i]
		bits := math.Float32bits(saved)
		bits++
		binary.LittleEndian.PutUint32(buf[i*4:], bits)

		probeAdd(&probe, b3Hash64NonZero(buf[:]), nil)
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(saved))
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count == floatCount+1, "result.count == floatCount+1")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Real baked hulls. Every box shares its entire topology section and differs in a handful of floats,
// which is the closest thing the engine produces to a worst case for a content hash.
func hashBoxHulls(t *testing.T) {
	const steps = 16

	probe := probeBegin(steps * steps * steps)

	for i := 0; i < steps; i++ {
		for j := 0; j < steps; j++ {
			for k := 0; k < steps; k++ {
				box := MakeBoxHull(0.5+0.25*float32(i), 0.5+0.25*float32(j), 0.5+0.25*float32(k))
				probeAdd(&probe, box.Base.Hash, b3SerializeHullBytes(&box.Base, true))
			}
		}
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count == steps*steps*steps, "result.count == steps*steps*steps")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Same box, moved and turned. The extent bytes are identical across the family so the hash has to
// separate these on transform alone.
func hashTransformedBoxHulls(t *testing.T) {
	const steps = 12

	probe := probeBegin(steps * steps)

	for i := 0; i < steps; i++ {
		for j := 0; j < steps; j++ {
			axis := Normalize(Vec3{X: 1.0, Y: 0.5 + 0.1*float32(j), Z: 0.25})
			transform := Transform{
				P: Vec3{X: 0.125 * float32(i), Y: -0.25 * float32(j), Z: 0.5 * float32(i+j)},
				Q: MakeQuatFromAxisAngle(axis, 0.05*float32(i*steps+j)),
			}

			box := MakeTransformedBoxHull(1.0, 2.0, 3.0, transform)
			probeAdd(&probe, box.Base.Hash, b3SerializeHullBytes(&box.Base, true))
		}
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count == steps*steps, "result.count == steps*steps")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Tessellated hulls across a parameter sweep. Neighboring parameters produce blobs that agree
// almost everywhere, including identical vertex counts and topology.
func hashProceduralHulls(t *testing.T) {
	probe := probeBegin(1024)

	for sides := 3; sides <= 18; sides++ {
		for r := 1; r <= 5; r++ {
			for h := 1; h <= 4; h++ {
				cylinder := CreateCylinder(0.5*float32(h), 0.25*float32(r), 0.0, sides)
				if cylinder != nil {
					probeAdd(&probe, cylinder.Hash, b3SerializeHullBytes(cylinder, true))
					DestroyHull(cylinder)
				}

				// Cones need at least four slices
				if sides >= 4 {
					cone := CreateCone(0.5*float32(h), 0.25*float32(r), 0.1*float32(r), sides)
					if cone != nil {
						probeAdd(&probe, cone.Hash, b3SerializeHullBytes(cone, true))
						DestroyHull(cone)
					}
				}
			}
		}
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count > 0, "result.count > 0")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Height fields are mostly a flat array of heights, so grids of nearby dimensions differ in very
// little beyond their counts. Small wave grids flatten to the plain grid, which is why the probe
// has to tell a duplicate blob apart from a collision.
func hashHeightFields(t *testing.T) {
	probe := probeBegin(512)

	for rows := 2; rows <= 14; rows++ {
		for cols := 2; cols <= 14; cols++ {
			scale := Vec3{X: 1.0, Y: 1.0, Z: 1.0}

			grid := CreateGrid(rows, cols, scale, false)
			probeAdd(&probe, grid.Hash, serializeHeightFieldBytes(grid))
			DestroyHeightField(grid)

			wave := CreateWave(rows, cols, scale, 0.25*float32(rows), 0.125*float32(cols), false)
			probeAdd(&probe, wave.Hash, serializeHeightFieldBytes(wave))
			DestroyHeightField(wave)
		}
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count > 0, "result.count > 0")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Meshes carry a baked BVH, so most of the blob is derived data that moves in lockstep with small
// parameter changes.
func hashMeshes(t *testing.T) {
	probe := probeBegin(256)

	for x := 2; x <= 10; x++ {
		for z := 2; z <= 10; z++ {
			grid := CreateGridMesh(x, z, 1.0, 1, false)
			probeAdd(&probe, grid.Hash, serializeMeshBytes(grid))
			DestroyMesh(grid)
		}
	}

	for radial := 3; radial <= 12; radial++ {
		for tubular := 3; tubular <= 12; tubular++ {
			torus := CreateTorusMesh(radial, tubular, 1.0, 0.25)
			probeAdd(&probe, torus.Hash, serializeMeshBytes(torus))
			DestroyMesh(torus)
		}
	}

	result := probeEnd(&probe)
	testEnsure(t, !result.overflow, "!result.overflow")
	testEnsure(t, result.count > 0, "result.count > 0")
	testEnsure(t, !result.sawZero, "!result.sawZero")
	testEnsure(t, result.collision == 0, "result.collision == 0")
}

// Voxel colliders sit on a regular grid, so their coordinate floats vary only in high bits. The
// hull database takes its home bucket from the low bits of the hash, so a mixer that cannot carry
// high bits downward funnels every hull into one bucket. The digests stay distinct throughout,
// which is exactly why the collision tests above cannot see it. From issue 120.
func hashVoxelDispersion(t *testing.T) {
	const hullCount = 3000
	const lowBits = 13
	const lowCount = 1 << lowBits

	seen := make([]bool, lowCount)

	distinctLow := 0
	for i := 0; i < hullCount; i++ {
		const cell = float32(0.25)
		offset := Vec3{
			X: float32(i%15) * cell,
			Y: float32((i/15)%20) * cell,
			Z: float32(i/300) * cell,
		}

		hull := MakeOffsetBoxHull(0.5*cell, 0.5*cell, 0.5*cell, offset)

		low := int(hull.Base.Hash & (lowCount - 1))
		if !seen[low] {
			seen[low] = true
			distinctLow++
		}
	}

	// Filling 8192 slots with 3000 draws tops out near 2500. The 32 bit hash this replaced reached 1.
	testEnsure(t, distinctLow > hullCount/2, "distinctLow > hullCount/2")
}

// The consequence of the above, measured where it hurt. These hulls drove the world hull database
// to two million buckets and a hundred and fifty milliseconds, since every insert walked one chain.
func hashVoxelHullDatabase(t *testing.T) {
	const hullCount = 3000

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	bodyId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()

	world := b3GetWorldFromId(worldId)
	hullMap := world.hullDatabase

	created := true
	for i := 0; i < hullCount; i++ {
		const cell = float32(0.25)
		offset := Vec3{
			X: float32(i%15) * cell,
			Y: float32((i/15)%20) * cell,
			Z: float32(i/300) * cell,
		}

		hull := MakeOffsetBoxHull(0.5*cell, 0.5*cell, 0.5*cell, offset)
		shapeId := CreateHullShape(bodyId, &shapeDef, &hull.Base)
		if shapeId.Index1 == 0 {
			created = false
			break
		}
	}

	entryCount := b3HullMapSize(hullMap)
	bucketCount := b3HullMapBucketCount(hullMap)

	DestroyWorld(worldId)

	testEnsure(t, created, "created")
	testEnsure(t, entryCount == hullCount, "entryCount == hullCount")

	// Healthy growth settles at 4096 for this many distinct hulls
	testEnsure(t, bucketCount <= 4*hullCount, "bucketCount <= 4*hullCount")
}

// Identical input must bake to an identical hash, or dedup silently stops working.
func hashStability(t *testing.T) {
	box1 := MakeBoxHull(1.0, 2.0, 3.0)
	box2 := MakeBoxHull(1.0, 2.0, 3.0)
	testEnsure(t, box1.Base.Hash == box2.Base.Hash, "box1.Base.Hash == box2.Base.Hash")

	cylinder1 := CreateCylinder(1.0, 0.5, 0.0, 12)
	cylinder2 := CreateCylinder(1.0, 0.5, 0.0, 12)
	sameHash := cylinder1.Hash == cylinder2.Hash
	sameSize := cylinder1.ByteCount == cylinder2.ByteCount
	sameBytes := sameSize && bytes.Equal(b3SerializeHullBytes(cylinder1, true), b3SerializeHullBytes(cylinder2, true))
	DestroyHull(cylinder1)
	DestroyHull(cylinder2)

	testEnsure(t, sameHash, "sameHash")
	testEnsure(t, sameBytes, "sameBytes")

	// An empty blob has no content to mix, so it takes the reserved value
	testEnsure(t, b3Hash64NonZero(nil) == 1, "b3Hash64NonZero(nil) == 1")
}

func TestHash(t *testing.T) {
	t.Run("HashWordFamily", hashWordFamily)
	t.Run("HashBitSweep", hashBitSweep)
	t.Run("HashZeroLengths", hashZeroLengths)
	t.Run("HashFloatSigns", hashFloatSigns)
	t.Run("HashFloatUlp", hashFloatUlp)
	t.Run("HashBoxHulls", hashBoxHulls)
	t.Run("HashTransformedBoxHulls", hashTransformedBoxHulls)
	t.Run("HashProceduralHulls", hashProceduralHulls)
	t.Run("HashHeightFields", hashHeightFields)
	t.Run("HashMeshes", hashMeshes)
	t.Run("HashVoxelDispersion", hashVoxelDispersion)
	t.Run("HashVoxelHullDatabase", hashVoxelHullDatabase)
	t.Run("HashStability", hashStability)
}
