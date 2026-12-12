// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// 1:1 Go port of src/hull.h and src/hull.c (Dirk Gregorius contributed portions of this code).

package box3d

import (
	"encoding/binary"
	"math"
)

// Big enough to handle AVX2.
const b3HullSoaPadding = 8

func b3GetHullSoaStride(count int) int {
	return (count + b3HullSoaPadding - 1) &^ (b3HullSoaPadding - 1)
}

const (
	b3AxisX = 0
	b3AxisY = 1
	b3AxisZ = 2

	b3MarkVisible = 0
	b3MarkDelete  = 1

	// Final hull is index-encoded with uint8, so vertex/edge/face counts are capped at 256.
	b3HullMaxCount = 256
)

// ---- Quickhull internal structs ----

type b3QHVertex struct {
	prev *b3QHVertex
	next *b3QHVertex

	conflictFace *b3QHFace
	position     Vec3

	// Index in the finalized hull, stamped during emit. NullIndex until then.
	finalIndex int
	reachable  bool
}

type b3QHHalfEdge struct {
	// Edge ring (CCW) around the owning face. Not an external list.
	prev *b3QHHalfEdge
	next *b3QHHalfEdge

	origin *b3QHVertex
	face   *b3QHFace
	twin   *b3QHHalfEdge

	// Index in the finalized hull, stamped during emit. NullIndex until then.
	finalIndex int
}

type b3QHFace struct {
	prev *b3QHFace
	next *b3QHFace

	edge *b3QHHalfEdge

	mark                int
	area                float32
	plane               Plane
	centroid            Vec3
	maxConflictDistance float32

	// Sentinel head for this face's conflict list of b3QHVertex.
	conflictListHead b3QHVertex

	// Cached farthest conflict vertex (above b3HullBuilder.minOutside).
	// nil when no conflict above threshold; maxConflictDistance is then minOutside.
	maxConflict *b3QHVertex

	// Index in the finalized hull, stamped during emit. NullIndex until then.
	finalIndex int
	flipped    bool
}

// One frame of the iterative horizon DFS. Replaces a recursive call to b3HullBuilderBuildHorizon.
type b3HorizonFrame struct {
	face      *b3QHFace
	startEdge *b3QHHalfEdge // ring termination sentinel
	edge      *b3QHHalfEdge // next edge to process
	started   bool          // false until the first edge of this ring has been processed
}

// All working memory for one hull build.
type b3HullBuilder struct {
	tolerance  float32
	minRadius  float32
	minOutside float32

	interiorPoint Vec3

	// List sentinels. Only prev/next are meaningful; other fields are unused.
	orphanedList b3QHVertex
	vertexList   b3QHVertex
	faceList     b3QHFace

	// Bump-allocated pools with pointer-based free lists for faces and edges.
	vertexBase     []b3QHVertex
	vertexCapacity int
	vertexCount    int

	edgeBase     []b3QHHalfEdge
	edgeCapacity int
	edgeCount    int

	// LIFO free list. Built with edge.next.
	edgeFreeHead *b3QHHalfEdge

	faceBase     []b3QHFace
	faceCapacity int
	faceCount    int

	// LIFO free list. Built with face.next.
	faceFreeHead *b3QHFace

	// Reusable scratch buffers.
	horizon         []*b3QHHalfEdge
	horizonCapacity int
	horizonCount    int

	cone         []*b3QHFace
	coneCapacity int
	coneCount    int

	mergedFaces         []*b3QHFace
	mergedFacesCapacity int
	mergedFacesCount    int

	// DFS stack used by the iterative b3HullBuilderBuildHorizon. Depth bounded by live faces.
	horizonStack         []b3HorizonFrame
	horizonStackCapacity int

	// Final counts of the constructed hull (vertexList / faceList / half-edges around faces).
	finalVertexCount   int
	finalHalfEdgeCount int
	finalFaceCount     int

	failed bool
}

// ---- Intrusive doubly-linked list helpers (1:1 with b3QHList_* in src/hull.c) ----

func b3QHVertexListInit(head *b3QHVertex) {
	head.prev = head
	head.next = head
}

func b3QHVertexListEmpty(head *b3QHVertex) bool {
	return head.next == head
}

func b3QHVertexListContains(node *b3QHVertex) bool {
	return node.prev != nil && node.next != nil
}

// Insert node before `where`.
func b3QHVertexListInsert(node, where *b3QHVertex) {
	b3Assert(!b3QHVertexListContains(node) && b3QHVertexListContains(where), "!contains(node) && contains(where)")

	node.prev = where.prev
	node.next = where

	node.prev.next = node
	node.next.prev = node
}

func b3QHVertexListRemove(node *b3QHVertex) {
	b3Assert(b3QHVertexListContains(node), "contains(node)")

	node.prev.next = node.next
	node.next.prev = node.prev

	node.prev = nil
	node.next = nil
}

// Note: matches C's b3QHList_PushBack(head, node) -> b3QHList_Insert(node, head->prev) verbatim.
func b3QHVertexListPushBack(head, node *b3QHVertex) {
	b3QHVertexListInsert(node, head.prev)
}

func b3QHFaceListInit(head *b3QHFace) {
	head.prev = head
	head.next = head
}

func b3QHFaceListContains(node *b3QHFace) bool {
	return node.prev != nil && node.next != nil
}

func b3QHFaceListInsert(node, where *b3QHFace) {
	b3Assert(!b3QHFaceListContains(node) && b3QHFaceListContains(where), "!contains(node) && contains(where)")

	node.prev = where.prev
	node.next = where

	node.prev.next = node
	node.next.prev = node
}

func b3QHFaceListRemove(node *b3QHFace) {
	b3Assert(b3QHFaceListContains(node), "contains(node)")

	node.prev.next = node.next
	node.next.prev = node.prev

	node.prev = nil
	node.next = nil
}

func b3QHFaceListPushBack(head, node *b3QHFace) {
	b3QHFaceListInsert(node, head.prev)
}

// ---- Pool allocation & retirement ----

func b3HullBuilderNewVertex(b *b3HullBuilder, position Vec3) *b3QHVertex {
	b3Assert(b.vertexCount < b.vertexCapacity, "b.vertexCount < b.vertexCapacity")
	vertex := &b.vertexBase[b.vertexCount]
	b.vertexCount++

	vertex.prev = nil
	vertex.next = nil
	vertex.conflictFace = nil
	vertex.position = position
	vertex.finalIndex = NullIndex
	vertex.reachable = false

	return vertex
}

func b3HullBuilderNewEdge(b *b3HullBuilder) *b3QHHalfEdge {
	var edge *b3QHHalfEdge
	if b.edgeFreeHead != nil {
		edge = b.edgeFreeHead
		b.edgeFreeHead = edge.next
	} else {
		b3Assert(b.edgeCount < b.edgeCapacity, "b.edgeCount < b.edgeCapacity")
		edge = &b.edgeBase[b.edgeCount]
		b.edgeCount++
	}
	// All other fields (prev/next/origin/face/twin) are written by NewFace immediately after.
	edge.finalIndex = NullIndex
	return edge
}

func b3HullBuilderRetireEdge(b *b3HullBuilder, edge *b3QHHalfEdge) {
	edge.next = b.edgeFreeHead
	b.edgeFreeHead = edge
}

func b3HullBuilderNewFace(b *b3HullBuilder, v1, v2, v3 *b3QHVertex) *b3QHFace {
	var face *b3QHFace
	if b.faceFreeHead != nil {
		face = b.faceFreeHead
		// next was used as free-list pointer; recover next head before we clobber.
		b.faceFreeHead = face.next
	} else {
		b3Assert(b.faceCount < b.faceCapacity, "b.faceCount < b.faceCapacity")
		face = &b.faceBase[b.faceCount]
		b.faceCount++
	}

	face.prev = nil
	face.next = nil
	face.maxConflict = nil
	face.maxConflictDistance = 0.0
	face.finalIndex = NullIndex

	edge1 := b3HullBuilderNewEdge(b)
	edge2 := b3HullBuilderNewEdge(b)
	edge3 := b3HullBuilderNewEdge(b)

	p1 := v1.position
	p2 := v2.position
	p3 := v3.position

	var plane Plane
	plane.Normal = Cross(Sub(p2, p1), Sub(p3, p1))
	var length float32
	plane.Normal = GetLengthAndNormalize(&length, plane.Normal)
	plane.Offset = Dot(plane.Normal, p1)

	area := 0.5 * length

	face.edge = edge1
	face.mark = b3MarkVisible
	face.area = area
	face.centroid = MulSV(1.0/3.0, Add(v1.position, Add(v2.position, v3.position)))
	face.plane = plane
	face.flipped = b3PlaneSeparation(plane, b.interiorPoint) > 0.0
	b3QHVertexListInit(&face.conflictListHead)

	edge1.prev = edge3
	edge1.next = edge2
	edge1.origin = v1
	edge1.face = face
	edge1.twin = nil

	edge2.prev = edge1
	edge2.next = edge3
	edge2.origin = v2
	edge2.face = face
	edge2.twin = nil

	edge3.prev = edge2
	edge3.next = edge1
	edge3.origin = v3
	edge3.face = face
	edge3.twin = nil

	return face
}

// Remove face and add to free list.
func b3HullBuilderRetireFace(b *b3HullBuilder, face *b3QHFace) {
	// Sometimes a cone face gets merged and never added to the list.
	if b3QHFaceListContains(face) {
		b3QHFaceListRemove(face)
	}

	face.edge = nil
	// prev is already nil after Remove (or was never set).
	b3Validate(face.prev == nil, "face.prev == nil")
	face.next = b.faceFreeHead
	b.faceFreeHead = face
}

// ---- Quickhull geometry helpers ----

func b3BuildBounds(vertices []Vec3) AABB {
	bounds := b3Bounds3Empty
	for i := 0; i < len(vertices); i++ {
		bounds.LowerBound = Min(bounds.LowerBound, vertices[i])
		bounds.UpperBound = Max(bounds.UpperBound, vertices[i])
	}
	return bounds
}

func b3FindFarthestPointsAlongCardinalAxes(tolerance float32, vertexBase []Vec3) (int, int) {
	index1Out := NullIndex
	index2Out := NullIndex

	v0 := vertexBase[0]
	minPt := [3]Vec3{v0, v0, v0}
	maxPt := [3]Vec3{v0, v0, v0}

	minIndex := [3]int{0, 0, 0}
	maxIndex := [3]int{0, 0, 0}

	for i := 1; i < len(vertexBase); i++ {
		v := vertexBase[i]

		if v.X < minPt[b3AxisX].X {
			minPt[b3AxisX] = v
			minIndex[b3AxisX] = i
		} else if v.X > maxPt[b3AxisX].X {
			maxPt[b3AxisX] = v
			maxIndex[b3AxisX] = i
		}

		if v.Y < minPt[b3AxisY].Y {
			minPt[b3AxisY] = v
			minIndex[b3AxisY] = i
		} else if v.Y > maxPt[b3AxisY].Y {
			maxPt[b3AxisY] = v
			maxIndex[b3AxisY] = i
		}

		if v.Z < minPt[b3AxisZ].Z {
			minPt[b3AxisZ] = v
			minIndex[b3AxisZ] = i
		} else if v.Z > maxPt[b3AxisZ].Z {
			maxPt[b3AxisZ] = v
			maxIndex[b3AxisZ] = i
		}
	}

	distance := Vec3{
		X: maxPt[b3AxisX].X - minPt[b3AxisX].X,
		Y: maxPt[b3AxisY].Y - minPt[b3AxisY].Y,
		Z: maxPt[b3AxisZ].Z - minPt[b3AxisZ].Z,
	}

	distanceArray := [3]float32{distance.X, distance.Y, distance.Z}
	maxElement := b3MaxElementIndex(distance)

	if distanceArray[maxElement] > 2.0*tolerance {
		index1Out = minIndex[maxElement]
		index2Out = maxIndex[maxElement]
	}

	return index1Out, index2Out
}

func b3FindFarthestPointFromLine(index1, index2 int, tolerance float32, vertexBase []Vec3) int {
	a := vertexBase[index1]
	b := vertexBase[index2]

	// |ap x ab|^2 / |ab|^2 is the squared perpendicular distance from p to the line.
	// Compares against (2 * tolerance)^2
	ab := Sub(b, a)
	abLengthSqr := Dot(ab, ab)
	b3Assert(abLengthSqr > 0.0, "abLengthSqr > 0.0")

	invAbLengthSqr := float32(1.0) / abLengthSqr
	maxDistanceSqr := 4.0 * tolerance * tolerance
	maxIndex := NullIndex

	for i := 0; i < len(vertexBase); i++ {
		if i == index1 || i == index2 {
			continue
		}

		ap := Sub(vertexBase[i], a)
		cross := Cross(ap, ab)
		distanceSqr := Dot(cross, cross) * invAbLengthSqr
		if distanceSqr > maxDistanceSqr {
			maxDistanceSqr = distanceSqr
			maxIndex = i
		}
	}

	return maxIndex
}

func b3FindFarthestPointFromPlane(index1, index2, index3 int, tolerance float32, vertexBase []Vec3) int {
	a := vertexBase[index1]
	b := vertexBase[index2]
	c := vertexBase[index3]

	plane := b3MakePlaneFromPoints(a, b, c)

	maxDistance := 2.0 * tolerance
	maxIndex := NullIndex

	for i := 0; i < len(vertexBase); i++ {
		if i == index1 || i == index2 || i == index3 {
			continue
		}

		distance := AbsFloat(b3PlaneSeparation(plane, vertexBase[i]))
		if distance > maxDistance {
			maxDistance = distance
			maxIndex = i
		}
	}

	return maxIndex
}

func b3IsEdgeConvex(edge *b3QHHalfEdge, tolerance float32) bool {
	distance := b3PlaneSeparation(edge.face.plane, edge.twin.face.centroid)
	return distance < -tolerance
}

func b3IsEdgeConcave(edge *b3QHHalfEdge, tolerance float32) bool {
	distance := b3PlaneSeparation(edge.face.plane, edge.twin.face.centroid)
	return distance > tolerance
}

func b3VertexCountOfFace(face *b3QHFace) int {
	count := 0
	edge := face.edge
	for {
		count++
		edge = edge.next
		if edge == face.edge {
			break
		}
	}
	return count
}

