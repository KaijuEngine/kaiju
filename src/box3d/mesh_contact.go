// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "math/bits"

const (
	b3ForceGhostCollisions    = false
	b3MaxPointsPerTriangle    = 32
	b3InitialTriangleCapacity = 512
	b3CullFilterThreshold     = 64
	b3CullSweepThreshold      = 256

	// 1.0027 degrees
	b3NeighborTolerance = float32(0.0175)
)

// b3ContactCache holds per-contact or per-triangle narrow-phase cache state.
type b3ContactCache struct {
	satCache     SATCache
	simplexCache SimplexCache
}

// b3TriangleCache pairs a mesh/height-field triangle index with its narrow-phase cache.
type b3TriangleCache struct {
	triangleIndex int
	cache         b3ContactCache
}

// b3MeshContact stores the cached broadphase query bounds and per-triangle contact caches.
type b3MeshContact struct {
	triangleCache b3Array[b3TriangleCache]
	queryBounds   AABB
}

// b3Cluster groups manifold points with similar triangle and contact normals.
type b3Cluster struct {
	manifoldNormal Vec3
	triangleNormal Vec3
	points         []LocalManifoldPoint
	pointCapacity  int
	pointCount     int
}

type b3NeighborResult int

const (
	// Admit for flat edges.
	b3NeighborAdmit b3NeighborResult = iota
	// Skip for convex edges.
	b3NeighborSkip
	// Snap for concave edges.
	b3NeighborSnap
	// Drop for a cliff.
	b3NeighborDrop
)

// b3MeshColliderA abstracts the mesh or height-field shape A in mesh contact generation.
type b3MeshColliderA struct {
	shapeType   ShapeType
	mesh        Mesh
	heightField *HeightFieldData
}

// b3MeshColliderB abstracts the convex shape B in mesh contact generation.
type b3MeshColliderB struct {
	shapeType ShapeType
	capsule   Capsule
	hull      *HullData
	sphere    Sphere
}

// b3MeshSATCounters tracks optional SAT call and cache-hit statistics.
type b3MeshSATCounters struct {
	satCallCount     int
	satCacheHitCount int
}

func b3IsSortedInts(array []int) bool {
	for i := 0; i < len(array)-1; i++ {
		if array[i] >= array[i+1] {
			return false
		}
	}
	return true
}

func b3GetColliderNeighborNormal(shape *b3MeshColliderA, triangleIndex, edgeIndex int, normal *Vec3) bool {
	if shape.shapeType == MeshShape {
		return b3GetMeshNeighborNormal(&shape.mesh, triangleIndex, edgeIndex, normal)
	}

	b3Assert(shape.shapeType == HeightShape, "shape.shapeType == HeightShape")
	return b3GetHeightFieldNeighborNormal(shape.heightField, triangleIndex, edgeIndex, normal)
}

func b3IsColliderConvexVertex(shape *b3MeshColliderA, triangleIndex, vertexIndex int) bool {
	if shape.shapeType == MeshShape {
		flags := b3GetMeshVertexFlag(&shape.mesh, triangleIndex, vertexIndex)
		return (flags & int(FlatVertex|ConcaveVertex)) == 0
	}

	b3Assert(shape.shapeType == HeightShape, "shape.shapeType == HeightShape")
	return b3IsHeightFieldVertexConvex(shape.heightField, triangleIndex, vertexIndex)
}

type b3TriangleQueryContext struct {
	indices []int
}

func b3CollectTriangleIndicesCallback(a, b, c Vec3, triangleIndex int, context any) bool {
	_ = a
	_ = b
	_ = c
	triangleContext := context.(*b3TriangleQueryContext)
	triangleContext.indices = append(triangleContext.indices, triangleIndex)
	return true
}

func b3RefreshMeshCache(meshContact *b3MeshContact, shapeA *b3MeshColliderA, xfA WorldTransform, bounds *AABB) {
	b3Assert(shapeA.shapeType == MeshShape || shapeA.shapeType == HeightShape, "shapeA is mesh or height field")

	// If the dynamic body didn't move out of the cached query bounds we are done!
	if AABBContains(meshContact.queryBounds, *bounds) {
		if shapeA.shapeType == MeshShape {
			for i := 0; i < meshContact.triangleCache.count(); i++ {
				ti := meshContact.triangleCache.data[i].triangleIndex
				b3Assert(0 <= ti && ti < int(shapeA.mesh.Data.TriangleCount), "cached triangleIndex in range")
			}
		}
		return
	}

	// Enlarge the query bounds to absorb small movement.
	radius := MaxAABBMargin() + SpeculativeDistance()
	extension := Vec3{X: radius, Y: radius, Z: radius}
	meshContact.queryBounds.LowerBound = Sub(bounds.LowerBound, extension)
	meshContact.queryBounds.UpperBound = Add(bounds.UpperBound, extension)

	// Query triangles.
	queryContext := b3TriangleQueryContext{
		indices: make([]int, 0, b3InitialTriangleCapacity),
	}

	// Bounds are in world space. Convert to the local mesh frame.
	meshTransform := Transform{P: xfA.P, Q: xfA.Q}
	localBounds := AABBTransform(InvertTransform(meshTransform), meshContact.queryBounds)
	if shapeA.shapeType == MeshShape {
		QueryMesh(&shapeA.mesh, localBounds, b3CollectTriangleIndicesCallback, &queryContext)
	} else {
		b3Assert(shapeA.shapeType == HeightShape, "shapeA.shapeType == HeightShape")
		QueryHeightField(shapeA.heightField, localBounds, b3CollectTriangleIndicesCallback, &queryContext)
	}

	triangleIndices := queryContext.indices
	triangleCount := len(triangleIndices)

	// Triangle indices must be sorted to match caches.
	b3Validate(b3IsSortedInts(triangleIndices), "triangleIndices must be sorted")

	// Create new contact cache and match with old one.
	contactCache := make([]b3ContactCache, triangleCount)
	oldCount := meshContact.triangleCache.count()
	oldData := meshContact.triangleCache.data

	index2 := 0
	for index1 := 0; index1 < triangleCount; index1++ {
		contactCache[index1] = b3ContactCache{}

		for index2 < oldCount && oldData[index2].triangleIndex < triangleIndices[index1] {
			index2++
		}

		if index2 < oldCount && oldData[index2].triangleIndex == triangleIndices[index1] {
			contactCache[index1] = oldData[index2].cache
		}
	}

	// Save new cache.
	meshContact.triangleCache.resize(triangleCount)
	for i := 0; i < triangleCount; i++ {
		meshContact.triangleCache.data[i] = b3TriangleCache{
			triangleIndex: triangleIndices[i],
			cache:         contactCache[i],
		}

		if shapeA.shapeType == MeshShape {
			ti := meshContact.triangleCache.data[i].triangleIndex
			b3Assert(0 <= ti && ti < int(shapeA.mesh.Data.TriangleCount), "triangleIndex in range")
		}
	}
}

// Returns true if (score, separation) should replace (bestScore, bestSeparation).
func b3IsBetterCullCandidate(score, separation, bestScore, bestSeparation, scoreTol, separationTol float32) bool {
	if score > bestScore+scoreTol {
		return true
	}
	if score < bestScore-scoreTol {
		return false
	}

	// Break the tie using separation.
	return separation < bestSeparation-separationTol
}

