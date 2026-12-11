// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"math"
	"sync/atomic"
)

// cosine of hull normal versus edge axis tolerance.
const b3CrossingTolerance = float32(0.1)

type b3TriangleData struct {
	v1, v2, v3 Vec3
	e1, e2, e3 Vec3
	plane      Plane
}

// Indexed by the 3-bit vertex mask.
var sTriangleFeatures = [8]TriangleFeature{
	FeatureNone,         // 000 (unreachable)
	FeatureVertex1,      // 001
	FeatureVertex2,      // 010
	FeatureEdge1,        // 011 v1,v2
	FeatureVertex3,      // 100
	FeatureEdge3,        // 101 v1,v3
	FeatureEdge2,        // 110 v2,v3
	FeatureTriangleFace, // 111
}

func b3GetTriangleFeature(cache *SimplexCache) TriangleFeature {
	count := int(cache.Count)
	b3Assert(0 < count && count < 4, "0 < count && count < 4")

	mask := 0
	for i := 0; i < count; i++ {
		b3Assert(cache.IndexA[i] < 3, "cache.IndexA[i] < 3")
		mask |= 1 << cache.IndexA[i]
	}

	return sTriangleFeatures[mask]
}

// CollideTriangleAndSphere collides a triangle and sphere. Normal points from triangle to sphere.
func CollideTriangleAndSphere(manifold *LocalManifold, capacity int, triangleA []Vec3, sphereB *Sphere) {
	manifold.PointCount = 0

	if capacity == 0 {
		return
	}

	center := sphereB.Center
	v1, v2, v3 := triangleA[0], triangleA[1], triangleA[2]
	plane := b3MakePlaneFromPoints(v1, v2, v3)

	offset := b3PlaneSeparation(plane, center)
	if offset < 0.0 {
		// Cull back side collision
		return
	}

	radius := sphereB.Radius

	// Closest point on triangle to sphere center
	closest := b3ClosestPointOnTriangle(v1, v2, v3, center)

	// Test separating axis
	squaredDistance := DistanceSquared(closest.Point, center)
	speculativeDistance := SpeculativeDistance()
	maxDistance := radius + speculativeDistance
	if squaredDistance > maxDistance*maxDistance {
		return
	}

	distance := b3Sqrtf(squaredDistance)

	// Normal points from triangle to sphere
	var normal Vec3
	if distance*distance > 1000.0*fltMin {
		normal = MulSV(1.0/distance, Sub(center, closest.Point))
	} else {
		normal = Normalize(Cross(Sub(v2, v1), Sub(v3, v1)))
	}

	// contact point mid-way: p = 0.5 * (c + q) - 0.5 * r * n
	contactPoint := MulSV(0.5, Add(Sub(center, MulSV(radius, normal)), closest.Point))

	manifold.Normal = normal
	manifold.PointCount = 1
	manifold.Feature = closest.Feature

	mp := &manifold.Points[0]
	mp.Point = contactPoint
	mp.Separation = distance - radius
	mp.Pair = b3FeaturePairSingle
}

func b3ClipSegmentToTriangleFace(segment *[2]b3ClipVertex, points []Vec3, plane Plane) bool {
	vertex1 := points[2]
	for i := 0; i < 3; i++ {
		vertex2 := points[i]
		tangent := Normalize(Sub(vertex2, vertex1))
		binormal := Cross(tangent, plane.Normal)

		clipPlane := b3MakePlaneFromNormalAndPoint(binormal, vertex1)

		vertexCount := 0
		p1 := segment[0]
		p2 := segment[1]

		distance1 := b3PlaneSeparation(clipPlane, p1.position)
		distance2 := b3PlaneSeparation(clipPlane, p2.position)

		if distance1 <= 0.0 {
			segment[vertexCount] = p1
			vertexCount++
		}
		if distance2 <= 0.0 {
			segment[vertexCount] = p2
			vertexCount++
		}

		if (distance1 > 0.0) != (distance2 > 0.0) {
			t := distance1 / (distance1 - distance2)
			segment[vertexCount].position = Lerp(p1.position, p2.position, t)
			if distance1 > 0.0 {
				segment[vertexCount].pair = p1.pair
			} else {
				segment[vertexCount].pair = p2.pair
			}
			vertexCount++
		}

		if vertexCount != 2 {
			return false
		}

		vertex1 = vertex2
	}

	return true
}

func b3QueryTriangleFaceAndCapsule(plane Plane, capsule *Capsule) b3SeparatingAxis {
	separation1 := b3PlaneSeparation(plane, capsule.Center1)
	separation2 := b3PlaneSeparation(plane, capsule.Center2)

	if separation1 < separation2 {
		return b3SeparatingAxis{
			normal:     plane.Normal,
			separation: separation1,
			indexA:     0,
			indexB:     0,
		}
	}

	return b3SeparatingAxis{
		normal:     plane.Normal,
		separation: separation2,
		indexA:     0,
		indexB:     1,
	}
}