func b3LinkFace(face *b3QHFace, index int, twin *b3QHHalfEdge) {
	b3Assert(face != twin.face, "face != twin.face")

	edge := face.edge
	for index > 0 {
		index--
		b3Assert(edge.face == face, "edge.face == face")
		edge = edge.next
	}

	b3Assert(edge != twin, "edge != twin")
	edge.twin = twin
	twin.twin = edge
}

func b3LinkFaces(face1 *b3QHFace, index1 int, face2 *b3QHFace, index2 int) {
	b3Assert(face1 != face2, "face1 != face2")

	edge1 := face1.edge
	for index1 > 0 {
		index1--
		edge1 = edge1.next
	}

	edge2 := face2.edge
	for index2 > 0 {
		index2--
		edge2 = edge2.next
	}

	b3Assert(edge1 != edge2, "edge1 != edge2")
	edge1.twin = edge2
	edge2.twin = edge1
}

func b3NewellPlane(face *b3QHFace) bool {
	count := 0
	centroid := Vec3Zero
	normal := Vec3Zero

	edge := face.edge
	b3Assert(edge.face == face, "edge.face == face")

	// Use the first vertex as the origin to reduce round-off
	origin := edge.origin.position

	for {
		twin := edge.twin
		b3Assert(twin.twin == edge, "twin.twin == edge")

		v1 := Sub(edge.origin.position, origin)
		v2 := Sub(twin.origin.position, origin)

		count++
		centroid = Add(centroid, v1)
		normal.X += float32((v1.Y - v2.Y) * (v1.Z + v2.Z))
		normal.Y += float32((v1.Z - v2.Z) * (v1.X + v2.X))
		normal.Z += float32((v1.X - v2.X) * (v1.Y + v2.Y))

		edge = edge.next
		if edge == face.edge {
			break
		}
	}

	length := Length(normal)
	if count < 3 || !(length > 0.0) {
		return false
	}

	centroid = MulSV(1.0/float32(count), centroid)
	centroid = Add(centroid, origin)
	normal = MulSV(1.0/length, normal)

	face.centroid = centroid
	face.plane = b3MakePlaneFromNormalAndPoint(normal, centroid)
	face.area = 0.5 * length
	return true
}

func b3CheckConsistency(face *b3QHFace) bool {
	if face.mark == b3MarkDelete {
		return false
	}

	if b3VertexCountOfFace(face) < 3 {
		return false
	}

	edge := face.edge
	for {
		twin := edge.twin

		if twin == nil {
			return false
		}
		if twin.face == nil {
			return false
		}
		if twin.face == face {
			return false
		}
		if twin.face.mark == b3MarkDelete {
			return false
		}
		if twin.twin != edge {
			return false
		}
		if edge.next.origin != twin.origin {
			return false
		}
		if edge.origin != twin.next.origin {
			return false
		}
		if edge.face != face {
			return false
		}

		edge = edge.next
		if edge == face.edge {
			break
		}
	}

	return true
}

func b3HullBuilderComputeTolerance(b *b3HullBuilder, points []Vec3) {
	bounds := b3BuildBounds(points)
	maxAbs := Max(Abs(bounds.LowerBound), Abs(bounds.UpperBound))

	maxSum := maxAbs.X + maxAbs.Y + maxAbs.Z
	maxCoord := MaxFloat(maxAbs.X, MaxFloat(maxAbs.Y, maxAbs.Z))
	maxDistance := MinFloat(sqrt3*maxCoord, maxSum)

	tolerance := (float32(3.0*maxDistance*1.01) + maxCoord) * fltEps

	b.tolerance = tolerance
	b.minRadius = float32(4.0 * b.tolerance)
	b.minOutside = 2.0 * b.minRadius
	b3Assert(b.minRadius < b.minOutside+3.0*fltEps, "b.minRadius < b.minOutside + 3.0 * fltEps")
}

func b3HullBuilderBuildInitialHull(b *b3HullBuilder, points []Vec3) bool {
	index1, index2 := b3FindFarthestPointsAlongCardinalAxes(b.tolerance, points)
	if index1 < 0 || index2 < 0 {
		return false
	}

	index3 := b3FindFarthestPointFromLine(index1, index2, b.tolerance, points)
	if index3 < 0 {
		return false
	}

	index4 := b3FindFarthestPointFromPlane(index1, index2, index3, b.tolerance, points)
	if index4 < 0 {
		return false
	}

	v1 := Sub(points[index1], points[index4])
	v2 := Sub(points[index2], points[index4])
	v3 := Sub(points[index3], points[index4])

	if b3ScalarTripleProduct(v1, v2, v3) < 0.0 {
		index2, index3 = index3, index2
	}

	b.interiorPoint = Vec3Zero
	b.interiorPoint = Add(b.interiorPoint, points[index1])
	b.interiorPoint = Add(b.interiorPoint, points[index2])
	b.interiorPoint = Add(b.interiorPoint, points[index3])
	b.interiorPoint = Add(b.interiorPoint, points[index4])
	b.interiorPoint = MulSV(0.25, b.interiorPoint)

	vertex1 := b3HullBuilderNewVertex(b, points[index1])
	b3QHVertexListPushBack(&b.vertexList, vertex1)
	vertex2 := b3HullBuilderNewVertex(b, points[index2])
	b3QHVertexListPushBack(&b.vertexList, vertex2)
	vertex3 := b3HullBuilderNewVertex(b, points[index3])
	b3QHVertexListPushBack(&b.vertexList, vertex3)
	vertex4 := b3HullBuilderNewVertex(b, points[index4])
	b3QHVertexListPushBack(&b.vertexList, vertex4)

	face1 := b3HullBuilderNewFace(b, vertex1, vertex2, vertex3)
	b3QHFaceListPushBack(&b.faceList, face1)
	face2 := b3HullBuilderNewFace(b, vertex4, vertex2, vertex1)
	b3QHFaceListPushBack(&b.faceList, face2)
	face3 := b3HullBuilderNewFace(b, vertex4, vertex3, vertex2)
	b3QHFaceListPushBack(&b.faceList, face3)
	face4 := b3HullBuilderNewFace(b, vertex4, vertex1, vertex3)
	b3QHFaceListPushBack(&b.faceList, face4)

	b3LinkFaces(face1, 0, face2, 1)
	b3LinkFaces(face1, 1, face3, 1)
	b3LinkFaces(face1, 2, face4, 1)

	b3LinkFaces(face2, 0, face3, 2)
	b3LinkFaces(face3, 0, face4, 2)
	b3LinkFaces(face4, 0, face2, 2)

	b3Validate(b3CheckConsistency(face1), "b3CheckConsistency(face1)")
	b3Validate(b3CheckConsistency(face2), "b3CheckConsistency(face2)")
	b3Validate(b3CheckConsistency(face3), "b3CheckConsistency(face3)")
	b3Validate(b3CheckConsistency(face4), "b3CheckConsistency(face4)")

	pointCount := len(points)
	for index := 0; index < pointCount; index++ {
		if index == index1 || index == index2 || index == index3 || index == index4 {
			continue
		}

		point := points[index]

		maxDistance := b.minOutside
		var maxFace *b3QHFace

		for face := b.faceList.next; face != &b.faceList; face = face.next {
			distance := b3PlaneSeparation(face.plane, point)
			if distance > maxDistance {
				maxDistance = distance
				maxFace = face
			}
		}

		if maxFace != nil {
			vertex := b3HullBuilderNewVertex(b, point)
			vertex.conflictFace = maxFace
			b3QHVertexListPushBack(&maxFace.conflictListHead, vertex)
			if maxDistance > maxFace.maxConflictDistance {
				maxFace.maxConflictDistance = maxDistance
				maxFace.maxConflict = vertex
			}
		}
	}

	return true
}

// Recompute the farthest-conflict cache after a face's plane changes.
// Walks the existing conflict list once; cost is bounded by that list, not the global pool.
func b3HullBuilderRecacheConflicts(face *b3QHFace, minOutside float32) {
	var maxVertex *b3QHVertex
	maxDistance := minOutside

	for vertex := face.conflictListHead.next; vertex != &face.conflictListHead; vertex = vertex.next {
		distance := b3PlaneSeparation(face.plane, vertex.position)
		if distance > maxDistance {
			maxDistance = distance
			maxVertex = vertex
		}
	}

	face.maxConflict = maxVertex
	face.maxConflictDistance = maxDistance
}

func b3HullBuilderNextConflictVertex(b *b3HullBuilder) *b3QHVertex {
	var maxVertex *b3QHVertex
	maxDistance := b.minOutside

	for face := b.faceList.next; face != &b.faceList; face = face.next {
		if face.maxConflict != nil && face.maxConflictDistance > maxDistance {
			maxDistance = face.maxConflictDistance
			maxVertex = face.maxConflict
		}
	}

	return maxVertex
}

// Move every conflict vertex of `face` onto the orphaned list and clear their conflictFace.
func b3HullBuilderDrainConflictList(b *b3HullBuilder, face *b3QHFace) {
	node := face.conflictListHead.next
	for node != &face.conflictListHead {
		orphan := node
		node = node.next

		orphan.conflictFace = nil
		b3QHVertexListRemove(orphan)
		b3QHVertexListPushBack(&b.orphanedList, orphan)
	}
	b3Assert(b3QHVertexListEmpty(&face.conflictListHead), "conflict list empty")
}

// Mark a face for deletion, drain its conflict list, and populate a fresh DFS frame for it.
func b3HullBuilderEnterHorizonFace(b *b3HullBuilder, face *b3QHFace, entryEdge *b3QHHalfEdge, frameOut *b3HorizonFrame) {
	face.mark = b3MarkDelete
	b3HullBuilderDrainConflictList(b, face)

	frameOut.face = face
	frameOut.started = false
	if entryEdge != nil {
		frameOut.startEdge = entryEdge
		frameOut.edge = entryEdge.next
	} else {
		frameOut.startEdge = face.edge
		frameOut.edge = face.edge
	}
}

func b3HullBuilderBuildHorizon(b *b3HullBuilder, apex *b3QHVertex, seed *b3QHFace) {
	stack := b.horizonStack
	top := 0

	b3Assert(top < b.horizonStackCapacity, "top < horizonStackCapacity")
	b3HullBuilderEnterHorizonFace(b, seed, nil, &stack[top])
	top++

	for top > 0 {
		f := &stack[top-1]

		if f.started && f.edge == f.startEdge {
			top--
			continue
		}
		f.started = true

		edge := f.edge
		twin := edge.twin
		f.edge = edge.next

		if twin.face.mark != b3MarkVisible {
			continue
		}

		distance := b3PlaneSeparation(twin.face.plane, apex.position)
		if distance > b.minRadius {
			b3Assert(top < b.horizonStackCapacity, "top < horizonStackCapacity")
			b3HullBuilderEnterHorizonFace(b, twin.face, twin, &stack[top])
			top++
		} else {
			b3Assert(b.horizonCount < b.horizonCapacity, "horizonCount < horizonCapacity")
			b.horizon[b.horizonCount] = edge
			b.horizonCount++
		}
	}
}

func b3HullBuilderBuildCone(b *b3HullBuilder, apex *b3QHVertex) {
	for i := 0; i < b.horizonCount; i++ {
		edge := b.horizon[i]
		b3Assert(edge.twin.twin == edge, "edge.twin.twin == edge")

		face := b3HullBuilderNewFace(b, apex, edge.origin, edge.twin.origin)
		b3Assert(b.coneCount < b.coneCapacity, "coneCount < coneCapacity")
		b.cone[b.coneCount] = face
		b.coneCount++

		b3LinkFace(face, 1, edge.twin)
	}

	face1 := b.cone[b.coneCount-1]
	for i := 0; i < b.coneCount; i++ {
		face2 := b.cone[i]
		b3LinkFaces(face1, 2, face2, 0)
		face1 = face2
	}
}

// Retire half-edges in the half-open ring range [begin, end) by pushing each onto edgeFreeHead.
func b3HullBuilderDestroyEdges(b *b3HullBuilder, begin, end *b3QHHalfEdge) {
	edge := begin
	for edge != end {
		next := edge.next
		b3HullBuilderRetireEdge(b, edge)
		edge = next
	}
}

func b3HullBuilderConnectEdges(b *b3HullBuilder, prev, next *b3QHHalfEdge) {
	b3Assert(prev != next, "prev != next")
	b3Assert(prev.face == next.face, "prev.face == next.face")

	// If both shared neighbors are the same face, prev and next together would orphan that face.
	if prev.twin.face == next.twin.face {
		// next is redundant.
		if next.face.edge == next {
			next.face.edge = prev
		}

		var twin *b3QHHalfEdge
		if b3VertexCountOfFace(prev.twin.face) == 3 {
			// Capture all 3 half-edges of the dead triangle before the rewire overwrites prev.twin.
			deadEdge0 := prev.twin      // prev.twin (will be rewired below)
			deadEdge1 := next.twin      // next.twin
			deadEdge2 := next.twin.prev // third edge of the dead triangle

			twin = deadEdge2.twin
			b3Assert(twin.face.mark != b3MarkDelete, "twin.face.mark != b3MarkDelete")

			if twin.face == prev.face {
				b.failed = true
				return
			}

			opposingFace := prev.twin.face
			opposingFace.mark = b3MarkDelete
			b3Assert(b.mergedFacesCount < b.mergedFacesCapacity, "mergedFacesCount < mergedFacesCapacity")
			b.mergedFaces[b.mergedFacesCount] = opposingFace
			b.mergedFacesCount++

			prev.next = next.next
			prev.next.prev = prev

			prev.twin = twin
			twin.twin = prev

			// Drop the redundant vertex (slot abandoned in the bump allocator).
			b3QHVertexListRemove(next.origin)

			// Retire the 3 half-edges of the dead triangle now that the rewire is complete.
			b3HullBuilderRetireEdge(b, deadEdge0)
			b3HullBuilderRetireEdge(b, deadEdge1)
			b3HullBuilderRetireEdge(b, deadEdge2)
		} else {
			twin = next.twin

			if twin.face.edge == prev.twin {
				twin.face.edge = twin
			}

			twin.next = prev.twin.next
			twin.next.prev = twin
			// prev.twin slot is retired to the edge free list.
			b3HullBuilderRetireEdge(b, prev.twin)

			prev.next = next.next
			prev.next.prev = prev

			prev.twin = twin
			twin.twin = prev

			// Drop the redundant vertex (slot abandoned in the bump allocator).
			b3QHVertexListRemove(next.origin)
		}

		// Twin.face changed shape; recompute its plane and refresh its cached max conflict.
		if !b3NewellPlane(twin.face) {
			b.failed = true
			return
		}

		b3HullBuilderRecacheConflicts(twin.face, b.minOutside)
	} else {
		prev.next = next
		next.prev = prev
	}
}