// Find the farthest point from the base point.
func b3FindFarthestCullPoint(points []Point2D, count, index int, scoreTol, separationTol float32) int {
	origin := points[index].P
	bestScore := float32(0.0)
	bestSeparation := fltMax
	bestIndex := NullIndex
	for i := 0; i < count; i++ {
		if i == index {
			continue
		}

		score := b3DistanceSquared2(origin, points[i].P)
		if b3IsBetterCullCandidate(score, points[i].Separation, bestScore, bestSeparation, scoreTol, separationTol) {
			bestIndex = i
			bestScore = score
			bestSeparation = points[i].Separation
		}
	}

	return bestIndex
}

func b3CullPoints(points []Point2D, count int, sweep bool) int {
	if count <= 1 {
		return count
	}

	linearSlop := LinearSlop()
	tol := float32(float32(0.25) * linearSlop)
	tolSqr := float32(tol * tol)
	separationTol := linearSlop

	var finalPoints [4]Point2D

	bestScore := float32(0.0)
	bestSeparation := fltMax
	bestIndex1 := NullIndex
	bestIndex2 := NullIndex

	if sweep {
		// Arbitrary search direction.
		axis := Vec2{X: 0.92106099, Y: 0.38941834}
		startIndex := 0
		startScore := b3Dot2(axis, points[0].P)
		startSeparation := points[0].Separation
		for i := 1; i < count; i++ {
			score := b3Dot2(axis, points[i].P)
			if b3IsBetterCullCandidate(score, points[i].Separation, startScore, startSeparation, tol, separationTol) {
				startIndex = i
				startScore = score
				startSeparation = points[i].Separation
			}
		}

		bestIndex1 = b3FindFarthestCullPoint(points, count, startIndex, tolSqr, separationTol)
		b3Assert(bestIndex1 != NullIndex, "bestIndex1 != NullIndex")
		bestIndex2 = b3FindFarthestCullPoint(points, count, bestIndex1, tolSqr, separationTol)
		b3Assert(bestIndex2 != NullIndex, "bestIndex2 != NullIndex")
		bestScore = b3DistanceSquared2(points[bestIndex1].P, points[bestIndex2].P)
	} else {
		// Step 1: the two points with the largest distance, ties broken by deepest combined separation.
		for i := 0; i < count; i++ {
			p1 := points[i].P
			for j := i + 1; j < count; j++ {
				score := b3DistanceSquared2(p1, points[j].P)
				// Separation sum heuristic.
				separation := points[i].Separation + points[j].Separation

				if b3IsBetterCullCandidate(score, separation, bestScore, bestSeparation, tolSqr, separationTol) {
					bestIndex1 = i
					bestIndex2 = j
					bestScore = score
					bestSeparation = separation
				}
			}
		}
	}

	if bestScore < tolSqr {
		// Choose deepest point.
		deepestIndex := 0
		for i := 1; i < count; i++ {
			if points[i].Separation < points[deepestIndex].Separation {
				deepestIndex = i
			}
		}

		if deepestIndex != 0 {
			points[0] = points[deepestIndex]
		}
		return 1
	}

	finalPoints[0] = points[bestIndex1]
	finalPoints[1] = points[bestIndex2]

	if count == 2 {
		points[0] = finalPoints[0]
		points[1] = finalPoints[1]
		return 2
	}

	// First anchor point.
	a := finalPoints[0].P

	// Second anchor point.
	b := finalPoints[1].P
	ba := b3Sub2(b, a)

	// Step 2: find the point with the maximum triangular area, ties broken by deepest separation.
	bestScore = 0.0
	bestSeparation = fltMax
	bestIndex3 := NullIndex
	bestSignedArea := float32(0.0)
	for i := 0; i < count; i++ {
		// Skip best points 1 and 2 rather than culling them. This preserves order under octagon culling.
		if i == bestIndex1 || i == bestIndex2 {
			continue
		}

		p := points[i].P
		signedArea := b3Cross2(ba, b3Sub2(p, a))
		score := AbsFloat(signedArea)

		if b3IsBetterCullCandidate(score, points[i].Separation, bestScore, bestSeparation, tolSqr, separationTol) {
			bestSignedArea = signedArea
			bestScore = score
			bestSeparation = points[i].Separation
			bestIndex3 = i
		}
	}

	if bestIndex3 == NullIndex {
		// All points collinear.
		points[0] = finalPoints[0]
		points[1] = finalPoints[1]
		return 2
	}

	// Store best point.
	finalPoints[2] = points[bestIndex3]

	if count == 3 {
		points[0] = finalPoints[0]
		points[1] = finalPoints[1]
		points[2] = finalPoints[2]
		return 3
	}

	// Step 4: get the point that adds the most area outside the current triangle.
	c := finalPoints[2].P

	// Ensure CCW ordering.
	if bestSignedArea < 0.0 {
		b, c = c, b
		ba = b3Sub2(b, a)
	}

	cb := b3Sub2(c, b)
	ac := b3Sub2(a, c)

	bestScore = 0.0
	bestSeparation = fltMax
	bestIndex4 := NullIndex
	for i := 0; i < count; i++ {
		if i == bestIndex1 || i == bestIndex2 || i == bestIndex3 {
			continue
		}

		p := points[i].P
		u1 := b3Cross2(b3Sub2(p, a), ba)
		u2 := b3Cross2(b3Sub2(p, b), cb)
		u3 := b3Cross2(b3Sub2(p, c), ac)
		score := MaxFloat(u1, MaxFloat(u2, u3))

		// Use the area tolerance for collinear points and hysteresis.
		if b3IsBetterCullCandidate(score, points[i].Separation, bestScore, bestSeparation, tolSqr, separationTol) {
			bestScore = score
			bestSeparation = points[i].Separation
			bestIndex4 = i
		}
	}

	if bestIndex4 == NullIndex {
		// No additional area.
		points[0] = finalPoints[0]
		points[1] = finalPoints[1]
		points[2] = finalPoints[2]
		return 3
	}

	// Store best point.
	finalPoints[3] = points[bestIndex4]

	// Full quad.
	points[0] = finalPoints[0]
	points[1] = finalPoints[1]
	points[2] = finalPoints[2]
	points[3] = finalPoints[3]
	return 4
}

// Drop interior points before computing the farthest two points. This is faster than brute-force O(N^2).
func b3DropInteriorPoints(points []Point2D, count int, margin float32) int {
	var extremes [8]int
	bests := [8]float32{
		points[0].P.X, points[0].P.X + points[0].P.Y, points[0].P.Y, points[0].P.Y - points[0].P.X,
		-points[0].P.X, -points[0].P.X - points[0].P.Y, -points[0].P.Y, points[0].P.X - points[0].P.Y,
	}

	// Find the maximum offsets in the octagon.
	for i := 1; i < count; i++ {
		p := points[i].P
		values := [8]float32{p.X, p.X + p.Y, p.Y, p.Y - p.X, -p.X, -p.X - p.Y, -p.Y, p.X - p.Y}
		for k := 0; k < 8; k++ {
			if values[k] > bests[k] {
				bests[k] = values[k]
				extremes[k] = i
			}
		}
	}

	// Build 8 planes as an approximate convex hull for culling.
	var normals [8]Vec2
	var offsets [8]float32
	edgeCount := 0
	for k := 0; k < 8; k++ {
		a := points[extremes[k]].P
		b := points[extremes[(k+1)&7]].P
		normal := Vec2{X: a.Y - b.Y, Y: b.X - a.X}
		length := b3Length2(normal)
		if length == 0.0 {
			continue
		}

		normals[edgeCount] = normal
		offsets[edgeCount] = b3Dot2(normal, a) + float32(margin*length)
		edgeCount++
	}

	if edgeCount < 3 {
		return count
	}

	// Cull points.
	keptCount := 0
	for i := 0; i < count; i++ {
		p := points[i].P
		interior := true
		for k := 0; k < edgeCount; k++ {
			if b3Dot2(normals[k], p) <= offsets[k] {
				interior = false
				break
			}
		}

		if !interior {
			points[keptCount] = points[i]
			keptCount++
		}
	}

	return keptCount
}