func b3QueryTriangleAndCapsuleEdges(vertices []Vec3, plane Plane, capsule *Capsule) b3SeparatingAxis {
	p1 := capsule.Center1
	p2 := capsule.Center2
	capsuleEdge := Sub(p2, p1)

	maxNormal := Vec3Zero
	maxSeparation := -fltMax
	maxIndex1 := NullIndex
	maxIndex2 := NullIndex
	const squaredTolerance = float32(0.005 * 0.005)

	edgeIndex := 2
	a := Dot(capsuleEdge, plane.Normal)
	v1 := vertices[2]
	for index := 0; index < 3; index++ {
		v2 := vertices[index]
		triangleEdge := Sub(v2, v1)
		sideNormal := Normalize(Cross(triangleEdge, plane.Normal))

		b := Dot(capsuleEdge, sideNormal)

		if float32(a*a)+float32(b*b) < squaredTolerance*LengthSquared(capsuleEdge) {
			v1 = v2
			edgeIndex = index
			continue
		}

		var axis Vec3
		if a*b <= 0.0 {
			t := b / (b - a)
			axis = Lerp(sideNormal, plane.Normal, t)
		} else {
			t := b / (a + b)
			axis = Lerp(sideNormal, Neg(plane.Normal), t)
		}

		b3Validate(LengthSquared(axis) > 1000.0*fltMin, "LengthSquared(axis) > 1000 * fltMin")
		axis = Normalize(axis)
		separation := Dot(axis, Sub(p1, v1))

		if separation > maxSeparation {
			maxNormal = axis
			maxSeparation = separation
			maxIndex1 = edgeIndex
			maxIndex2 = 0
		}

		v1 = v2
		edgeIndex = index
	}

	return b3SeparatingAxis{
		normal:     maxNormal,
		separation: maxSeparation,
		indexA:     maxIndex1,
		indexB:     maxIndex2,
	}
}

func b3BuildTriangleAndCapsuleFaceContact(manifold *LocalManifold, triangle []Vec3, plane Plane, capsule *Capsule) {
	b3Assert(manifold.PointCount == 0, "manifold.PointCount == 0")

	var segment [2]b3ClipVertex
	segment[0].position = capsule.Center1
	segment[0].separation = 0.0
	segment[0].pair = b3MakeFeaturePair(b3FeatureShapeA, 0, b3FeatureShapeA, 0)
	segment[1].position = capsule.Center2
	segment[1].separation = 0.0
	segment[1].pair = b3MakeFeaturePair(b3FeatureShapeA, 1, b3FeatureShapeA, 1)

	havePoints := b3ClipSegmentToTriangleFace(&segment, triangle, plane)
	if !havePoints {
		return
	}

	radius := capsule.Radius
	distance1 := b3PlaneSeparation(plane, segment[0].position)
	distance2 := b3PlaneSeparation(plane, segment[1].position)

	speculativeDistance := SpeculativeDistance()
	if distance1 > speculativeDistance+radius && distance2 > speculativeDistance+radius {
		return
	}

	point1 := MulSub(segment[0].position, 0.5*(distance1+capsule.Radius), plane.Normal)
	point2 := MulSub(segment[1].position, 0.5*(distance2+capsule.Radius), plane.Normal)

	manifold.Normal = plane.Normal
	manifold.Feature = FeatureTriangleFace
	manifold.PointCount = 2

	pt := &manifold.Points[0]
	pt.Point = point1
	pt.Separation = distance1 - capsule.Radius
	pt.Pair = segment[0].pair

	pt = &manifold.Points[1]
	pt.Point = point2
	pt.Separation = distance2 - capsule.Radius
	pt.Pair = segment[1].pair
}

func b3BuildTriangleAndCapsuleEdgeContact(manifold *LocalManifold, triangle []Vec3, plane Plane, capsule *Capsule, query b3SeparatingAxis) {
	b3Assert(0 <= query.indexA && query.indexA < 3, "0 <= query.indexA < 3")

	p1 := capsule.Center1
	p2 := capsule.Center2
	capsuleEdge := Sub(p2, p1)

	v1 := triangle[query.indexA]
	v2 := triangle[(query.indexA+1)%3]
	triangleEdge := Sub(v2, v1)

	sideNormal := Normalize(Cross(triangleEdge, plane.Normal))

	a := Dot(capsuleEdge, plane.Normal)
	b := Dot(capsuleEdge, sideNormal)

	const squaredTolerance = float32(0.005 * 0.005)
	if float32(a*a)+float32(b*b) < squaredTolerance*LengthSquared(capsuleEdge) {
		return
	}

	normal := query.normal
	result := LineDistance(v1, triangleEdge, p1, capsuleEdge)

	if result.Fraction1 < 0.0 || 1.0 < result.Fraction1 || result.Fraction2 < 0.0 || 1.0 < result.Fraction2 {
		return
	}

	point := Lerp(result.Point1, MulSub(result.Point2, capsule.Radius, normal), 0.5)
	separation := Dot(normal, Sub(p1, v1))

	manifold.Normal = normal
	manifold.PointCount = 1

	edgesFeatures := [3]TriangleFeature{FeatureEdge1, FeatureEdge2, FeatureEdge3}
	manifold.Feature = edgesFeatures[query.indexA]

	pt := &manifold.Points[0]
	pt.Point = point
	pt.Separation = separation - capsule.Radius
	pt.Pair = b3MakeFeaturePair(b3FeatureShapeA, query.indexA, b3FeatureShapeB, query.indexB)
}