func b3HullBuilderAbsorbFaces(b *b3HullBuilder, face *b3QHFace) {
	for i := 0; i < b.mergedFacesCount; i++ {
		b3Assert(b.mergedFaces[i].mark == b3MarkDelete, "mergedFaces[i].mark == b3MarkDelete")
		head := &b.mergedFaces[i].conflictListHead

		node := head.next
		for node != head {
			vertex := node
			node = node.next

			b3QHVertexListRemove(vertex)

			distance := b3PlaneSeparation(face.plane, vertex.position)
			if distance > b.minOutside {
				b3QHVertexListPushBack(&face.conflictListHead, vertex)
				vertex.conflictFace = face
				if distance > face.maxConflictDistance {
					face.maxConflictDistance = distance
					face.maxConflict = vertex
				}
			} else {
				b3QHVertexListPushBack(&b.orphanedList, vertex)
				vertex.conflictFace = nil
			}
		}

		b3Assert(b3QHVertexListEmpty(head), "merged face conflict list empty")

		// Conflict list is now drained. Retire this face to the free list.
		b3HullBuilderRetireFace(b, b.mergedFaces[i])
	}
}

func b3HullBuilderConnectFaces(b *b3HullBuilder, edge *b3QHHalfEdge) {
	face := edge.face
	twin := edge.twin

	edgePrev := edge.prev
	edgeNext := edge.next
	twinPrev := twin.prev
	twinNext := twin.next

	for edgePrev.twin.face == twin.face {
		b3Assert(edgePrev.twin == twinNext, "edgePrev.twin == twinNext")
		b3Assert(twinNext.twin == edgePrev, "twinNext.twin == edgePrev")

		edgePrev = edgePrev.prev
		twinNext = twinNext.next

		if edgePrev == edge {
			b.failed = true
			return
		}
	}
	b3Assert(edgePrev.face != twinNext.face, "edgePrev.face != twinNext.face")

	for edgeNext.twin.face == twin.face {
		b3Assert(edgeNext.twin == twinPrev, "edgeNext.twin == twinPrev")
		b3Assert(twinPrev.twin == edgeNext, "twinPrev.twin == edgeNext")

		edgeNext = edgeNext.next
		twinPrev = twinPrev.prev

		if edgeNext == edge {
			b.failed = true
			return
		}
	}
	b3Assert(edgeNext.face != twinPrev.face, "edgeNext.face != twinPrev.face")

	face.edge = edgePrev

	// Discard opposing face. mergedFaces is single-buffered: ConnectFaces does not nest.
	b.mergedFacesCount = 0
	b3Assert(b.mergedFacesCount < b.mergedFacesCapacity, "mergedFacesCount < mergedFacesCapacity")
	b.mergedFaces[b.mergedFacesCount] = twin.face
	b.mergedFacesCount++
	twin.face.mark = b3MarkDelete
	twin.face.edge = nil

	for absorbed := twinNext; absorbed != twinPrev.next; absorbed = absorbed.next {
		absorbed.face = face
	}

	b3HullBuilderDestroyEdges(b, edgePrev.next, edgeNext)
	b3HullBuilderDestroyEdges(b, twinPrev.next, twinNext)

	if twinNext == twinPrev && edgePrev.twin.face == twinNext.twin.face {
		b.failed = true
		return
	}

	b3HullBuilderConnectEdges(b, edgePrev, twinNext)
	if b.failed {
		return
	}

	b3HullBuilderConnectEdges(b, twinPrev, edgeNext)
	if b.failed || !b3NewellPlane(face) {
		b.failed = true
		return
	}

	// Existing conflicts now have stale distances under the new plane; AbsorbFaces will then
	// add more incrementally and update the cache as it goes.
	b3HullBuilderRecacheConflicts(face, b.minOutside)
	b3Validate(b3CheckConsistency(face), "b3CheckConsistency(face)")

	b3HullBuilderAbsorbFaces(b, face)
}

func b3HullBuilderMergeConcave(b *b3HullBuilder, face *b3QHFace) bool {
	edge := face.edge
	for {
		twin := edge.twin
		if b3IsEdgeConcave(edge, b.minRadius) || b3IsEdgeConcave(twin, b.minRadius) {
			b3HullBuilderConnectFaces(b, edge)
			return !b.failed
		}
		edge = edge.next
		if edge == face.edge {
			break
		}
	}
	return false
}

func b3HullBuilderMergeCoplanar(b *b3HullBuilder, face *b3QHFace) bool {
	edge := face.edge
	for {
		twin := edge.twin
		if !b3IsEdgeConvex(edge, b.minRadius) || !b3IsEdgeConvex(twin, b.minRadius) {
			b3HullBuilderConnectFaces(b, edge)
			return !b.failed
		}
		edge = edge.next
		if edge == face.edge {
			break
		}
	}
	return false
}

func b3HullBuilderMergeFaces(b *b3HullBuilder) {
	for i := 0; i < b.coneCount; i++ {
		face := b.cone[i]
		if face.mark == b3MarkVisible && face.flipped {
			face.flipped = false

			bestArea := float32(0.0)
			var bestEdge *b3QHHalfEdge

			edge := face.edge
			for {
				twin := edge.twin
				area := twin.face.area
				if area > bestArea {
					bestArea = area
					bestEdge = edge
				}

				edge = edge.next
				if edge == face.edge {
					break
				}
			}

			b3Assert(bestEdge != nil, "bestEdge != nil")
			b3HullBuilderConnectFaces(b, bestEdge)
			if b.failed {
				return
			}
		}
	}

	for i := 0; i < b.coneCount; i++ {
		face := b.cone[i]
		if face.mark == b3MarkVisible {
			for b3HullBuilderMergeConcave(b, face) {
			}

			if b.failed {
				return
			}
		}
	}

	for i := 0; i < b.coneCount; i++ {
		face := b.cone[i]
		if face.mark == b3MarkVisible {
			for b3HullBuilderMergeCoplanar(b, face) {
			}

			if b.failed {
				return
			}
		}
	}
}

func b3HullBuilderResolveVertices(b *b3HullBuilder) {
	node := b.orphanedList.next
	for node != &b.orphanedList {
		vertex := node
		node = node.next
		b3QHVertexListRemove(vertex)

		maxDistance := b.minOutside
		var maxFace *b3QHFace

		for i := 0; i < b.coneCount; i++ {
			if b.cone[i].mark == b3MarkVisible {
				distance := b3PlaneSeparation(b.cone[i].plane, vertex.position)
				if distance > maxDistance {
					maxDistance = distance
					maxFace = b.cone[i]
				}
			}
		}

		if maxFace != nil {
			b3Assert(maxFace.mark == b3MarkVisible, "maxFace.mark == b3MarkVisible")
			b3QHVertexListPushBack(&maxFace.conflictListHead, vertex)
			vertex.conflictFace = maxFace
			if maxDistance > maxFace.maxConflictDistance {
				maxFace.maxConflictDistance = maxDistance
				maxFace.maxConflict = vertex
			}
		}
		// Otherwise: vertex is interior to the hull. Its slot in the bump pool is abandoned.
	}

	b3Assert(b3QHVertexListEmpty(&b.orphanedList), "orphanedList empty")
}

func b3HullBuilderResolveFaces(b *b3HullBuilder) {
	// Splice deleted faces out of the face list. Faces already retired by AbsorbFaces are no
	// longer on faceList, so guard with b3QHFaceListContains before removing.
	node := b.faceList.next
	for node != &b.faceList {
		face := node
		node = node.next

		if face.mark == b3MarkDelete && b3QHFaceListContains(face) {
			b3Assert(b3QHVertexListEmpty(&face.conflictListHead), "face conflict list empty")

			// Each half-edge is owned by exactly one face, so ring walks over the
			// dead region retire every interior edge exactly once. Merge deleted
			// faces are already off the face list.
			start := face.edge
			edge := start
			for {
				next := edge.next
				b3HullBuilderRetireEdge(b, edge)
				edge = next
				if edge == start {
					break
				}
			}

			b3HullBuilderRetireFace(b, face)
		}
	}

	for i := 0; i < b.coneCount; i++ {
		face := b.cone[i]
		if face.mark == b3MarkDelete {
			continue
		}
		b3QHFaceListPushBack(&b.faceList, face)
	}
}

func b3HullBuilderAddVertexToHull(b *b3HullBuilder, vertex *b3QHVertex) {
	face := vertex.conflictFace
	vertex.conflictFace = nil
	b3QHVertexListRemove(vertex)
	b3QHVertexListPushBack(&b.vertexList, vertex)

	b.horizonCount = 0
	b3HullBuilderBuildHorizon(b, vertex, face)
	b3Assert(b.horizonCount >= 3, "b.horizonCount >= 3")

	b.coneCount = 0
	b3HullBuilderBuildCone(b, vertex)
	b3Assert(b.coneCount >= 3, "b.coneCount >= 3")

	b3HullBuilderMergeFaces(b)
	if b.failed {
		return
	}

	b3HullBuilderResolveVertices(b)
	b3HullBuilderResolveFaces(b)
}

func b3HullBuilderCleanHull(b *b3HullBuilder, origin Vec3) {
	faceCount := 0
	halfEdgeCount := 0

	for face := b.faceList.next; face != &b.faceList; face = face.next {
		edge := face.edge
		for {
			edge.origin.reachable = true
			edge = edge.next
			halfEdgeCount++
			if edge == face.edge {
				break
			}
		}

		face.plane.Offset += Dot(face.plane.Normal, origin)
		face.centroid = Add(face.centroid, origin)
		faceCount++
	}

	vertexCount := 0
	node := b.vertexList.next
	for node != &b.vertexList {
		vertex := node
		node = node.next

		if !vertex.reachable {
			b3QHVertexListRemove(vertex)
		} else {
			vertex.position = Add(vertex.position, origin)
			vertexCount++
		}
	}

	b.interiorPoint = Add(b.interiorPoint, origin)

	b.finalVertexCount = vertexCount
	b.finalHalfEdgeCount = halfEdgeCount
	b.finalFaceCount = faceCount
}

func b3HullBuilderIsConsistent(b *b3HullBuilder) bool {
	v := b.finalVertexCount
	e := b.finalHalfEdgeCount / 2
	f := b.finalFaceCount

	if v-e+f != 2 || f < 4 {
		return false
	}

	for face := b.faceList.next; face != &b.faceList; face = face.next {
		if face.edge.face != face {
			return false
		}

		if !b3CheckConsistency(face) {
			return false
		}

		if b3PlaneSeparation(face.plane, b.interiorPoint) > 0 {
			return false
		}

		if face.mark != b3MarkVisible {
			return false
		}

		edge := face.edge
		for {
			if edge.next.origin != edge.twin.origin {
				return false
			}
			if edge.prev.next != edge {
				return false
			}
			if edge.next.prev != edge {
				return false
			}
			if edge.twin.twin != edge {
				return false
			}
			if edge.face != face {
				return false
			}
			if DistanceSquared(edge.origin.position, edge.twin.origin.position) < 1000.0*fltMin {
				return false
			}

			edge = edge.next
			if edge == face.edge {
				break
			}
		}
	}

	return true
}

// Determine if this hull is too thin to be usable as a collision shape.
func b3HullBuilderIsThin(b *b3HullBuilder) bool {
	first := b.vertexList.next
	lower := first.position
	upper := first.position
	for vertex := b.vertexList.next; vertex != &b.vertexList; vertex = vertex.next {
		lower = Min(lower, vertex.position)
		upper = Max(upper, vertex.position)
	}

	extent := Sub(upper, lower)
	maxExtent := MaxFloat(extent.X, MaxFloat(extent.Y, extent.Z))
	minWidth := MaxFloat(0.001*maxExtent, LinearSlop())

	for face := b.faceList.next; face != &b.faceList; face = face.next {
		width := float32(0.0)
		for vertex := b.vertexList.next; vertex != &b.vertexList; vertex = vertex.next {
			width = MaxFloat(width, -b3PlaneSeparation(face.plane, vertex.position))
			if width >= minWidth {
				break
			}
		}

		if width < minWidth {
			return true
		}
	}

	return false
}

// Returns false if hull creation failed.
func b3HullBuilderConstruct(b *b3HullBuilder, points []Vec3, maxVertexCount int, origin Vec3, shiftedPoints []Vec3) bool {
	pointCount := len(points)
	if pointCount < 4 {
		return false
	}

	for i := 0; i < pointCount; i++ {
		shiftedPoints[i] = Sub(points[i], origin)
	}

	b3HullBuilderComputeTolerance(b, shiftedPoints)
	if !b3HullBuilderBuildInitialHull(b, shiftedPoints) {
		return false
	}

	budget := ClampInt(maxVertexCount-4, 0, b3HullMaxCount-4)

	vertex := b3HullBuilderNextConflictVertex(b)
	for vertex != nil && budget > 0 {
		b3HullBuilderAddVertexToHull(b, vertex)
		if b.failed {
			return false
		}

		vertex = b3HullBuilderNextConflictVertex(b)
		budget -= 1
	}

	if b3HullBuilderIsThin(b) {
		return false
	}

	b3HullBuilderCleanHull(b, origin)
	return b3HullBuilderIsConsistent(b)
}

type b3HullWorkSizes struct {
	n                    int
	m                    int
	vertexCapacity       int
	edgeCapacity         int
	faceCapacity         int
	horizonCapacity      int
	coneCapacity         int
	mergedFacesCapacity  int
	horizonStackCapacity int
}

