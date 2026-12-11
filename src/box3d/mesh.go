// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// 1:1 Go port of src/mesh.c (Dirk Gregorius contributed portions of this code).

package box3d

import (
	"encoding/binary"
	"math"
)

const (
	b3BinCount                = 8
	b3DesiredTrianglesPerLeaf = 4
	b3MeshLeafNode            = 3
	b3MaximumTrianglesPerLeaf = 8
	b3MeshStackSize           = 256
	b3EdgeAngleSteps          = float32(127.0)
	b3MeshDataHeaderSize      = 104 // sizeof(b3MeshData) in C17
)

func b3IsMeshLeaf(node *MeshNode) bool {
	return node.isLeaf()
}

func b3GetLeftChildIndex(nodes []MeshNode, nodeIndex int) int {
	b3Assert(!nodes[nodeIndex].isLeaf(), "!isLeaf")
	return nodeIndex + 1
}

func b3GetRightChildIndex(nodes []MeshNode, nodeIndex int) int {
	b3Assert(!nodes[nodeIndex].isLeaf(), "!isLeaf")
	return nodeIndex + int(nodes[nodeIndex].childOffset())
}

func b3GetMeshNodeHeight(nodes []MeshNode, nodeIndex int) int {
	if nodes[nodeIndex].isLeaf() {
		return 0
	}

	leftHeight := b3GetMeshNodeHeight(nodes, b3GetLeftChildIndex(nodes, nodeIndex))
	rightHeight := b3GetMeshNodeHeight(nodes, b3GetRightChildIndex(nodes, nodeIndex))

	return 1 + MaxInt(leftHeight, rightHeight)
}

// GetHeight returns the height of the mesh BVH.
func GetHeight(mesh *MeshData) int {
	if mesh == nil || len(mesh.Nodes) == 0 {
		return 0
	}
	return b3GetMeshNodeHeight(mesh.Nodes, 0)
}

func b3IsDegenerateTriangle(v1, v2, v3 Vec3, minArea float32) bool {
	normal := Cross(Sub(v2, v1), Sub(v3, v1))
	lengthSq := LengthSquared(normal)
	return lengthSq < minArea*minArea
}

func b3IsNonDegenerateMesh(mesh *MeshData, minArea float32) bool {
	triangles := mesh.Triangles
	vertices := mesh.Vertices
	vertexCount := mesh.VertexCount

	for index := int32(0); index < mesh.TriangleCount; index++ {
		triangle := triangles[index]
		if triangle.Index1 >= vertexCount || triangle.Index2 >= vertexCount || triangle.Index3 >= vertexCount {
			return false
		}
		if triangle.Index1 == triangle.Index2 || triangle.Index1 == triangle.Index3 || triangle.Index2 == triangle.Index3 {
			return false
		}

		vertex1 := vertices[triangle.Index1]
		vertex2 := vertices[triangle.Index2]
		vertex3 := vertices[triangle.Index3]
		if b3IsDegenerateTriangle(vertex1, vertex2, vertex3, minArea) {
			return false
		}
	}

	return true
}

func b3GetMeshNodeAABB(node *MeshNode) AABB {
	return AABB{
		LowerBound: node.LowerBound,
		UpperBound: node.UpperBound,
	}
}

func b3IsConsistentMesh(mesh *MeshData) bool {
	if len(mesh.Nodes) == 0 {
		return false
	}
	nodes := mesh.Nodes
	triangles := mesh.Triangles
	vertices := mesh.Vertices

	count := 0
	var stack [b3MeshStackSize]int
	stack[count] = 0
	count++

	for count > 0 {
		count--
		nodeIndex := stack[count]
		node := &nodes[nodeIndex]
		nodeBounds := b3GetMeshNodeAABB(node)

		if !node.isLeaf() {
			child1 := b3GetLeftChildIndex(nodes, nodeIndex)
			bounds1 := b3GetMeshNodeAABB(&nodes[child1])
			child2 := b3GetRightChildIndex(nodes, nodeIndex)
			bounds2 := b3GetMeshNodeAABB(&nodes[child2])

			if !AABBContains(nodeBounds, bounds1) {
				return false
			}
			if !AABBContains(nodeBounds, bounds2) {
				return false
			}

			stack[count] = child2
			count++
			stack[count] = child1
			count++
		} else {
			triangleBounds := b3Bounds3Empty
			triCount := node.triangleCount()
			for index := uint32(0); index < triCount; index++ {
				triangleIndex := int(node.TriangleOffset + index)
				b3Assert(0 <= triangleIndex && triangleIndex < int(mesh.TriangleCount), "triangleIndex in range")

				triangle := triangles[triangleIndex]

				vertexBounds := b3Bounds3Empty
				vertexBounds = b3AABBAddPoint(vertexBounds, vertices[triangle.Index1])
				vertexBounds = b3AABBAddPoint(vertexBounds, vertices[triangle.Index2])
				vertexBounds = b3AABBAddPoint(vertexBounds, vertices[triangle.Index3])

				triangleBounds = AABBUnion(triangleBounds, vertexBounds)
			}

			if !AABBContains(nodeBounds, triangleBounds) {
				return false
			}
		}
	}

	return true
}

func b3IsValidMesh(meshData *MeshData) bool {
	if meshData == nil {
		return false
	}
	if meshData.Version != MeshVersion {
		return false
	}
	if int(meshData.ByteCount) < b3MeshDataHeaderSize {
		return false
	}
	if b3ValidationEnabled {
		return b3IsConsistentMesh(meshData)
	}
	return true
}

// b3GetMeshTriangle returns the scaled triangle with winding adjusted for negative scale.
func b3GetMeshTriangle(mesh *Mesh, triangleIndex int) b3Triangle {
	b3Assert(0 <= triangleIndex && triangleIndex < int(mesh.Data.TriangleCount), "triangleIndex in range")

	triangles := mesh.Data.Triangles
	vertices := mesh.Data.Vertices

	var result b3Triangle
	triangle := triangles[triangleIndex]
	scale := mesh.Scale

	result.Vertices[0] = Mul(scale, vertices[triangle.Index1])
	result.I1 = int(triangle.Index1)

	if scale.X*scale.Y*scale.Z < 0.0 {
		result.Vertices[1] = Mul(scale, vertices[triangle.Index3])
		result.Vertices[2] = Mul(scale, vertices[triangle.Index2])
		result.I2 = int(triangle.Index3)
		result.I3 = int(triangle.Index2)
	} else {
		result.Vertices[1] = Mul(scale, vertices[triangle.Index2])
		result.Vertices[2] = Mul(scale, vertices[triangle.Index3])
		result.I2 = int(triangle.Index2)
		result.I3 = int(triangle.Index3)
	}

	return result
}

// Node for a vertex linked list in spatial hash welding.
type b3VertexNode struct {
	vertexIndex   int32
	nextNodeIndex int
}

type b3SpatialHash struct {
	nodes       b3Array[b3VertexNode]
	vertices    []Vec3
	vertexCount int
	vertexMap   map[uint64]int
	cellSize    float32
	tolerance   float32
}

func b3CreateSpatialHash(vertices []Vec3, vertexCount int, tolerance float32) b3SpatialHash {
	var h b3SpatialHash
	h.vertices = vertices
	h.vertexCount = vertexCount
	h.tolerance = tolerance
	h.cellSize = 2.0 * tolerance
	h.nodes.reserve(vertexCount)
	h.vertexMap = make(map[uint64]int, vertexCount)
	b3Assert(h.cellSize > 0.0, "h.cellSize > 0.0")
	return h
}

func b3DestroySpatialHash(h *b3SpatialHash) {
	h.vertexMap = nil
	h.nodes.destroy()
}

// Welding works by bucketing nearby vertices into identical keys in a hash table.
func b3SpatialHashFindDuplicate(h *b3SpatialHash, currentIndex int32) int32 {
	b3Assert(int(currentIndex) < h.vertexCount, "currentIndex < vertexCount")
	vertex := h.vertices[currentIndex]
	cellSize := h.cellSize
	tolerance := h.tolerance

	baseX := int32(math.Floor(float64(vertex.X / cellSize)))
	baseY := int32(math.Floor(float64(vertex.Y / cellSize)))
	baseZ := int32(math.Floor(float64(vertex.Z / cellSize)))

	// Check the current cell and all 26 neighboring cells (3x3x3)
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for dz := int32(-1); dz <= 1; dz++ {
				x := baseX + dx
				y := baseY + dy
				z := baseZ + dz

				var key uint64
				key ^= uint64(x) + 0x9e3779b9 + (key << 6) + (key >> 2)
				key ^= uint64(y) + 0x9e3779b9 + (key << 6) + (key >> 2)
				key ^= uint64(z) + 0x9e3779b9 + (key << 6) + (key >> 2)

				if nodeIndex, ok := h.vertexMap[key]; ok {
					for nodeIndex != NullIndex {
						node := h.nodes.data[nodeIndex]
						existingIndex := node.vertexIndex
						b3Assert(existingIndex < currentIndex, "existingIndex < currentIndex")
						b3Assert(int(existingIndex) < h.vertexCount, "existingIndex < vertexCount")

						other := h.vertices[existingIndex]
						if AbsFloat(vertex.X-other.X) <= tolerance &&
							AbsFloat(vertex.Y-other.Y) <= tolerance &&
							AbsFloat(vertex.Z-other.Z) <= tolerance {
							return existingIndex
						}

						nodeIndex = node.nextNodeIndex
					}
				}
			}
		}
	}

	// No duplicate found, add to hash table
	var currentKey uint64
	currentKey ^= uint64(baseX) + 0x9e3779b9 + (currentKey << 6) + (currentKey >> 2)
	currentKey ^= uint64(baseY) + 0x9e3779b9 + (currentKey << 6) + (currentKey >> 2)
	currentKey ^= uint64(baseZ) + 0x9e3779b9 + (currentKey << 6) + (currentKey >> 2)

	if nodeIndex, ok := h.vertexMap[currentKey]; ok {
		node := b3VertexNode{
			vertexIndex:   currentIndex,
			nextNodeIndex: nodeIndex,
		}
		h.vertexMap[currentKey] = h.nodes.count()
		h.nodes.push(node)
	} else {
		node := b3VertexNode{
			vertexIndex:   currentIndex,
			nextNodeIndex: NullIndex,
		}
		h.vertexMap[currentKey] = h.nodes.count()
		h.nodes.push(node)
	}

	return NullIndex
}

type b3WeldData struct {
	srcVertices []Vec3
	srcIndices  []int32
	dstVertices []Vec3
	dstIndices  []int32
	vertexCount int
	indexCount  int
}

func b3WeldVertices(data *b3WeldData, tolerance float32) int {
	vertexCount := data.vertexCount
	uniqueCount := 0

	spatialHash := b3CreateSpatialHash(data.srcVertices, vertexCount, tolerance)
	vertexMapping := make([]int32, vertexCount)

	for i := 0; i < vertexCount; i++ {
		duplicateIndex := b3SpatialHashFindDuplicate(&spatialHash, int32(i))
		if duplicateIndex == NullIndex {
			vertexMapping[i] = int32(uniqueCount)
			data.dstVertices[uniqueCount] = data.srcVertices[i]
			uniqueCount++
		} else {
			vertexMapping[i] = vertexMapping[duplicateIndex]
		}
	}

	indexCount := data.indexCount
	for i := 0; i < indexCount; i++ {
		srcIndex := int(data.srcIndices[i])
		b3Assert(0 <= srcIndex && srcIndex < vertexCount, "srcIndex in range")
		data.dstIndices[i] = vertexMapping[srcIndex]
	}

	b3DestroySpatialHash(&spatialHash)
	return uniqueCount
}

func b3StoreMeshLeaf(node *MeshNode, aabb *AABB, triangleCount, triangleOffset int) {
	node.Data = b3PackMeshLeafNode(uint32(triangleCount))
	node.TriangleOffset = uint32(triangleOffset)
	node.LowerBound = aabb.LowerBound
	node.UpperBound = aabb.UpperBound
}

type b3Primitive struct {
	aabb          AABB
	center        Vec3
	triangleIndex int
	binIndex      [3]int8
}

func b3PrimitiveBoundsScalar(primitives []b3Primitive) AABB {
	lower := Vec3{fltMax, fltMax, fltMax}
	upper := Vec3{-fltMax, -fltMax, -fltMax}

	for i := range primitives {
		lower = Min(lower, primitives[i].aabb.LowerBound)
		upper = Max(upper, primitives[i].aabb.UpperBound)
	}

	return AABB{LowerBound: lower, UpperBound: upper}
}

func b3PrimitiveCenterBoundsScalar(primitives []b3Primitive) AABB {
	lower := primitives[0].center
	upper := lower

	for i := 1; i < len(primitives); i++ {
		c := primitives[i].center
		lower = Min(lower, c)
		upper = Max(upper, c)
	}

	return AABB{LowerBound: lower, UpperBound: upper}
}

func b3PrimitiveBounds(primitives []b3Primitive) AABB {
	return b3MeshPrimitiveBoundsW4(primitives)
}

func b3PrimitiveCenterBounds(primitives []b3Primitive) AABB {
	return b3MeshPrimitiveCenterBoundsW4(primitives)
}

type b3Bucket struct {
	lower Vec3
	upper Vec3
	count int
}

type b3Split struct {
	leftBounds  AABB
	rightBounds AABB
	axis        int
	index       int
}