// Fallback if culling leads to all points separated. Rare.
func b3KeepDeepestPoint(kept []Point2D, keptCount int, points []LocalManifoldPoint, count int, origin, u, v Vec3) {
	deepest := 0
	for i := 1; i < count; i++ {
		if points[i].Separation < points[deepest].Separation {
			deepest = i
		}
	}

	keptSeparation := fltMax
	for i := 0; i < keptCount; i++ {
		if kept[i].OriginalIndex == deepest {
			return
		}

		keptSeparation = MinFloat(keptSeparation, points[kept[i].OriginalIndex].Separation)
	}

	separation := points[deepest].Separation
	if separation <= 0.0 || separation >= keptSeparation-LinearSlop() {
		return
	}

	replaceIndex := 0
	bestArea := float32(-1.0)
	for candidate := 0; candidate < keptCount; candidate++ {
		var ring [MaxManifoldPoints]Vec2
		ringCount := 0
		for i := 0; i < keptCount; i++ {
			index := kept[i].OriginalIndex
			if i == candidate {
				index = deepest
			}
			d := Sub(points[index].Point, origin)
			ring[ringCount] = Vec2{X: Dot(d, u), Y: Dot(d, v)}
			ringCount++
		}

		area := float32(0.0)
		for i := 0; i < ringCount; i++ {
			for j := i + 1; j < ringCount; j++ {
				for k := j + 1; k < ringCount; k++ {
					signedArea := b3Cross2(b3Sub2(ring[j], ring[i]), b3Sub2(ring[k], ring[i]))
					area = MaxFloat(area, AbsFloat(signedArea))
				}
			}
		}

		if area > bestArea {
			bestArea = area
			replaceIndex = candidate
		}
	}

	kept[replaceIndex].OriginalIndex = deepest
}

func b3ReduceCluster(points []LocalManifoldPoint, count1 int, normal Vec3) int {
	targetCount := 1
	if count1 <= targetCount {
		return count1
	}

	pts := make([]Point2D, count1)
	u := Perp(normal)
	v := Cross(normal, u)
	origin := points[0].Point

	for i := 0; i < count1; i++ {
		d := Sub(points[i].Point, origin)
		pts[i].P = Vec2{X: Dot(d, u), Y: Dot(d, v)}
		pts[i].Separation = points[i].Separation
		pts[i].OriginalIndex = i
	}

	var hull []Point2D
	var count2 int
	if MaxManifoldPoints == 4 {
		hull = pts
		if count1 <= b3CullFilterThreshold {
			count2 = b3CullPoints(pts, count1, false)
		} else {
			// Many points. Reduce point count using bounding octagon.
			keptCount := b3DropInteriorPoints(pts, count1, 0.25*LinearSlop())
			count2 = b3CullPoints(pts, keptCount, keptCount > b3CullSweepThreshold)
		}
	} else {
		hull = make([]Point2D, 2*count1)
		hullCount := Hull2D(pts, count1, hull, 0)
		count2 = SimplifyHull2D(hull, hullCount, MaxManifoldPoints)
	}
	b3Assert(count2 <= MaxManifoldPoints, "count2 <= MaxManifoldPoints")

	b3KeepDeepestPoint(hull, count2, points, count1, origin, u, v)

	var finalPoints [MaxManifoldPoints]LocalManifoldPoint
	for i := 0; i < count2; i++ {
		index := hull[i].OriginalIndex
		b3Assert(0 <= index && index < count1, "0 <= index < count1")
		finalPoints[i] = points[index]
	}

	copy(points[:count2], finalPoints[:count2])
	return count2
}

// Cross product of triangle edge with neighbor triangle normal. A vector pointing away from the edge
// in the neighbor triangle plane towards its center.
// tangent = cross(e, n)
func b3GetNeighborTangent(shape *b3MeshColliderA, triangleIndex int, vertices []Vec3, meshToLocal Matrix3, edgeIndex int, tangent *Vec3) bool {
	var neighborNormal Vec3

	haveNeighbor := b3GetColliderNeighborNormal(shape, triangleIndex, edgeIndex, &neighborNormal)
	if !haveNeighbor {
		// Cliff edge axis along negative triangle normal.
		*tangent = Neg(b3MakeNormalFromPoints(vertices[0], vertices[1], vertices[2]))
		return false
	}

	neighborNormal = MulMV(meshToLocal, neighborNormal)
	edge := Normalize(Sub(vertices[(edgeIndex+1)%3], vertices[edgeIndex]))
	*tangent = Cross(edge, neighborNormal)
	return true
}

// Is the normal in the vertex Voronoi region?
func b3IsInVertexRegion(vertices []Vec3, vertexIndex int, normal Vec3) bool {
	vertex := vertices[vertexIndex]
	nextIdx := 0
	if vertexIndex < 2 {
		nextIdx = vertexIndex + 1
	}
	prevIdx := 2
	if vertexIndex > 0 {
		prevIdx = vertexIndex - 1
	}
	next := vertices[nextIdx]
	previous := vertices[prevIdx]
	e1 := Sub(next, vertex)
	e2 := Sub(previous, vertex)
	return Dot(normal, e1) <= 0.0 && Dot(normal, e2) <= 0.0
}

// b3IsInVertexCone is used to avoid ghost collisions at vertices.
func b3IsInVertexCone(shape *b3MeshColliderA, triangleIndex, vertexIndex int, meshToLocal Matrix3, normal Vec3) bool {
	meshNormal := MulMV(Transpose(meshToLocal), normal)
	tolerance := b3NeighborTolerance

	if shape.shapeType == MeshShape {
		return b3IsInMeshVertexRing(&shape.mesh, triangleIndex, vertexIndex, meshNormal, tolerance)
	}

	b3Assert(shape.shapeType == HeightShape, "shape.shapeType == HeightShape")
	toleranceSquared := tolerance * tolerance

	triangle := b3GetHeightFieldTriangle(shape.heightField, triangleIndex)
	indices := [3]int{triangle.I1, triangle.I2, triangle.I3}
	vertex := indices[vertexIndex]

	var fanTriangles [6]int
	fanCount := b3GetHeightFieldVertexTriangles(shape.heightField, vertex, &fanTriangles)

	for i := 0; i < fanCount; i++ {
		fanIndex := fanTriangles[i]
		fan := b3GetHeightFieldTriangle(shape.heightField, fanIndex)
		fanIndices := [3]int{fan.I1, fan.I2, fan.I3}
		k := 2
		if fanIndices[0] == vertex {
			k = 0
		} else if fanIndices[1] == vertex {
			k = 1
		}
		b3Assert(fanIndices[k] == vertex, "fanIndices[k] == vertex")

		next := 0
		if k < 2 {
			next = k + 1
		}
		previous := 2
		if k > 0 {
			previous = k - 1
		}
		edges := [2]Vec3{
			Sub(fan.Vertices[next], fan.Vertices[k]),
			Sub(fan.Vertices[previous], fan.Vertices[k]),
		}
		edgeIndices := [2]int{k, previous}

		for j := 0; j < 2; j++ {
			lean := Dot(meshNormal, edges[j])
			if lean > 0.0 && lean*lean > toleranceSquared*LengthSquared(edges[j]) {
				return false
			}

			var neighborNormal Vec3
			if !b3GetColliderNeighborNormal(shape, fanIndex, edgeIndices[j], &neighborNormal) {
				// Cliff at boundary or hole.
				fanNormal := b3MakeNormalFromPoints(fan.Vertices[0], fan.Vertices[1], fan.Vertices[2])
				if Dot(meshNormal, fanNormal) < -tolerance {
					return false
				}
			}
		}
	}

	return true
}

