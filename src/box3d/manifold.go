// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

// Dirk Gregorius contributed portions of this code

package box3d

import "math"

const b3MaxClipPoints = 64

type b3SeparatingAxis struct {
	normal     Vec3
	separation float32
	indexA     int
	indexB     int
	axisType   SeparatingFeature
}

type b3AxisQuery struct {
	faceA            b3SeparatingAxis
	faceB            b3SeparatingAxis
	edge             b3SeparatingAxis
	separatedFeature SeparatingFeature
}

type b3ClipVertex struct {
	position   Vec3
	separation float32
	pair       FeaturePair
}

type b3FeatureOwner uint8

const (
	b3FeatureShapeA b3FeatureOwner = 0
	b3FeatureShapeB b3FeatureOwner = 1
)

// b3FeaturePairSingle is used for single point contact, such as sphere-sphere, sphere-capsule, sphere-triangle.
var b3FeaturePairSingle = FeaturePair{}

func b3MakeFeatureId(pair FeaturePair) uint32 {
	return (uint32(pair.Owner1) << 24) | (uint32(pair.Index1) << 16) | (uint32(pair.Owner2) << 8) | uint32(pair.Index2)
}

func b3GetBestAxis(query *b3AxisQuery) b3SeparatingAxis {
	b3Validate(query.faceA.axisType == FaceAxisA, "query.faceA.axisType == FaceAxisA")
	b3Validate(query.edge.axisType == EdgePairAxis, "query.edge.axisType == EdgePairAxis")
	b3Validate(query.faceB.axisType == FaceAxisB, "query.faceB.axisType == FaceAxisB")

	if query.faceA.separation > query.faceB.separation {
		if query.edge.separation > query.faceA.separation {
			return query.edge
		}

		return query.faceA
	}

	if query.edge.separation > query.faceB.separation {
		return query.edge
	}

	return query.faceB
}

// b3FindIncidentFace finds the incident face on hull for a given reference normal and closest vertex.
// This was extended to make the wedge shape get the correct incident face.
// Instead of looking directly for the most anti-parallel face, we first find the closest vertex (passed in).
// Then we look for all edges coming out of that vertex and look for the edge that is
// most perpendicular to the reference normal.
// Then from that edge, we select the adjacent face that is most anti-parallel to the reference normal.
func b3FindIncidentFace(hull *HullData, refNormal Vec3, vertexIndex int) int {
	b3Assert(0 <= vertexIndex && vertexIndex < int(hull.VertexCount), "0 <= vertexIndex < hull.VertexCount")

	vertices := GetHullVertices(hull)
	edges := GetHullEdges(hull)
	planes := GetHullPlanes(hull)
	points := GetHullPoints(hull)

	minEdgeIndex := -1
	minEdgeProjection := fltMax

	vertex := &vertices[vertexIndex]
	startEdgeIndex := int(vertex.Edge)
	edgeIndex := startEdgeIndex
	edge := &edges[edgeIndex]
	edgeOrigin := points[edge.Origin]
	b3Assert(int(edge.Origin) == vertexIndex, "edge.Origin == vertexIndex")

	for {
		twin := &edges[edge.Twin]
		twinOrigin := points[twin.Origin]

		axis := Normalize(Sub(twinOrigin, edgeOrigin))
		edgeProjection := AbsFloat(Dot(axis, refNormal))
		if edgeProjection < minEdgeProjection {
			minEdgeIndex = edgeIndex
			minEdgeProjection = edgeProjection
		}

		edgeIndex = int(twin.Next)
		edge = &edges[edgeIndex]
		b3Assert(int(edge.Origin) == vertexIndex, "edge.Origin == vertexIndex")
		if edgeIndex == startEdgeIndex {
			break
		}
	}
	b3Assert(minEdgeIndex >= 0, "minEdgeIndex >= 0")

	minEdge := &edges[minEdgeIndex]
	minFaceIndex1 := int(minEdge.Face)
	minPlane1 := planes[minFaceIndex1]

	minTwin := &edges[minEdge.Twin]
	minFaceIndex2 := int(minTwin.Face)
	minPlane2 := planes[minFaceIndex2]

	if Dot(minPlane1.Normal, refNormal) < Dot(minPlane2.Normal, refNormal) {
		return minFaceIndex1
	}
	return minFaceIndex2
}