func b3ComputeHullWorkSizes(pointCount, clampedMaxCount int) b3HullWorkSizes {
	var s b3HullWorkSizes
	s.n = pointCount
	s.m = clampedMaxCount

	// Vertices: 4 initial hull vertices + at most one per remaining input point. No free list.
	s.vertexCapacity = pointCount + 4

	// Edges and faces use free-list recycling; capacity is proportional to live hull size.
	// edgeCapacity: peak is ~twice live edges plus cone edges. Minimum 48.
	s.edgeCapacity = MaxInt(48, 24*s.m-48)

	// faceCapacity: peak intermediate state live faces (<=2*M-4) plus full cone (<=3*M-6). Minimum 16.
	s.faceCapacity = MaxInt(16, 5*s.m-10)

	// Horizon/cone bounded by current half-edge count. Merged faces by face count.
	s.horizonCapacity = MaxInt(6, 3*s.m-6)
	s.coneCapacity = s.horizonCapacity
	s.mergedFacesCapacity = MaxInt(4, 2*s.m-4)

	// Horizon DFS depth is bounded by the number of live faces (Euler: <=2*M-4).
	s.horizonStackCapacity = MaxInt(4, 2*s.m-4)

	return s
}

func b3HullBuilderInit(b *b3HullBuilder, s *b3HullWorkSizes) {
	*b = b3HullBuilder{}
	b3QHVertexListInit(&b.orphanedList)
	b3QHVertexListInit(&b.vertexList)
	b3QHFaceListInit(&b.faceList)

	b.vertexBase = make([]b3QHVertex, s.vertexCapacity)
	b.vertexCapacity = s.vertexCapacity

	b.edgeBase = make([]b3QHHalfEdge, s.edgeCapacity)
	b.edgeCapacity = s.edgeCapacity

	b.faceBase = make([]b3QHFace, s.faceCapacity)
	b.faceCapacity = s.faceCapacity

	b.horizon = make([]*b3QHHalfEdge, s.horizonCapacity)
	b.horizonCapacity = s.horizonCapacity

	b.cone = make([]*b3QHFace, s.coneCapacity)
	b.coneCapacity = s.coneCapacity

	b.mergedFaces = make([]*b3QHFace, s.mergedFacesCapacity)
	b.mergedFacesCapacity = s.mergedFacesCapacity

	b.horizonStack = make([]b3HorizonFrame, s.horizonStackCapacity)
	b.horizonStackCapacity = s.horizonStackCapacity
}

// ---- Hull layout, binary serialization, hashing, comparison ----

const b3HullDataHeaderBytes = 152 // _Static_assert(sizeof(b3HullData) == 152)

func b3ComputeHullLayout(vertexCount, edgeCount, faceCount int) (
	vertexOffset, pointOffset, edgeOffset, planeOffset, faceOffset,
	soaVertexOffset, soaNormalOffset, edgeCosineOffset, byteCount int,
) {
	soaVertexCount := b3GetHullSoaStride(vertexCount)
	soaNormalCount := b3GetHullSoaStride(faceCount)

	bc := b3AlignUp8(b3HullDataHeaderBytes)
	vertexOffset = int(bc)
	bc += b3AlignUp8(uint64(vertexCount) * 1)
	pointOffset = int(bc)
	bc += b3AlignUp8(uint64(vertexCount) * 12)
	edgeOffset = int(bc)
	bc += b3AlignUp8(uint64(edgeCount) * 4)
	planeOffset = int(bc)
	bc += b3AlignUp8(uint64(faceCount) * 16)
	faceOffset = int(bc)
	bc += b3AlignUp8(uint64(faceCount) * 1)
	soaVertexOffset = int(bc)
	bc += b3AlignUp8(uint64(3*soaVertexCount) * 4)
	soaNormalOffset = int(bc)
	bc += b3AlignUp8(uint64(3*soaNormalCount) * 4)
	edgeCosineOffset = int(bc)
	bc += b3AlignUp8(uint64(edgeCount/2) * 4)
	byteCount = int(bc)
	return
}

// b3SerializeHullBytes serializes a HullData into the exact C17 packed little-endian byte layout
// (152-byte b3HullData header + 8-byte-aligned trailing arrays). When includeHash is false,
// the 8-byte hash field is written as zero (used when computing hull.Hash).
func b3SerializeHullBytes(hull *HullData, includeHash bool) []byte {
	vc := int(hull.VertexCount)
	ec := int(hull.EdgeCount)
	fc := int(hull.FaceCount)

	vertexOffset, pointOffset, edgeOffset, planeOffset, faceOffset,
		soaVertexOffset, soaNormalOffset, edgeCosineOffset, byteCount := b3ComputeHullLayout(vc, ec, fc)

	buf := make([]byte, byteCount)
	le := binary.LittleEndian

	putF32 := func(off int, v float32) {
		le.PutUint32(buf[off:], math.Float32bits(v))
	}
	putVec3 := func(off int, v Vec3) {
		le.PutUint32(buf[off+0:], math.Float32bits(v.X))
		le.PutUint32(buf[off+4:], math.Float32bits(v.Y))
		le.PutUint32(buf[off+8:], math.Float32bits(v.Z))
	}

	// b3HullData header (152 bytes)
	le.PutUint64(buf[0:], hull.Version)
	if includeHash {
		le.PutUint64(buf[8:], hull.Hash)
	}
	putVec3(16, hull.AABB.LowerBound)
	putVec3(28, hull.AABB.UpperBound)
	putF32(40, hull.SurfaceArea)
	putF32(44, hull.Volume)
	putF32(48, hull.InnerRadius)
	putVec3(52, hull.Center)
	putVec3(64, hull.CentralInertia.CX)
	putVec3(76, hull.CentralInertia.CY)
	putVec3(88, hull.CentralInertia.CZ)
	le.PutUint32(buf[100:], uint32(hull.VertexCount))
	le.PutUint32(buf[104:], uint32(vertexOffset))
	le.PutUint32(buf[108:], uint32(pointOffset))
	le.PutUint32(buf[112:], uint32(hull.EdgeCount))
	le.PutUint32(buf[116:], uint32(edgeOffset))
	le.PutUint32(buf[120:], uint32(hull.FaceCount))
	le.PutUint32(buf[124:], uint32(planeOffset))
	le.PutUint32(buf[128:], uint32(faceOffset))
	le.PutUint32(buf[132:], uint32(soaVertexOffset))
	le.PutUint32(buf[136:], uint32(soaNormalOffset))
	le.PutUint32(buf[140:], uint32(edgeCosineOffset))
	le.PutUint32(buf[144:], uint32(byteCount))
	le.PutUint32(buf[148:], 0) // explicit padding

	// Vertices
	for i := 0; i < vc && i < len(hull.Vertices); i++ {
		buf[vertexOffset+i] = hull.Vertices[i].Edge
	}

	// Points
	for i := 0; i < vc && i < len(hull.Points); i++ {
		putVec3(pointOffset+i*12, hull.Points[i])
	}

	// Edges
	for i := 0; i < ec && i < len(hull.Edges); i++ {
		off := edgeOffset + i*4
		e := hull.Edges[i]
		buf[off+0] = e.Next
		buf[off+1] = e.Twin
		buf[off+2] = e.Origin
		buf[off+3] = e.Face
	}

	// Planes
	for i := 0; i < fc && i < len(hull.Planes); i++ {
		off := planeOffset + i*16
		pl := hull.Planes[i]
		putVec3(off, pl.Normal)
		putF32(off+12, pl.Offset)
	}

	// Faces
	for i := 0; i < fc && i < len(hull.Faces); i++ {
		buf[faceOffset+i] = hull.Faces[i].Edge
	}

	// SOA vertices
	soaVertexLen := 3 * b3GetHullSoaStride(vc)
	for i := 0; i < soaVertexLen && i < len(hull.SoaVertices); i++ {
		putF32(soaVertexOffset+i*4, hull.SoaVertices[i])
	}

	// SOA normals
	soaNormalLen := 3 * b3GetHullSoaStride(fc)
	for i := 0; i < soaNormalLen && i < len(hull.SoaNormals); i++ {
		putF32(soaNormalOffset+i*4, hull.SoaNormals[i])
	}

	// Edge cosines
	cosineCount := ec / 2
	for i := 0; i < cosineCount && i < len(hull.EdgeCosines); i++ {
		putF32(edgeCosineOffset+i*4, hull.EdgeCosines[i])
	}

	return buf
}

func b3ComputeHullHash(hull *HullData) uint64 {
	bytes := b3SerializeHullBytes(hull, false)
	return b3Hash64NonZero(bytes)
}

func b3HashHullData(hull *HullData) uint64 {
	if hull.Hash != 0 {
		return hull.Hash
	}
	return b3ComputeHullHash(hull)
}

func b3Float32BitEqual(a, b float32) bool {
	return math.Float32bits(a) == math.Float32bits(b)
}

func b3Vec3BitEqual(a, b Vec3) bool {
	return math.Float32bits(a.X) == math.Float32bits(b.X) &&
		math.Float32bits(a.Y) == math.Float32bits(b.Y) &&
		math.Float32bits(a.Z) == math.Float32bits(b.Z)
}

func b3Mat3BitEqual(a, b Matrix3) bool {
	return b3Vec3BitEqual(a.CX, b.CX) && b3Vec3BitEqual(a.CY, b.CY) && b3Vec3BitEqual(a.CZ, b.CZ)
}

func b3CompareHullData(hull1, hull2 *HullData) bool {
	if hull1 == hull2 {
		return true
	}
	if hull1 == nil || hull2 == nil {
		return false
	}

	if hull1.ByteCount != hull2.ByteCount {
		return false
	}
	if hull1.Version != hull2.Version ||
		hull1.Hash != hull2.Hash ||
		hull1.VertexCount != hull2.VertexCount ||
		hull1.EdgeCount != hull2.EdgeCount ||
		hull1.FaceCount != hull2.FaceCount {
		return false
	}

	if !b3Vec3BitEqual(hull1.AABB.LowerBound, hull2.AABB.LowerBound) ||
		!b3Vec3BitEqual(hull1.AABB.UpperBound, hull2.AABB.UpperBound) ||
		!b3Float32BitEqual(hull1.SurfaceArea, hull2.SurfaceArea) ||
		!b3Float32BitEqual(hull1.Volume, hull2.Volume) ||
		!b3Float32BitEqual(hull1.InnerRadius, hull2.InnerRadius) ||
		!b3Vec3BitEqual(hull1.Center, hull2.Center) ||
		!b3Mat3BitEqual(hull1.CentralInertia, hull2.CentralInertia) {
		return false
	}

	if len(hull1.Vertices) != len(hull2.Vertices) ||
		len(hull1.Points) != len(hull2.Points) ||
		len(hull1.Edges) != len(hull2.Edges) ||
		len(hull1.Planes) != len(hull2.Planes) ||
		len(hull1.Faces) != len(hull2.Faces) ||
		len(hull1.SoaVertices) != len(hull2.SoaVertices) ||
		len(hull1.SoaNormals) != len(hull2.SoaNormals) ||
		len(hull1.EdgeCosines) != len(hull2.EdgeCosines) {
		return false
	}

	for i := range hull1.Vertices {
		if hull1.Vertices[i] != hull2.Vertices[i] {
			return false
		}
	}
	for i := range hull1.Points {
		if !b3Vec3BitEqual(hull1.Points[i], hull2.Points[i]) {
			return false
		}
	}
	for i := range hull1.Edges {
		if hull1.Edges[i] != hull2.Edges[i] {
			return false
		}
	}
	for i := range hull1.Planes {
		if !b3Vec3BitEqual(hull1.Planes[i].Normal, hull2.Planes[i].Normal) ||
			!b3Float32BitEqual(hull1.Planes[i].Offset, hull2.Planes[i].Offset) {
			return false
		}
	}
	for i := range hull1.Faces {
		if hull1.Faces[i] != hull2.Faces[i] {
			return false
		}
	}
	for i := range hull1.SoaVertices {
		if !b3Float32BitEqual(hull1.SoaVertices[i], hull2.SoaVertices[i]) {
			return false
		}
	}
	for i := range hull1.SoaNormals {
		if !b3Float32BitEqual(hull1.SoaNormals[i], hull2.SoaNormals[i]) {
			return false
		}
	}
	for i := range hull1.EdgeCosines {
		if !b3Float32BitEqual(hull1.EdgeCosines[i], hull2.EdgeCosines[i]) {
			return false
		}
	}

	return true
}

// ---- b3HullMap (content-addressed map *HullData -> int, matching verstable in src/hull.h) ----

type b3HullMapEntry struct {
	Key  *HullData
	Val  int
	hash uint64
	used bool
}

type b3HullMap struct {
	buckets  []b3HullMapEntry
	capacity int
	count    int
}

func b3HullMapInit(m *b3HullMap) {
	m.buckets = nil
	m.capacity = 0
	m.count = 0
}

func b3HullMapCleanup(m *b3HullMap) {
	m.buckets = nil
	m.capacity = 0
	m.count = 0
}

func b3HullMapSize(m *b3HullMap) int {
	return m.count
}

func b3HullMapBucketCount(m *b3HullMap) int {
	return m.capacity
}

func b3HullMapByteCount(m *b3HullMap) int {
	// Struct size + bucket array bytes (key + val + hash + metadata ~ 32 bytes per bucket).
	byteCount := 40
	if m.capacity > 0 {
		byteCount += m.capacity * 32
	}
	return byteCount
}

func b3HullMapGrow(m *b3HullMap, newCapacity int) {
	if newCapacity < 16 {
		newCapacity = 16
	}
	newCapacity = b3RoundUpPowerOf2(newCapacity)
	if newCapacity <= m.capacity {
		return
	}

	oldBuckets := m.buckets
	m.buckets = make([]b3HullMapEntry, newCapacity)
	m.capacity = newCapacity
	mask := uint64(newCapacity - 1)

	for i := range oldBuckets {
		e := &oldBuckets[i]
		if !e.used {
			continue
		}
		idx := int(e.hash & mask)
		for m.buckets[idx].used {
			idx = (idx + 1) & int(mask)
		}
		m.buckets[idx] = *e
	}
}

func b3HullMapReserve(m *b3HullMap, minSize int) {
	if minSize <= 0 {
		return
	}
	// Keep load factor <= 0.75 so healthy growth settles at 4096 for 3000 entries.
	required := (minSize*4 + 2) / 3
	if required > m.capacity {
		b3HullMapGrow(m, required)
	}
}