// CollideTriangleAndCapsule collides a triangle and capsule. Normal points from triangle to capsule.
func CollideTriangleAndCapsule(manifold *LocalManifold, capacity int, triangleA []Vec3, capsuleB *Capsule, cache *SimplexCache) {
	manifold.PointCount = 0

	if capacity < 2 {
		return
	}

	v1, v2, v3 := triangleA[0], triangleA[1], triangleA[2]
	plane := b3MakePlaneFromPoints(v1, v2, v3)
	capsuleCenter := Lerp(capsuleB.Center1, capsuleB.Center2, 0.5)

	offset := b3PlaneSeparation(plane, capsuleCenter)
	if offset < 0.0 {
		// Cull back side collision
		return
	}

	capsulePts := [2]Vec3{capsuleB.Center1, capsuleB.Center2}
	distanceInput := DistanceInput{
		ProxyA:    ShapeProxy{Points: triangleA[:3], Radius: 0.0},
		ProxyB:    ShapeProxy{Points: capsulePts[:], Radius: 0.0},
		Transform: TransformIdentity,
		UseRadii:  false,
	}

	distanceOutput := ShapeDistance(&distanceInput, cache, nil)
	speculativeDistance := SpeculativeDistance()
	radius := capsuleB.Radius
	if distanceOutput.Distance > radius+speculativeDistance {
		// Shapes are separated, persist the cache
		return
	}

	if distanceOutput.Distance > 100.0*fltEps {
		// Shallow penetration
		delta := Normalize(Sub(distanceOutput.PointB, distanceOutput.PointA))

		const kTolerance = float32(0.2)
		cosAngle := AbsFloat(Dot(plane.Normal, delta))
		if cosAngle > kTolerance {
			var segment [2]b3ClipVertex
			segment[0].position = capsuleB.Center1
			segment[0].separation = 0.0
			segment[0].pair = b3MakeFeaturePair(b3FeatureShapeA, 0, b3FeatureShapeA, 0)
			segment[1].position = capsuleB.Center2
			segment[1].separation = 0.0
			segment[1].pair = b3MakeFeaturePair(b3FeatureShapeA, 1, b3FeatureShapeA, 1)

			havePoints := b3ClipSegmentToTriangleFace(&segment, triangleA, plane)
			if havePoints {
				distance1 := b3PlaneSeparation(plane, segment[0].position)
				distance2 := b3PlaneSeparation(plane, segment[1].position)

				normal := plane.Normal
				point1 := MulSub(segment[0].position, 0.5*(radius+distance1), normal)
				point2 := MulSub(segment[1].position, 0.5*(radius+distance2), normal)

				manifold.Normal = normal
				manifold.Feature = FeatureTriangleFace
				manifold.PointCount = 2

				mp := &manifold.Points[0]
				mp.Point = point1
				mp.Separation = distance1 - radius
				mp.Pair = segment[0].pair

				mp = &manifold.Points[1]
				mp.Point = point2
				mp.Separation = distance2 - radius
				mp.Pair = segment[1].pair

				return
			}
		}

		// Create contact from closest points.
		point := Lerp(distanceOutput.PointA, MulSub(distanceOutput.PointB, radius, delta), 0.5)

		manifold.Normal = delta
		manifold.PointCount = 1
		manifold.Feature = b3GetTriangleFeature(cache)

		mp := &manifold.Points[0]
		mp.Point = point
		mp.Separation = distanceOutput.Distance - radius
		mp.Pair = b3FeaturePairSingle

		return
	}

	// Deep penetration
	faceQuery := b3QueryTriangleFaceAndCapsule(plane, capsuleB)
	if faceQuery.separation > radius {
		return
	}

	edgeQuery := b3QueryTriangleAndCapsuleEdges(triangleA, plane, capsuleB)
	if edgeQuery.separation > radius {
		return
	}

	faceSeparation := faceQuery.separation - radius
	b3BuildTriangleAndCapsuleFaceContact(manifold, triangleA, plane, capsuleB)
	b3Validate(manifold.PointCount == 0 || manifold.PointCount == 2, "pointCount == 0 || pointCount == 2")
	if manifold.PointCount == 2 {
		faceSeparation = MinFloat(manifold.Points[0].Separation, manifold.Points[1].Separation)
	}

	if edgeQuery.indexA == NullIndex {
		return
	}

	linearSlop := LinearSlop()
	edgeSeparation := edgeQuery.separation - radius
	if manifold.PointCount == 0 || edgeSeparation > faceSeparation+linearSlop {
		b3BuildTriangleAndCapsuleEdgeContact(manifold, triangleA, plane, capsuleB, edgeQuery)
	}
}

func b3GetTriangleSupport(points *[3]Vec3, direction Vec3) int {
	index := 0
	distance := Dot(points[0], direction)

	d := Dot(points[1], direction)
	if d > distance {
		distance = d
		index = 1
	}

	d = Dot(points[2], direction)
	if d > distance {
		return 2
	}

	return index
}

func b3QueryTriangleFace(triangle *b3TriangleData, hull *HullData) b3SeparatingAxis {
	hullPoints := GetHullPoints(hull)
	plane := triangle.plane
	normal := Neg(plane.Normal)
	vertexIndex := b3FindHullSupportVertex(hull, normal)
	support := hullPoints[vertexIndex]
	separation := b3PlaneSeparation(plane, support)

	return b3SeparatingAxis{
		normal:     plane.Normal,
		separation: separation,
		indexA:     0,
		indexB:     vertexIndex,
		axisType:   FaceAxisA,
	}
}