// Check the vertex flags to determine if this normal is admissible.
func b3AdmitsVertexNormal(shape *b3MeshColliderA, triangleIndex int, vertices []Vec3, vertexIndex int, meshToLocal Matrix3, normal Vec3) bool {
	if !b3IsInVertexRegion(vertices, vertexIndex, normal) {
		// Not in the vertex region so this vertex cannot admit the normal.
		return false
	}

	if !b3IsColliderConvexVertex(shape, triangleIndex, vertexIndex) {
		return false
	}

	return b3IsInVertexCone(shape, triangleIndex, vertexIndex, meshToLocal, normal)
}

// Voronoi test of an edge or vertex normal against the neighbor normals.
func b3TestNeighbors(shape *b3MeshColliderA, triangleIndex int, vertices []Vec3, meshToLocal Matrix3, feature TriangleFeature, candidateNormal Vec3, ownerEdge *int) b3NeighborResult {
	*ownerEdge = NullIndex

	edges := [2]int{0, 0}
	edgeCount := 1
	vertexIndex := NullIndex

	switch feature {
	case FeatureEdge1:
		edges[0] = 0
	case FeatureEdge2:
		edges[0] = 1
	case FeatureEdge3:
		edges[0] = 2
	case FeatureVertex1:
		edges[0] = 0
		edges[1] = 2
		edgeCount = 2
		vertexIndex = 0
	case FeatureVertex2:
		edges[0] = 0
		edges[1] = 1
		edgeCount = 2
		vertexIndex = 1
	case FeatureVertex3:
		edges[0] = 1
		edges[1] = 2
		edgeCount = 2
		vertexIndex = 2
	default:
		return b3NeighborAdmit
	}

	triangleNormal := b3MakeNormalFromPoints(vertices[0], vertices[1], vertices[2])
	tolerance := b3NeighborTolerance
	admit := true
	convex := false

	for i := 0; i < edgeCount; i++ {
		// neighborTangent = cross(edgeAxis, neighborTriangleNormal)
		var neighborTangent Vec3
		haveNeighbor := b3GetNeighborTangent(shape, triangleIndex, vertices, meshToLocal, edges[i], &neighborTangent)

		// Does the candidate normal lean into the neighbor's face region?
		admitted := Dot(candidateNormal, neighborTangent) <= tolerance
		if !admitted && haveNeighbor && *ownerEdge == NullIndex {
			*ownerEdge = edges[i]
		}

		admit = admit && admitted

		// Convex if at least one edge is convex.
		convex = convex || Dot(triangleNormal, neighborTangent) < -tolerance
	}

	if admit {
		if vertexIndex == NullIndex || b3IsInVertexCone(shape, triangleIndex, vertexIndex, meshToLocal, candidateNormal) {
			return b3NeighborAdmit
		}

		inVertexRegion := b3IsInVertexRegion(vertices, vertexIndex, candidateNormal)
		if inVertexRegion {
			return b3NeighborSkip
		}
		return b3NeighborSnap
	}

	// Check vertex area first to avoid a saddle tunnel.
	if vertexIndex != NullIndex && b3IsInVertexRegion(vertices, vertexIndex, candidateNormal) &&
		b3IsInVertexCone(shape, triangleIndex, vertexIndex, meshToLocal, candidateNormal) {
		return b3NeighborAdmit
	}

	if convex {
		// Edge is convex. Drop for a cliff with no deep consideration.
		if *ownerEdge == NullIndex {
			return b3NeighborDrop
		}
		return b3NeighborSkip
	}

	return b3NeighborSnap
}

// Classify a clipped hull point relative to the triangle features. ORs into the vertex and edge masks.
// Returns false if the point isn't close to an edge or vertex.
func b3ClassifyHullFacePoint(vertices []Vec3, triangleNormal, point Vec3, pair FeaturePair, vertexMask, edgeMask *int) bool {
	b3Assert(pair.Owner1 != pair.Owner2 || pair.Index1 != pair.Index2, "distinct feature pair entries")

	linearSlop := LinearSlop()

	var edges [3]int
	edgeCount := 0
	if pair.Owner1 == uint8(b3FeatureShapeA) {
		edges[edgeCount] = int(pair.Index1)
		edgeCount++
	}

	if pair.Owner2 == uint8(b3FeatureShapeA) && (edgeCount == 0 || int(pair.Index2) != edges[0]) {
		edges[edgeCount] = int(pair.Index2)
		edgeCount++
	}

	if edgeCount == 0 {
		// Close to an edge?
		for i := 0; i < 3; i++ {
			vertex := vertices[i]
			next := 0
			if i < 2 {
				next = i + 1
			}
			edge := Normalize(Sub(vertices[next], vertex))
			inwardTangent := Cross(triangleNormal, edge)
			if Dot(inwardTangent, Sub(point, vertex)) <= linearSlop {
				edges[edgeCount] = i
				edgeCount++
			}
		}
	}

	if edgeCount == 0 || edgeCount == 3 {
		// Not close to any triangle edge or triangle is very small.
		return false
	}

	if edgeCount == 2 {
		// Close to two edges, mask the shared vertex.
		a := edges[0]
		b := edges[1]
		nextA := 0
		if a < 2 {
			nextA = a + 1
		}
		vertex := a
		if nextA == b {
			vertex = b
		}
		*vertexMask |= 1 << vertex
		return true
	}

	b3Assert(edgeCount == 1, "edgeCount == 1")

	// Close to only one edge. Determine if it should be classified as a vertex or edge point.
	edge := edges[0]
	next := 0
	if edge < 2 {
		next = edge + 1
	}
	if DistanceSquared(point, vertices[edge]) <= linearSlop*linearSlop {
		*vertexMask |= 1 << edge
	} else if DistanceSquared(point, vertices[next]) <= linearSlop*linearSlop {
		*vertexMask |= 1 << next
	} else {
		*edgeMask |= 1 << edge
	}

	return true
}

func b3IsSubset(mask, allowed int) bool {
	return (mask & ^allowed) == 0
}