func b3HullMapGet(m *b3HullMap, key *HullData) *b3HullMapEntry {
	if m.capacity == 0 || key == nil {
		return nil
	}
	h := b3HashHullData(key)
	mask := uint64(m.capacity - 1)
	idx := int(h & mask)
	for m.buckets[idx].used {
		if m.buckets[idx].hash == h && b3CompareHullData(m.buckets[idx].Key, key) {
			return &m.buckets[idx]
		}
		idx = (idx + 1) & int(mask)
	}
	return nil
}

func b3HullMapInsert(m *b3HullMap, key *HullData, val int) *b3HullMapEntry {
	if m.capacity == 0 || (m.count+1)*4 > m.capacity*3 {
		newCap := m.capacity * 2
		if newCap < 16 {
			newCap = 16
		}
		b3HullMapGrow(m, newCap)
	}

	h := b3HashHullData(key)
	mask := uint64(m.capacity - 1)
	idx := int(h & mask)
	for m.buckets[idx].used {
		if m.buckets[idx].hash == h && b3CompareHullData(m.buckets[idx].Key, key) {
			m.buckets[idx].Val = val
			return &m.buckets[idx]
		}
		idx = (idx + 1) & int(mask)
	}

	m.buckets[idx] = b3HullMapEntry{
		Key:  key,
		Val:  val,
		hash: h,
		used: true,
	}
	m.count++
	return &m.buckets[idx]
}

func b3HullMapGetOrInsert(m *b3HullMap, key *HullData, val int) *b3HullMapEntry {
	if entry := b3HullMapGet(m, key); entry != nil {
		return entry
	}
	return b3HullMapInsert(m, key, val)
}

func b3HullMapErase(m *b3HullMap, key *HullData) bool {
	if m.capacity == 0 || key == nil {
		return false
	}
	h := b3HashHullData(key)
	mask := uint64(m.capacity - 1)
	i := int(h & mask)
	for m.buckets[i].used {
		if m.buckets[i].hash == h && b3CompareHullData(m.buckets[i].Key, key) {
			b3HullMapEraseAt(m, i)
			return true
		}
		i = (i + 1) & int(mask)
	}
	return false
}

func b3HullMapEraseAt(m *b3HullMap, i int) {
	m.buckets[i] = b3HullMapEntry{}
	b3Assert(m.count > 0, "m.count > 0")
	m.count--

	mask := uint64(m.capacity - 1)
	j := i
	for {
		j = (j + 1) & int(mask)
		if !m.buckets[j].used {
			break
		}
		k := int(m.buckets[j].hash & mask)
		if i <= j {
			if i < k && k <= j {
				continue
			}
		} else {
			if i < k || k <= j {
				continue
			}
		}
		m.buckets[i] = m.buckets[j]
		m.buckets[j] = b3HullMapEntry{}
		i = j
	}
}

// ---- Hull properties & queries ----

func b3UpdateHullEdgeCosines(hull *HullData) {
	edges := hull.Edges
	planes := hull.Planes
	cosines := hull.EdgeCosines
	count := int(hull.EdgeCount) / 2

	for i := 0; i < count; i++ {
		cosines[i] = Dot(planes[edges[2*i].Face].Normal, planes[edges[2*i+1].Face].Normal)
	}
}

func b3FindHullSupportVertexScalar(vx, vy, vz []float32, loopCount int, direction Vec3) int {
	bestIndex := NullIndex
	bestDot := -fltMax

	dx := b3SplatW4(direction.X)
	dy := b3SplatW4(direction.Y)
	dz := b3SplatW4(direction.Z)
	four := b3SplatW4(4.0)
	index := b3SetW4(0.0, 1.0, 2.0, 3.0)
	bestDotW := b3SplatW4(-fltMax)
	bestIndexW := b3SplatW4(-1.0)

	for i := 0; i < loopCount; i += 4 {
		dot := b3AddW4(b3AddW4(b3MulW4(dx, b3LoadW4(vx[i:])), b3MulW4(dy, b3LoadW4(vy[i:]))),
			b3MulW4(dz, b3LoadW4(vz[i:])))
		mask := b3GreaterThanW4(dot, bestDotW)
		bestDotW = b3BlendW4(bestDotW, dot, mask)
		bestIndexW = b3BlendW4(bestIndexW, index, mask)
		index = b3AddW4(index, four)
	}

	var dots [4]float32
	var indices [4]float32
	b3StoreW4(dots[:], bestDotW)
	b3StoreW4(indices[:], bestIndexW)

	for lane := 0; lane < 4; lane++ {
		laneIndex := int(indices[lane])
		if laneIndex >= 0 && (dots[lane] > bestDot || (dots[lane] == bestDot && laneIndex < bestIndex)) {
			bestIndex = laneIndex
			bestDot = dots[lane]
		}
	}

	return bestIndex
}

func b3FindHullSupportVertex(hull *HullData, direction Vec3) int {
	vertexCount := int(hull.VertexCount)
	soaVertexCount := b3GetHullSoaStride(vertexCount)
	vx := hull.SoaVertices
	vy := vx[soaVertexCount:]
	vz := vy[soaVertexCount:]
	loopCount := (vertexCount + 3) &^ 3
	bestIndex := b3FindHullSupportVertexW4(vx, vy, vz, loopCount, direction)
	b3Assert(0 <= bestIndex && bestIndex < vertexCount, "0 <= bestIndex < vertexCount")
	return bestIndex
}

func b3FindHullSupportFace(hull *HullData, direction Vec3) int {
	bestIndex := NullIndex
	bestDot := -fltMax

	faceCount := int(hull.FaceCount)
	planes := hull.Planes

	for index := 0; index < faceCount; index++ {
		dot := Dot(planes[index].Normal, direction)
		if dot > bestDot {
			bestDot = dot
			bestIndex = index
		}
	}
	b3Assert(bestIndex >= 0, "bestIndex >= 0")

	return bestIndex
}

func b3IsValidHull(hull *HullData) bool {
	if hull == nil || hull.Version != HullVersion {
		return false
	}

	v := int(hull.VertexCount)
	e := int(hull.EdgeCount) / 2
	f := int(hull.FaceCount)

	if v-e+f != 2 {
		return false
	}

	vertices := hull.Vertices
	edges := hull.Edges
	for index := 0; index < v; index++ {
		vertex := vertices[index]
		edge := edges[vertex.Edge]

		if int(edge.Origin) != index {
			return false
		}
	}

	for index := 0; index < int(hull.EdgeCount); index += 2 {
		edge := edges[index+0]
		twin := edges[index+1]

		if int(edge.Twin) != index+1 {
			return false
		}

		if int(twin.Twin) != index+0 {
			return false
		}
	}

	faces := hull.Faces
	planes := hull.Planes
	for faceIndex := 0; faceIndex < f; faceIndex++ {
		face := faces[faceIndex]

		baseEdgeIndex := int(face.Edge)

		plane := planes[faceIndex]
		if b3PlaneSeparation(plane, hull.Center) >= 0.0 {
			return false
		}

		edgeIndex := baseEdgeIndex
		for {
			edge := edges[edgeIndex]
			next := edges[edge.Next]
			twin := edges[edge.Twin]

			if int(edge.Face) != faceIndex {
				return false
			}

			if int(twin.Twin) != edgeIndex {
				return false
			}

			if next.Origin != twin.Origin {
				return false
			}

			edgeIndex = int(edge.Next)
			if edgeIndex == baseEdgeIndex {
				break
			}
		}
	}

	if hull.Volume <= 0.0 {
		return false
	}

	if hull.SurfaceArea <= 0.0 {
		return false
	}

	if hull.InnerRadius <= 0.0 {
		return false
	}

	return true
}

// CreateCylinder creates a tessellated cylinder as a hull.
func CreateCylinder(height, radius, yOffset float32, sides int) *HullData {
	b3Assert(height > 0.0, "height > 0.0")
	b3Assert(radius > 0.0, "radius > 0.0")
	b3Assert(3 <= sides && sides <= 32, "3 <= sides <= 32")

	pointCount := 2 * sides
	points := make([]Vec3, pointCount)

	alpha := float32(0.0)
	deltaAlpha := 2.0 * PI / float32(sides)

	for index := 0; index < sides; index++ {
		sinAlpha := Sin(alpha)
		cosAlpha := Cos(alpha)

		points[2*index+0] = Vec3{X: radius * cosAlpha, Y: yOffset, Z: radius * sinAlpha}
		points[2*index+1] = Vec3{X: radius * cosAlpha, Y: yOffset + height, Z: radius * sinAlpha}

		alpha += deltaAlpha
	}

	hull := CreateHull(points, pointCount)
	b3Assert(int(hull.VertexCount) == pointCount, "hull.VertexCount == pointCount")
	b3Assert(int(hull.EdgeCount) == 6*sides, "hull.EdgeCount == 6*sides")
	b3Assert(int(hull.FaceCount) == sides+2, "hull.FaceCount == sides+2")

	return hull
}

// CreateCone creates a tessellated cone as a hull.
func CreateCone(height, radius1, radius2 float32, slices int) *HullData {
	b3Assert(height > 0.0, "height > 0.0")
	b3Assert(radius1 > 0.0, "radius1 > 0.0")
	b3Assert(radius2 > 0.0, "radius2 > 0.0")
	b3Assert(4 <= slices && slices <= 32, "4 <= slices <= 32")

	pointCount := 2 * slices
	points := make([]Vec3, pointCount)

	alpha := float32(0.0)
	deltaAlpha := 2.0 * PI / float32(slices)

	for index := 0; index < slices; index++ {
		sinAlpha := Sin(alpha)
		cosAlpha := Cos(alpha)

		points[2*index+0] = Vec3{X: radius1 * cosAlpha, Y: 0.0, Z: radius1 * sinAlpha}
		points[2*index+1] = Vec3{X: radius2 * cosAlpha, Y: height, Z: radius2 * sinAlpha}

		alpha += deltaAlpha
	}

	hull := CreateHull(points, pointCount)
	b3Assert(int(hull.VertexCount) == pointCount, "hull.VertexCount == pointCount")
	b3Assert(int(hull.EdgeCount) == 6*slices, "hull.EdgeCount == 6*slices")
	b3Assert(int(hull.FaceCount) == slices+2, "hull.FaceCount == slices+2")

	return hull
}

// CreateRock creates a rock shaped hull using a 10-point Fibonacci lattice.
func CreateRock(radius float32) *HullData {
	const pointCount = 10

	// Golden ratio
	phi := (1.0 + b3Sqrtf(5.0)) / 2.0

	// Fibonacci lattice
	var points [pointCount]Vec3

	// Azimuthal angle
	theta := 2.0 * PI / phi

	cs := CosSin{Cosine: 1.0, Sine: 0.0}
	deltaCS := ComputeCosSin(theta)

	for i := 0; i < pointCount; i++ {
		// Z coordinate
		z := 1.0 - (2.0*float32(i)+1.0)/float32(pointCount)
		// Radius in xy-plane
		radiusXY := b3Sqrtf(1.0 - float32(z*z))

		points[i].X = radius * radiusXY * cs.Cosine
		points[i].Y = radius * radiusXY * cs.Sine
		points[i].Z = radius * z

		cs0 := cs
		cs.Cosine = float32(deltaCS.Cosine*cs0.Cosine) - float32(deltaCS.Sine*cs0.Sine)
		cs.Sine = float32(deltaCS.Sine*cs0.Cosine) + float32(deltaCS.Cosine*cs0.Sine)
	}

	return CreateHull(points[:], pointCount)
}

// PEEL's BasicRandom. This is just for testing.
func b3NextComplexHullRandom(state *uint32) uint32 {
	*state = *state*2147001325 + 715136305
	return *state
}

func b3ComplexHullRandomFloat(state *uint32) float32 {
	return float32(b3NextComplexHullRandom(state)&0xffff)/65535.0 - 0.5
}

func b3ComplexHullRandomDirection(state *uint32) Vec3 {
	var point Vec3
	for {
		point.X = b3ComplexHullRandomFloat(state)
		point.Y = b3ComplexHullRandomFloat(state)
		point.Z = b3ComplexHullRandomFloat(state)
		if Dot(point, point) <= 0.25 {
			break
		}
	}
	return Normalize(point)
}

// CreateComplexHull creates a hull of 32 pseudo-random points on a sphere (PEEL convex pile hull).
func CreateComplexHull(radius float32) *HullData {
	const pointCount = 32

	var points [pointCount]Vec3
	state := uint32(42)
	for i := 0; i < pointCount; i++ {
		points[i] = MulSV(radius, b3ComplexHullRandomDirection(&state))
	}

	return CreateHull(points[:], pointCount)
}

func b3UpdateHullBounds(hull *HullData) {
	points := hull.Points
	vertexCount := int(hull.VertexCount)

	b3Assert(vertexCount > 0, "vertexCount > 0")
	bounds := AABB{LowerBound: points[0], UpperBound: points[0]}

	for i := 1; i < vertexCount; i++ {
		p := points[i]
		bounds.LowerBound = Min(bounds.LowerBound, p)
		bounds.UpperBound = Max(bounds.UpperBound, p)
	}

	hull.AABB = bounds
}