func b3QueryHullFace(triangle *b3TriangleData, hull *HullData) b3SeparatingAxis {
	hullPlanes := GetHullPlanes(hull)
	faceCount := int(hull.FaceCount)

	trianglePoints := [3]Vec3{triangle.v1, triangle.v2, triangle.v3}

	maxNormal := Vec3Zero
	maxFaceSeparation := float32(math.Inf(-1))
	maxFaceIndex := NullIndex
	maxVertexIndex := NullIndex

	for faceIndex := 0; faceIndex < faceCount; faceIndex++ {
		plane := hullPlanes[faceIndex]

		vertexIndex := b3GetTriangleSupport(&trianglePoints, Neg(plane.Normal))
		support := trianglePoints[vertexIndex]
		separation := b3PlaneSeparation(plane, support)
		if separation > maxFaceSeparation {
			maxNormal = plane.Normal
			maxFaceSeparation = separation
			maxFaceIndex = faceIndex
			maxVertexIndex = vertexIndex
		}
	}

	// Normal points from triangle to hull
	return b3SeparatingAxis{
		normal:     Neg(maxNormal),
		separation: maxFaceSeparation,
		indexA:     maxVertexIndex,
		indexB:     maxFaceIndex,
		axisType:   FaceAxisB,
	}
}

func b3QueryTriangleAndHullEdges(triangle *b3TriangleData, hull *HullData) b3SeparatingAxis {
	result := b3SeparatingAxis{
		normal:     Vec3Zero,
		separation: float32(math.Inf(-1)),
		indexA:     NullIndex,
		indexB:     NullIndex,
		axisType:   EdgePairAxis,
	}

	trianglePoints := [3]Vec3{triangle.v1, triangle.v2, triangle.v3}
	triangleEdges := [3]Vec3{triangle.e1, triangle.e2, triangle.e3}
	triNormal := triangle.plane.Normal

	hullEdges := GetHullEdges(hull)
	hullPoints := GetHullPoints(hull)
	hullPlanes := GetHullPlanes(hull)
	edgeCount := int(hull.EdgeCount)
	const squaredTolerance = float32(0.005 * 0.005)

	for i := 0; i < edgeCount; i += 2 {
		edge := &hullEdges[i]
		twin := &hullEdges[i+1]
		b3Assert(int(edge.Twin) == i+1 && int(twin.Twin) == i, "edge twin pair")

		hullPoint := hullPoints[edge.Origin]
		hullEdge := Sub(hullPoints[twin.Origin], hullPoint)

		hullNormal1 := hullPlanes[edge.Face].Normal
		hullNormal2 := hullPlanes[twin.Face].Normal

		for j := 0; j < 3; j++ {
			triEdge := triangleEdges[j]

			cab := Dot(hullNormal1, triEdge)
			dab := Dot(hullNormal2, triEdge)
			bcd := Dot(triNormal, hullEdge)
			if cab*dab >= 0.0 || cab*bcd <= 0.0 {
				continue
			}

			if MaxFloat(cab*cab, dab*dab) < squaredTolerance*LengthSquared(triEdge) {
				continue
			}

			t := cab / (cab - dab)
			axis := Lerp(hullNormal1, hullNormal2, t)
			b3Validate(LengthSquared(axis) > 1000.0*fltMin, "LengthSquared(axis) > 1000 * fltMin")
			axis = Normalize(axis)
			separation := Dot(axis, Sub(trianglePoints[j], hullPoint))

			if separation > result.separation {
				result.normal = Neg(axis)
				result.separation = separation
				result.indexA = j
				result.indexB = i
			}
		}
	}

	return result
}