func b3MakeFeaturePair(owner1 b3FeatureOwner, index1 int, owner2 b3FeatureOwner, index2 int) FeaturePair {
	b3Assert(0 <= index1 && index1 <= math.MaxUint8, "0 <= index1 <= math.MaxUint8")
	b3Assert(0 <= index2 && index2 <= math.MaxUint8, "0 <= index2 <= math.MaxUint8")

	return FeaturePair{
		Owner1: uint8(owner1),
		Index1: uint8(index1),
		Owner2: uint8(owner2),
		Index2: uint8(index2),
	}
}

// b3FlipPair flips a feature pair so that choosing face A or B as the reference face
// does not change the resulting feature pair, allowing contact impulses to persist
// across reference face flip-flop.
func b3FlipPair(pair FeaturePair) FeaturePair {
	b3Assert(pair.Owner1 == 0 || pair.Owner1 == 1, "pair.Owner1 == 0 || pair.Owner1 == 1")
	b3Assert(pair.Owner2 == 0 || pair.Owner2 == 1, "pair.Owner2 == 0 || pair.Owner2 == 1")
	pair.Owner1, pair.Owner2 = 1-pair.Owner2, 1-pair.Owner1
	pair.Index1, pair.Index2 = pair.Index2, pair.Index1
	return pair
}

func b3ValidatePolygon(polygon []b3ClipVertex, count int) bool {
	// Empty polygons are valid (we can clip away all points when re-constructing manifolds from cache)
	if count == 0 {
		return true
	}

	// Validate that incoming and outgoing edges match
	vertex1 := polygon[count-1]
	for i := 0; i < count; i++ {
		vertex2 := polygon[i]

		if vertex1.pair.Owner2 != vertex2.pair.Owner1 {
			return false
		}

		if vertex1.pair.Index2 != vertex2.pair.Index1 {
			return false
		}

		vertex1 = vertex2
	}

	return true
}

func b3ClipPolygon(out []b3ClipVertex, polygon []b3ClipVertex, count int, clipPlane Plane, edge int, refPlane Plane) int {
	b3Assert(count >= 3, "count >= 3")

	vertex1 := polygon[count-1]
	distance1 := b3PlaneSeparation(clipPlane, vertex1.position)
	outCount := 0

	for index := 0; index < count; index++ {
		vertex2 := polygon[index]
		distance2 := b3PlaneSeparation(clipPlane, vertex2.position)

		// Clip edge against plane (Sutherland-Hodgman clipping)
		if distance1 <= 0.0 && distance2 <= 0.0 {
			// Both vertices are behind the plane - keep vertex2
			out[outCount] = vertex2
			outCount++
		} else if distance1 <= 0.0 && distance2 > 0.0 {
			// Vertex1 is behind the plane, vertex2 is in front -> intersection point
			fraction := distance1 / (distance1 - distance2)
			position := MulAdd(vertex1.position, fraction, Sub(vertex2.position, vertex1.position))

			// Keep intersection point and adjust outgoing edge
			var vertex b3ClipVertex
			vertex.position = position
			vertex.separation = b3PlaneSeparation(refPlane, position)
			vertex.pair = vertex2.pair
			vertex.pair.Owner2 = uint8(b3FeatureShapeA)
			vertex.pair.Index2 = uint8(edge)
			out[outCount] = vertex
			outCount++
		} else if distance2 <= 0.0 && distance1 > 0.0 {
			// Vertex1 is in front, vertex2 is behind the plane -> intersection point
			fraction := distance1 / (distance1 - distance2)
			position := MulAdd(vertex1.position, fraction, Sub(vertex2.position, vertex1.position))

			// Keep intersection point and adjust incoming edge
			var vertex b3ClipVertex
			vertex.position = position
			vertex.separation = b3PlaneSeparation(refPlane, position)
			vertex.pair = vertex1.pair
			vertex.pair.Owner1 = uint8(b3FeatureShapeA)
			vertex.pair.Index1 = uint8(edge)
			out[outCount] = vertex
			outCount++

			// And also keep vertex2
			out[outCount] = vertex2
			outCount++
		}

		// Keep vertex2 as starting vertex for next edge
		vertex1 = vertex2
		distance1 = distance2
	}

	b3Validate(b3ValidatePolygon(out, outCount), "b3ValidatePolygon(out, outCount)")

	return outCount
}