func b3SplitBinnedSah(primitives []b3Primitive) b3Split {
	count := len(primitives)
	split := b3Split{
		axis:  -1,
		index: -1,
	}

	bounds := b3PrimitiveCenterBounds(primitives)
	emptyLower := Vec3{fltMax, fltMax, fltMax}
	emptyUpper := Vec3{-fltMax, -fltMax, -fltMax}

	bestBucket := -1
	bestCost := fltMax

	extent := AABBExtents(bounds)
	linearSlop := LinearSlop()
	var binAxis [3]bool
	var factors [3]float32
	var axisBuckets [3][b3BinCount]b3Bucket

	for axis := 0; axis < 3; axis++ {
		binAxis[axis] = b3GetByIndex(extent, axis) >= linearSlop
		if binAxis[axis] {
			factors[axis] = float32(b3BinCount) * (1.0 - fltEps) /
				(b3GetByIndex(bounds.UpperBound, axis) - b3GetByIndex(bounds.LowerBound, axis))
		} else {
			factors[axis] = 0.0
		}

		for i := 0; i < b3BinCount; i++ {
			axisBuckets[axis][i].lower = emptyLower
			axisBuckets[axis][i].upper = emptyUpper
			axisBuckets[axis][i].count = 0
		}
	}

	for i := 0; i < count; i++ {
		center := primitives[i].center
		indexX := int(factors[0] * (center.X - bounds.LowerBound.X))
		indexY := int(factors[1] * (center.Y - bounds.LowerBound.Y))
		indexZ := int(factors[2] * (center.Z - bounds.LowerBound.Z))
		b3Assert(0 <= indexX && indexX < b3BinCount, "0 <= indexX < b3BinCount")
		b3Assert(0 <= indexY && indexY < b3BinCount, "0 <= indexY < b3BinCount")
		b3Assert(0 <= indexZ && indexZ < b3BinCount, "0 <= indexZ < b3BinCount")

		primitives[i].binIndex[0] = int8(indexX)
		primitives[i].binIndex[1] = int8(indexY)
		primitives[i].binIndex[2] = int8(indexZ)

		lower := primitives[i].aabb.LowerBound
		upper := primitives[i].aabb.UpperBound

		bucketX := &axisBuckets[0][indexX]
		bucketX.count++
		bucketX.lower = Min(bucketX.lower, lower)
		bucketX.upper = Max(bucketX.upper, upper)

		bucketY := &axisBuckets[1][indexY]
		bucketY.count++
		bucketY.lower = Min(bucketY.lower, lower)
		bucketY.upper = Max(bucketY.upper, upper)

		bucketZ := &axisBuckets[2][indexZ]
		bucketZ.count++
		bucketZ.lower = Min(bucketZ.lower, lower)
		bucketZ.upper = Max(bucketZ.upper, upper)
	}

	for axis := 0; axis < 3; axis++ {
		if !binAxis[axis] {
			continue
		}

		buckets := &axisBuckets[axis]

		for i := 0; i < b3BinCount-1; i++ {
			leftCount := 0
			leftLower := emptyLower
			leftUpper := emptyUpper
			for k := 0; k <= i; k++ {
				leftCount += buckets[k].count
				leftLower = Min(leftLower, buckets[k].lower)
				leftUpper = Max(leftUpper, buckets[k].upper)
			}

			rightCount := 0
			rightLower := emptyLower
			rightUpper := emptyUpper
			for k := i + 1; k < b3BinCount; k++ {
				rightCount += buckets[k].count
				rightLower = Min(rightLower, buckets[k].lower)
				rightUpper = Max(rightUpper, buckets[k].upper)
			}

			leftBounds := AABB{LowerBound: leftLower, UpperBound: leftUpper}
			rightBounds := AABB{LowerBound: rightLower, UpperBound: rightUpper}

			b3Assert(leftCount+rightCount == count, "leftCount + rightCount == count")
			if leftCount > 0 && rightCount > 0 {
				cost := float32(float32(leftCount)*AABBArea(leftBounds)) + float32(float32(rightCount)*AABBArea(rightBounds))
				if cost < bestCost {
					bestBucket = i
					bestCost = cost

					split.axis = axis
					split.index = leftCount
					split.leftBounds = leftBounds
					split.rightBounds = rightBounds
				}
			}
		}
	}

	// Partition
	if bestBucket >= 0 {
		axis := split.axis
		splitIndex := 0
		for i := 0; i < count; i++ {
			index := int(primitives[i].binIndex[axis])
			if index <= bestBucket {
				primitives[i], primitives[splitIndex] = primitives[splitIndex], primitives[i]
				splitIndex++
			}
		}
		b3Assert(splitIndex == split.index, "splitIndex == split.index")
	}

	return split
}

func b3SplitHalf(primitives []b3Primitive) b3Split {
	count := len(primitives)
	splitIndex := count / 2

	leftBounds := b3PrimitiveBounds(primitives[:splitIndex])
	rightBounds := b3PrimitiveBounds(primitives[splitIndex:])

	bounds := AABBUnion(leftBounds, rightBounds)
	axis := b3MajorAxis(AABBExtents(bounds))

	return b3Split{
		axis:        axis,
		index:       splitIndex,
		leftBounds:  leftBounds,
		rightBounds: rightBounds,
	}
}

func b3SplitMedian(primitives []b3Primitive) b3Split {
	count := len(primitives)
	b3Assert(count > 2, "count > 2")

	centerBounds := b3PrimitiveCenterBounds(primitives)
	lowerBound := centerBounds.LowerBound
	upperBound := centerBounds.UpperBound

	d := Sub(upperBound, lowerBound)
	c := MulSV(0.5, Add(lowerBound, upperBound))

	split := b3Split{index: -1}

	i1, i2 := 0, count
	if d.X >= d.Y && d.X >= d.Z {
		split.axis = 0
		pivot := c.X
		for i1 < i2 {
			for i1 < i2 && primitives[i1].center.X < pivot {
				i1++
			}
			for i1 < i2 && primitives[i2-1].center.X >= pivot {
				i2--
			}
			if i1 < i2 {
				primitives[i1], primitives[i2-1] = primitives[i2-1], primitives[i1]
				i1++
				i2--
			}
		}
	} else if d.Y >= d.Z {
		split.axis = 1
		pivot := c.Y
		for i1 < i2 {
			for i1 < i2 && primitives[i1].center.Y < pivot {
				i1++
			}
			for i1 < i2 && primitives[i2-1].center.Y >= pivot {
				i2--
			}
			if i1 < i2 {
				primitives[i1], primitives[i2-1] = primitives[i2-1], primitives[i1]
				i1++
				i2--
			}
		}
	} else {
		split.axis = 2
		pivot := c.Z
		for i1 < i2 {
			for i1 < i2 && primitives[i1].center.Z < pivot {
				i1++
			}
			for i1 < i2 && primitives[i2-1].center.Z >= pivot {
				i2--
			}
			if i1 < i2 {
				primitives[i1], primitives[i2-1] = primitives[i2-1], primitives[i1]
				i1++
				i2--
			}
		}
	}

	b3Assert(i1 == i2, "i1 == i2")
	b3Assert(0 <= i1 && i1 < count, "0 <= i1 < count")

	if i1 == 0 || i1 == count-1 {
		i1 = count / 2
	}

	split.index = i1
	split.leftBounds = b3PrimitiveBounds(primitives[:i1])
	split.rightBounds = b3PrimitiveBounds(primitives[i1:])
	return split
}

func b3ValidateSplit(primitives []b3Primitive, split *b3Split) bool {
	if split.axis < 0 {
		return false
	}
	for i := 0; i < split.index; i++ {
		if !AABBContains(split.leftBounds, primitives[i].aabb) {
			return false
		}
	}
	for i := split.index; i < len(primitives); i++ {
		if !AABBContains(split.rightBounds, primitives[i].aabb) {
			return false
		}
	}
	return true
}

func b3BuildRecursive(nodes *b3Array[MeshNode], primitives []b3Primitive, baseOffset int, useMedianSplit bool, height *int) int {
	count := len(primitives)
	if count > b3DesiredTrianglesPerLeaf {
		var split b3Split
		if useMedianSplit {
			split = b3SplitMedian(primitives)
		} else {
			split = b3SplitBinnedSah(primitives)
		}

		if split.axis < 0 {
			if count > b3MaximumTrianglesPerLeaf {
				split = b3SplitHalf(primitives)
			} else {
				bounds := b3PrimitiveBounds(primitives)
				index := nodes.addIndex()
				b3StoreMeshLeaf(&nodes.data[index], &bounds, count, baseOffset)
				return index
			}
		}
		b3Validate(b3ValidateSplit(primitives, &split), "b3ValidateSplit")

		index := nodes.addIndex()
		heightLeft, heightRight := 0, 0
		leftIndex := b3BuildRecursive(nodes, primitives[:split.index], baseOffset, useMedianSplit, &heightLeft)
		rightIndex := b3BuildRecursive(nodes, primitives[split.index:], baseOffset+split.index, useMedianSplit, &heightRight)

		*height = MaxInt(heightLeft, heightRight) + 1
		b3Assert(leftIndex-index == 1 && rightIndex-index > 1, "child offsets valid")

		aabb := AABBUnion(split.leftBounds, split.rightBounds)
		node := &nodes.data[index]
		node.Data = b3PackMeshInternalNode(uint32(split.axis), uint32(rightIndex-index))
		node.LowerBound = aabb.LowerBound
		node.UpperBound = aabb.UpperBound
		node.TriangleOffset = 0

		return index
	}

	aabb := b3PrimitiveBounds(primitives)
	index := nodes.addIndex()
	b3StoreMeshLeaf(&nodes.data[index], &aabb, count, baseOffset)
	*height = 1
	return index
}

func b3SortMeshTriangles(mesh *MeshData) bool {
	nodes := mesh.Nodes
	triangles := mesh.Triangles
	materialIndices := mesh.MaterialIndices
	triCountTotal := int(mesh.TriangleCount)

	offset := 0
	tempTriangles := make([]MeshTriangle, 0, triCountTotal)
	tempMaterialIndices := make([]uint8, 0, triCountTotal)

	count := 0
	var stack [b3MeshStackSize]int
	stack[count] = 0
	count++

	for count > 0 {
		count--
		nodeIndex := stack[count]
		node := &nodes[nodeIndex]

		if !node.isLeaf() {
			if count >= b3MeshStackSize-2 {
				return false
			}
			stack[count] = b3GetRightChildIndex(nodes, nodeIndex)
			count++
			stack[count] = b3GetLeftChildIndex(nodes, nodeIndex)
			count++
		} else {
			triangleCount := int(node.triangleCount())
			triangleOffset := int(node.TriangleOffset)

			for triangle := 0; triangle < triangleCount; triangle++ {
				index := triangleOffset + triangle
				tempTriangles = append(tempTriangles, triangles[index])
				tempMaterialIndices = append(tempMaterialIndices, materialIndices[index])
			}

			node.TriangleOffset = uint32(offset)
			offset += triangleCount
		}
	}

	b3Assert(offset == len(tempTriangles), "offset == len(tempTriangles)")
	b3Assert(len(tempTriangles) == triCountTotal, "len(tempTriangles) == triangleCount")
	b3Assert(len(tempMaterialIndices) == triCountTotal, "len(tempMaterialIndices) == triangleCount")

	copy(triangles, tempTriangles)
	copy(materialIndices, tempMaterialIndices)

	return true
}

type b3MeshEdge struct {
	vertex1            int
	vertex2            int
	triangle1          int
	triangle2          int
	triangleCount      uint16
	triangleEdgeIndex1 uint8
	triangleEdgeIndex2 uint8
}