// M. Kallay - "Computing the Moment of Inertia of a Solid Defined by a Triangle Mesh"
func b3UpdateHullBulkProperties(hull *HullData) bool {
	points := hull.Points
	faces := hull.Faces
	edges := hull.Edges
	planes := hull.Planes

	area := float32(0.0)
	volume := float32(0.0)
	center := Vec3Zero

	// Use the first vertex to reduce round-off errors.
	origin := points[0]

	xx := float32(0.0)
	xy := float32(0.0)
	yy := float32(0.0)
	xz := float32(0.0)
	zz := float32(0.0)
	yz := float32(0.0)

	faceCount := int(hull.FaceCount)

	for faceIndex := 0; faceIndex < faceCount; faceIndex++ {
		face := faces[faceIndex]
		edge1Idx := int(face.Edge)
		edge2Idx := int(edges[edge1Idx].Next)
		edge3Idx := int(edges[edge2Idx].Next)

		b3Assert(edge1Idx != edge3Idx, "edge1 != edge3")
		b3Assert(int(edges[edge1Idx].Origin) < int(hull.VertexCount), "edge1.origin < vertexCount")

		v1 := Sub(points[edges[edge1Idx].Origin], origin)

		for {
			b3Assert(int(edges[edge2Idx].Origin) < int(hull.VertexCount), "edge2.origin < vertexCount")
			b3Assert(int(edges[edge3Idx].Origin) < int(hull.VertexCount), "edge3.origin < vertexCount")

			v2 := Sub(points[edges[edge2Idx].Origin], origin)
			v3 := Sub(points[edges[edge3Idx].Origin], origin)

			area += Length(Cross(Sub(v2, v1), Sub(v3, v1)))

			det := b3ScalarTripleProduct(v1, v2, v3)

			volume += det

			v4 := Add(v1, Add(v2, v3))
			center = Add(center, MulSV(det, v4))

			xx += float32(det * (float32(v1.X*v1.X) + float32(v2.X*v2.X) + float32(v3.X*v3.X) + float32(v4.X*v4.X)))
			yy += float32(det * (float32(v1.Y*v1.Y) + float32(v2.Y*v2.Y) + float32(v3.Y*v3.Y) + float32(v4.Y*v4.Y)))
			zz += float32(det * (float32(v1.Z*v1.Z) + float32(v2.Z*v2.Z) + float32(v3.Z*v3.Z) + float32(v4.Z*v4.Z)))
			xy += float32(det * (float32(v1.X*v1.Y) + float32(v2.X*v2.Y) + float32(v3.X*v3.Y) + float32(v4.X*v4.Y)))
			xz += float32(det * (float32(v1.X*v1.Z) + float32(v2.X*v2.Z) + float32(v3.X*v3.Z) + float32(v4.X*v4.Z)))
			yz += float32(det * (float32(v1.Y*v1.Z) + float32(v2.Y*v2.Z) + float32(v3.Y*v3.Z) + float32(v4.Y*v4.Z)))

			edge2Idx = edge3Idx
			edge3Idx = int(edges[edge3Idx].Next)
			if edge1Idx == edge3Idx {
				break
			}
		}
	}

	b3Validate(volume > 0.0, "volume > 0.0")

	localCenter := Vec3Zero
	if volume > 0.0 {
		localCenter = MulSV(0.25/volume, center)
	}
	center = Add(localCenter, origin)

	radius := fltMax
	for faceIndex := 0; faceIndex < faceCount; faceIndex++ {
		plane := planes[faceIndex]
		distance := b3PlaneSeparation(plane, center)
		b3Validate(distance < 0.0, "distance < 0.0")

		radius = MinFloat(radius, -distance)
	}

	b3Validate(0.0 < radius && radius < fltMax, "0.0 < radius < fltMax")

	inertia := Matrix3{
		CX: Vec3{X: yy + zz, Y: -xy, Z: -xz},
		CY: Vec3{X: -xy, Y: xx + zz, Z: -yz},
		CZ: Vec3{X: -xz, Y: -yz, Z: xx + yy},
	}

	mass := volume / 6.0

	centralInertia := MulSM(1.0/120.0, inertia)
	centralInertia = SubMM(centralInertia, Steiner(mass, localCenter))

	hull.Center = center
	hull.CentralInertia = centralInertia
	hull.Volume = mass
	hull.SurfaceArea = 0.5 * area
	hull.InnerRadius = radius

	if mass <= 0.0 {
		return false
	}
	if volume <= 0.0 {
		return false
	}
	if area <= 0.0 {
		return false
	}
	if radius <= 0.0 {
		return false
	}

	return true
}

// CreateHull builds a generic convex hull from a point cloud.
func CreateHull(points []Vec3, maxVertexCount int) *HullData {
	pointCount := len(points)
	if pointCount < 4 {
		return nil
	}

	origin := points[0]
	clampedMaxCount := ClampInt(maxVertexCount, 4, MaxHullVertices)

	sizes := b3ComputeHullWorkSizes(pointCount, clampedMaxCount)
	var builder b3HullBuilder
	b3HullBuilderInit(&builder, &sizes)

	shiftedPoints := make([]Vec3, pointCount)

	if !b3HullBuilderConstruct(&builder, points, clampedMaxCount, origin, shiftedPoints) {
		return nil
	}

	if builder.finalVertexCount > MaxHullVertices {
		b3Log("hull final vertex count of %d exceeds limit of %d", builder.finalVertexCount, MaxHullVertices)
		return nil
	}

	if builder.finalFaceCount > MaxHullFaces {
		b3Log("hull final face count of %d exceeds limit of %d", builder.finalFaceCount, MaxHullFaces)
		return nil
	}

	maxHalfEdgeCount := 2 * MaxHullEdges
	if builder.finalHalfEdgeCount > maxHalfEdgeCount {
		b3Log("hull final half edge count of %d exceeds limit of %d", builder.finalHalfEdgeCount, maxHalfEdgeCount)
		return nil
	}

	// Walk lists into temp arrays bounded by b3HullMaxCount, stamping finalIndex on each node so
	// the resolution pass below is O(E + F) instead of O(E^2 + F^2).
	var tempVertices [b3HullMaxCount]*b3QHVertex
	vertexCount := 0
	for vertex := builder.vertexList.next; vertex != &builder.vertexList; vertex = vertex.next {
		b3Assert(vertexCount < b3HullMaxCount, "vertexCount < b3HullMaxCount")
		vertex.finalIndex = vertexCount
		tempVertices[vertexCount] = vertex
		vertexCount++
	}

	// Collect edges in twin-paired order (i, i+1) by stamping each pair as we discover it.
	var tempFaces [b3HullMaxCount]*b3QHFace
	var tempEdges [b3HullMaxCount]*b3QHHalfEdge
	faceCount := 0
	edgeCount := 0

	for face := builder.faceList.next; face != &builder.faceList; face = face.next {
		b3Assert(faceCount < b3HullMaxCount, "faceCount < b3HullMaxCount")
		face.finalIndex = faceCount
		tempFaces[faceCount] = face
		faceCount++

		edge := face.edge
		for {
			if edge.finalIndex < 0 {
				b3Assert(edgeCount+1 < b3HullMaxCount, "edgeCount+1 < b3HullMaxCount")

				edge.finalIndex = edgeCount
				tempEdges[edgeCount] = edge
				edgeCount++
				edge.twin.finalIndex = edgeCount
				tempEdges[edgeCount] = edge.twin
				edgeCount++
			}
			edge = edge.next
			if edge == face.edge {
				break
			}
		}
	}

	soaVertexCount := b3GetHullSoaStride(vertexCount)
	soaNormalCount := b3GetHullSoaStride(faceCount)
	_, _, _, _, _, _, _, _, byteCount := b3ComputeHullLayout(vertexCount, edgeCount, faceCount)

	hull := &HullData{
		Version:     HullVersion,
		VertexCount: int32(vertexCount),
		EdgeCount:   int32(edgeCount),
		FaceCount:   int32(faceCount),
		ByteCount:   int32(byteCount),
		Vertices:    make([]HullVertex, vertexCount),
		Points:      make([]Vec3, vertexCount),
		Edges:       make([]HullHalfEdge, edgeCount),
		Planes:      make([]Plane, faceCount),
		Faces:       make([]HullFace, faceCount),
		SoaVertices: make([]float32, 3*soaVertexCount),
		SoaNormals:  make([]float32, 3*soaNormalCount),
		EdgeCosines: make([]float32, edgeCount/2),
	}
	b3TrackAlloc(int64(byteCount))

	vx := hull.SoaVertices
	vy := vx[soaVertexCount:]
	vz := vy[soaVertexCount:]

	for index := 0; index < vertexCount; index++ {
		hull.Vertices[index].Edge = 0
		p := tempVertices[index].position
		hull.Points[index] = p

		vx[index] = p.X
		vy[index] = p.Y
		vz[index] = p.Z
	}

	for index := vertexCount; index < soaVertexCount; index++ {
		vx[index] = vx[0]
		vy[index] = vy[0]
		vz[index] = vz[0]
	}

	for index := 0; index < edgeCount; index++ {
		edge := tempEdges[index]
		b3Assert(0 <= edge.next.finalIndex && edge.next.finalIndex <= math.MaxUint8, "edge.next.finalIndex in uint8")
		b3Assert(0 <= edge.twin.finalIndex && edge.twin.finalIndex <= math.MaxUint8, "edge.twin.finalIndex in uint8")
		b3Assert(0 <= edge.face.finalIndex && edge.face.finalIndex <= math.MaxUint8, "edge.face.finalIndex in uint8")
		b3Assert(0 <= edge.origin.finalIndex && edge.origin.finalIndex <= math.MaxUint8, "edge.origin.finalIndex in uint8")

		hull.Edges[index] = HullHalfEdge{
			Next:   uint8(edge.next.finalIndex),
			Twin:   uint8(edge.twin.finalIndex),
			Origin: uint8(edge.origin.finalIndex),
			Face:   uint8(edge.face.finalIndex),
		}

		hull.Vertices[edge.origin.finalIndex].Edge = uint8(index)
	}

	nx := hull.SoaNormals
	ny := nx[soaNormalCount:]
	nz := ny[soaNormalCount:]

	for index := 0; index < faceCount; index++ {
		face := tempFaces[index]
		b3Assert(0 <= face.edge.finalIndex && face.edge.finalIndex <= math.MaxUint8, "face.edge.finalIndex in uint8")

		hull.Faces[index].Edge = uint8(face.edge.finalIndex)
		hull.Planes[index] = face.plane

		n := face.plane.Normal
		nx[index] = n.X
		ny[index] = n.Y
		nz[index] = n.Z
	}

	for index := faceCount; index < soaNormalCount; index++ {
		nx[index] = 0.0
		ny[index] = 0.0
		nz[index] = 0.0
	}

	b3UpdateHullEdgeCosines(hull)
	b3UpdateHullBounds(hull)
	if !b3UpdateHullBulkProperties(hull) {
		DestroyHull(hull)
		return nil
	}

	if !b3IsValidHull(hull) {
		DestroyHull(hull)
		return nil
	}

	hull.Hash = 0
	hull.Hash = b3ComputeHullHash(hull)

	return hull
}

// CloneHull deep clones a hull.
func CloneHull(hull *HullData) *HullData {
	if hull == nil || !b3IsValidHull(hull) {
		return nil
	}

	clone := &HullData{
		Version:        hull.Version,
		Hash:           hull.Hash,
		AABB:           hull.AABB,
		SurfaceArea:    hull.SurfaceArea,
		Volume:         hull.Volume,
		InnerRadius:    hull.InnerRadius,
		Center:         hull.Center,
		CentralInertia: hull.CentralInertia,
		VertexCount:    hull.VertexCount,
		EdgeCount:      hull.EdgeCount,
		FaceCount:      hull.FaceCount,
		ByteCount:      hull.ByteCount,
		Vertices:       append([]HullVertex(nil), hull.Vertices...),
		Points:         append([]Vec3(nil), hull.Points...),
		Edges:          append([]HullHalfEdge(nil), hull.Edges...),
		Planes:         append([]Plane(nil), hull.Planes...),
		Faces:          append([]HullFace(nil), hull.Faces...),
		SoaVertices:    append([]float32(nil), hull.SoaVertices...),
		SoaNormals:     append([]float32(nil), hull.SoaNormals...),
		EdgeCosines:    append([]float32(nil), hull.EdgeCosines...),
	}
	b3TrackAlloc(int64(clone.ByteCount))

	return clone
}

// CloneAndTransformHull clones and transforms a hull. Supports non-uniform and mirroring scale.
func CloneAndTransformHull(original *HullData, transform Transform, scale Vec3) *HullData {
	if original == nil || !b3IsValidHull(original) {
		return nil
	}

	hull := CloneHull(original)
	if hull == nil {
		return nil
	}

	safeScale := SafeScale(scale)

	edges := hull.Edges
	faces := hull.Faces
	faceCount := int(hull.FaceCount)
	vertexCount := int(hull.VertexCount)

	if safeScale.X*safeScale.Y*safeScale.Z < 0.0 {
		// Reflected: reverse edge winding for each face.
		for i := 0; i < faceCount; i++ {
			face := faces[i]

			startEdgeIndex := int(face.Edge)
			currentEdgeIndex := startEdgeIndex
			prevEdgeIndex := NullIndex

			for {
				edge := &edges[currentEdgeIndex]
				if int(edge.Next) == startEdgeIndex {
					prevEdgeIndex = currentEdgeIndex
					break
				}
				currentEdgeIndex = int(edge.Next)
				if currentEdgeIndex == startEdgeIndex {
					break
				}
			}

			b3Assert(prevEdgeIndex != NullIndex, "prevEdgeIndex != NullIndex")

			currentEdgeIndex = startEdgeIndex
			for {
				edge := &edges[currentEdgeIndex]
				nextIndex := edge.Next
				edge.Next = uint8(prevEdgeIndex)

				if currentEdgeIndex < int(edge.Twin) {
					twin := &edges[edge.Twin]
					edge.Origin, twin.Origin = twin.Origin, edge.Origin
				}

				prevEdgeIndex = currentEdgeIndex
				currentEdgeIndex = int(nextIndex)
				if currentEdgeIndex == startEdgeIndex {
					break
				}
			}
		}

		vertices := hull.Vertices
		for i := 0; i < vertexCount; i++ {
			edge := edges[vertices[i].Edge]
			vertices[i].Edge = edge.Twin
		}
	}

	matrix := MakeMatrixFromQuat(transform.Q)
	points := hull.Points

	soaVertexCount := b3GetHullSoaStride(vertexCount)
	vx := hull.SoaVertices
	vy := vx[soaVertexCount:]
	vz := vy[soaVertexCount:]

	for i := 0; i < vertexCount; i++ {
		p := Add(MulMV(matrix, Mul(safeScale, points[i])), transform.P)
		points[i] = p
		vx[i] = p.X
		vy[i] = p.Y
		vz[i] = p.Z
	}

	for i := vertexCount; i < soaVertexCount; i++ {
		vx[i] = vx[0]
		vy[i] = vy[0]
		vz[i] = vz[0]
	}

	planes := hull.Planes
	soaNormalCount := b3GetHullSoaStride(faceCount)
	nx := hull.SoaNormals
	ny := nx[soaNormalCount:]
	nz := ny[soaNormalCount:]

	for i := 0; i < faceCount; i++ {
		count := 0
		centroid := Vec3Zero
		normal := Vec3Zero

		face := faces[i]
		startEdgeIndex := face.Edge
		currentEdgeIndex := startEdgeIndex

		startEdge := edges[currentEdgeIndex]
		b3Assert(int(startEdge.Face) == i, "startEdge.Face == i")
		b3Assert(int(startEdge.Origin) < vertexCount, "startEdge.Origin < vertexCount")

		origin := points[startEdge.Origin]

		for {
			edge := edges[currentEdgeIndex]
			twin := edges[edge.Twin]
			b3Assert(twin.Twin == currentEdgeIndex, "twin.Twin == currentEdgeIndex")

			v1 := Sub(points[edge.Origin], origin)
			v2 := Sub(points[twin.Origin], origin)

			count++
			centroid = Add(centroid, v1)
			normal.X += float32((v1.Y - v2.Y) * (v1.Z + v2.Z))
			normal.Y += float32((v1.Z - v2.Z) * (v1.X + v2.X))
			normal.Z += float32((v1.X - v2.X) * (v1.Y + v2.Y))

			currentEdgeIndex = edge.Next
			if currentEdgeIndex == startEdgeIndex {
				break
			}
		}

		b3Assert(count > 0, "count > 0")
		centroid = MulSV(1.0/float32(count), centroid)
		centroid = Add(centroid, origin)

		area := Length(normal)
		b3Assert(area > 0.0, "area > 0.0")
		normal = MulSV(1.0/area, normal)

		planes[i] = b3MakePlaneFromNormalAndPoint(normal, centroid)

		nx[i] = normal.X
		ny[i] = normal.Y
		nz[i] = normal.Z
	}

	for i := faceCount; i < soaNormalCount; i++ {
		nx[i] = 0.0
		ny[i] = 0.0
		nz[i] = 0.0
	}

	b3UpdateHullEdgeCosines(hull)
	b3UpdateHullBounds(hull)
	if !b3UpdateHullBulkProperties(hull) {
		DestroyHull(hull)
		return nil
	}

	// Must ensure the hash is 0 so it doesn't contribute to itself.
	hull.Hash = 0
	hull.Hash = b3ComputeHullHash(hull)

	b3Validate(b3IsValidHull(hull), "b3IsValidHull(hull)")

	return hull
}