// Voronoi test of neighbors based on deepest point.
func b3TestHullFaceNeighbors(shape *b3MeshColliderA, triangleIndex int, vertices []Vec3, meshToLocal Matrix3, manifold *LocalManifold, nearFeature *TriangleFeature) b3NeighborResult {
	*nearFeature = FeatureNone
	normal := manifold.Normal
	triangleNormal := b3MakeNormalFromPoints(vertices[0], vertices[1], vertices[2])
	tolerance := b3NeighborTolerance
	cosAngle := Dot(normal, triangleNormal)
	if cosAngle > 0.0 && cosAngle*cosAngle >= 1.0-tolerance*tolerance {
		// Face normal (flipped to point from A to B) is parallel to triangle normal.
		return b3NeighborAdmit
	}

	minSeparation := manifold.Points[0].Separation
	for i := 1; i < manifold.PointCount; i++ {
		minSeparation = MinFloat(minSeparation, manifold.Points[i].Separation)
	}

	// Determine if the overlapped points are on the triangle face or boundary. Classify
	// considering all points within slop of deepest point.
	depthLimit := minSeparation + LinearSlop()
	vertexMask := 0
	edgeMask := 0
	onFace := false
	for i := 0; i < manifold.PointCount; i++ {
		manifoldPoint := &manifold.Points[i]
		if manifoldPoint.Separation > depthLimit {
			continue
		}

		// Clip points were moved onto the hull face, step back along the normal to the triangle.
		point := MulSub(manifoldPoint.Point, manifoldPoint.Separation, normal)
		onBoundary := b3ClassifyHullFacePoint(vertices, triangleNormal, point, manifoldPoint.Pair, &vertexMask, &edgeMask)

		onFace = onFace || !onBoundary
	}

	vertexFeatures := [3]TriangleFeature{FeatureVertex1, FeatureVertex2, FeatureVertex3}
	edgeFeatures := [3]TriangleFeature{FeatureEdge1, FeatureEdge2, FeatureEdge3}

	// If the hull overlaps this triangle then determine if a deepest point is close to a vertex.
	if minSeparation < 0.0 {
		for i := 0; i < 3; i++ {
			if (vertexMask & (1 << i)) == 0 {
				continue
			}

			admit := b3AdmitsVertexNormal(shape, triangleIndex, vertices, i, meshToLocal, normal)
			if admit {
				// This vertex tentatively accepts the normal.
				*nearFeature = vertexFeatures[i]
				return b3NeighborAdmit
			}
		}
	}

	if onFace {
		// A tilted hull face over the triangle interior, the triangle face owns the normal.
		return b3NeighborSnap
	}

	b3Assert(edgeMask != 0 || vertexMask != 0, "edgeMask != 0 || vertexMask != 0")

	feature := FeatureNone
	edges := [2]int{0, 0}
	edgeCount := 0

	// Is the contact point close to only one vertex?
	if edgeMask == 0 && vertexMask != 0 && (vertexMask&(vertexMask-1)) == 0 {
		vertex := 2
		if vertexMask == 1 {
			vertex = 0
		} else if vertexMask == 2 {
			vertex = 1
		}
		feature = vertexFeatures[vertex]
		edges[0] = vertex
		if vertex > 0 {
			edges[1] = vertex - 1
		} else {
			edges[1] = 2
		}
		edgeCount = 2
	} else {
		// Is the contact point close to an edge?
		for i := 0; i < 3; i++ {
			next := 0
			if i < 2 {
				next = i + 1
			}
			edgeBit := 1 << i
			vertexBits := (1 << i) | (1 << next)

			// Is this edge and its vertices a subset? One mask can be zero and always a subset.
			if b3IsSubset(edgeMask, edgeBit) && b3IsSubset(vertexMask, vertexBits) {
				feature = edgeFeatures[i]
				edges[0] = i
				edgeCount = 1
				break
			}
		}
	}

	if feature == FeatureNone {
		return b3NeighborSnap
	}

	for i := 0; i < edgeCount; i++ {
		edgeIndex := edges[i]
		vertex := vertices[edgeIndex]
		next := 0
		if edgeIndex < 2 {
			next = edgeIndex + 1
		}
		edge := Normalize(Sub(vertices[next], vertex))
		inwardTangent := Cross(triangleNormal, edge)

		// An edge or vertex normal cone tilts outward from the triangle and an edge cone is perpendicular to the
		// edge, a hull face normal need be neither.
		if Dot(normal, inwardTangent) > tolerance {
			return b3NeighborSnap
		}

		if edgeCount == 1 && AbsFloat(Dot(normal, edge)) > tolerance {
			return b3NeighborSnap
		}
	}

	*nearFeature = feature

	// Never skip a hull face, its normal can miss the whole vertex cone so every triangle would
	// skip, the face contact is empty when the hull is off this triangle.
	var ownerEdge int
	result := b3TestNeighbors(shape, triangleIndex, vertices, meshToLocal, feature, normal, &ownerEdge)
	if result == b3NeighborSkip || result == b3NeighborDrop {
		return b3NeighborSnap
	}
	return result
}

// Special handling if a boundary collision drops all points. Rare.
func b3CollideBoundaryEdge(manifold *LocalManifold, shapeA *b3MeshColliderA, triangleIndex int, vertices []Vec3, meshToLocal Matrix3, hull *HullData, speculativeDistance float32) {
	linearSlop := LinearSlop()

	input := DistanceInput{
		ProxyA:    ShapeProxy{Points: vertices[:3], Radius: 0.0},
		ProxyB:    ShapeProxy{Points: GetHullPoints(hull)[:hull.VertexCount], Radius: 0.0},
		Transform: TransformIdentity,
		UseRadii:  false,
	}
	var simplexCache SimplexCache
	output := ShapeDistance(&input, &simplexCache, nil)

	if output.Distance < OverlapSlop() || output.Distance > speculativeDistance {
		return
	}

	tolerance := float32(0.01) * linearSlop
	feature := FeatureNone
	onBoundary := false
	vertexFeatures := [3]TriangleFeature{FeatureVertex1, FeatureVertex2, FeatureVertex3}
	edgeFeatures := [3]TriangleFeature{FeatureEdge1, FeatureEdge2, FeatureEdge3}
	for i := 0; i < 3; i++ {
		a := vertices[i]
		next := 0
		if i < 2 {
			next = i + 1
		}
		e := Sub(vertices[next], a)
		t := ClampFloat(Dot(Sub(output.PointA, a), e)/LengthSquared(e), 0.0, 1.0)
		closest := MulAdd(a, t, e)
		if DistanceSquared(closest, output.PointA) >= tolerance*tolerance {
			continue
		}

		var neighborNormal Vec3
		onBoundary = onBoundary || !b3GetColliderNeighborNormal(shapeA, triangleIndex, i, &neighborNormal)

		if DistanceSquared(a, output.PointA) < tolerance*tolerance {
			feature = vertexFeatures[i]
		} else if DistanceSquared(Add(a, e), output.PointA) < tolerance*tolerance {
			feature = vertexFeatures[next]
		} else if feature == FeatureNone {
			feature = edgeFeatures[i]
		}
	}

	if !onBoundary || feature == FeatureNone {
		return
	}

	var ownerEdge int
	if b3TestNeighbors(shapeA, triangleIndex, vertices, meshToLocal, feature, output.Normal, &ownerEdge) != b3NeighborAdmit {
		return
	}

	point := &manifold.Points[0]
	point.Point = Lerp(output.PointA, output.PointB, 0.5)
	point.Separation = output.Distance
	point.Pair = b3MakeFeaturePair(b3FeatureShapeA, int(feature), b3FeatureShapeA, int(feature))
	manifold.Normal = output.Normal
	manifold.PointCount = 1
	manifold.Feature = feature
}