// Lookup table for 8-bit compressed triangle neighbor angles.
var b3QuantizedCosSin = [255]CosSin{
	{1.0, 0.0},
	{0.9999235, 0.012368159},
	{0.99969405, 0.024734428},
	{0.9993117, 0.03709691},
	{0.99877644, 0.04945372},
	{0.99808836, 0.061802965},
	{0.99724764, 0.074142754},
	{0.9962543, 0.0864712},
	{0.99510866, 0.09878642},
	{0.9938107, 0.111086525},
	{0.9923608, 0.12336964},
	{0.990759, 0.13563387},
	{0.9890057, 0.14787737},
	{0.9871011, 0.16009824},
	{0.9850455, 0.17229462},
	{0.98283917, 0.18446463},
	{0.98048246, 0.19660644},
	{0.97797585, 0.20871817},
	{0.97531956, 0.22079796},
	{0.9725141, 0.23284398},
	{0.96955985, 0.24485438},
	{0.9664573, 0.25682732},
	{0.9632069, 0.26876098},
	{0.9598091, 0.2806535},
	{0.95626456, 0.29250312},
	{0.9525737, 0.304308},
	{0.9487371, 0.3160663},
	{0.9447554, 0.32777625},
	{0.9406291, 0.33943605},
	{0.936359, 0.35104394},
	{0.9319456, 0.36259815},
	{0.9273896, 0.37409684},
	{0.9226918, 0.38553834},
	{0.9178528, 0.39692086},
	{0.91287345, 0.40824264},
	{0.9077544, 0.419502},
	{0.9024965, 0.43069714},
	{0.89710057, 0.44182643},
	{0.89156735, 0.4528881},
	{0.88589776, 0.4638805},
	{0.8800927, 0.47480196},
	{0.8741529, 0.48565078},
	{0.8680794, 0.4964253},
	{0.8618732, 0.5071239},
	{0.8555351, 0.51774484},
	{0.8490661, 0.52828664},
	{0.8424672, 0.5387476},
	{0.83573943, 0.5491262},
	{0.8288838, 0.55942076},
	{0.82190144, 0.5696297},
	{0.8147933, 0.57975155},
	{0.8075605, 0.58978474},
	{0.8002042, 0.59972763},
	{0.79272544, 0.60957885},
	{0.78512543, 0.6193367},
	{0.7774054, 0.62899995},
	{0.7695663, 0.6385669},
	{0.76160955, 0.6480362},
	{0.7535363, 0.65740633},
	{0.74534774, 0.66667587},
	{0.73704517, 0.6758435},
	{0.7286299, 0.6849077},
	{0.7201031, 0.6938671},
	{0.71146613, 0.70272034},
	{0.70272034, 0.71146613},
	{0.6938671, 0.7201031},
	{0.6849077, 0.7286299},
	{0.6758435, 0.73704517},
	{0.66667587, 0.74534774},
	{0.65740633, 0.7535363},
	{0.6480362, 0.76160955},
	{0.6385669, 0.7695663},
	{0.62899995, 0.7774054},
	{0.6193367, 0.78512543},
	{0.60957885, 0.79272544},
	{0.59972763, 0.8002042},
	{0.58978474, 0.8075605},
	{0.57975155, 0.8147933},
	{0.5696297, 0.82190144},
	{0.55942076, 0.8288838},
	{0.5491262, 0.83573943},
	{0.5387476, 0.8424672},
	{0.52828664, 0.8490661},
	{0.51774484, 0.8555351},
	{0.5071239, 0.8618732},
	{0.4964253, 0.8680794},
	{0.48565078, 0.8741529},
	{0.47480196, 0.8800927},
	{0.4638805, 0.88589776},
	{0.4528881, 0.89156735},
	{0.44182643, 0.89710057},
	{0.43069714, 0.9024965},
	{0.419502, 0.9077544},
	{0.40824264, 0.91287345},
	{0.39692086, 0.9178528},
	{0.38553834, 0.9226918},
	{0.37409684, 0.9273896},
	{0.36259815, 0.9319456},
	{0.35104394, 0.936359},
	{0.33943605, 0.9406291},
	{0.32777625, 0.9447554},
	{0.3160663, 0.9487371},
	{0.304308, 0.9525737},
	{0.29250312, 0.95626456},
	{0.2806535, 0.9598091},
	{0.26876098, 0.9632069},
	{0.25682732, 0.9664573},
	{0.24485438, 0.96955985},
	{0.23284398, 0.9725141},
	{0.22079796, 0.97531956},
	{0.20871817, 0.97797585},
	{0.19660644, 0.98048246},
	{0.18446463, 0.98283917},
	{0.17229462, 0.9850455},
	{0.16009824, 0.9871011},
	{0.14787737, 0.9890057},
	{0.13563387, 0.990759},
	{0.12336964, 0.9923608},
	{0.111086525, 0.9938107},
	{0.09878642, 0.99510866},
	{0.0864712, 0.9962543},
	{0.074142754, 0.99724764},
	{0.061802965, 0.99808836},
	{0.04945372, 0.99877644},
	{0.03709691, 0.9993117},
	{0.024734428, 0.99969405},
	{0.012368159, 0.9999235},
	{0.0, 1.0},
	{-0.012368159, 0.9999235},
	{-0.024734428, 0.99969405},
	{-0.03709691, 0.9993117},
	{-0.04945372, 0.99877644},
	{-0.061802965, 0.99808836},
	{-0.074142754, 0.99724764},
	{-0.0864712, 0.9962543},
	{-0.09878642, 0.99510866},
	{-0.111086525, 0.9938107},
	{-0.12336964, 0.9923608},
	{-0.13563387, 0.990759},
	{-0.14787737, 0.9890057},
	{-0.16009824, 0.9871011},
	{-0.17229462, 0.9850455},
	{-0.18446463, 0.98283917},
	{-0.19660644, 0.98048246},
	{-0.20871817, 0.97797585},
	{-0.22079796, 0.97531956},
	{-0.23284398, 0.9725141},
	{-0.24485438, 0.96955985},
	{-0.25682732, 0.9664573},
	{-0.26876098, 0.9632069},
	{-0.2806535, 0.9598091},
	{-0.29250312, 0.95626456},
	{-0.304308, 0.9525737},
	{-0.3160663, 0.9487371},
	{-0.32777625, 0.9447554},
	{-0.33943605, 0.9406291},
	{-0.35104394, 0.936359},
	{-0.36259815, 0.9319456},
	{-0.37409684, 0.9273896},
	{-0.38553834, 0.9226918},
	{-0.39692086, 0.9178528},
	{-0.40824264, 0.91287345},
	{-0.419502, 0.9077544},
	{-0.43069714, 0.9024965},
	{-0.44182643, 0.89710057},
	{-0.4528881, 0.89156735},
	{-0.4638805, 0.88589776},
	{-0.47480196, 0.8800927},
	{-0.48565078, 0.8741529},
	{-0.4964253, 0.8680794},
	{-0.5071239, 0.8618732},
	{-0.51774484, 0.8555351},
	{-0.52828664, 0.8490661},
	{-0.5387476, 0.8424672},
	{-0.5491262, 0.83573943},
	{-0.55942076, 0.8288838},
	{-0.5696297, 0.82190144},
	{-0.57975155, 0.8147933},
	{-0.58978474, 0.8075605},
	{-0.59972763, 0.8002042},
	{-0.60957885, 0.79272544},
	{-0.6193367, 0.78512543},
	{-0.62899995, 0.7774054},
	{-0.6385669, 0.7695663},
	{-0.6480362, 0.76160955},
	{-0.65740633, 0.7535363},
	{-0.66667587, 0.74534774},
	{-0.6758435, 0.73704517},
	{-0.6849077, 0.7286299},
	{-0.6938671, 0.7201031},
	{-0.70272034, 0.71146613},
	{-0.71146613, 0.70272034},
	{-0.7201031, 0.6938671},
	{-0.7286299, 0.6849077},
	{-0.73704517, 0.6758435},
	{-0.74534774, 0.66667587},
	{-0.7535363, 0.65740633},
	{-0.76160955, 0.6480362},
	{-0.7695663, 0.6385669},
	{-0.7774054, 0.62899995},
	{-0.78512543, 0.6193367},
	{-0.79272544, 0.60957885},
	{-0.8002042, 0.59972763},
	{-0.8075605, 0.58978474},
	{-0.8147933, 0.57975155},
	{-0.82190144, 0.5696297},
	{-0.8288838, 0.55942076},
	{-0.83573943, 0.5491262},
	{-0.8424672, 0.5387476},
	{-0.8490661, 0.52828664},
	{-0.8555351, 0.51774484},
	{-0.8618732, 0.5071239},
	{-0.8680794, 0.4964253},
	{-0.8741529, 0.48565078},
	{-0.8800927, 0.47480196},
	{-0.88589776, 0.4638805},
	{-0.89156735, 0.4528881},
	{-0.89710057, 0.44182643},
	{-0.9024965, 0.43069714},
	{-0.9077544, 0.419502},
	{-0.91287345, 0.40824264},
	{-0.9178528, 0.39692086},
	{-0.9226918, 0.38553834},
	{-0.9273896, 0.37409684},
	{-0.9319456, 0.36259815},
	{-0.936359, 0.35104394},
	{-0.9406291, 0.33943605},
	{-0.9447554, 0.32777625},
	{-0.9487371, 0.3160663},
	{-0.9525737, 0.304308},
	{-0.95626456, 0.29250312},
	{-0.9598091, 0.2806535},
	{-0.9632069, 0.26876098},
	{-0.9664573, 0.25682732},
	{-0.96955985, 0.24485438},
	{-0.9725141, 0.23284398},
	{-0.97531956, 0.22079796},
	{-0.97797585, 0.20871817},
	{-0.98048246, 0.19660644},
	{-0.98283917, 0.18446463},
	{-0.9850455, 0.17229462},
	{-0.9871011, 0.16009824},
	{-0.9890057, 0.14787737},
	{-0.990759, 0.13563387},
	{-0.9923608, 0.12336964},
	{-0.9938107, 0.111086525},
	{-0.99510866, 0.09878642},
	{-0.9962543, 0.0864712},
	{-0.99724764, 0.074142754},
	{-0.99808836, 0.061802965},
	{-0.99877644, 0.04945372},
	{-0.9993117, 0.03709691},
	{-0.99969405, 0.024734428},
	{-0.9999235, 0.012368159},
	{-1.0, 0.0},
}

func b3GetQuantizedCosSin(code int) CosSin {
	b3Assert(-254 <= code && code <= 254, "-254 <= code <= 254")
	absCode := code
	if absCode < 0 {
		absCode = -absCode
	}
	index := MinInt(absCode, 254)
	cs := b3QuantizedCosSin[index]
	if code < 0 {
		cs.Sine = -cs.Sine
	}
	return cs
}

func b3QuantizeEdgeAngle(radians float32) int8 {
	scaled := float32(radians * (b3EdgeAngleSteps / PI))
	var quantized int
	if scaled >= 0.0 {
		quantized = int(scaled + 0.5)
	} else {
		quantized = -int(0.5 - scaled)
	}
	return int8(ClampInt(quantized, -127, 127))
}

func b3FoldOctahedral(x, y float32) Vec3 {
	sx := float32(-1.0)
	if x >= 0.0 {
		sx = 1.0
	}
	sy := float32(-1.0)
	if y >= 0.0 {
		sy = 1.0
	}
	return Vec3{
		X: (1.0 - AbsFloat(y)) * sx,
		Y: (1.0 - AbsFloat(x)) * sy,
		Z: 0.0,
	}
}

func b3DecodeRingDirection(code uint16) Vec3 {
	x := float32(float32(code&0xFF)*(2.0/255.0)) - 1.0
	y := float32(float32(code>>8)*(2.0/255.0)) - 1.0
	z := 1.0 - AbsFloat(x) - AbsFloat(y)
	if z < 0.0 {
		folded := b3FoldOctahedral(x, y)
		x = folded.X
		y = folded.Y
	}
	return Normalize(Vec3{X: x, Y: y, Z: z})
}

type b3RingEncoder struct {
	x        []float32
	y        []float32
	z        []float32
	entries  []uint16
	count    int
	capacity int
}

func b3PushRingEntry(encoder *b3RingEncoder, direction Vec3) {
	index := encoder.count
	b3Assert(index < encoder.capacity, "index < encoder.capacity")
	encoder.x[index] = direction.X
	encoder.y[index] = direction.Y
	encoder.z[index] = direction.Z
	encoder.count = index + 1
}

func b3MeshEncodeRingEntriesW4Scalar(xs, ys, zs []float32, count int) {
	for i := 0; i < count; i += 4 {
		x := b3LoadW4(xs[i:])
		y := b3LoadW4(ys[i:])
		z := b3LoadW4(zs[i:])
		zero := b3ZeroW4()
		one := b3SplatW4(1.0)
		minusOne := b3SplatW4(-1.0)
		sum := b3AddW4(b3AddW4(b3AbsW4(x), b3AbsW4(y)), b3AbsW4(z))
		ox := b3DivW4(x, sum)
		oy := b3DivW4(y, sum)
		fx := b3MulW4(b3SubW4(one, b3AbsW4(oy)), b3BlendW4(one, minusOne, b3LessThanW4(ox, zero)))
		fy := b3MulW4(b3SubW4(one, b3AbsW4(ox)), b3BlendW4(one, minusOne, b3LessThanW4(oy, zero)))
		below := b3LessThanW4(z, zero)
		ox = b3BlendW4(ox, fx, below)
		oy = b3BlendW4(oy, fy, below)
		scale := b3SplatW4(127.5)
		half := b3SplatW4(0.5)
		b3StoreW4(xs[i:], b3AddW4(b3MulW4(scale, b3AddW4(ox, one)), half))
		b3StoreW4(ys[i:], b3AddW4(b3MulW4(scale, b3AddW4(oy, one)), half))
	}
}

func b3MeshComputeDihedralAnglesW4Scalar(ys, xs, lenSqs []float32, count int) {
	for i := 0; i < count; i += 4 {
		x := b3MulW4(b3LoadW4(xs[i:]), b3SqrtW4(b3LoadW4(lenSqs[i:])))
		angle := b3Atan2W4(b3LoadW4(ys[i:]), x)
		b3StoreW4(ys[i:], angle)
	}
}

func b3EncodeRingEntries(encoder *b3RingEncoder) {
	xs := encoder.x
	ys := encoder.y
	zs := encoder.z
	count := encoder.count

	paddedCount := (count + 3) &^ 3
	b3Assert(paddedCount <= encoder.capacity, "paddedCount <= encoder.capacity")
	for i := count; i < paddedCount; i++ {
		xs[i] = 0.0
		ys[i] = 0.0
		zs[i] = 1.0
	}

	b3MeshEncodeRingEntriesW4(xs, ys, zs, count)

	for i := 0; i < count; i++ {
		u := ClampInt(int(xs[i]), 0, 255)
		v := ClampInt(int(ys[i]), 0, 255)
		encoder.entries[i] = uint16(u | (v << 8))
	}
}