func b3CollideHullFace(manifold *LocalManifold, pointCapacity int, triangle *b3TriangleData, hull *HullData, query b3SeparatingAxis, cache *SATCache, enableSpeculative bool) float32 {
	b3Validate(query.axisType == FaceAxisB, "query.axisType == FaceAxisB")
	b3Validate(0 <= query.indexA && query.indexA < 3, "valid query.indexA")
	b3Validate(0 <= query.indexB && query.indexB < int(hull.FaceCount), "valid query.indexB")

	manifold.PointCount = 0

	hullFaces := GetHullFaces(hull)
	hullEdges := GetHullEdges(hull)
	hullPlanes := GetHullPlanes(hull)
	hullPoints := GetHullPoints(hull)

	refPlane := hullPlanes[query.indexB]

	var buffer1, buffer2 [b3MaxClipPoints]b3ClipVertex

	v1 := triangle.v1
	v2 := triangle.v2
	v3 := triangle.v3
	buffer1[0].position = v1
	buffer1[0].separation = b3PlaneSeparation(refPlane, v1)
	buffer1[0].pair = b3MakeFeaturePair(b3FeatureShapeB, 2, b3FeatureShapeB, 0)
	buffer1[1].position = v2
	buffer1[1].separation = b3PlaneSeparation(refPlane, v2)
	buffer1[1].pair = b3MakeFeaturePair(b3FeatureShapeB, 0, b3FeatureShapeB, 1)
	buffer1[2].position = v3
	buffer1[2].separation = b3PlaneSeparation(refPlane, v3)
	buffer1[2].pair = b3MakeFeaturePair(b3FeatureShapeB, 1, b3FeatureShapeB, 2)
	pointCount := 3

	input := buffer1[:]
	output := buffer2[:]

	face := &hullFaces[query.indexB]
	startEdge := int(face.Edge)
	edgeIndex := startEdge

	for {
		edge := &hullEdges[edgeIndex]
		nextEdgeIndex := int(edge.Next)
		next := &hullEdges[nextEdgeIndex]
		vertex1 := hullPoints[edge.Origin]
		vertex2 := hullPoints[next.Origin]
		tangent := Normalize(Sub(vertex2, vertex1))
		binormal := Cross(tangent, refPlane.Normal)

		clipPlane := b3MakePlaneFromNormalAndPoint(binormal, vertex1)

		pointCount = b3ClipPolygon(output, input, pointCount, clipPlane, edgeIndex, refPlane)
		b3Assert(pointCount <= b3MaxClipPoints, "pointCount <= b3MaxClipPoints")

		if pointCount < 3 {
			*cache = SATCache{}
			return query.separation
		}

		output, input = input, output
		edgeIndex = nextEdgeIndex
		if edgeIndex == startEdge {
			break
		}
	}

	pointCount = MinInt(pointCount, pointCapacity)
	minSeparation := fltMax
	finalPointCount := 0
	meshRestOffset := MeshRestOffset()

	for i := 0; i < pointCount; i++ {
		clipPoint := &input[i]
		minSeparation = MinFloat(minSeparation, clipPoint.separation)

		if !enableSpeculative && clipPoint.separation > meshRestOffset {
			continue
		}

		point := MulSub(clipPoint.position, clipPoint.separation, refPlane.Normal)

		pt := &manifold.Points[finalPointCount]
		pt.Point = point
		pt.Separation = clipPoint.separation
		pt.Pair = b3FlipPair(clipPoint.pair)

		finalPointCount++
	}

	speculativeDistance := meshRestOffset
	if enableSpeculative {
		speculativeDistance = SpeculativeDistance()
	}
	if minSeparation > speculativeDistance {
		manifold.PointCount = 0
		*cache = SATCache{}
		return minSeparation
	}

	manifold.PointCount = finalPointCount
	manifold.Normal = Neg(refPlane.Normal)
	manifold.Feature = FeatureHullFace

	cache.Separation = minSeparation
	cache.Type = uint8(FaceAxisB)
	cache.IndexA = uint8(query.indexA)
	cache.IndexB = uint8(query.indexB)
	return minSeparation
}

func b3CollideTriangleFace(manifold *LocalManifold, pointCapacity int, triangle *b3TriangleData, hull *HullData, query b3SeparatingAxis, cache *SATCache, enableSpeculative bool) float32 {
	b3Validate(query.axisType == FaceAxisA, "query.axisType == FaceAxisA")
	b3Validate(query.indexA == 0, "query.indexA == 0")
	b3Validate(0 <= query.indexB && query.indexB < int(hull.VertexCount), "valid query.indexB")
	b3Validate(manifold.PointCount == 0, "manifold.PointCount == 0")

	hullFaces := GetHullFaces(hull)
	hullEdges := GetHullEdges(hull)
	hullPoints := GetHullPoints(hull)

	refPlane := triangle.plane
	incFace := b3FindIncidentFace(hull, refPlane.Normal, query.indexB)

	var buffer1, buffer2 [2 * b3MaxClipPoints]b3ClipVertex
	pointCount := 0
	face := &hullFaces[incFace]
	startEdge := int(face.Edge)
	hullEdgeIndex := startEdge

	for {
		edge := &hullEdges[hullEdgeIndex]
		nextEdgeIndex := int(edge.Next)
		next := &hullEdges[nextEdgeIndex]

		hullPoint := hullPoints[next.Origin]
		buffer1[pointCount].position = hullPoint
		buffer1[pointCount].separation = b3PlaneSeparation(refPlane, hullPoint)
		buffer1[pointCount].pair = b3MakeFeaturePair(b3FeatureShapeB, hullEdgeIndex, b3FeatureShapeB, nextEdgeIndex)

		pointCount++
		hullEdgeIndex = nextEdgeIndex
		if hullEdgeIndex == startEdge || pointCount >= 2*b3MaxClipPoints {
			break
		}
	}

	b3Assert(pointCount >= 3, "pointCount >= 3")

	input := buffer1[:]
	output := buffer2[:]

	trianglePoints := [3]Vec3{triangle.v1, triangle.v2, triangle.v3}
	triangleEdges := [3]Vec3{triangle.e1, triangle.e2, triangle.e3}

	for i := 0; i < 3 && pointCount > 0; i++ {
		sideNormal := Normalize(Cross(triangleEdges[i], refPlane.Normal))
		clipPlane := b3MakePlaneFromNormalAndPoint(sideNormal, trianglePoints[i])

		pointCount = b3ClipPolygon(output, input, pointCount, clipPlane, i, refPlane)
		b3Assert(pointCount <= 2*b3MaxClipPoints, "pointCount <= 2*b3MaxClipPoints")

		output, input = input, output
	}

	if pointCount == 0 {
		*cache = SATCache{}
		return fltMax
	}

	pointCount = MinInt(pointCount, pointCapacity)
	minSeparation := fltMax
	meshRestOffset := MeshRestOffset()

	finalPointCount := 0
	for i := 0; i < pointCount; i++ {
		clipPoint := &input[i]
		minSeparation = MinFloat(minSeparation, clipPoint.separation)

		if !enableSpeculative && clipPoint.separation > meshRestOffset {
			continue
		}

		point := clipPoint.position

		pt := &manifold.Points[finalPointCount]
		pt.Point = point
		pt.Separation = clipPoint.separation
		pt.Pair = clipPoint.pair

		finalPointCount++
	}

	speculativeDistance := meshRestOffset
	if enableSpeculative {
		speculativeDistance = SpeculativeDistance()
	}
	if minSeparation >= speculativeDistance {
		*cache = SATCache{}
		return minSeparation
	}

	manifold.PointCount = finalPointCount
	manifold.Normal = refPlane.Normal
	manifold.Feature = FeatureTriangleFace

	cache.Separation = minSeparation
	cache.Type = uint8(FaceAxisA)
	cache.IndexA = uint8(query.indexA)
	cache.IndexB = uint8(query.indexB)
	return minSeparation
}