func b3CollideMeshTriangles(shapeA *b3MeshColliderA, shapeB *b3MeshColliderB, transformAtoB Transform, triangleCaches []b3TriangleCache, enableSpeculative, handleGhosts, isFast bool, manifoldCapacity int, counters *b3MeshSATCounters) []b3Cluster {
	triangleCount := len(triangleCaches)
	if triangleCount == 0 {
		return nil
	}

	// Collide with triangles and build manifolds.
	acceptedManifolds := make([]*LocalManifold, 0, triangleCount)

	relativeMatrix := MakeMatrixFromQuat(transformAtoB.Q)
	linearSlop := LinearSlop()

	// Rest offset ("polygon skin") pushes apart shapes after a TOI event and improves mesh collision quality.
	restOffset := MeshRestOffset()

	var hullB *HullData
	if shapeB.shapeType == HullShape {
		hullB = shapeB.hull
	}
	hullSpeculativeDistance := restOffset
	if enableSpeculative {
		hullSpeculativeDistance = SpeculativeDistance()
	}
	hullMargin := Vec3{X: hullSpeculativeDistance, Y: hullSpeculativeDistance, Z: hullSpeculativeDistance}

	survivorIndices := make([]int, 0, triangleCount)
	survivorVertices := make([]Vec3, 3*triangleCount)
	survivorCount := 0

	var meshTriangles []MeshTriangle
	var meshVertices []Vec3
	meshScale := Vec3One
	meshFlipped := false
	unitScale := true
	if shapeA.shapeType == MeshShape {
		meshTriangles = GetMeshTriangles(shapeA.mesh.Data)
		meshVertices = GetMeshVertices(shapeA.mesh.Data)
		meshScale = shapeA.mesh.Scale
		meshFlipped = meshScale.X*meshScale.Y*meshScale.Z < 0.0
		unitScale = meshScale.X == 1.0 && meshScale.Y == 1.0 && meshScale.Z == 1.0
	}

	var cullParams b3MeshCullParams
	cullParams.m = relativeMatrix
	cullParams.p = transformAtoB.P
	cullParams.margin = hullMargin.X
	if hullB != nil {
		cullParams.hullLower = hullB.AABB.LowerBound
		cullParams.hullUpper = hullB.AABB.UpperBound
		cullParams.hasHull = 1
	}

	for baseIndex := 0; baseIndex < triangleCount; baseIndex += 4 {
		laneCount := MinInt(4, triangleCount-baseIndex)

		for lane := 0; lane < 4; lane++ {
			index := baseIndex + MinInt(lane, laneCount-1)
			triangleIndex := triangleCaches[index].triangleIndex

			if meshVertices != nil {
				meshTriangle := meshTriangles[triangleIndex]
				v1 := meshVertices[meshTriangle.Index1]
				var v2, v3 Vec3
				if meshFlipped {
					v2 = meshVertices[meshTriangle.Index3]
					v3 = meshVertices[meshTriangle.Index2]
				} else {
					v2 = meshVertices[meshTriangle.Index2]
					v3 = meshVertices[meshTriangle.Index3]
				}

				if !unitScale {
					v1 = Mul(meshScale, v1)
					v2 = Mul(meshScale, v2)
					v3 = Mul(meshScale, v3)
				}

				cullParams.lanes[0][lane] = v1
				cullParams.lanes[1][lane] = v2
				cullParams.lanes[2][lane] = v3
			} else {
				b3Assert(shapeA.shapeType == HeightShape, "shapeA.shapeType == HeightShape")
				triangle := b3GetHeightFieldTriangle(shapeA.heightField, triangleIndex)
				cullParams.lanes[0][lane] = triangle.Vertices[0]
				cullParams.lanes[1][lane] = triangle.Vertices[1]
				cullParams.lanes[2][lane] = triangle.Vertices[2]
			}
		}

		sepMask := b3MeshTransformCull4(&cullParams)

		keepMask := (uint32(1) << laneCount) - 1
		if hullB != nil {
			cullMask := keepMask & sepMask
			keepMask &^= cullMask

			for cullMask != 0 {
				lane := bits.TrailingZeros32(cullMask)
				cullMask &= cullMask - 1
				triangleCaches[baseIndex+lane].cache.satCache = SATCache{}
			}
		}

		if keepMask == 0 {
			continue
		}

		for keepMask != 0 {
			lane := bits.TrailingZeros32(keepMask)
			keepMask &= keepMask - 1

			base := 3 * survivorCount
			survivorVertices[base+0] = Vec3{X: cullParams.outX[0][lane], Y: cullParams.outY[0][lane], Z: cullParams.outZ[0][lane]}
			survivorVertices[base+1] = Vec3{X: cullParams.outX[1][lane], Y: cullParams.outY[1][lane], Z: cullParams.outZ[1][lane]}
			survivorVertices[base+2] = Vec3{X: cullParams.outX[2][lane], Y: cullParams.outY[2][lane], Z: cullParams.outZ[2][lane]}
			survivorIndices = append(survivorIndices, baseIndex+lane)
			survivorCount++
		}
	}

	if survivorCount == 0 {
		return nil
	}

	// Make room for clip points. Additional capacity for a heavy clip.
	pointBufferCapacity := b3MaxPointsPerTriangle*survivorCount + 2*b3MaxClipPoints
	pointBuffer := make([]LocalManifoldPoint, pointBufferCapacity)
	totalPointCount := 0

	manifoldBuffer := make([]LocalManifold, survivorCount)
	manifoldCount := 0

	survivorManifolds := make([]int, survivorCount)
	for i := 0; i < survivorCount; i++ {
		survivorManifolds[i] = NullIndex
	}

	for survivorIndex := 0; survivorIndex < survivorCount && totalPointCount+3 < pointBufferCapacity; survivorIndex++ {
		index := survivorIndices[survivorIndex]
		triangleIndex := triangleCaches[index].triangleIndex
		vertices := survivorVertices[3*survivorIndex : 3*survivorIndex+3]

		cache := &triangleCaches[index].cache
		pointCapacity := pointBufferCapacity - totalPointCount
		manifold := &manifoldBuffer[manifoldCount]
		manifold.Points = pointBuffer[totalPointCount:]
		manifold.PointCount = 0
		manifold.Feature = FeatureNone

		switch shapeB.shapeType {
		case CapsuleShape:
			CollideTriangleAndCapsule(manifold, pointCapacity, vertices, &shapeB.capsule, &cache.simplexCache)

		case HullShape:
			// Cached edge contact is dangerous at high speed because the hull can rotate around
			// the edge and tunnel through the triangle.
			if isFast && cache.satCache.Type == uint8(EdgePairAxis) {
				cache.satCache = SATCache{}
			}

			CollideTriangleAndHull(manifold, pointCapacity, vertices[0], vertices[1], vertices[2], hullB, &cache.satCache, enableSpeculative)
			if counters != nil {
				counters.satCallCount++
				counters.satCacheHitCount += int(cache.satCache.Hit)
			}

		case SphereShape:
			CollideTriangleAndSphere(manifold, pointCapacity, vertices, &shapeB.sphere)

		default:
			b3Assert(false, "unsupported shapeB type in b3CollideMeshTriangles")
			return nil
		}

		nearFeature := manifold.Feature
		result := b3NeighborAdmit
		ownerEdge := NullIndex
		var meshFlags uint8
		if manifold.Feature == FeatureHullFace {
			meshFlags = uint8(MeshContactHullFace)
		}

		if handleGhosts && manifold.PointCount > 0 && manifold.Feature != FeatureTriangleFace {
			if manifold.Feature == FeatureHullFace {
				result = b3TestHullFaceNeighbors(shapeA, triangleIndex, vertices, relativeMatrix, manifold, &nearFeature)
			} else {
				result = b3TestNeighbors(shapeA, triangleIndex, vertices, relativeMatrix, manifold.Feature, manifold.Normal, &ownerEdge)
			}

			// Check deep overlap before skipping.
			if result == b3NeighborSkip {
				deep := false
				for i := 0; i < manifold.PointCount; i++ {
					if manifold.Points[i].Separation < -2.0*linearSlop {
						deep = true
						break
					}
				}

				if deep {
					meshFlags |= uint8(MeshContactDeep)

					// Handle deep overlap.
					if shapeB.shapeType == SphereShape {
						// No way to snap a deep sphere normal.
						var neighborNormal Vec3
						if ownerEdge != NullIndex && b3GetColliderNeighborNormal(shapeA, triangleIndex, ownerEdge, &neighborNormal) {
							neighborNormal = MulMV(relativeMatrix, neighborNormal)
							neighborSeparation := Dot(neighborNormal, Sub(shapeB.sphere.Center, vertices[ownerEdge]))
							if neighborSeparation < 0.0 {
								// Neighbor would cull, so better keep this one.
								result = b3NeighborAdmit
							}
						}
					} else {
						// In deep overlap the owning neighbor may apply backside culling.
						result = b3NeighborSnap
					}
				}
			}

			if result == b3NeighborSnap {
				meshFlags |= uint8(MeshContactSnapped)
			}

			rawSeparation := fltMax
			for i := 0; i < manifold.PointCount; i++ {
				rawSeparation = MinFloat(rawSeparation, manifold.Points[i].Separation)
			}

			if result == b3NeighborSkip || result == b3NeighborSnap || result == b3NeighborDrop {
				// Skip leaves the normal to the neighbor. A sphere off the face cannot snap.
				manifold.PointCount = 0
			}

			if result == b3NeighborSnap && shapeB.shapeType == CapsuleShape {
				// Snap clips the segment to the triangle for a face contact. May clip all points.
				plane := b3MakePlaneFromPoints(vertices[0], vertices[1], vertices[2])
				b3BuildTriangleAndCapsuleFaceContact(manifold, vertices, plane, &shapeB.capsule)
			} else if result == b3NeighborSnap && shapeB.shapeType == HullShape {
				b3BuildTriangleAndHullFaceContact(manifold, pointCapacity, vertices, hullB, &cache.satCache, enableSpeculative)
				if rawSeparation > 0.0 {
					b3CollideBoundaryEdge(manifold, shapeA, triangleIndex, vertices, relativeMatrix, hullB, hullSpeculativeDistance)
				}
			}
		}

		manifoldPointCount := manifold.PointCount

		if manifoldPointCount > 0 {
			b3Assert(manifold.Feature != FeatureNone, "manifold.Feature != FeatureNone")

			pointFeature := manifold.Feature
			if pointFeature == FeatureHullFace && nearFeature != FeatureHullFace && nearFeature != FeatureNone {
				pointFeature = nearFeature
			} else if pointFeature == FeatureHullFace && nearFeature == FeatureNone && result == b3NeighborAdmit {
				pointFeature = FeatureTriangleFace
			}

			for i := 0; i < manifoldPointCount; i++ {
				manifold.Points[i].TriangleFeature = uint8(pointFeature)
				manifold.Points[i].MeshFlags = meshFlags
			}

			manifold.TriangleIndex = triangleIndex
			manifold.TriangleNormal = b3MakeNormalFromPoints(vertices[0], vertices[1], vertices[2])

			survivorManifolds[survivorIndex] = manifoldCount
			manifoldCount++
			totalPointCount += manifoldPointCount
		}
	}

	if hullB != nil && handleGhosts {
		// Cull triangles fully below the hull face when it rests on a triangle and has a tilted manifold normal.
		// This helps when a box slides across a chamfered channel.
		tolerance := b3NeighborTolerance
		cosSquaredTolerance := float32(1.0) - tolerance*tolerance
		var resting *LocalManifold
		for i := 0; i < manifoldCount && resting == nil; i++ {
			manifold := &manifoldBuffer[i]
			cosAngle := Dot(manifold.Normal, manifold.TriangleNormal)
			if manifold.PointCount > 0 && manifold.Feature == FeatureHullFace && cosAngle > 0.0 && cosAngle*cosAngle >= cosSquaredTolerance {
				resting = manifold
			}
		}

		if resting != nil {
			normal := resting.TriangleNormal
			hullPoints := GetHullPoints(hullB)
			hullBottom := fltMax
			for i := 0; i < int(hullB.VertexCount); i++ {
				hullBottom = MinFloat(hullBottom, Dot(normal, hullPoints[i]))
			}

			restingSeparation := fltMax
			for i := 0; i < resting.PointCount; i++ {
				restingSeparation = MinFloat(restingSeparation, resting.Points[i].Separation)
			}

			// Padding.
			hullBottom = MinFloat(hullBottom, hullBottom-restingSeparation+float32(0.25*linearSlop))

			for i := 0; i < survivorCount; i++ {
				if survivorManifolds[i] == NullIndex {
					continue
				}

				manifold := &manifoldBuffer[survivorManifolds[i]]
				vertices := survivorVertices[3*i : 3*i+3]
				cosAngle := Dot(manifold.Normal, normal)
				height := MaxFloat(Dot(normal, vertices[0]), MaxFloat(Dot(normal, vertices[1]), Dot(normal, vertices[2])))
				if (cosAngle <= 0.0 || cosAngle*cosAngle < cosSquaredTolerance) && height < hullBottom {
					manifold.PointCount = 0
				}
			}
		}
	}

	for manifoldIndex := 0; manifoldIndex < manifoldCount; manifoldIndex++ {
		manifold := &manifoldBuffer[manifoldIndex]
		if manifold.PointCount > 0 {
			acceptedManifolds = append(acceptedManifolds, manifold)
		}
	}

	acceptedManifoldCount := len(acceptedManifolds)
	b3Assert(acceptedManifoldCount <= triangleCount, "acceptedManifoldCount <= triangleCount")

	if acceptedManifoldCount == 0 {
		return nil
	}

	clusters := make([]b3Cluster, acceptedManifoldCount)
	clusterMemberships := make([]int, acceptedManifoldCount)

	// Cluster tolerance is tighter than the warm starting manifold matching tolerance.
	const clusterThreshold = float32(0.996)
	clusterCount := 0
	clusterPointCount := 0
	for i := 0; i < acceptedManifoldCount; i++ {
		clusterMemberships[i] = NullIndex

		manifold := acceptedManifolds[i]
		clusterPointCount += manifold.PointCount

		// Cluster based on the triangle normal and contact normal.
		allowClustering := true
		manifoldNormal := manifold.Normal
		triangleNormal := manifold.TriangleNormal
		clusterIndex := NullIndex
		for j := 0; j < clusterCount && allowClustering; j++ {
			cosManifoldAngle := Dot(clusters[j].manifoldNormal, manifoldNormal)
			cosTriangleAngle := Dot(clusters[j].triangleNormal, triangleNormal)
			if cosManifoldAngle <= clusterThreshold || cosTriangleAngle <= clusterThreshold {
				continue
			}

			// Found a cluster.
			clusterIndex = j
			break
		}

		if clusterIndex != NullIndex {
			clusterMemberships[i] = clusterIndex
			clusters[clusterIndex].pointCapacity += manifold.PointCount
		} else {
			clusters[clusterCount].manifoldNormal = manifoldNormal
			clusters[clusterCount].triangleNormal = triangleNormal
			clusters[clusterCount].pointCapacity = manifold.PointCount
			clusterMemberships[i] = clusterCount
			clusterCount++
		}
	}

	if clusterPointCount == 0 {
		return nil
	}

	if clusterCount > manifoldCapacity {
		clusterSeparations := make([]float32, clusterCount)
		clusterRemap := make([]int, clusterCount)
		for i := 0; i < clusterCount; i++ {
			clusterSeparations[i] = fltMax
			clusterRemap[i] = NullIndex
		}

		// Compute cluster separations.
		for i := 0; i < acceptedManifoldCount; i++ {
			manifold := acceptedManifolds[i]
			clusterIndex := clusterMemberships[i]
			for j := 0; j < manifold.PointCount; j++ {
				clusterSeparations[clusterIndex] = MinFloat(clusterSeparations[clusterIndex], manifold.Points[j].Separation)
			}
		}

		keptCount := 0

		// If there are 8 or more manifolds then find the best per octant region.
		if manifoldCapacity >= 8 {
			octantClusters := [8]int{
				NullIndex, NullIndex, NullIndex, NullIndex,
				NullIndex, NullIndex, NullIndex, NullIndex,
			}
			for i := 0; i < clusterCount; i++ {
				normal := InvRotateVector(transformAtoB.Q, clusters[i].manifoldNormal)
				octant := 0
				if normal.X > 0.0 {
					octant |= 1
				}
				if normal.Y > 0.0 {
					octant |= 2
				}
				if normal.Z > 0.0 {
					octant |= 4
				}
				best := octantClusters[octant]
				if best == NullIndex || clusterSeparations[i] < clusterSeparations[best] {
					octantClusters[octant] = i
				}
			}

			for i := 0; i < 8; i++ {
				if octantClusters[i] != NullIndex {
					// This cluster wins the octant.
					clusterRemap[octantClusters[i]] = 0
					keptCount++
				}
			}
		}

		// If the octant culling left some capacity then find the deepest remaining clusters.
		for keptCount < manifoldCapacity {
			best := NullIndex
			for i := 0; i < clusterCount; i++ {
				if clusterRemap[i] != NullIndex {
					continue
				}

				if best == NullIndex || clusterSeparations[i] < clusterSeparations[best] {
					best = i
				}
			}

			b3Assert(best != NullIndex, "best != NullIndex")

			// This cluster wins the separation test.
			clusterRemap[best] = 0
			keptCount++
		}

		// Remap the winning clusters.
		keptCount = 0
		for i := 0; i < clusterCount; i++ {
			if clusterRemap[i] != NullIndex {
				clusters[keptCount] = clusters[i]
				clusterRemap[i] = keptCount
				keptCount++
			}
		}

		for i := 0; i < acceptedManifoldCount; i++ {
			clusterMemberships[i] = clusterRemap[clusterMemberships[i]]
		}

		clusterCount = keptCount
	}

	clusters = clusters[:clusterCount]

	// Setup clusters.
	clusterPoints := make([]LocalManifoldPoint, clusterPointCount)
	pointOffset := 0

	for i := 0; i < clusterCount; i++ {
		cluster := &clusters[i]
		cluster.points = clusterPoints[pointOffset : pointOffset+cluster.pointCapacity]
		cluster.pointCount = 0
		pointOffset += cluster.pointCapacity
	}

	// Populate clusters.
	for i := 0; i < acceptedManifoldCount; i++ {
		clusterIndex := clusterMemberships[i]
		if clusterIndex == NullIndex {
			continue
		}

		b3Assert(0 <= clusterIndex && clusterIndex < clusterCount, "clusterIndex in range")

		am := acceptedManifolds[i]
		cm := &clusters[clusterIndex]
		for j := 0; j < am.PointCount; j++ {
			b3Assert(cm.pointCount < cm.pointCapacity, "cm.pointCount < cm.pointCapacity")
			ap := &am.Points[j]
			cp := &cm.points[cm.pointCount]

			cp.TriangleIndex = am.TriangleIndex
			cp.Point = ap.Point
			cp.Separation = ap.Separation
			cp.Pair = ap.Pair
			cp.TriangleFeature = ap.TriangleFeature
			cp.MeshFlags = ap.MeshFlags
			cm.pointCount++
		}
	}

	// Simplify clusters.
	for i := 0; i < clusterCount; i++ {
		cm := &clusters[i]
		b3Assert(cm.pointCount == cm.pointCapacity, "cm.pointCount == cm.pointCapacity")
		reducedCount := b3ReduceCluster(cm.points, cm.pointCount, cm.triangleNormal)
		cm.pointCount = reducedCount
	}

	return clusters
}