func b3GetMeshNeighborNormal(mesh *Mesh, triangleIndex, edgeIndex int, normal *Vec3) bool {
	data := mesh.Data
	b3Assert(0 <= triangleIndex && triangleIndex < int(data.TriangleCount), "triangleIndex in range")
	b3Assert(0 <= edgeIndex && edgeIndex < 3, "edgeIndex in range")

	edgeAngles := data.EdgeAngles
	if len(edgeAngles) == 0 {
		return false
	}

	scale := mesh.Scale
	if scale.X*scale.Y*scale.Z < 0.0 {
		edgeIndex = 2 - edgeIndex
	}

	quantized := edgeAngles[3*triangleIndex+edgeIndex]
	if quantized == BoundaryEdgeAngle {
		return false
	}

	triangles := data.Triangles
	vertices := data.Vertices
	triangle := triangles[triangleIndex]
	indices := [3]int32{triangle.Index1, triangle.Index2, triangle.Index3}

	a := vertices[indices[edgeIndex]]
	b := vertices[indices[(edgeIndex+1)%3]]
	c := vertices[indices[(edgeIndex+2)%3]]
	n := Normalize(Cross(Sub(b, a), Sub(c, a)))
	outward := Cross(Normalize(Sub(b, a)), n)

	cs := b3GetQuantizedCosSin(2 * int(quantized))
	unscaled := Add(MulSV(cs.Cosine, n), MulSV(cs.Sine, outward))

	absScale := Abs(scale)
	if absScale.Y == absScale.X && absScale.Z == absScale.X {
		nx, ny, nz := unscaled.X, unscaled.Y, unscaled.Z
		if scale.X < 0.0 {
			nx = -nx
		}
		if scale.Y < 0.0 {
			ny = -ny
		}
		if scale.Z < 0.0 {
			nz = -nz
		}
		*normal = Vec3{X: nx, Y: ny, Z: nz}
		return true
	}

	invScale := Vec3{X: 1.0 / scale.X, Y: 1.0 / scale.Y, Z: 1.0 / scale.Z}
	*normal = Normalize(Mul(invScale, unscaled))
	return true
}

func b3GetMeshVertexIndex(mesh *Mesh, triangle MeshTriangle, vertexIndex int) int {
	scale := mesh.Scale
	if scale.X*scale.Y*scale.Z < 0.0 {
		vertexIndex = (3 - vertexIndex) % 3
	}
	indices := [3]int32{triangle.Index1, triangle.Index2, triangle.Index3}
	return int(indices[vertexIndex])
}

func b3GetMeshVertexFlag(mesh *Mesh, triangleIndex, vertexIndex int) int {
	data := mesh.Data
	b3Assert(0 <= triangleIndex && triangleIndex < int(data.TriangleCount), "triangleIndex in range")
	b3Assert(0 <= vertexIndex && vertexIndex < 3, "vertexIndex in range")

	vertexFlags := data.VertexFlags
	if len(vertexFlags) == 0 {
		return int(FlatVertex)
	}

	triangle := data.Triangles[triangleIndex]
	index := b3GetMeshVertexIndex(mesh, triangle, vertexIndex)
	return int(vertexFlags[index])
}

// b3MeshGetVertexRing returns the encoded ring direction codes and cliff count for vertexIndex.
// ok is false if the mesh has no vertex rings; entries is nil for flat vertices.
func b3MeshGetVertexRing(data *MeshData, vertexIndex int) (entries []uint16, cliffCount int, ok bool) {
	if data == nil || len(data.VertexRingHdrs) == 0 {
		return nil, 0, false
	}
	b3Assert(0 <= vertexIndex && vertexIndex < len(data.VertexRingHdrs), "vertexIndex in range")
	hdr := data.VertexRingHdrs[vertexIndex]
	if hdr.Count == 0 {
		return nil, 0, true
	}
	count := int(hdr.Count)
	entries = make([]uint16, count)
	start := int(hdr.Start)
	for i := 0; i < count; i++ {
		entries[i] = binary.LittleEndian.Uint16(data.VertexRing[start+2*i:])
	}
	return entries, int(hdr.Flags), true
}

// b3IsInMeshVertexRing tests whether the candidate manifold normal lies inside the vertex Voronoi region.
func b3IsInMeshVertexRing(mesh *Mesh, triangleIndex, vertexIndex int, normal Vec3, tolerance float32) bool {
	data := mesh.Data
	b3Assert(0 <= triangleIndex && triangleIndex < int(data.TriangleCount), "triangleIndex in range")
	b3Assert(0 <= vertexIndex && vertexIndex < 3, "vertexIndex in range")

	if len(data.VertexRingHdrs) == 0 {
		return true
	}

	triangles := data.Triangles
	triangle := triangles[triangleIndex]
	vertex := b3GetMeshVertexIndex(mesh, triangle, vertexIndex)

	scale := mesh.Scale
	var edgeScale, cliffScale Vec3
	absScale := Abs(scale)
	uniform := absScale.Y == absScale.X && absScale.Z == absScale.X
	if uniform {
		sx, sy, sz := float32(1.0), float32(1.0), float32(1.0)
		if scale.X < 0.0 {
			sx = -1.0
		}
		if scale.Y < 0.0 {
			sy = -1.0
		}
		if scale.Z < 0.0 {
			sz = -1.0
		}
		edgeScale = Vec3{X: sx, Y: sy, Z: sz}
		cliffScale = edgeScale
	} else {
		edgeScale = scale
		cliffScale = Vec3{X: 1.0 / scale.X, Y: 1.0 / scale.Y, Z: 1.0 / scale.Z}
	}

	hdr := data.VertexRingHdrs[vertex]
	if hdr.Count == 0 {
		// Flat vertex
		vertices := data.Vertices
		faceNormal := b3MakeNormalFromPoints(vertices[triangle.Index1], vertices[triangle.Index2], vertices[triangle.Index3])
		faceNormal = Normalize(Mul(cliffScale, faceNormal))
		cosAngle := Dot(normal, faceNormal)
		return cosAngle > 0.0 && cosAngle*cosAngle >= 1.0-float32(tolerance*tolerance)
	}

	entryCount := int(hdr.Count)
	cliffCount := int(hdr.Flags)
	edgeCount := entryCount - cliffCount
	start := int(hdr.Start)

	edgeNormal := Mul(edgeScale, normal)
	cliffNormal := Mul(cliffScale, normal)

	for i := 0; i < entryCount; i++ {
		isCliff := i >= edgeCount
		code := binary.LittleEndian.Uint16(data.VertexRing[start+2*i:])
		direction := b3DecodeRingDirection(code)

		var lean float32
		if isCliff {
			lean = Dot(cliffNormal, direction)
		} else {
			lean = Dot(edgeNormal, direction)
		}

		limit := tolerance
		if !uniform {
			if isCliff {
				limit *= Length(Mul(cliffScale, direction))
			} else {
				limit *= Length(Mul(edgeScale, direction))
			}
		}

		if lean > limit {
			return false
		}
	}

	return true
}

func b3IdentifyEdges(mesh *MeshData, normals []Vec3) {
	triangles := mesh.Triangles
	vertices := mesh.Vertices
	flags := mesh.Flags
	edgeAngles := mesh.EdgeAngles
	b3Assert(len(edgeAngles) > 0, "edgeAngles allocated")

	triangleCount := int(mesh.TriangleCount)
	edgeCount := 3 * triangleCount

	for i := 0; i < edgeCount; i++ {
		edgeAngles[i] = BoundaryEdgeAngle
	}

	edges := make([]b3MeshEdge, edgeCount)

	for i := 0; i < triangleCount; i++ {
		triangle := &triangles[i]
		i1 := int(triangle.Index1)
		i2 := int(triangle.Index2)
		i3 := int(triangle.Index3)

		edges[3*i+0] = b3MeshEdge{
			vertex1:            MinInt(i1, i2),
			vertex2:            MaxInt(i1, i2),
			triangle1:          i,
			triangle2:          NullIndex,
			triangleCount:      1,
			triangleEdgeIndex1: 0,
			triangleEdgeIndex2: 0xFF,
		}
		edges[3*i+1] = b3MeshEdge{
			vertex1:            MinInt(i2, i3),
			vertex2:            MaxInt(i2, i3),
			triangle1:          i,
			triangle2:          NullIndex,
			triangleCount:      1,
			triangleEdgeIndex1: 1,
			triangleEdgeIndex2: 0xFF,
		}
		edges[3*i+2] = b3MeshEdge{
			vertex1:            MinInt(i3, i1),
			vertex2:            MaxInt(i3, i1),
			triangle1:          i,
			triangle2:          NullIndex,
			triangleCount:      1,
			triangleEdgeIndex1: 2,
			triangleEdgeIndex2: 0xFF,
		}

		v1 := vertices[i1]
		v2 := vertices[i2]
		v3 := vertices[i3]
		e1 := Sub(v2, v1)
		e2 := Sub(v3, v1)
		normals[i] = Normalize(Cross(e1, e2))
	}

	// Counting sort for edges
	vertexCount := int(mesh.VertexCount)
	edgeStarts := make([]int, vertexCount+1)
	sortedEdges := make([]int, edgeCount)
	stamps := make([]int, vertexCount)
	firstEdges := make([]int, vertexCount)

	for i := 0; i < vertexCount; i++ {
		stamps[i] = NullIndex
	}

	for i := 0; i < edgeCount; i++ {
		b3Assert(0 <= edges[i].vertex1 && edges[i].vertex2 < vertexCount, "edge vertex range")
		edgeStarts[edges[i].vertex1+1]++
	}

	for i := 0; i < vertexCount; i++ {
		edgeStarts[i+1] += edgeStarts[i]
	}

	for i := 0; i < edgeCount; i++ {
		vertex1 := edges[i].vertex1
		sortedEdges[edgeStarts[vertex1]] = i
		edgeStarts[vertex1]++
	}

	// Find unique edges and assign adjacency
	begin := 0
	for vertex1 := 0; vertex1 < vertexCount; vertex1++ {
		end := edgeStarts[vertex1]
		for j := begin; j < end; j++ {
			i := sortedEdges[j]
			edge := &edges[i]
			vertex2 := edge.vertex2

			if stamps[vertex2] != vertex1 {
				stamps[vertex2] = vertex1
				firstEdges[vertex2] = i
				continue
			}

			otherIndex := firstEdges[vertex2]
			b3Assert(otherIndex < i, "otherIndex < i")

			base := &edges[otherIndex]
			if base.triangleCount == 1 {
				base.triangle2 = edge.triangle1
				base.triangleEdgeIndex2 = edge.triangleEdgeIndex1
			}
			base.triangleCount++
		}
		begin = end
	}

	angleCapacity := (edgeCount/2 + 3) &^ 3
	angleYs := make([]float32, angleCapacity)
	angleXs := make([]float32, angleCapacity)
	angleLengthSqs := make([]float32, angleCapacity)
	angleSlots := make([]int, 2*angleCapacity)
	angleCount := 0

	concaveFlags := [3]uint8{uint8(ConcaveEdge1), uint8(ConcaveEdge2), uint8(ConcaveEdge3)}
	invConcaveFlags := [3]uint8{uint8(InverseConcaveEdge1), uint8(InverseConcaveEdge2), uint8(InverseConcaveEdge3)}

	for i := 0; i < edgeCount; i++ {
		edge := &edges[i]
		if edge.triangleCount != 2 {
			continue
		}

		b3Assert(edge.triangleEdgeIndex1 < 3, "triangleEdgeIndex1 < 3")
		b3Assert(edge.triangleEdgeIndex2 < 3, "triangleEdgeIndex2 < 3")

		triangle1 := &triangles[edge.triangle1]
		triangle2 := &triangles[edge.triangle2]
		flag1 := &flags[edge.triangle1]
		flag2 := &flags[edge.triangle2]

		j1 := int(triangle2.Index1)
		j2 := int(triangle2.Index2)
		j3 := int(triangle2.Index3)

		opposite := NullIndex
		switch edge.triangleEdgeIndex2 {
		case 0:
			opposite = j3
		case 1:
			opposite = j1
		case 2:
			opposite = j2
		default:
			b3Assert(false, "invalid edge index")
		}

		i1 := int(triangle1.Index1)
		i2 := int(triangle1.Index2)
		i3 := int(triangle1.Index3)

		v1 := vertices[i1]
		v2 := vertices[i2]
		v3 := vertices[i3]
		p := vertices[opposite]
		n1 := normals[edge.triangle1]
		n2 := normals[edge.triangle2]

		indices1 := [3]int{i1, i2, i3}
		indices2 := [3]int{j1, j2, j3}
		k1 := int(edge.triangleEdgeIndex1)
		k2 := int(edge.triangleEdgeIndex2)
		if indices1[k1] == indices2[(k2+1)%3] {
			a := vertices[indices1[k1]]
			b := vertices[indices1[(k1+1)%3]]
			edgeVector := Sub(b, a)
			outward := Cross(edgeVector, n1)
			b3Assert(angleCount < angleCapacity, "angleCount < angleCapacity")
			angleYs[angleCount] = Dot(n2, outward)
			angleXs[angleCount] = Dot(n2, n1)
			angleLengthSqs[angleCount] = Dot(edgeVector, edgeVector)
			angleSlots[2*angleCount+0] = 3*edge.triangle1 + k1
			angleSlots[2*angleCount+1] = 3*edge.triangle2 + k2
			angleCount++
		}

		const cos5Deg float32 = 0.9962
		signedVolume := b3SignedVolume(v1, v2, v3, p)
		cosAngle := Dot(n1, n2)
		if signedVolume > 0.0 || cosAngle > cos5Deg {
			*flag1 |= concaveFlags[edge.triangleEdgeIndex1]
			*flag2 |= concaveFlags[edge.triangleEdgeIndex2]
		}
		if signedVolume < 0.0 || cosAngle > cos5Deg {
			*flag1 |= invConcaveFlags[edge.triangleEdgeIndex1]
			*flag2 |= invConcaveFlags[edge.triangleEdgeIndex2]
		}
	}

	paddedAngleCount := (angleCount + 3) &^ 3
	b3Assert(paddedAngleCount <= angleCapacity, "paddedAngleCount <= angleCapacity")
	for i := angleCount; i < paddedAngleCount; i++ {
		angleYs[i] = 0.0
		angleXs[i] = 0.0
		angleLengthSqs[i] = 0.0
	}

	b3MeshComputeDihedralAnglesW4(angleYs, angleXs, angleLengthSqs, angleCount)

	for i := 0; i < angleCount; i++ {
		quantized := b3QuantizeEdgeAngle(angleYs[i])
		edgeAngles[angleSlots[2*i+0]] = quantized
		edgeAngles[angleSlots[2*i+1]] = quantized
	}

	vertexFlags := mesh.VertexFlags
	b3Assert(len(vertexFlags) == vertexCount, "vertexFlags allocated")
	for i := 0; i < vertexCount; i++ {
		vertexFlags[i] = uint8(FlatVertex)
	}

	// Vertex flags for ghost collision handling
	for i := 0; i < triangleCount; i++ {
		indices := [3]int{int(triangles[i].Index1), int(triangles[i].Index2), int(triangles[i].Index3)}
		for k := 0; k < 3; k++ {
			angle := edgeAngles[3*i+k]
			a := indices[k]
			nextK := k + 1
			if k == 2 {
				nextK = 0
			}
			b := indices[nextK]

			if angle != 0 {
				vertexFlags[a] &^= uint8(FlatVertex)
				vertexFlags[b] &^= uint8(FlatVertex)
			}
			if angle < 0 && angle != BoundaryEdgeAngle {
				vertexFlags[a] |= uint8(ConcaveVertex)
				vertexFlags[b] |= uint8(ConcaveVertex)
			}
		}
	}
}