func b3CollideTriangleAndHullEdges(manifold *LocalManifold, capacity int, trianglePoint, triangleEdge Vec3, hull *HullData, query b3SeparatingAxis, cache *SATCache) {
	b3Validate(query.axisType == EdgePairAxis, "query.axisType == EdgePairAxis")
	b3Validate(0 <= query.indexA && query.indexA < 3, "valid query.indexA")
	b3Validate(0 <= query.indexB && query.indexB < int(hull.EdgeCount), "valid query.indexB")
	b3Validate(query.separation <= 2.0*SpeculativeDistance(), "query.separation <= 2*SpeculativeDistance")

	pA := trianglePoint
	eA := triangleEdge

	edgesB := GetHullEdges(hull)
	pointsB := GetHullPoints(hull)
	edgeB := &edgesB[query.indexB]
	twinB := &edgesB[edgeB.Twin]
	pB := pointsB[edgeB.Origin]
	qB := pointsB[twinB.Origin]
	eB := Sub(qB, pB)

	result := LineDistance(pA, eA, pB, eB)

	if capacity == 0 || result.Fraction1 < 0.0 || 1.0 < result.Fraction1 || result.Fraction2 < 0.0 || 1.0 < result.Fraction2 {
		b3Assert(manifold.PointCount == 0, "manifold.PointCount == 0")
		*cache = SATCache{}
		return
	}

	separation := Dot(query.normal, Sub(pB, pA))
	point := MulSV(0.5, Add(result.Point1, result.Point2))

	pt := &manifold.Points[0]
	pt.Point = point
	pt.Separation = separation
	pt.Pair = b3MakeFeaturePair(b3FeatureShapeA, query.indexA, b3FeatureShapeB, query.indexB)

	cache.Separation = separation
	cache.Type = uint8(EdgePairAxis)
	cache.IndexA = uint8(query.indexA)
	cache.IndexB = uint8(query.indexB)

	manifold.Normal = query.normal
	manifold.PointCount = 1

	edgesFeatures := [3]TriangleFeature{FeatureEdge1, FeatureEdge2, FeatureEdge3}
	manifold.Feature = edgesFeatures[query.indexA]
}

// b3BuildTriangleAndHullFaceContact is a triangle face contact wrapper.
func b3BuildTriangleAndHullFaceContact(manifold *LocalManifold, capacity int, triangle []Vec3, hull *HullData, cache *SATCache, enableSpeculative bool) {
	manifold.PointCount = 0

	triangleData := b3TriangleData{
		v1:    triangle[0],
		v2:    triangle[1],
		v3:    triangle[2],
		e1:    Sub(triangle[1], triangle[0]),
		e2:    Sub(triangle[2], triangle[1]),
		e3:    Sub(triangle[0], triangle[2]),
		plane: b3MakePlaneFromPoints(triangle[0], triangle[1], triangle[2]),
	}

	query := b3QueryTriangleFace(&triangleData, hull)
	var faceCache SATCache
	b3CollideTriangleFace(manifold, capacity, &triangleData, hull, query, &faceCache, enableSpeculative)

	if manifold.PointCount > 0 {
		*cache = faceCache
	}
}

var (
	b3TriangleConvexCalls atomic.Int32
	b3TriangleCacheHits   atomic.Int32
)