// DestroyHull frees tracked hull memory. Nil is ignored.
func DestroyHull(hull *HullData) {
	if hull == nil {
		return
	}
	b3TrackFree(int64(hull.ByteCount))
}

// ComputeHullMass computes mass properties of a hull.
func ComputeHullMass(shape *HullData, density float32) MassData {
	return MassData{
		Mass:    density * shape.Volume,
		Center:  shape.Center,
		Inertia: MulSM(density, shape.CentralInertia),
	}
}

// ComputeHullAABB computes the bounding box of a transformed hull.
func ComputeHullAABB(shape *HullData, transform Transform) AABB {
	return AABBTransform(transform, shape.AABB)
}

func b3ComputeSweptHullAABB(shape *HullData, xf1, xf2 Transform) AABB {
	aabb1 := AABBTransform(xf1, shape.AABB)
	aabb2 := AABBTransform(xf2, shape.AABB)
	return AABBUnion(aabb1, aabb2)
}

// OverlapHull tests overlap between a hull and a shape proxy.
func OverlapHull(shape *HullData, shapeTransform Transform, proxy *ShapeProxy) bool {
	input := DistanceInput{
		ProxyA:    ShapeProxy{Points: shape.Points, Radius: 0.0},
		ProxyB:    *proxy,
		Transform: InvMulTransforms(shapeTransform, TransformIdentity),
		UseRadii:  true,
	}

	var cache SimplexCache
	output := ShapeDistance(&input, &cache, nil)
	return output.Distance < OverlapSlop()
}

// RayCastHull ray casts against a hull in local space.
func RayCastHull(shape *HullData, input *RayCastInput) CastOutput {
	b3Assert(IsValidRay(input), "IsValidRay(input)")
	var output CastOutput

	lower := float32(0.0)
	upper := input.MaxFraction
	bestFace := NullIndex

	planes := shape.Planes
	faceCount := int(shape.FaceCount)

	for faceIndex := 0; faceIndex < faceCount; faceIndex++ {
		plane := planes[faceIndex]

		distance := plane.Offset - Dot(plane.Normal, input.Origin)
		denominator := Dot(plane.Normal, input.Translation)

		if denominator == 0.0 {
			if distance < 0.0 {
				return output
			}
		} else {
			fraction := distance / denominator

			if denominator < 0.0 {
				if fraction > lower {
					bestFace = faceIndex
					lower = fraction
				}
			} else {
				if fraction < upper {
					upper = fraction
				}
			}

			if upper < lower {
				return output
			}
		}
	}

	if bestFace >= 0 {
		output.Point = Add(input.Origin, MulSV(lower, input.Translation))
		output.Normal = planes[bestFace].Normal
		output.Fraction = lower
		output.Hit = true
	} else {
		output.Point = input.Origin
		output.Hit = true
	}

	return output
}

// ShapeCastHull performs a linear shape cast against a hull.
func ShapeCastHull(shape *HullData, input *ShapeCastInput) CastOutput {
	pairInput := ShapeCastPairInput{
		ProxyA:       ShapeProxy{Points: shape.Points, Radius: 0.0},
		ProxyB:       input.Proxy,
		Transform:    TransformIdentity,
		TranslationB: input.Translation,
		MaxFraction:  input.MaxFraction,
		CanEncroach:  input.CanEncroach,
	}

	return ShapeCast(&pairInput)
}

func b3CollideMoverAndHull(result *PlaneResult, shape *HullData, mover *Capsule) int {
	moverPoints := [2]Vec3{mover.Center1, mover.Center2}
	distanceInput := DistanceInput{
		ProxyA:    ShapeProxy{Points: shape.Points, Radius: 0.0},
		ProxyB:    ShapeProxy{Points: moverPoints[:], Radius: mover.Radius},
		Transform: TransformIdentity,
		UseRadii:  false,
	}

	totalRadius := mover.Radius

	var cache SimplexCache
	distanceOutput := ShapeDistance(&distanceInput, &cache, nil)

	if distanceOutput.Distance == 0.0 {
		// I could handle deep overlap on hulls, but there is no reasonable solution for
		// deep overlap on meshes. So if someone converted a hull to a mesh there would be
		// different behavior.
		return 0
	}

	if distanceOutput.Distance <= totalRadius {
		plane := Plane{Normal: distanceOutput.Normal, Offset: totalRadius - distanceOutput.Distance}
		*result = PlaneResult{Plane: plane, Point: distanceOutput.PointA}
		return 1
	}

	return 0
}

func b3ComputeHullExtent(hull *HullData, origin Vec3) b3ShapeExtent {
	points := hull.Points

	extent := b3ShapeExtent{
		MinExtent: hull.InnerRadius,
		MaxExtent: Vec3Zero,
	}
	for index := 0; index < int(hull.VertexCount); index++ {
		point := points[index]
		extent.MaxExtent = Max(extent.MaxExtent, Abs(Sub(point, origin)))
	}

	return extent
}

func b3ComputeHullProjectedArea(hull *HullData, direction Vec3) float32 {
	area := float32(0.0)

	faceCount := int(hull.FaceCount)
	hullFaces := hull.Faces
	hullEdges := hull.Edges
	hullPoints := hull.Points

	for i := 0; i < faceCount; i++ {
		face := hullFaces[i]

		baseEdge := int(face.Edge)
		edge := hullEdges[baseEdge]
		p1 := hullPoints[edge.Origin]

		edgeIndex := int(edge.Next)
		edge = hullEdges[edgeIndex]
		p2 := hullPoints[edge.Origin]

		edgeIndex = int(edge.Next)

		for {
			edge = hullEdges[edgeIndex]
			p3 := hullPoints[edge.Origin]

			e1 := Sub(p2, p1)
			e2 := Sub(p3, p1)
			n := Cross(e1, e2)
			a := Dot(n, direction)
			area += MaxFloat(a, 0.0)

			p2 = p3
			edgeIndex = int(edge.Next)
			if edgeIndex == baseEdge {
				break
			}
		}
	}

	return 0.5 * area
}

// ---- Box hull builders ----

const b3BoxHullByteCount = 696 // _Static_assert(sizeof(b3BoxHull) == 696)

var b3BoxHullTemplate = BoxHull{
	Base: HullData{
		Version:     HullVersion,
		ByteCount:   b3BoxHullByteCount,
		Hash:        0,
		VertexCount: 8,
		EdgeCount:   24,
		FaceCount:   6,
	},
	BoxVertices: [8]HullVertex{
		{Edge: 8},
		{Edge: 1},
		{Edge: 0},
		{Edge: 9},
		{Edge: 13},
		{Edge: 3},
		{Edge: 5},
		{Edge: 11},
	},
	BoxEdges: [24]HullHalfEdge{
		{2, 1, 2, 0}, {17, 0, 1, 5}, {4, 3, 1, 0}, {20, 2, 5, 3},
		{6, 5, 5, 0}, {23, 4, 6, 4}, {0, 7, 6, 0}, {18, 6, 2, 2},
		{10, 9, 0, 1}, {21, 8, 3, 5}, {12, 11, 3, 1}, {16, 10, 7, 2},
		{14, 13, 7, 1}, {19, 12, 4, 4}, {8, 15, 4, 1}, {22, 14, 0, 3},
		{7, 17, 3, 2}, {9, 16, 2, 5}, {11, 19, 6, 2}, {5, 18, 7, 4},
		{15, 21, 1, 3}, {1, 20, 0, 5}, {3, 23, 4, 3}, {13, 22, 5, 4},
	},
	BoxFaces: [6]HullFace{
		{Edge: 0},
		{Edge: 8},
		{Edge: 16},
		{Edge: 20},
		{Edge: 19},
		{Edge: 21},
	},
}

// MakeTransformedBoxHull creates a transformed box as a stack-friendly hull.
func MakeTransformedBoxHull(hx, hy, hz float32, transform Transform) BoxHull {
	b3Assert(IsValidTransform(transform), "IsValidTransform(transform)")

	boxHull := b3BoxHullTemplate

	minH := 0.2 * LinearSlop()
	h := Max(Vec3{minH, minH, minH}, Vec3{hx, hy, hz})

	boxHull.Base.SurfaceArea = 8.0 * (float32(h.X*h.Y) + float32(h.X*h.Z) + float32(h.Y*h.Z))
	boxHull.Base.Volume = 8.0 * h.X * h.Y * h.Z
	boxHull.Base.InnerRadius = MinFloat(h.X, MinFloat(h.Y, h.Z))
	boxHull.Base.Center = transform.P

	boxInertia := b3BoxInertia(boxHull.Base.Volume, Neg(h), h)
	boxHull.Base.CentralInertia = b3RotateInertia(transform.Q, boxInertia)

	lower := Neg(h)
	upper := h

	boxHull.BoxPlanes[0] = b3TransformPlane(transform, b3MakePlaneFromNormalAndPoint(Neg(Vec3AxisX), lower))
	boxHull.BoxPlanes[1] = b3TransformPlane(transform, b3MakePlaneFromNormalAndPoint(Vec3AxisX, upper))
	boxHull.BoxPlanes[2] = b3TransformPlane(transform, b3MakePlaneFromNormalAndPoint(Neg(Vec3AxisY), lower))
	boxHull.BoxPlanes[3] = b3TransformPlane(transform, b3MakePlaneFromNormalAndPoint(Vec3AxisY, upper))
	boxHull.BoxPlanes[4] = b3TransformPlane(transform, b3MakePlaneFromNormalAndPoint(Neg(Vec3AxisZ), lower))
	boxHull.BoxPlanes[5] = b3TransformPlane(transform, b3MakePlaneFromNormalAndPoint(Vec3AxisZ, upper))

	boxHull.BoxPoints[0] = TransformPoint(transform, Vec3{h.X, h.Y, h.Z})
	boxHull.BoxPoints[1] = TransformPoint(transform, Vec3{-h.X, h.Y, h.Z})
	boxHull.BoxPoints[2] = TransformPoint(transform, Vec3{-h.X, -h.Y, h.Z})
	boxHull.BoxPoints[3] = TransformPoint(transform, Vec3{h.X, -h.Y, h.Z})
	boxHull.BoxPoints[4] = TransformPoint(transform, Vec3{h.X, h.Y, -h.Z})
	boxHull.BoxPoints[5] = TransformPoint(transform, Vec3{-h.X, h.Y, -h.Z})
	boxHull.BoxPoints[6] = TransformPoint(transform, Vec3{-h.X, -h.Y, -h.Z})
	boxHull.BoxPoints[7] = TransformPoint(transform, Vec3{h.X, -h.Y, -h.Z})
	boxHull.Base.AABB = MakeAABB(boxHull.BoxPoints[:], 0)

	// SOA
	boxHull.VX[0] = boxHull.BoxPoints[0].X
	boxHull.VX[1] = boxHull.BoxPoints[1].X
	boxHull.VX[2] = boxHull.BoxPoints[2].X
	boxHull.VX[3] = boxHull.BoxPoints[3].X
	boxHull.VX[4] = boxHull.BoxPoints[4].X
	boxHull.VX[5] = boxHull.BoxPoints[5].X
	boxHull.VX[6] = boxHull.BoxPoints[6].X
	boxHull.VX[7] = boxHull.BoxPoints[7].X

	boxHull.VY[0] = boxHull.BoxPoints[0].Y
	boxHull.VY[1] = boxHull.BoxPoints[1].Y
	boxHull.VY[2] = boxHull.BoxPoints[2].Y
	boxHull.VY[3] = boxHull.BoxPoints[3].Y
	boxHull.VY[4] = boxHull.BoxPoints[4].Y
	boxHull.VY[5] = boxHull.BoxPoints[5].Y
	boxHull.VY[6] = boxHull.BoxPoints[6].Y
	boxHull.VY[7] = boxHull.BoxPoints[7].Y

	boxHull.VZ[0] = boxHull.BoxPoints[0].Z
	boxHull.VZ[1] = boxHull.BoxPoints[1].Z
	boxHull.VZ[2] = boxHull.BoxPoints[2].Z
	boxHull.VZ[3] = boxHull.BoxPoints[3].Z
	boxHull.VZ[4] = boxHull.BoxPoints[4].Z
	boxHull.VZ[5] = boxHull.BoxPoints[5].Z
	boxHull.VZ[6] = boxHull.BoxPoints[6].Z
	boxHull.VZ[7] = boxHull.BoxPoints[7].Z

	boxHull.NX[0] = boxHull.BoxPlanes[0].Normal.X
	boxHull.NX[1] = boxHull.BoxPlanes[1].Normal.X
	boxHull.NX[2] = boxHull.BoxPlanes[2].Normal.X
	boxHull.NX[3] = boxHull.BoxPlanes[3].Normal.X
	boxHull.NX[4] = boxHull.BoxPlanes[4].Normal.X
	boxHull.NX[5] = boxHull.BoxPlanes[5].Normal.X
	boxHull.NX[6] = 0.0
	boxHull.NX[7] = 0.0

	boxHull.NY[0] = boxHull.BoxPlanes[0].Normal.Y
	boxHull.NY[1] = boxHull.BoxPlanes[1].Normal.Y
	boxHull.NY[2] = boxHull.BoxPlanes[2].Normal.Y
	boxHull.NY[3] = boxHull.BoxPlanes[3].Normal.Y
	boxHull.NY[4] = boxHull.BoxPlanes[4].Normal.Y
	boxHull.NY[5] = boxHull.BoxPlanes[5].Normal.Y
	boxHull.NY[6] = 0.0
	boxHull.NY[7] = 0.0

	boxHull.NZ[0] = boxHull.BoxPlanes[0].Normal.Z
	boxHull.NZ[1] = boxHull.BoxPlanes[1].Normal.Z
	boxHull.NZ[2] = boxHull.BoxPlanes[2].Normal.Z
	boxHull.NZ[3] = boxHull.BoxPlanes[3].Normal.Z
	boxHull.NZ[4] = boxHull.BoxPlanes[4].Normal.Z
	boxHull.NZ[5] = boxHull.BoxPlanes[5].Normal.Z
	boxHull.NZ[6] = 0.0
	boxHull.NZ[7] = 0.0

	// Wire Base slices cleanly so &boxHull.Base is a complete, valid HullData.
	soaVertices := make([]float32, 24)
	copy(soaVertices[0:8], boxHull.VX[:])
	copy(soaVertices[8:16], boxHull.VY[:])
	copy(soaVertices[16:24], boxHull.VZ[:])

	soaNormals := make([]float32, 24)
	copy(soaNormals[0:8], boxHull.NX[:])
	copy(soaNormals[8:16], boxHull.NY[:])
	copy(soaNormals[16:24], boxHull.NZ[:])

	boxHull.Base.Vertices = boxHull.BoxVertices[:]
	boxHull.Base.Points = boxHull.BoxPoints[:]
	boxHull.Base.Edges = boxHull.BoxEdges[:]
	boxHull.Base.Planes = boxHull.BoxPlanes[:]
	boxHull.Base.Faces = boxHull.BoxFaces[:]
	boxHull.Base.SoaVertices = soaVertices
	boxHull.Base.SoaNormals = soaNormals
	boxHull.Base.EdgeCosines = boxHull.EdgeCosines[:]

	// Must ensure the hash is 0 so it doesn't contribute to itself.
	boxHull.Base.Hash = 0
	boxHull.Base.Hash = b3ComputeHullHash(&boxHull.Base)

	return boxHull
}