// Push the ring entry directions of a vertex to the encoder. Returns the cliff count.
func b3BuildVertexRing(mesh *MeshData, normals []Vec3, fan []int, vertex int, stamps []int, encoder *b3RingEncoder) int {
	triangles := mesh.Triangles
	vertices := mesh.Vertices
	edgeAngles := mesh.EdgeAngles

	for i := 0; i < len(fan); i++ {
		triangle := triangles[fan[i]]
		indices := [3]int{int(triangle.Index1), int(triangle.Index2), int(triangle.Index3)}
		k := 2
		if indices[0] == vertex {
			k = 0
		} else if indices[1] == vertex {
			k = 1
		}

		nextK := k + 1
		if k == 2 {
			nextK = 0
		}
		prevK := k - 1
		if k == 0 {
			prevK = 2
		}
		others := [2]int{indices[nextK], indices[prevK]}

		for j := 0; j < 2; j++ {
			other := others[j]
			if stamps[other] == vertex {
				continue
			}
			stamps[other] = vertex
			b3PushRingEntry(encoder, Sub(vertices[other], vertices[vertex]))
		}
	}

	cliffCount := 0
	for i := 0; i < len(fan); i++ {
		triangleIndex := fan[i]
		triangle := triangles[triangleIndex]
		indices := [3]int{int(triangle.Index1), int(triangle.Index2), int(triangle.Index3)}
		k := 2
		if indices[0] == vertex {
			k = 0
		} else if indices[1] == vertex {
			k = 1
		}
		prevK := k - 1
		if k == 0 {
			prevK = 2
		}
		edgeIndices := [2]int{k, prevK}

		for j := 0; j < 2; j++ {
			if edgeAngles[3*triangleIndex+edgeIndices[j]] != BoundaryEdgeAngle {
				continue
			}
			b3PushRingEntry(encoder, Neg(normals[triangleIndex]))
			cliffCount++
		}
	}

	return cliffCount
}

// Build a neighbor angle ring for each vertex to mitigate ghost collisions.
func b3AppendVertexRings(mesh *MeshData, normals []Vec3) {
	triangles := mesh.Triangles
	vertexFlags := mesh.VertexFlags
	b3Assert(len(vertexFlags) > 0, "vertexFlags != nil")

	vertexCount := int(mesh.VertexCount)
	triangleCount := int(mesh.TriangleCount)

	fanStarts := make([]int, vertexCount+1)
	fans := make([]int, 3*triangleCount)
	cursors := make([]int, vertexCount)
	stamps := make([]int, vertexCount)
	ringStarts := make([]int, vertexCount+1)

	for i := 0; i < triangleCount; i++ {
		fanStarts[triangles[i].Index1+1]++
		fanStarts[triangles[i].Index2+1]++
		fanStarts[triangles[i].Index3+1]++
	}
	for i := 0; i < vertexCount; i++ {
		fanStarts[i+1] += fanStarts[i]
	}

	copy(cursors, fanStarts[:vertexCount])
	for i := 0; i < triangleCount; i++ {
		v1 := triangles[i].Index1
		fans[cursors[v1]] = i
		cursors[v1]++
		v2 := triangles[i].Index2
		fans[cursors[v2]] = i
		cursors[v2]++
		v3 := triangles[i].Index3
		fans[cursors[v3]] = i
		cursors[v3]++
	}

	for i := 0; i < vertexCount; i++ {
		stamps[i] = NullIndex
	}

	startsOffset := uint64(mesh.ByteCount)
	ringOffset := startsOffset + b3AlignUp8(uint64(vertexCount+1)*4)

	edgeAngles := mesh.EdgeAngles
	entryBound := 0
	for i := 0; i < vertexCount; i++ {
		if (vertexFlags[i] & uint8(FlatVertex)) == 0 {
			entryBound += 2 * (fanStarts[i+1] - fanStarts[i])
		}
	}
	for i := 0; i < 3*triangleCount; i++ {
		if edgeAngles[i] == BoundaryEdgeAngle {
			entryBound += 2
		}
	}

	capacity := (entryBound + 3) &^ 3
	encoder := b3RingEncoder{
		x:        make([]float32, capacity),
		y:        make([]float32, capacity),
		z:        make([]float32, capacity),
		entries:  make([]uint16, capacity),
		count:    0,
		capacity: capacity,
	}

	entryStarts := make([]int, vertexCount+1)
	cliffCounts := make([]int, vertexCount)

	offset := ringOffset
	for i := 0; i < vertexCount; i++ {
		ringStarts[i] = int(offset)
		entryStarts[i] = encoder.count
		cliffCounts[i] = 0
		if (vertexFlags[i] & uint8(FlatVertex)) != 0 {
			continue
		}

		fan := fans[fanStarts[i]:fanStarts[i+1]]
		cliffCounts[i] = b3BuildVertexRing(mesh, normals, fan, i, stamps, &encoder)
		entryCount := encoder.count - entryStarts[i]
		offset += 2 + uint64(entryCount)*2
	}

	ringStarts[vertexCount] = int(offset)
	entryStarts[vertexCount] = encoder.count

	b3EncodeRingEntries(&encoder)

	byteCount := ringOffset + b3AlignUp8(offset-ringOffset)
	ringBlobLen := int(byteCount - startsOffset)
	ringBlob := make([]byte, ringBlobLen)
	ringHdrs := make([]b3MeshVertexRing, vertexCount)

	for i := 0; i <= vertexCount; i++ {
		binary.LittleEndian.PutUint32(ringBlob[4*i:], uint32(ringStarts[i]))
	}

	for i := 0; i < vertexCount; i++ {
		if ringStarts[i+1] == ringStarts[i] {
			continue
		}

		b3Assert(cliffCounts[i] <= 0xFFFF, "cliffCount <= UINT16_MAX")
		rel := ringStarts[i] - int(startsOffset)
		binary.LittleEndian.PutUint16(ringBlob[rel:], uint16(cliffCounts[i]))

		entryCount := entryStarts[i+1] - entryStarts[i]
		b3Assert(entryCount <= 0xFFFF, "entryCount <= UINT16_MAX")
		for e := 0; e < entryCount; e++ {
			binary.LittleEndian.PutUint16(ringBlob[rel+2+2*e:], encoder.entries[entryStarts[i]+e])
		}

		ringHdrs[i] = b3MeshVertexRing{
			Start: uint32(rel + 2),
			Count: uint16(entryCount),
			Flags: uint16(cliffCounts[i]),
		}
	}

	mesh.ByteCount = int32(byteCount)
	mesh.VertexRing = ringBlob
	mesh.VertexRingHdrs = ringHdrs
}