// CollideTriangleAndHull collides a triangle (in local space of the hull) and a convex hull.
// Normal points from triangle to hull.
func CollideTriangleAndHull(manifold *LocalManifold, capacity int, v1, v2, v3 Vec3, hullB *HullData, cache *SATCache, enableSpeculative bool) {
	manifold.PointCount = 0
	manifold.Feature = FeatureNone

	if capacity < 4 {
		return
	}

	trianglePlane := b3MakePlaneFromPoints(v1, v2, v3)
	linearSlop := LinearSlop()

	offset := b3PlaneSeparation(trianglePlane, hullB.Center)
	if SeparatingFeature(cache.Type) == BacksideAxis {
		if AbsFloat(cache.Separation-offset) < linearSlop {
			return
		}

		cache.Type = uint8(InvalidAxis)
	}

	if offset < -linearSlop {
		cache.Type = uint8(BacksideAxis)
		cache.Separation = offset
		return
	}

	trianglePoints := [3]Vec3{v1, v2, v3}
	triangleEdges := [3]Vec3{Sub(v2, v1), Sub(v3, v2), Sub(v1, v3)}

	triangle := b3TriangleData{
		v1:    v1,
		v2:    v2,
		v3:    v3,
		e1:    triangleEdges[0],
		e2:    triangleEdges[1],
		e3:    triangleEdges[2],
		plane: trianglePlane,
	}

	edges := GetHullEdges(hullB)
	hullPlanes := GetHullPlanes(hullB)
	hullPoints := GetHullPoints(hullB)

	speculativeDistance := MeshRestOffset()
	if enableSpeculative {
		speculativeDistance = SpeculativeDistance()
	}
	cache.Hit = 1

	// Attempt to use the cache to speed up collision
	switch SeparatingFeature(cache.Type) {
	case FaceAxisA:
		b3Assert(cache.IndexA == 0, "cache.IndexA == 0")

		vertexIndex := b3FindHullSupportVertex(hullB, Neg(trianglePlane.Normal))
		support := hullPoints[vertexIndex]
		separation := b3PlaneSeparation(trianglePlane, support)
		if separation > speculativeDistance {
			return
		}

		faceQuery := b3SeparatingAxis{
			normal:     trianglePlane.Normal,
			separation: separation,
			indexA:     int(cache.IndexA),
			indexB:     vertexIndex,
			axisType:   FaceAxisA,
		}

		localCache := *cache
		clippedSeparation := b3CollideTriangleFace(manifold, capacity, &triangle, hullB, faceQuery, &localCache, enableSpeculative)

		if manifold.PointCount > 0 && AbsFloat(cache.Separation-clippedSeparation) < linearSlop {
			return
		}

		manifold.PointCount = 0
		*cache = SATCache{}

	case FaceAxisB:
		b3Assert(int(cache.IndexB) < int(hullB.FaceCount), "cache.IndexB < hullB.FaceCount")

		plane := hullPlanes[cache.IndexB]

		vertexIndex := 0
		distance := -Dot(v1, plane.Normal)
		for i := 1; i < 3; i++ {
			d := -Dot(trianglePoints[i], plane.Normal)
			if d > distance {
				distance = d
				vertexIndex = i
			}
		}

		support := trianglePoints[vertexIndex]
		separation := b3PlaneSeparation(plane, support)
		if separation > speculativeDistance {
			return
		}

		isDeep := separation < -2.0*linearSlop

		if !isDeep {
			faceQuery := b3SeparatingAxis{
				normal:     Neg(plane.Normal),
				separation: separation,
				indexA:     vertexIndex,
				indexB:     int(cache.IndexB),
				axisType:   FaceAxisB,
			}

			localCache := *cache
			clippedSeparation := b3CollideHullFace(manifold, capacity, &triangle, hullB, faceQuery, &localCache, enableSpeculative)

			if manifold.PointCount > 0 && AbsFloat(cache.Separation-clippedSeparation) < linearSlop {
				return
			}
		}

		manifold.PointCount = 0
		*cache = SATCache{}

	case EdgePairAxis:
		b3Assert(cache.IndexA < 3, "cache.IndexA < 3")
		indexA := int(cache.IndexA)

		triPoint := trianglePoints[indexA]
		triEdge := triangleEdges[indexA]

		b3Assert(int(cache.IndexB) < int(hullB.EdgeCount)-1, "cache.IndexB < hullB.EdgeCount - 1")
		indexB := int(cache.IndexB)

		edge2 := &edges[indexB]
		twin2 := &edges[indexB+1]
		b3Assert(int(edge2.Twin) == indexB+1 && int(twin2.Twin) == indexB, "edge2 twin pair")

		hullPoint := hullPoints[edge2.Origin]
		hullEdge := Sub(hullPoints[twin2.Origin], hullPoint)
		hullNormal1 := hullPlanes[edge2.Face].Normal
		hullNormal2 := hullPlanes[twin2.Face].Normal

		cab := Dot(hullNormal1, triEdge)
		dab := Dot(hullNormal2, triEdge)
		bcd := Dot(trianglePlane.Normal, hullEdge)

		if cab*dab < 0.0 && cab*bcd > 0.0 {
			const squaredTolerance = float32(0.005 * 0.005)
			if MaxFloat(cab*cab, dab*dab) >= squaredTolerance*LengthSquared(triEdge) {
				t := cab / (cab - dab)
				axis := Lerp(hullNormal1, hullNormal2, t)
				b3Validate(LengthSquared(axis) > 1000.0*fltMin, "LengthSquared(axis) > 1000 * fltMin")
				axis = Normalize(axis)
				separation := Dot(axis, Sub(triPoint, hullPoint))
				if separation > speculativeDistance {
					return
				}

				if AbsFloat(cache.Separation-separation) < linearSlop {
					edgeQuery := b3SeparatingAxis{
						normal:     Neg(axis),
						indexA:     indexA,
						indexB:     indexB,
						separation: separation,
						axisType:   EdgePairAxis,
					}

					localCache := *cache
					b3CollideTriangleAndHullEdges(manifold, capacity, triPoint, triEdge, hullB, edgeQuery, &localCache)

					if manifold.PointCount > 0 {
						return
					}
				}
			}
		}

		*cache = SATCache{}

	case ManualFaceAxisA:
		query := b3QueryTriangleFace(&triangle, hullB)
		b3CollideTriangleFace(manifold, capacity, &triangle, hullB, query, cache, enableSpeculative)
		return

	case ManualFaceAxisB:
		query := b3QueryHullFace(&triangle, hullB)
		b3CollideHullFace(manifold, capacity, &triangle, hullB, query, cache, enableSpeculative)
		return

	case ManualEdgePairAxis:
		query := b3QueryTriangleAndHullEdges(&triangle, hullB)
		if query.indexA != NullIndex {
			trianglePoint := trianglePoints[query.indexA]
			triangleEdge := triangleEdges[query.indexA]
			b3CollideTriangleAndHullEdges(manifold, capacity, trianglePoint, triangleEdge, hullB, query, cache)
		}
		return

	default:
		b3Assert(SeparatingFeature(cache.Type) == InvalidAxis, "cache.Type == InvalidAxis")
	}

	// Cache miss
	cache.Hit = 0

	// Find axis of minimum penetration
	faceQueryA := b3QueryTriangleFace(&triangle, hullB)
	if faceQueryA.separation > speculativeDistance {
		cache.Separation = faceQueryA.separation
		cache.Type = uint8(FaceAxisA)
		cache.IndexA = uint8(faceQueryA.indexA)
		cache.IndexB = uint8(faceQueryA.indexB)
		return
	}

	faceQueryB := b3QueryHullFace(&triangle, hullB)
	if faceQueryB.separation > speculativeDistance {
		cache.Separation = faceQueryB.separation
		cache.Type = uint8(FaceAxisB)
		cache.IndexA = uint8(faceQueryB.indexA)
		cache.IndexB = uint8(faceQueryB.indexB)
		return
	}

	edgeQuery := b3QueryTriangleAndHullEdges(&triangle, hullB)
	if edgeQuery.separation > speculativeDistance {
		cache.Separation = edgeQuery.separation
		cache.Type = uint8(EdgePairAxis)
		cache.IndexA = uint8(edgeQuery.indexA)
		cache.IndexB = uint8(edgeQuery.indexB)
		return
	}

	var clipSeparation float32

	// Don't admit a hull face significantly opposed to the triangle face.
	pushingDown := Dot(faceQueryB.normal, trianglePlane.Normal) < -0.25
	if faceQueryB.separation >= faceQueryA.separation && !pushingDown {
		clipSeparation = b3CollideHullFace(manifold, capacity, &triangle, hullB, faceQueryB, cache, enableSpeculative)
	} else {
		clipSeparation = b3CollideTriangleFace(manifold, capacity, &triangle, hullB, faceQueryA, cache, enableSpeculative)
	}

	if edgeQuery.indexA != NullIndex {
		maxFaceSeparation := MaxFloat(faceQueryA.separation, faceQueryB.separation)

		crossesEdge := false
		if manifold.PointCount >= 1 && manifold.Feature == FeatureHullFace && edgeQuery.separation > clipSeparation {
			edgeAxis := Normalize(triangleEdges[edgeQuery.indexA])
			crossesEdge = AbsFloat(Dot(faceQueryB.normal, edgeAxis)) > b3CrossingTolerance
		}

		if (manifold.PointCount == 0 && edgeQuery.separation > maxFaceSeparation) ||
			(manifold.PointCount == 1 && edgeQuery.separation > clipSeparation+linearSlop) || crossesEdge {
			b3Assert(0 <= edgeQuery.indexA && edgeQuery.indexA < 3, "valid edgeQuery.indexA")
			trianglePoint := trianglePoints[edgeQuery.indexA]
			triangleEdge := triangleEdges[edgeQuery.indexA]
			manifold.PointCount = 0
			b3CollideTriangleAndHullEdges(manifold, capacity, trianglePoint, triangleEdge, hullB, edgeQuery, cache)

			if crossesEdge && manifold.PointCount == 0 {
				b3CollideHullFace(manifold, capacity, &triangle, hullB, faceQueryB, cache, enableSpeculative)
			}
		}
	}

	// Fallback to GJK in the speculative region if SAT produced no points.
	if manifold.PointCount == 0 {
		triangleB := [3]Vec3{v1, v2, v3}
		input := DistanceInput{
			ProxyA:    ShapeProxy{Points: triangleB[:], Radius: 0.0},
			ProxyB:    ShapeProxy{Points: hullPoints, Radius: 0.0},
			Transform: TransformIdentity,
			UseRadii:  false,
		}

		var simplexCache SimplexCache
		output := ShapeDistance(&input, &simplexCache, nil)

		if 0.0 < output.Distance && output.Distance <= speculativeDistance {
			b3Assert(0 < simplexCache.Count && simplexCache.Count <= 3, "0 < simplexCache.Count <= 3")

			manifold.PointCount = 1
			manifold.Feature = b3GetTriangleFeature(&simplexCache)
			manifold.Normal = output.Normal
			manifold.Points[0].Point = output.PointB
			manifold.Points[0].Separation = output.Distance
			manifold.Points[0].Pair = b3FeaturePairSingle
		}

		*cache = SATCache{}
	}
}