// MakeCubeHull creates a cube as a hull. Do not call DestroyHull on this.
func MakeCubeHull(halfWidth float32) BoxHull {
	return MakeBoxHull(halfWidth, halfWidth, halfWidth)
}

// MakeOffsetBoxHull creates an offset box as a hull. Do not call DestroyHull on this.
func MakeOffsetBoxHull(hx, hy, hz float32, offset Vec3) BoxHull {
	transform := Transform{P: offset, Q: QuatIdentity}
	return MakeTransformedBoxHull(hx, hy, hz, transform)
}

// MakeBoxHull creates a box as a hull. Do not call DestroyHull on this.
func MakeBoxHull(hx, hy, hz float32) BoxHull {
	return MakeTransformedBoxHull(hx, hy, hz, TransformIdentity)
}

// ScaleBox resolves post-scale on a box into updated half-widths and transform.
func ScaleBox(halfWidths *Vec3, transform *Transform, postScale Vec3, minHalfWidth float32) {
	b3Assert(IsValidFloat(minHalfWidth) && minHalfWidth > 0.0, "IsValidFloat(minHalfWidth) && minHalfWidth > 0.0")

	q := transform.Q

	if postScale.X < 0.0 || postScale.Y < 0.0 || postScale.Z < 0.0 {
		m := MakeMatrixFromQuat(q)
		m.CX.X *= postScale.X
		m.CY.X *= postScale.X
		m.CZ.X *= postScale.X
		m.CX.Y *= postScale.Y
		m.CY.Y *= postScale.Y
		m.CZ.Y *= postScale.Y
		m.CX.Z *= postScale.Z
		m.CY.Z *= postScale.Z
		m.CZ.Z *= postScale.Z
		m.CX = Normalize(m.CX)
		m.CY = Normalize(m.CY)
		m.CZ = Normalize(m.CZ)
		if postScale.X < 0.0 {
			m.CX = Neg(m.CX)
		}
		if postScale.Y < 0.0 {
			m.CY = Neg(m.CY)
		}
		if postScale.Z < 0.0 {
			m.CZ = Neg(m.CZ)
		}
		q = MakeQuatFromMatrix(&m)
	}

	absScale := Abs(postScale)

	h := *halfWidths
	p1 := Mul(absScale, RotateVector(q, Neg(h)))
	p2 := Mul(absScale, RotateVector(q, h))

	localP1 := InvRotateVector(q, p1)
	localP2 := InvRotateVector(q, p2)

	lower := Min(localP1, localP2)
	upper := Max(localP1, localP2)

	scaledHalfWidth := MulSV(0.5, Sub(upper, lower))

	mLimit := Vec3{minHalfWidth, minHalfWidth, minHalfWidth}
	*halfWidths = Max(scaledHalfWidth, mLimit)
	transform.P = Mul(postScale, transform.P)
	transform.Q = q
}

// MakeScaledBoxHull creates a transformed box hull with post scaling.
func MakeScaledBoxHull(halfWidths Vec3, transform Transform, postScale Vec3) BoxHull {
	b3Assert(IsValidTransform(transform), "IsValidTransform(transform)")

	h := halfWidths
	xf := transform
	ScaleBox(&h, &xf, postScale, 4.0*LinearSlop())
	return MakeTransformedBoxHull(h.X, h.Y, h.Z, xf)
}

// ---- 2D hull (Andrew's monotone chain) ----

// b3Cross2D computes cross(b - a, c - a).
func b3Cross2D(a, b, c Vec2) float32 {
	return float32((b.X-a.X)*(c.Y-a.Y)) - float32((b.Y-a.Y)*(c.X-a.X))
}

// SimplifyHull2D iteratively removes vertices contributing the least area until count <= target.
func SimplifyHull2D(hull []Point2D, count1 int, target int) int {
	b3Assert(target >= 3, "target >= 3")

	if count1 <= 3 {
		return count1
	}

	linearSlop := LinearSlop()
	areaTol := float32(0.25 * linearSlop * linearSlop)
	count2 := count1

	for {
		minArea := fltMax
		minIndex := 0

		for i := 0; i < count2; i++ {
			prev := (i + count2 - 1) % count2
			next := (i + 1) % count2
			area := b3Cross2D(hull[prev].P, hull[i].P, hull[next].P)
			b3Validate(area >= -fltEps, "area >= -fltEps")

			if area+areaTol < minArea {
				minArea = area
				minIndex = i
			}
		}

		if count2 <= 3 || (minArea > areaTol && count2 <= target) {
			break
		}

		count2 -= 1
		if minIndex < count2 {
			copy(hull[minIndex:count2], hull[minIndex+1:count2+1])
		}
	}

	return count2
}

// b3IsPoint2DLess is the comparator for sorting points for the 2D hull.
func b3IsPoint2DLess(a, b *Point2D) bool {
	if a.P.X != b.P.X {
		return a.P.X < b.P.X
	}

	if a.P.Y != b.P.Y {
		return a.P.Y < b.P.Y
	}

	return a.OriginalIndex < b.OriginalIndex
}

// Zero-allocation quicksort matching src/qsort.h for Point2D slices.
func b3SortPoint2D(pts []Point2D, less func(i, j int) bool) {
	n := len(pts)
	if n <= 1 {
		return
	}

	const qThresh = 16
	var stack [48]struct{ l, r int }
	sp := 0
	l := 0
	r := n - 1

	for {
		if r-l+1 >= qThresh {
			m := l + ((r - l) >> 1)
			a1, a2, a3 := l+1, m, r
			if less(a2, a1) {
				if less(a3, a2) {
					pts[a1], pts[a3] = pts[a3], pts[a1]
				} else {
					pts[a1], pts[a2] = pts[a2], pts[a1]
					if less(a3, a2) {
						pts[a2], pts[a3] = pts[a3], pts[a2]
					}
				}
			} else if less(a3, a2) {
				pts[a2], pts[a3] = pts[a3], pts[a2]
				if less(a2, a1) {
					pts[a1], pts[a2] = pts[a2], pts[a1]
				}
			}
			pts[l], pts[m] = pts[m], pts[l]

			i := l + 1
			j := r
			for {
				for {
					i++
					if !less(i, l) {
						break
					}
				}
				for {
					j--
					if !less(l, j) {
						break
					}
				}
				if i >= j {
					break
				}
				pts[i], pts[j] = pts[j], pts[i]
			}
			i = j + 1
			pts[l], pts[j] = pts[j], pts[l]
			j--

			if j-l >= r-i {
				if i == r {
					r = j
				} else {
					stack[sp].l = l
					stack[sp].r = j
					sp++
					l = i
				}
			} else {
				if l == j {
					l = i
				} else {
					stack[sp].l = i
					stack[sp].r = r
					sp++
					r = j
				}
			}
		} else {
			for i := l + 1; i <= r; i++ {
				for j := i; j > l && less(j, j-1); j-- {
					pts[j], pts[j-1] = pts[j-1], pts[j]
				}
			}
			if sp == 0 {
				break
			}
			sp--
			l = stack[sp].l
			r = stack[sp].r
		}
	}
}

// b3Weld2D welds points that have been sorted in O(n) time.
func b3Weld2D(pts []Point2D, count1 int) int {
	if count1 <= 1 {
		return count1
	}

	linearSlop := 0.25 * LinearSlop()
	tolSqr := linearSlop * linearSlop

	count2 := 1
	baseIndex := 0
	for i := 1; i < count1; i++ {
		distanceSqr := b3DistanceSquared2(pts[i].P, pts[baseIndex].P)
		if distanceSqr < tolSqr {
			if pts[i].OriginalIndex < pts[baseIndex].OriginalIndex {
				pts[baseIndex] = pts[i]
			}
		} else {
			pts[count2] = pts[i]
			baseIndex = count2
			count2 += 1
		}
	}

	return count2
}

// b3MergeExact2D only merges points that line up exactly.
func b3MergeExact2D(pts []Point2D, count1 int) int {
	separationTol := LinearSlop()

	count2 := 0
	for i := 0; i < count1; i++ {
		point := pts[i]
		if count2 > 0 && pts[count2-1].P.X == point.P.X && pts[count2-1].P.Y == point.P.Y {
			if point.Separation < pts[count2-1].Separation-separationTol {
				pts[count2-1] = point
			}
		} else {
			pts[count2] = point
			count2 += 1
		}
	}

	return count2
}

// Hull2D computes a 2D convex hull using Andrew's monotone chain algorithm.
// hull must have space for at least 2 * count points.
func Hull2D(pts []Point2D, count int, hull []Point2D, flags Hull2DFlags) int {
	if count <= 0 {
		return 0
	}

	b3SortPoint2D(pts[:count], func(i, j int) bool {
		return b3IsPoint2DLess(&pts[i], &pts[j])
	})

	var count1 int
	if flags&Hull2DExactMerge != 0 {
		count1 = b3MergeExact2D(pts, count)
	} else {
		count1 = b3Weld2D(pts, count)
	}

	keepCollinear := (flags & Hull2DKeepCollinear) != 0

	count2 := 0
	if count1 <= 2 {
		for i := 0; i < count1; i++ {
			hull[i] = pts[i]
		}
		count2 = count1
	} else {
		for i := 0; i < count1; i++ {
			for count2 >= 2 {
				area := b3Cross2D(hull[count2-2].P, hull[count2-1].P, pts[i].P)
				if area > 0.0 || (keepCollinear && area == 0.0) {
					break
				}
				count2 -= 1
			}

			b3Validate(count2 < 2*count1, "count2 < 2*count1")
			hull[count2] = pts[i]
			count2 += 1
		}

		lowerCount := count2 + 1
		lowerIndex := count2 - 2

		for i := count1 - 2; i >= 0; i-- {
			if lowerIndex >= 0 && hull[lowerIndex].P.X == pts[i].P.X && hull[lowerIndex].P.Y == pts[i].P.Y {
				lowerIndex -= 1
				if i > 0 {
					continue
				}
			}

			for count2 >= lowerCount {
				area := b3Cross2D(hull[count2-2].P, hull[count2-1].P, pts[i].P)
				if area > 0.0 || (keepCollinear && area == 0.0) {
					break
				}
				count2 -= 1
			}

			b3Validate(count2 < 2*count1, "count2 < 2*count1")
			hull[count2] = pts[i]
			count2 += 1
		}

		b3Validate(hull[0].OriginalIndex == hull[count2-1].OriginalIndex, "hull closed")
		count2 -= 1
	}

	b3Validate(count2 <= count1, "count2 <= count1")

	if flags&Hull2DIndexOrder != 0 {
		b3SortPoint2D(hull[:count2], func(i, j int) bool {
			return hull[i].OriginalIndex < hull[j].OriginalIndex
		})
	}

	return count2
}