// Mesh collision testing interface.
func b3CollideMeshAndShape(manifolds []Manifold, capacity int, mesh *Mesh, shapeB *b3MeshColliderB, localBounds AABB, transformBtoA Transform, enableSpeculative, handleGhosts bool) int {
	if capacity > len(manifolds) {
		capacity = len(manifolds)
	}
	if capacity <= 0 {
		return 0
	}

	meshShape := b3MeshColliderA{
		shapeType: MeshShape,
		mesh:      *mesh,
	}

	margin := SpeculativeDistance()
	extension := Vec3{X: margin, Y: margin, Z: margin}
	shapeBounds := AABBTransform(transformBtoA, localBounds)
	queryBounds := AABB{
		LowerBound: Sub(shapeBounds.LowerBound, extension),
		UpperBound: Add(shapeBounds.UpperBound, extension),
	}

	queryContext := b3TriangleQueryContext{
		indices: make([]int, 0, b3InitialTriangleCapacity),
	}

	QueryMesh(mesh, queryBounds, b3CollectTriangleIndicesCallback, &queryContext)

	triangleCount := len(queryContext.indices)
	triangleCaches := make([]b3TriangleCache, triangleCount)
	for i := 0; i < triangleCount; i++ {
		triangleCaches[i] = b3TriangleCache{triangleIndex: queryContext.indices[i]}
	}

	transformAtoB := InvertTransform(transformBtoA)

	manifoldCapacity := MinInt(capacity, MaxManifolds)
	clusters := b3CollideMeshTriangles(&meshShape, shapeB, transformAtoB, triangleCaches, enableSpeculative, handleGhosts, false, manifoldCapacity, nil)

	count := MinInt(len(clusters), capacity)
	matrixB := MakeMatrixFromQuat(transformBtoA.Q)
	restOffset := MeshRestOffset()

	for i := 0; i < count; i++ {
		cluster := &clusters[i]
		manifold := &manifolds[i]
		*manifold = Manifold{}
		manifold.Normal = MulMV(matrixB, cluster.manifoldNormal)
		manifold.PointCount = cluster.pointCount

		for j := 0; j < cluster.pointCount; j++ {
			source := &cluster.points[j]
			target := &manifold.Points[j]
			target.AnchorB = MulMV(matrixB, source.Point)
			target.AnchorA = Add(target.AnchorB, transformBtoA.P)
			target.Separation = source.Separation - restOffset
			target.FeatureId = b3MakeFeatureId(source.Pair)
			target.TriangleIndex = source.TriangleIndex
			target.TriangleFeature = source.TriangleFeature
			target.MeshFlags = source.MeshFlags
		}
	}

	return count
}