// b3HashMeshData hashes the canonical C17-layout binary representation of MeshData (with hash field zeroed).
func b3HashMeshData(mesh *MeshData) uint64 {
	if mesh == nil {
		return 1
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
	// Header (104 bytes)
	binary.LittleEndian.PutUint64(buf[0:], mesh.Version)
	// buf[8:16] = 0 (hash field zeroed)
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

	// Nodes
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

	// Vertices
	off = int(vertexOffset)
	for i := 0; i < vertexCount; i++ {
		v := mesh.Vertices[i]
		binary.LittleEndian.PutUint32(buf[off+0:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(buf[off+4:], math.Float32bits(v.Y))
		binary.LittleEndian.PutUint32(buf[off+8:], math.Float32bits(v.Z))
		off += 12
	}

	// Triangles
	off = int(triangleOffset)
	for i := 0; i < triangleCount; i++ {
		t := mesh.Triangles[i]
		binary.LittleEndian.PutUint32(buf[off+0:], uint32(t.Index1))
		binary.LittleEndian.PutUint32(buf[off+4:], uint32(t.Index2))
		binary.LittleEndian.PutUint32(buf[off+8:], uint32(t.Index3))
		off += 12
	}

	// MaterialIndices & Flags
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

	return b3Hash64NonZero(buf)
}

// b3CompareMeshData checks structural equality of two MeshData instances.
func b3CompareMeshData(a, b *MeshData) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Version != b.Version || a.Hash != b.Hash || a.ByteCount != b.ByteCount ||
		a.Bounds != b.Bounds || a.SurfaceArea != b.SurfaceArea || a.TreeHeight != b.TreeHeight ||
		a.DegenerateCount != b.DegenerateCount || a.NodeCount != b.NodeCount ||
		a.VertexCount != b.VertexCount || a.TriangleCount != b.TriangleCount ||
		a.MaterialCount != b.MaterialCount {
		return false
	}
	if len(a.Nodes) != len(b.Nodes) || len(a.Vertices) != len(b.Vertices) ||
		len(a.Triangles) != len(b.Triangles) || len(a.MaterialIndices) != len(b.MaterialIndices) ||
		len(a.Flags) != len(b.Flags) || len(a.EdgeAngles) != len(b.EdgeAngles) ||
		len(a.VertexFlags) != len(b.VertexFlags) || len(a.VertexRing) != len(b.VertexRing) {
		return false
	}
	for i := range a.Nodes {
		if a.Nodes[i] != b.Nodes[i] {
			return false
		}
	}
	for i := range a.Vertices {
		if a.Vertices[i] != b.Vertices[i] {
			return false
		}
	}
	for i := range a.Triangles {
		if a.Triangles[i] != b.Triangles[i] {
			return false
		}
	}
	for i := range a.MaterialIndices {
		if a.MaterialIndices[i] != b.MaterialIndices[i] {
			return false
		}
	}
	for i := range a.Flags {
		if a.Flags[i] != b.Flags[i] {
			return false
		}
	}
	for i := range a.EdgeAngles {
		if a.EdgeAngles[i] != b.EdgeAngles[i] {
			return false
		}
	}
	for i := range a.VertexFlags {
		if a.VertexFlags[i] != b.VertexFlags[i] {
			return false
		}
	}
	for i := range a.VertexRing {
		if a.VertexRing[i] != b.VertexRing[i] {
			return false
		}
	}
	return true
}

// CreateGridMesh creates a grid mesh along the x and z axes.
func CreateGridMesh(xCount, zCount int, cellWidth float32, materialCount int, identifyEdges bool) *MeshData {
	b3Assert(0 <= materialCount && materialCount <= 255, "0 <= materialCount <= 255")

	vertexCount := (xCount + 1) * (zCount + 1)
	vertices := make([]Vec3, vertexCount)
	index := 0

	xWidth := cellWidth * float32(xCount)
	zWidth := cellWidth * float32(zCount)

	x := -0.5 * xWidth
	for ix := 0; ix <= xCount; ix++ {
		z := -0.5 * zWidth
		for iz := 0; iz <= zCount; iz++ {
			vertices[index] = Vec3{X: x, Y: 0.0, Z: z}
			z += cellWidth
			index++
		}
		x += cellWidth
	}
	b3Assert(index == vertexCount, "index == vertexCount")

	triangleCount := 2 * xCount * zCount
	indices := make([]int32, 3*triangleCount)

	var materialIndices []uint8
	if materialCount > 0 {
		materialIndices = make([]uint8, triangleCount)
	}

	materialIndex := 0
	index = 0
	for ix := 0; ix < xCount; ix++ {
		for iz := 0; iz < zCount; iz++ {
			index1 := iz + (zCount+1)*ix
			index2 := index1 + 1
			index3 := index2 + (zCount + 1)
			index4 := index3 - 1

			b3Assert(index1 < vertexCount && index2 < vertexCount && index3 < vertexCount && index4 < vertexCount, "grid indices in range")

			indices[index+0] = int32(index1)
			indices[index+1] = int32(index2)
			indices[index+2] = int32(index3)

			indices[index+3] = int32(index3)
			indices[index+4] = int32(index4)
			indices[index+5] = int32(index1)

			if materialCount > 0 {
				materialIndices[2*materialIndex+0] = uint8(materialIndex % materialCount)
				materialIndices[2*materialIndex+1] = uint8(materialIndex % materialCount)
			}

			materialIndex++
			index += 6
		}
	}
	b3Assert(index == 3*triangleCount, "index == 3 * triangleCount")

	def := MeshDef{
		Vertices:        vertices,
		Indices:         indices,
		MaterialIndices: materialIndices,
		UseMedianSplit:  true,
		IdentifyEdges:   identifyEdges,
	}

	return CreateMesh(&def, nil)
}

// CreateWaveMesh creates a wave mesh along the x and z axes.
func CreateWaveMesh(xCount, zCount int, cellWidth, amplitude, rowFrequency, columnFrequency float32) *MeshData {
	vertexCount := (xCount + 1) * (zCount + 1)
	vertices := make([]Vec3, vertexCount)
	index := 0

	xWidth := cellWidth * float32(xCount)
	zWidth := cellWidth * float32(zCount)

	omegaZ := 2.0 * PI * rowFrequency * cellWidth
	omegaX := 2.0 * PI * columnFrequency * cellWidth

	x := -0.5 * xWidth
	for ix := 0; ix <= xCount; ix++ {
		cs := ComputeCosSin(omegaX * float32(ix))
		rowHeight := cs.Sine

		z := -0.5 * zWidth
		for iz := 0; iz <= zCount; iz++ {
			cs = ComputeCosSin(omegaZ * float32(iz))
			columnHeight := cs.Sine

			y := amplitude * rowHeight * columnHeight
			vertices[index] = Vec3{X: x, Y: y, Z: z}
			z += cellWidth
			index++
		}
		x += cellWidth
	}
	b3Assert(index == vertexCount, "index == vertexCount")

	triangleCount := 2 * xCount * zCount
	indices := make([]int32, 3*triangleCount)

	index = 0
	for ix := 0; ix < xCount; ix++ {
		for iz := 0; iz < zCount; iz++ {
			index1 := iz + (zCount+1)*ix
			index2 := index1 + 1
			index3 := index2 + (zCount + 1)
			index4 := index3 - 1

			b3Assert(index1 < vertexCount && index2 < vertexCount && index3 < vertexCount && index4 < vertexCount, "wave indices in range")

			indices[index+0] = int32(index1)
			indices[index+1] = int32(index2)
			indices[index+2] = int32(index3)

			indices[index+3] = int32(index3)
			indices[index+4] = int32(index4)
			indices[index+5] = int32(index1)

			index += 6
		}
	}
	b3Assert(index == 3*triangleCount, "index == 3 * triangleCount")

	def := MeshDef{
		Vertices:       vertices,
		Indices:        indices,
		UseMedianSplit: true,
		IdentifyEdges:  true,
	}

	return CreateMesh(&def, nil)
}

// CreateTorusMesh creates a torus mesh.
func CreateTorusMesh(radialResolution, tubularResolution int, radius, thickness float32) *MeshData {
	vertices := make([]Vec3, 0, radialResolution*tubularResolution)

	for radialIndex := 0; radialIndex < radialResolution; radialIndex++ {
		for tubularIndex := 0; tubularIndex < tubularResolution; tubularIndex++ {
			u := float32(tubularIndex) / float32(tubularResolution) * twoPI
			v := float32(radialIndex) / float32(radialResolution) * twoPI

			x := (radius + float32(thickness*Cos(v))) * Cos(u)
			y := (radius + float32(thickness*Cos(v))) * Sin(u)
			z := thickness * Sin(v)

			vertices = append(vertices, Vec3{X: x, Y: y, Z: z})
		}
	}

	indices := make([]int32, 0, 6*radialResolution*tubularResolution)
	for radialIndex1 := 0; radialIndex1 < radialResolution; radialIndex1++ {
		radialIndex2 := (radialIndex1 + 1) % radialResolution
		for tubularIndex1 := 0; tubularIndex1 < tubularResolution; tubularIndex1++ {
			tubularIndex2 := (tubularIndex1 + 1) % tubularResolution
			index1 := int32(radialIndex1*tubularResolution + tubularIndex1)
			index2 := int32(radialIndex1*tubularResolution + tubularIndex2)
			index3 := int32(radialIndex2*tubularResolution + tubularIndex2)
			index4 := int32(radialIndex2*tubularResolution + tubularIndex1)

			indices = append(indices, index1, index2, index3, index3, index4, index1)
		}
	}

	def := MeshDef{
		Vertices:       vertices,
		Indices:        indices,
		UseMedianSplit: false,
		IdentifyEdges:  true,
	}

	return CreateMesh(&def, nil)
}

// CreateBoxMesh creates a box mesh.
func CreateBoxMesh(center, extent Vec3, identifyEdges bool) *MeshData {
	x, y, z := extent.X, extent.Y, extent.Z
	vertices := []Vec3{
		{x, y, z}, {-x, y, z}, {-x, -y, z}, {x, -y, z},
		{x, y, -z}, {-x, y, -z}, {-x, -y, -z}, {x, -y, -z},
	}

	for i := 0; i < 8; i++ {
		vertices[i] = Add(vertices[i], center)
	}

	indices := []int32{
		0, 1, 3, 1, 2, 3, // front
		0, 4, 1, 1, 4, 5, // top
		0, 3, 7, 4, 0, 7, // right
		4, 7, 5, 6, 5, 7, // back
		1, 5, 2, 6, 2, 5, // left
		3, 2, 7, 6, 7, 2, // bottom
	}

	def := MeshDef{
		Vertices:       vertices,
		Indices:        indices,
		UseMedianSplit: false,
		IdentifyEdges:  identifyEdges,
	}

	return CreateMesh(&def, nil)
}

// CreateHollowBoxMesh creates an inward-facing hollow box mesh.
func CreateHollowBoxMesh(center, extent Vec3) *MeshData {
	x, y, z := extent.X, extent.Y, extent.Z
	vertices := []Vec3{
		{x, y, z}, {-x, y, z}, {-x, -y, z}, {x, -y, z},
		{x, y, -z}, {-x, y, -z}, {-x, -y, -z}, {x, -y, -z},
	}

	for i := 0; i < 8; i++ {
		vertices[i] = Add(vertices[i], center)
	}

	indices := []int32{
		3, 1, 0, 3, 2, 1, // front
		1, 4, 0, 5, 4, 1, // top
		7, 3, 0, 7, 0, 4, // right
		5, 7, 4, 7, 5, 6, // back
		2, 5, 1, 5, 2, 6, // left
		7, 2, 3, 2, 7, 6, // bottom
	}

	def := MeshDef{
		Vertices:       vertices,
		Indices:        indices,
		UseMedianSplit: false,
		IdentifyEdges:  true,
	}

	return CreateMesh(&def, nil)
}

// CreatePlatformMesh creates a truncated pyramid platform mesh.
func CreatePlatformMesh(center Vec3, height, topWidth, bottomWidth float32) *MeshData {
	hb := 0.5 * bottomWidth
	ht := 0.5 * topWidth
	hy := 0.5 * height
	vertices := []Vec3{
		{ht, hy, ht}, {-ht, hy, ht}, {-hb, -hy, hb}, {hb, -hy, hb},
		{ht, hy, -ht}, {-ht, hy, -ht}, {-hb, -hy, -hb}, {hb, -hy, -hb},
	}

	for i := 0; i < 8; i++ {
		vertices[i] = Add(vertices[i], center)
	}

	indices := []int32{
		0, 1, 3, 1, 2, 3, // front
		0, 4, 1, 1, 4, 5, // top
		0, 3, 7, 4, 0, 7, // right
		4, 7, 5, 6, 5, 7, // back
		1, 5, 2, 6, 2, 5, // left
		3, 2, 7, 6, 7, 2, // bottom
	}

	def := MeshDef{
		Vertices:       vertices,
		Indices:        indices,
		UseMedianSplit: true,
		IdentifyEdges:  true,
	}

	return CreateMesh(&def, nil)
}

// CreateMesh creates a generic triangle mesh with a BVH and optional edge/vertex-ring adjacency.
func CreateMesh(def *MeshDef, degenerateTriangleIndices []int) *MeshData {
	if def == nil {
		return nil
	}

	vertexCount := len(def.Vertices)
	triangleCount := len(def.Indices) / 3
	if vertexCount < 3 || triangleCount <= 0 || len(def.Indices) < 3*triangleCount {
		return nil
	}

	meshBounds := b3Bounds3Empty

	indices := make([]int32, 3*triangleCount)
	vertices := make([]Vec3, vertexCount)

	if def.WeldVertices && def.WeldTolerance > 0.0 {
		data := b3WeldData{
			srcVertices: def.Vertices,
			srcIndices:  def.Indices,
			dstVertices: vertices,
			dstIndices:  indices,
			vertexCount: vertexCount,
			indexCount:  3 * triangleCount,
		}
		vertexCount = b3WeldVertices(&data, def.WeldTolerance)
		vertices = vertices[:vertexCount]
		b3Assert(vertexCount <= len(def.Vertices), "vertexCount <= len(def.Vertices)")
	} else {
		copy(vertices, def.Vertices)
		copy(indices, def.Indices[:3*triangleCount])
	}

	primitives := make([]b3Primitive, 0, triangleCount)
	degenerateCount := 0
	degenerateCapacity := len(degenerateTriangleIndices)
	linearSlop := LinearSlop()
	minArea := 0.01 * linearSlop * linearSlop
	surfaceArea := float32(0.0)
	materialCount := 1
	clockWise := def.ClockWiseWinding
	hasMaterials := len(def.MaterialIndices) > 0

	for index := 0; index < triangleCount; index++ {
		index1 := int(indices[3*index+0])
		index2 := int(indices[3*index+1])
		index3 := int(indices[3*index+2])

		b3Assert(0 <= index1 && index1 < vertexCount, "index1 in range")
		b3Assert(0 <= index2 && index2 < vertexCount, "index2 in range")
		b3Assert(0 <= index3 && index3 < vertexCount, "index3 in range")

		vertex1 := vertices[index1]
		vertex2 := vertices[index2]
		vertex3 := vertices[index3]

		normal := Cross(Sub(vertex2, vertex1), Sub(vertex3, vertex1))
		area := float32(0.5 * Length(normal))

		if area < minArea {
			if index1 != index2 && index1 != index3 && index2 != index3 {
				if degenerateTriangleIndices != nil && degenerateCount < degenerateCapacity {
					degenerateTriangleIndices[degenerateCount] = index
				}
				degenerateCount++
			}
			continue
		}

		surfaceArea += area

		box := AABB{
			LowerBound: Min(vertex1, Min(vertex2, vertex3)),
			UpperBound: Max(vertex1, Max(vertex2, vertex3)),
		}
		center := AABBCenter(box)

		primitives = append(primitives, b3Primitive{
			aabb:          box,
			center:        center,
			triangleIndex: index,
		})

		if hasMaterials {
			materialCount = MaxInt(materialCount, int(def.MaterialIndices[index])+1)
		}

		meshBounds = AABBUnion(meshBounds, box)
	}

	triangleCount = len(primitives)

	if !IsSaneAABB(meshBounds) {
		return nil
	}

	var tempNodes b3Array[MeshNode]
	tempNodes.reserve(2*triangleCount - 1)

	treeHeight := 0
	b3BuildRecursive(&tempNodes, primitives, 0, def.UseMedianSplit, &treeHeight)

	// Compute canonical byteCount matching C17 blob layout
	byteCount := b3AlignUp8(b3MeshDataHeaderSize)
	byteCount += b3AlignUp8(uint64(tempNodes.count()) * 32)
	byteCount += b3AlignUp8(uint64(vertexCount) * 12)
	byteCount += b3AlignUp8(uint64(triangleCount) * 12)
	byteCount += b3AlignUp8(uint64(triangleCount))
	byteCount += b3AlignUp8(uint64(triangleCount))
	if def.IdentifyEdges {
		byteCount += b3AlignUp8(uint64(3 * triangleCount))
		byteCount += b3AlignUp8(uint64(vertexCount))
	}

	mesh := &MeshData{
		Version:         MeshVersion,
		ByteCount:       int32(byteCount),
		Bounds:          meshBounds,
		SurfaceArea:     surfaceArea,
		TreeHeight:      int32(treeHeight),
		DegenerateCount: int32(degenerateCount),
		NodeCount:       int32(tempNodes.count()),
		VertexCount:     int32(vertexCount),
		TriangleCount:   int32(triangleCount),
		MaterialCount:   int32(materialCount),
		Nodes:           make([]MeshNode, tempNodes.count()),
		Vertices:        make([]Vec3, vertexCount),
		Triangles:       make([]MeshTriangle, triangleCount),
		MaterialIndices: make([]uint8, triangleCount),
		Flags:           make([]uint8, triangleCount),
	}

	if def.IdentifyEdges {
		mesh.EdgeAngles = make([]int8, 3*triangleCount)
		mesh.VertexFlags = make([]uint8, vertexCount)
	}

	copy(mesh.Nodes, tempNodes.data)
	copy(mesh.Vertices, vertices)

	for index := 0; index < triangleCount; index++ {
		primitive := primitives[index]

		i1 := 3*primitive.triangleIndex + 0
		i2 := 3*primitive.triangleIndex + 1
		i3 := 3*primitive.triangleIndex + 2
		if clockWise {
			i2, i3 = i3, i2
		}

		mesh.Triangles[index] = MeshTriangle{
			Index1: indices[i1],
			Index2: indices[i2],
			Index3: indices[i3],
		}
		mesh.Flags[index] = 0

		if hasMaterials {
			mesh.MaterialIndices[index] = def.MaterialIndices[primitive.triangleIndex]
		}
	}

	if !b3SortMeshTriangles(mesh) {
		return nil
	}

	if def.IdentifyEdges {
		normals := make([]Vec3, mesh.TriangleCount)
		b3IdentifyEdges(mesh, normals)
		b3AppendVertexRings(mesh, normals)
	}

	b3Validate(b3IsNonDegenerateMesh(mesh, minArea), "b3IsNonDegenerateMesh")
	b3Validate(b3IsConsistentMesh(mesh), "b3IsConsistentMesh")

	mesh.Hash = 0
	mesh.Hash = b3HashMeshData(mesh)

	b3TrackAlloc(int64(mesh.ByteCount))
	return mesh
}

// DestroyMesh releases tracked memory for a mesh.
func DestroyMesh(mesh *MeshData) {
	if mesh == nil {
		return
	}
	b3TrackFree(int64(mesh.ByteCount))
}

func b3MakeLocalProxyBuf(proxy *ShapeProxy, transform Transform, buffer []Vec3) ShapeProxy {
	invTransform := InvertTransform(transform)
	r := MakeMatrixFromQuat(invTransform.Q)

	count := MinInt(len(proxy.Points), MaxShapeCastPoints)
	for i := 0; i < count; i++ {
		buffer[i] = Add(MulMV(r, proxy.Points[i]), invTransform.P)
	}

	return ShapeProxy{
		Points: buffer[:count],
		Radius: proxy.Radius,
	}
}

func b3ComputeLocalProxyAABB(proxy *ShapeProxy) AABB {
	points := proxy.Points
	aabb := AABB{
		LowerBound: points[0],
		UpperBound: points[0],
	}
	for i := 1; i < len(points); i++ {
		aabb.LowerBound = Min(aabb.LowerBound, points[i])
		aabb.UpperBound = Max(aabb.UpperBound, points[i])
	}
	r := Vec3{X: proxy.Radius, Y: proxy.Radius, Z: proxy.Radius}
	aabb.LowerBound = Sub(aabb.LowerBound, r)
	aabb.UpperBound = Add(aabb.UpperBound, r)
	return aabb
}

// OverlapMesh tests whether a shape proxy overlaps a mesh.
func OverlapMesh(shape *Mesh, shapeTransform Transform, proxy *ShapeProxy) bool {
	b3Assert(len(proxy.Points) > 0, "len(proxy.Points) > 0")
	if shape == nil || shape.Data == nil || len(shape.Data.Nodes) == 0 {
		return false
	}

	var cache SimplexCache
	var buffer [MaxShapeCastPoints]Vec3
	localProxy := b3MakeLocalProxyBuf(proxy, shapeTransform, buffer[:])
	aabb := b3ComputeLocalProxyAABB(&localProxy)

	meshScale := shape.Scale
	invScale := b3DivV(b3OneVConst, meshScale)
	temp1 := b3MulV(invScale, aabb.LowerBound)
	temp2 := b3MulV(invScale, aabb.UpperBound)
	invScaledBoundsMin := b3MinV(temp1, temp2)
	invScaledBoundsMax := b3MaxV(temp1, temp2)
	invScaledBoundsCenter := b3MulV(b3HalfVConst, b3AddV(invScaledBoundsMin, invScaledBoundsMax))
	invScaledBoundsExtent := b3SubV(invScaledBoundsMax, invScaledBoundsCenter)

	input := DistanceInput{
		ProxyB:    localProxy,
		Transform: TransformIdentity,
		UseRadii:  true,
	}

	nodes := shape.Data.Nodes
	triangles := shape.Data.Triangles
	vertices := shape.Data.Vertices

	count := 0
	var stack [b3MeshStackSize]int
	nodeIndex := 0
	tolerance := 0.1 * LinearSlop()

	for {
		node := &nodes[nodeIndex]
		nodeMin := node.LowerBound
		nodeMax := node.UpperBound
		if b3TestBoundsOverlap(nodeMin, nodeMax, invScaledBoundsMin, invScaledBoundsMax) {
			if node.isLeaf() {
				triangleCount := int(node.triangleCount())
				triangleOffset := int(node.TriangleOffset)

				for index := 0; index < triangleCount; index++ {
					triangleIndex := triangleOffset + index
					triangle := triangles[triangleIndex]

					vertex1 := vertices[triangle.Index1]
					vertex2 := vertices[triangle.Index2]
					vertex3 := vertices[triangle.Index3]

					if b3TestBoundsTriangleOverlap(invScaledBoundsCenter, invScaledBoundsExtent, vertex1, vertex2, vertex3) {
						triangleVertices := [3]Vec3{
							Mul(meshScale, vertex1),
							Mul(meshScale, vertex2),
							Mul(meshScale, vertex3),
						}
						input.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
						cache.Count = 0

						output := ShapeDistance(&input, &cache, nil)
						if output.Distance < tolerance {
							return true
						}
					}
				}
			} else {
				b3Assert(count <= b3MeshStackSize-1, "stack overflow")
				stack[count] = b3GetRightChildIndex(nodes, nodeIndex)
				count++
				nodeIndex = b3GetLeftChildIndex(nodes, nodeIndex)
				continue
			}
		}

		if count == 0 {
			break
		}
		count--
		nodeIndex = stack[count]
	}

	return false
}

// ComputeMeshAABB computes the bounding box of a transformed, scaled mesh.
func ComputeMeshAABB(shape *MeshData, transform Transform, scale Vec3) AABB {
	scaledLower := Mul(scale, shape.Bounds.LowerBound)
	scaledUpper := Mul(scale, shape.Bounds.UpperBound)
	bounds := AABB{LowerBound: Min(scaledLower, scaledUpper), UpperBound: Max(scaledLower, scaledUpper)}
	return AABBTransform(transform, bounds)
}

// RayCastMesh performs a ray cast against a mesh in local space.
func RayCastMesh(mesh *Mesh, input *RayCastInput) CastOutput {
	data := mesh.Data
	meshScale := mesh.Scale

	bestOutput := CastOutput{
		Fraction:      input.MaxFraction,
		TriangleIndex: NullIndex,
	}

	if data == nil || len(data.Nodes) == 0 {
		return bestOutput
	}

	lambda := b3SplatV(input.MaxFraction)
	rayStart := input.Origin
	rayDelta := input.Translation

	invScale := b3DivV(b3OneVConst, meshScale)
	ccw := meshScale.X*meshScale.Y*meshScale.Z > 0.0

	invScaledRayStart := b3MulV(invScale, rayStart)
	invScaledRayDelta := b3MulV(invScale, rayDelta)
	invScaledRayEnd := b3AddV(invScaledRayStart, b3MulV(lambda, invScaledRayDelta))
	invScaledRayMin := b3MinV(invScaledRayStart, invScaledRayEnd)
	invScaledRayMax := b3MaxV(invScaledRayStart, invScaledRayEnd)

	nodes := data.Nodes
	triangles := data.Triangles
	vertices := data.Vertices
	materialIndices := data.MaterialIndices

	count := 0
	var stack [b3MeshStackSize]int
	nodeIndex := 0

	for {
		node := &nodes[nodeIndex]
		nodeMin := node.LowerBound
		nodeMax := node.UpperBound

		if b3TestBoundsOverlap(nodeMin, nodeMax, invScaledRayMin, invScaledRayMax) &&
			b3TestBoundsRayOverlap(nodeMin, nodeMax, invScaledRayStart, invScaledRayDelta) {
			if node.isLeaf() {
				triangleCount := int(node.triangleCount())
				triangleOffset := int(node.TriangleOffset)

				for index := 0; index < triangleCount; index++ {
					triangleIndex := triangleOffset + index
					triangle := triangles[triangleIndex]

					vertex1 := Mul(meshScale, vertices[triangle.Index1])
					var vertex2, vertex3 Vec3
					if ccw {
						vertex2 = Mul(meshScale, vertices[triangle.Index2])
						vertex3 = Mul(meshScale, vertices[triangle.Index3])
					} else {
						vertex2 = Mul(meshScale, vertices[triangle.Index3])
						vertex3 = Mul(meshScale, vertices[triangle.Index2])
					}

					alpha := b3IntersectRayTriangle(rayStart, rayDelta, vertex1, vertex2, vertex3)
					b3Assert(0.0 <= alpha && alpha <= 1.0, "0 <= alpha <= 1")

					if alpha < bestOutput.Fraction {
						edge1 := Sub(vertex2, vertex1)
						edge2 := Sub(vertex3, vertex1)
						bestOutput.Normal = Normalize(Cross(edge1, edge2))
						bestOutput.Point = Add(input.Origin, MulSV(alpha, input.Translation))
						bestOutput.Fraction = alpha
						bestOutput.TriangleIndex = triangleIndex
						bestOutput.MaterialIndex = int(materialIndices[triangleIndex])
						bestOutput.Hit = true

						lambda = b3SplatV(alpha)
						invScaledRayEnd = b3AddV(invScaledRayStart, b3MulV(lambda, invScaledRayDelta))
						invScaledRayMin = b3MinV(invScaledRayStart, invScaledRayEnd)
						invScaledRayMax = b3MaxV(invScaledRayStart, invScaledRayEnd)
					}
				}
			} else {
				axis := int(node.axis())
				if b3GetByIndex(invScaledRayDelta, axis) > 0.0 {
					b3Assert(count <= b3MeshStackSize-1, "stack overflow")
					stack[count] = b3GetRightChildIndex(nodes, nodeIndex)
					count++
					nodeIndex = b3GetLeftChildIndex(nodes, nodeIndex)
				} else {
					b3Assert(count <= b3MeshStackSize-1, "stack overflow")
					stack[count] = b3GetLeftChildIndex(nodes, nodeIndex)
					count++
					nodeIndex = b3GetRightChildIndex(nodes, nodeIndex)
				}
				continue
			}
		}

		if count == 0 {
			break
		}
		count--
		nodeIndex = stack[count]
	}

	return bestOutput
}

// ShapeCastMesh performs a linear shape cast against a mesh in local space.
func ShapeCastMesh(mesh *Mesh, input *ShapeCastInput) CastOutput {
	data := mesh.Data
	meshScale := mesh.Scale

	bestOutput := CastOutput{
		Fraction:      input.MaxFraction,
		TriangleIndex: NullIndex,
	}

	if data == nil || len(data.Nodes) == 0 {
		return bestOutput
	}

	lambda := b3SplatV(input.MaxFraction)

	shapeBounds := MakeAABB(input.Proxy.Points, input.Proxy.Radius)
	center := AABBCenter(shapeBounds)
	shapeExtent := AABBExtents(shapeBounds)

	rayStart := center
	rayDelta := input.Translation
	rayEnd := b3AddV(rayStart, b3MulV(lambda, rayDelta))
	rayMin := b3MinV(rayStart, rayEnd)
	rayMax := b3MaxV(rayStart, rayEnd)

	invScale := b3DivV(b3OneVConst, meshScale)
	absInvScale := b3AbsV(invScale)
	ccw := meshScale.X*meshScale.Y*meshScale.Z > 0.0

	invScaledRayStart := b3MulV(invScale, rayStart)
	invScaledRayDelta := b3MulV(invScale, rayDelta)
	invScaledRayEnd := b3AddV(invScaledRayStart, b3MulV(lambda, invScaledRayDelta))
	invScaledRayMin := b3MinV(invScaledRayStart, invScaledRayEnd)
	invScaledRayMax := b3MaxV(invScaledRayStart, invScaledRayEnd)
	invScaledShapeExtent := b3MulV(absInvScale, shapeExtent)

	nodes := data.Nodes
	triangles := data.Triangles
	vertices := data.Vertices
	materialIndices := data.MaterialIndices

	count := 0
	var stack [b3MeshStackSize]int
	nodeIndex := 0

	for {
		node := &nodes[nodeIndex]
		nodeMin := b3SubV(node.LowerBound, invScaledShapeExtent)
		nodeMax := b3AddV(node.UpperBound, invScaledShapeExtent)

		if b3TestBoundsOverlap(nodeMin, nodeMax, invScaledRayMin, invScaledRayMax) &&
			b3TestBoundsRayOverlap(nodeMin, nodeMax, invScaledRayStart, invScaledRayDelta) {
			if node.isLeaf() {
				triangleCount := int(node.triangleCount())
				triangleOffset := int(node.TriangleOffset)

				for index := 0; index < triangleCount; index++ {
					triangleIndex := triangleOffset + index
					triangle := triangles[triangleIndex]

					vertex1 := Mul(meshScale, vertices[triangle.Index1])
					var vertex2, vertex3 Vec3
					if ccw {
						vertex2 = Mul(meshScale, vertices[triangle.Index2])
						vertex3 = Mul(meshScale, vertices[triangle.Index3])
					} else {
						vertex2 = Mul(meshScale, vertices[triangle.Index3])
						vertex3 = Mul(meshScale, vertices[triangle.Index2])
					}

					triangleMin := b3SubV(b3MinV(vertex1, b3MinV(vertex2, vertex3)), shapeExtent)
					triangleMax := b3AddV(b3MaxV(vertex1, b3MaxV(vertex2, vertex3)), shapeExtent)

					if !b3TestBoundsOverlap(triangleMin, triangleMax, rayMin, rayMax) {
						continue
					}

					if b3SignedVolume(vertex1, vertex2, vertex3, center) < 0.0 {
						continue
					}

					origin := vertex1
					triangleVertices := [3]Vec3{Vec3Zero, Sub(vertex2, origin), Sub(vertex3, origin)}
					shiftedOrigin := Transform{P: Neg(origin), Q: QuatIdentity}

					pairInput := ShapeCastPairInput{
						ProxyA:       ShapeProxy{Points: triangleVertices[:], Radius: 0.0},
						ProxyB:       input.Proxy,
						Transform:    shiftedOrigin,
						MaxFraction:  bestOutput.Fraction,
						TranslationB: input.Translation,
						CanEncroach:  input.CanEncroach,
					}

					pairOutput := ShapeCast(&pairInput)
					if pairOutput.Hit {
						pairOutput.Point = Add(pairOutput.Point, origin)

						bestOutput = pairOutput
						bestOutput.TriangleIndex = triangleIndex
						bestOutput.MaterialIndex = int(materialIndices[triangleIndex])

						lambda = b3SplatV(pairOutput.Fraction)
						rayEnd = b3AddV(rayStart, b3MulV(lambda, rayDelta))
						rayMin = b3MinV(rayStart, rayEnd)
						rayMax = b3MaxV(rayStart, rayEnd)

						invScaledRayEnd = b3AddV(invScaledRayStart, b3MulV(lambda, invScaledRayDelta))
						invScaledRayMin = b3MinV(invScaledRayStart, invScaledRayEnd)
						invScaledRayMax = b3MaxV(invScaledRayStart, invScaledRayEnd)
					}
				}
			} else {
				axis := int(node.axis())
				if b3GetByIndex(invScaledRayDelta, axis) > 0.0 {
					b3Assert(count <= b3MeshStackSize-1, "stack overflow")
					stack[count] = b3GetRightChildIndex(nodes, nodeIndex)
					count++
					nodeIndex = b3GetLeftChildIndex(nodes, nodeIndex)
				} else {
					b3Assert(count <= b3MeshStackSize-1, "stack overflow")
					stack[count] = b3GetLeftChildIndex(nodes, nodeIndex)
					count++
					nodeIndex = b3GetRightChildIndex(nodes, nodeIndex)
				}
				continue
			}
		}

		if count == 0 {
			break
		}
		count--
		nodeIndex = stack[count]
	}

	return bestOutput
}

func b3CollideMoverAndMesh(planes []PlaneResult, shape *Mesh, mover *Capsule) int {
	capacity := len(planes)
	if capacity == 0 || shape == nil || shape.Data == nil || len(shape.Data.Nodes) == 0 {
		return 0
	}

	moverPoints := [2]Vec3{mover.Center1, mover.Center2}
	distanceInput := DistanceInput{
		ProxyB:    ShapeProxy{Points: moverPoints[:], Radius: 0.0},
		Transform: TransformIdentity,
		UseRadii:  false,
	}

	var cache SimplexCache
	radius := mover.Radius
	center := Lerp(mover.Center1, mover.Center2, 0.5)
	r := b3SplatV(radius)
	boundsMin := b3SubV(b3MinV(mover.Center1, mover.Center2), r)
	boundsMax := b3AddV(b3MaxV(mover.Center1, mover.Center2), r)

	meshScale := shape.Scale
	ccw := meshScale.X*meshScale.Y*meshScale.Z > 0.0
	invScale := b3DivV(b3OneVConst, meshScale)
	temp1 := b3MulV(invScale, boundsMin)
	temp2 := b3MulV(invScale, boundsMax)
	invScaledBoundsMin := b3MinV(temp1, temp2)
	invScaledBoundsMax := b3MaxV(temp1, temp2)
	invScaledBoundsCenter := b3MulV(b3HalfVConst, b3AddV(invScaledBoundsMin, invScaledBoundsMax))
	invScaledBoundsExtent := b3SubV(invScaledBoundsMax, invScaledBoundsCenter)

	nodes := shape.Data.Nodes
	triangles := shape.Data.Triangles
	vertices := shape.Data.Vertices
	materialIndices := shape.Data.MaterialIndices

	count := 0
	var stack [b3MeshStackSize]int
	nodeIndex := 0
	planeCount := 0

	for planeCount < capacity {
		node := &nodes[nodeIndex]
		nodeMin := node.LowerBound
		nodeMax := node.UpperBound
		if b3TestBoundsOverlap(nodeMin, nodeMax, invScaledBoundsMin, invScaledBoundsMax) {
			if node.isLeaf() {
				triangleCount := int(node.triangleCount())
				triangleOffset := int(node.TriangleOffset)

				for index := 0; index < triangleCount; index++ {
					triangleIndex := triangleOffset + index
					triangle := triangles[triangleIndex]

					vertex1 := vertices[triangle.Index1]
					vertex2 := vertices[triangle.Index2]
					vertex3 := vertices[triangle.Index3]
					if !ccw {
						vertex2, vertex3 = vertex3, vertex2
					}

					if b3TestBoundsTriangleOverlap(invScaledBoundsCenter, invScaledBoundsExtent, vertex1, vertex2, vertex3) {
						triangleVertices := [3]Vec3{
							Mul(meshScale, vertex1),
							Mul(meshScale, vertex2),
							Mul(meshScale, vertex3),
						}

						if b3SignedVolume(triangleVertices[0], triangleVertices[1], triangleVertices[2], center) < 0.0 {
							continue
						}

						distanceInput.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
						cache.Count = 0

						distanceOutput := ShapeDistance(&distanceInput, &cache, nil)
						if distanceOutput.Distance == 0.0 {
							// deep overlap
						} else if distanceOutput.Distance <= mover.Radius {
							plane := Plane{
								Normal: distanceOutput.Normal,
								Offset: mover.Radius - distanceOutput.Distance,
							}
							planes[planeCount] = PlaneResult{
								Plane:         plane,
								Point:         distanceOutput.PointA,
								TriangleIndex: triangleIndex,
								ChildIndex:    0,
								MaterialIndex: int(materialIndices[triangleIndex]),
							}
							planeCount++
							if planeCount == capacity {
								return planeCount
							}
						}
					}
				}
			} else {
				b3Assert(count <= b3MeshStackSize-1, "stack overflow")
				stack[count] = b3GetRightChildIndex(nodes, nodeIndex)
				count++
				nodeIndex = b3GetLeftChildIndex(nodes, nodeIndex)
				continue
			}
		}

		if count == 0 {
			break
		}
		count--
		nodeIndex = stack[count]
	}

	return planeCount
}

// QueryMesh queries a mesh for triangles overlapping a bounding box in local space.
func QueryMesh(mesh *Mesh, bounds AABB, fcn MeshQueryFcn, context any) {
	if mesh == nil || mesh.Data == nil || len(mesh.Data.Nodes) == 0 {
		return
	}

	meshScale := mesh.Scale
	ccw := meshScale.X*meshScale.Y*meshScale.Z > 0.0

	invScale := b3DivV(b3OneVConst, meshScale)
	temp1 := b3MulV(invScale, bounds.LowerBound)
	temp2 := b3MulV(invScale, bounds.UpperBound)
	invScaledBoundsMin := b3MinV(temp1, temp2)
	invScaledBoundsMax := b3MaxV(temp1, temp2)
	invScaledBoundsCenter := b3MulV(b3HalfVConst, b3AddV(invScaledBoundsMin, invScaledBoundsMax))
	invScaledBoundsExtent := b3SubV(invScaledBoundsMax, invScaledBoundsCenter)

	data := mesh.Data
	nodes := data.Nodes
	triangles := data.Triangles
	vertices := data.Vertices

	if !b3TestBoundsOverlap(nodes[0].LowerBound, nodes[0].UpperBound, invScaledBoundsMin, invScaledBoundsMax) {
		return
	}

	count := 0
	var stack [b3MeshStackSize]int
	nodeIndex := 0

	for {
		node := &nodes[nodeIndex]
		if node.isLeaf() {
			triangleCount := int(node.triangleCount())
			triangleOffset := int(node.TriangleOffset)

			for index := 0; index < triangleCount; index++ {
				triangleIndex := triangleOffset + index
				triangle := triangles[triangleIndex]

				vertex1 := vertices[triangle.Index1]
				vertex2 := vertices[triangle.Index2]
				vertex3 := vertices[triangle.Index3]

				if b3TestBoundsTriangleOverlap(invScaledBoundsCenter, invScaledBoundsExtent, vertex1, vertex2, vertex3) {
					a := Mul(meshScale, vertex1)
					var b, c Vec3
					if ccw {
						b = Mul(meshScale, vertex2)
						c = Mul(meshScale, vertex3)
					} else {
						b = Mul(meshScale, vertex3)
						c = Mul(meshScale, vertex2)
					}

					if !fcn(a, b, c, triangleIndex, context) {
						return
					}
				}
			}
		} else {
			leftChild := b3GetLeftChildIndex(nodes, nodeIndex)
			rightChild := b3GetRightChildIndex(nodes, nodeIndex)

			overlapLeft := b3TestBoundsOverlap(nodes[leftChild].LowerBound, nodes[leftChild].UpperBound, invScaledBoundsMin, invScaledBoundsMax)
			overlapRight := b3TestBoundsOverlap(nodes[rightChild].LowerBound, nodes[rightChild].UpperBound, invScaledBoundsMin, invScaledBoundsMax)

			if overlapLeft {
				if overlapRight {
					b3Assert(count <= b3MeshStackSize-1, "stack overflow")
					stack[count] = rightChild
					count++
				}
				nodeIndex = leftChild
				continue
			}

			if overlapRight {
				nodeIndex = rightChild
				continue
			}
		}

		if count == 0 {
			break
		}
		count--
		nodeIndex = stack[count]
	}
}

type b3MeshImpactContext struct {
	toiInput            TOIInput
	toiOutput           TOIOutput
	localCentroidB      Vec3
	meshLocalCentroidB1 Vec3
	meshLocalCentroidB2 Vec3
	fallbackRadius      float32
	isSensor            bool
}

func b3MeshTimeOfImpactCallback(a, b, c Vec3, _ int, context any) bool {
	toiContext := context.(*b3MeshImpactContext)

	c1 := toiContext.meshLocalCentroidB1
	c2 := toiContext.meshLocalCentroidB2

	n := Normalize(Cross(Sub(b, a), Sub(c, a)))
	offset1 := Dot(n, Sub(c1, a))
	offset2 := Dot(n, Sub(c2, a))

	if offset1 < 0.0 {
		return true
	}

	if !toiContext.isSensor && offset1-offset2 < toiContext.fallbackRadius && offset2 > toiContext.fallbackRadius {
		return true
	}

	triangle := [3]Vec3{a, b, c}
	toiContext.toiInput.ProxyA.Points = triangle[:]

	output := TimeOfImpact(&toiContext.toiInput)

	if 0.0 < output.Fraction && output.Fraction < toiContext.toiInput.MaxFraction {
		toiContext.toiOutput = output
		toiContext.toiInput.MaxFraction = output.Fraction
	} else if 0.0 == output.Fraction {
		fallbackInput := toiContext.toiInput
		centroid := [1]Vec3{toiContext.localCentroidB}
		fallbackInput.ProxyB = ShapeProxy{
			Points: centroid[:],
			Radius: toiContext.fallbackRadius + LinearSlop(),
		}
		output = TimeOfImpact(&fallbackInput)

		if 0.0 < output.Fraction && output.Fraction < toiContext.toiInput.MaxFraction {
			toiContext.toiOutput = output
			toiContext.toiInput.MaxFraction = output.Fraction
			toiContext.toiOutput.UsedFallback = true
		}
	}

	return true
}

func b3MeshTimeOfImpact(mesh *Mesh, proxyB ShapeProxy, localCentroidB Vec3, fallbackRadius float32, isSensor bool, sweepA, sweepB Sweep, localBounds AABB, maxFraction float32) TOIOutput {
	xfA := Transform{
		P: Sub(sweepA.C1, RotateVector(sweepA.Q1, sweepA.LocalCenter)),
		Q: sweepA.Q1,
	}
	xfB1 := Transform{
		P: Sub(sweepB.C1, RotateVector(sweepB.Q1, sweepB.LocalCenter)),
		Q: sweepB.Q1,
	}
	xfB2 := Transform{
		P: Sub(sweepB.C2, RotateVector(sweepB.Q2, sweepB.LocalCenter)),
		Q: sweepB.Q2,
	}

	ctx := b3MeshImpactContext{
		toiInput: TOIInput{
			ProxyB:      proxyB,
			SweepA:      sweepA,
			SweepB:      sweepB,
			MaxFraction: maxFraction,
		},
		localCentroidB:      localCentroidB,
		meshLocalCentroidB1: InvTransformPoint(xfA, TransformPoint(xfB1, localCentroidB)),
		meshLocalCentroidB2: InvTransformPoint(xfA, TransformPoint(xfB2, localCentroidB)),
		fallbackRadius:      fallbackRadius,
		isSensor:            isSensor,
	}

	QueryMesh(mesh, localBounds, b3MeshTimeOfImpactCallback, &ctx)
	return ctx.toiOutput
}