// CollideMeshAndHull computes contact manifolds between a mesh and a convex hull.
func CollideMeshAndHull(manifolds []Manifold, capacity int, mesh *Mesh, hull *HullData, transformBtoA Transform, enableSpeculative, handleGhosts bool) int {
	hullShape := b3MeshColliderB{
		shapeType: HullShape,
		hull:      hull,
	}

	return b3CollideMeshAndShape(manifolds, capacity, mesh, &hullShape, hull.AABB, transformBtoA, enableSpeculative, handleGhosts)
}

// CollideMeshAndSphere computes contact manifolds between a mesh and a sphere.
func CollideMeshAndSphere(manifolds []Manifold, capacity int, mesh *Mesh, sphere *Sphere, transformBtoA Transform, enableSpeculative, handleGhosts bool) int {
	sphereShape := b3MeshColliderB{
		shapeType: SphereShape,
		sphere:    *sphere,
	}

	extent := Vec3{X: sphere.Radius, Y: sphere.Radius, Z: sphere.Radius}
	bounds := AABB{
		LowerBound: Sub(sphere.Center, extent),
		UpperBound: Add(sphere.Center, extent),
	}
	return b3CollideMeshAndShape(manifolds, capacity, mesh, &sphereShape, bounds, transformBtoA, enableSpeculative, handleGhosts)
}
