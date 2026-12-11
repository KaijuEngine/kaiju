// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

// Dirk Gregorius contributed portions of this code

package box3d

const (
	b3MaxSimplexVertices = 4
	b3MaxGJKIterations   = 32
)

func b3GetProxySupport(proxy *ShapeProxy, axis Vec3) int {
	count := len(proxy.Points)
	points := proxy.Points

	b3Assert(count > 0, "count > 0")

	// We move the first vertex into the origin for improved precision.
	// This is necessary since we don't have shape transforms and
	// vertices can potentially be far away from the origin (large).
	origin := points[0]
	maxIndex := 0
	maxProjection := float32(0.0)

	for index := 1; index < count; index++ {
		// We subtract the first vertex since we are shifting into the origin.
		projection := Dot(axis, Sub(points[index], origin))
		if projection > maxProjection {
			maxIndex = index
			maxProjection = projection
		}
	}

	return maxIndex
}

func b3GetPointSupport(points []Vec3, axis Vec3) int {
	count := len(points)
	b3Assert(count > 0, "count > 0")

	// We move the first vertex into the origin for improved precision.
	// This is necessary since we don't have shape transforms and
	// vertices can potentially be far away from the origin (large).
	origin := points[0]
	maxIndex := 0
	maxProjection := float32(0.0)

	for index := 1; index < count; index++ {
		// We subtract the first vertex since we are shifting into the origin.
		projection := Dot(axis, Sub(points[index], origin))
		if projection > maxProjection {
			maxIndex = index
			maxProjection = projection
		}
	}

	return maxIndex
}

func b3BarycentricCoordsEdge(out *[3]float32, a, b Vec3) {
	ab := Sub(b, a)

	// Last element is divisor
	divisor := Dot(ab, ab)

	out[0] = Dot(b, ab)
	out[1] = -Dot(a, ab)
	out[2] = divisor
}

func b3BarycentricCoordsTri(out *[4]float32, a, b, c Vec3) {
	ab := Sub(b, a)
	ac := Sub(c, a)

	bXC := Cross(b, c)
	cXA := Cross(c, a)
	aXB := Cross(a, b)

	abXAc := Cross(ab, ac)

	// Last element is divisor
	divisor := Dot(abXAc, abXAc)

	out[0] = Dot(bXC, abXAc)
	out[1] = Dot(cXA, abXAc)
	out[2] = Dot(aXB, abXAc)
	out[3] = divisor
}

func b3BarycentricCoordsTet(out *[5]float32, a, b, c, d Vec3) {
	ab := Sub(b, a)
	ac := Sub(c, a)
	ad := Sub(d, a)

	// Last element is divisor (forced to be positive)
	divisor := b3ScalarTripleProduct(ab, ac, ad)

	sign := float32(1.0)
	if divisor < 0.0 {
		sign = -1.0
	}
	out[0] = sign * b3ScalarTripleProduct(b, c, d)
	out[1] = sign * b3ScalarTripleProduct(a, d, c)
	out[2] = sign * b3ScalarTripleProduct(a, b, d)
	out[3] = sign * b3ScalarTripleProduct(a, c, b)
	out[4] = sign * divisor
}

func b3GetMetric(simplex *Simplex) float32 {
	count := simplex.Count
	b3Assert(1 <= count && count <= 4, "1 <= count && count <= 4")

	vertices := &simplex.Vertices

	switch count {
	case 1:
		return 0.0

	case 2:
		a := vertices[0].W
		b := vertices[1].W
		return Distance(a, b)

	case 3:
		a := vertices[0].W
		b := vertices[1].W
		c := vertices[2].W
		return Length(Cross(Sub(b, a), Sub(c, a))) / 2.0

	case 4:
		a := vertices[0].W
		b := vertices[1].W
		c := vertices[2].W
		d := vertices[3].W
		return b3ScalarTripleProduct(Sub(b, a), Sub(c, a), Sub(d, a)) / 6.0

	default:
		b3Assert(false, "Should never get here!")
	}

	return 0.0
}

func b3WriteCache(cache *SimplexCache, simplex *Simplex) {
	count := simplex.Count
	cache.Metric = b3GetMetric(simplex)
	cache.Count = uint16(count)
	for index := 0; index < count; index++ {
		cache.IndexA[index] = uint8(simplex.Vertices[index].IndexA)
		cache.IndexB[index] = uint8(simplex.Vertices[index].IndexB)
	}
}

func b3SolveSimplex2(simplex *Simplex) bool {
	vs := &simplex.Vertices
	b3Assert(simplex.Count == 2, "simplex.Count == 2")

	// Vertex regions
	a := vs[0].W
	b := vs[1].W
	ab := Sub(b, a)

	// Last element is divisor
	divisor := Dot(ab, ab)

	u := Dot(b, ab)
	v := -Dot(a, ab)

	// V( A )
	if v <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0].A = 1.0

		return true
	}

	// V( B )
	if u <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = vs[1]
		vs[0].A = 1.0

		return true
	}

	// Edge region
	if divisor <= 0.0 {
		return false
	}

	// VR( AB )
	denominator := float32(1.0) / divisor
	vs[0].A = denominator * u
	vs[1].A = denominator * v

	return true
}

func b3SolveSimplex3(simplex *Simplex) bool {
	vs := &simplex.Vertices
	b3Assert(simplex.Count == 3, "simplex.Count == 3")

	// Get simplex (be aware of aliasing here!)
	v1 := vs[0]
	v2 := vs[1]
	v3 := vs[2]

	// Vertex regions
	var wAB, wBC, wCA [3]float32
	b3BarycentricCoordsEdge(&wAB, v1.W, v2.W)
	b3BarycentricCoordsEdge(&wBC, v2.W, v3.W)
	b3BarycentricCoordsEdge(&wCA, v3.W, v1.W)

	// VR( A )
	if wAB[1] <= 0.0 && wCA[0] <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = v1
		vs[0].A = 1.0

		return true
	}

	// VR( B )
	if wBC[1] <= 0.0 && wAB[0] <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = v2
		vs[0].A = 1.0

		return true
	}

	// VR( C )
	if wCA[1] <= 0.0 && wBC[0] <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = v3
		vs[0].A = 1.0

		return true
	}

	// Edge regions
	var wABC [4]float32
	b3BarycentricCoordsTri(&wABC, v1.W, v2.W, v3.W)

	// VR( AB )
	if wABC[2] <= 0.0 && wAB[0] > 0.0 && wAB[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = v1
		vs[1] = v2

		// Normalize
		divisor := wAB[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wAB[0] / divisor
		vs[1].A = wAB[1] / divisor

		return true
	}

	// VR( BC )
	if wABC[0] <= 0.0 && wBC[0] > 0.0 && wBC[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = v2
		vs[1] = v3

		// Normalize
		divisor := wBC[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wBC[0] / divisor
		vs[1].A = wBC[1] / divisor

		return true
	}

	// VR( CA )
	if wABC[1] <= 0.0 && wCA[0] > 0.0 && wCA[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = v3
		vs[1] = v1

		// Normalize
		divisor := wCA[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wCA[0] / divisor
		vs[1].A = wCA[1] / divisor

		return true
	}

	// Face region
	divisor := wABC[3]
	if divisor <= 0.0 {
		return false
	}

	// VR( ABC )
	vs[0].A = wABC[0] / divisor
	vs[1].A = wABC[1] / divisor
	vs[2].A = wABC[2] / divisor

	return true
}

func b3SolveSimplex4(simplex *Simplex) bool {
	vs := &simplex.Vertices

	// Get simplex (be aware of aliasing here!)
	b3Assert(simplex.Count == 4, "simplex.Count == 4")
	vertexA := vs[0]
	vertexB := vs[1]
	vertexC := vs[2]
	vertexD := vs[3]

	// Vertex region
	var wAB, wAC, wAD, wBC, wCD, wDB [3]float32
	b3BarycentricCoordsEdge(&wAB, vertexA.W, vertexB.W)
	b3BarycentricCoordsEdge(&wAC, vertexA.W, vertexC.W)
	b3BarycentricCoordsEdge(&wAD, vertexA.W, vertexD.W)
	b3BarycentricCoordsEdge(&wBC, vertexB.W, vertexC.W)
	b3BarycentricCoordsEdge(&wCD, vertexC.W, vertexD.W)
	b3BarycentricCoordsEdge(&wDB, vertexD.W, vertexB.W)

	// VR( A )
	if wAB[1] <= 0.0 && wAC[1] <= 0.0 && wAD[1] <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = vertexA

		vs[0].A = 1.0

		return true
	}

	// VR( B )
	if wAB[0] <= 0.0 && wDB[0] <= 0.0 && wBC[1] <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = vertexB

		vs[0].A = 1.0

		return true
	}

	// VR( C )
	if wAC[0] <= 0.0 && wBC[0] <= 0.0 && wCD[1] <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = vertexC

		vs[0].A = 1.0

		return true
	}

	// VR( D )
	if wAD[0] <= 0.0 && wCD[0] <= 0.0 && wDB[1] <= 0.0 {
		// Reduce simplex
		simplex.Count = 1
		vs[0] = vertexD

		vs[0].A = 1.0

		return true
	}

	// Edge region
	var wACB, wABD, wADC, wBCD [4]float32
	b3BarycentricCoordsTri(&wACB, vertexA.W, vertexC.W, vertexB.W)
	b3BarycentricCoordsTri(&wABD, vertexA.W, vertexB.W, vertexD.W)
	b3BarycentricCoordsTri(&wADC, vertexA.W, vertexD.W, vertexC.W)
	b3BarycentricCoordsTri(&wBCD, vertexB.W, vertexC.W, vertexD.W)

	// VR( AB )
	if wABD[2] <= 0.0 && wACB[1] <= 0.0 && wAB[0] > 0.0 && wAB[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = vertexA
		vs[1] = vertexB

		// Normalize
		divisor := wAB[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wAB[0] / divisor
		vs[1].A = wAB[1] / divisor

		return true
	}

	// VR( AC )
	if wACB[2] <= 0.0 && wADC[1] <= 0.0 && wAC[0] > 0.0 && wAC[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = vertexA
		vs[1] = vertexC

		// Normalize
		divisor := wAC[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wAC[0] / divisor
		vs[1].A = wAC[1] / divisor

		return true
	}

	// VR( AD )
	if wADC[2] <= 0.0 && wABD[1] <= 0.0 && wAD[0] > 0.0 && wAD[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = vertexA
		vs[1] = vertexD

		// Normalize
		divisor := wAD[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wAD[0] / divisor
		vs[1].A = wAD[1] / divisor

		return true
	}

	// VR( BC )
	if wACB[0] <= 0.0 && wBCD[2] <= 0.0 && wBC[0] > 0.0 && wBC[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = vertexB
		vs[1] = vertexC

		// Normalize
		divisor := wBC[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wBC[0] / divisor
		vs[1].A = wBC[1] / divisor

		return true
	}

	// VR( CD )
	if wADC[0] <= 0.0 && wBCD[0] <= 0.0 && wCD[0] > 0.0 && wCD[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = vertexC
		vs[1] = vertexD

		// Normalize
		divisor := wCD[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wCD[0] / divisor
		vs[1].A = wCD[1] / divisor

		return true
	}

	// VR( DB )
	if wABD[0] <= 0.0 && wBCD[1] <= 0.0 && wDB[0] > 0.0 && wDB[1] > 0.0 {
		// Reduce simplex
		simplex.Count = 2
		vs[0] = vertexD
		vs[1] = vertexB

		// Normalize
		divisor := wDB[2]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wDB[0] / divisor
		vs[1].A = wDB[1] / divisor

		return true
	}

	// Face regions
	var wABCD [5]float32
	b3BarycentricCoordsTet(&wABCD, vertexA.W, vertexB.W, vertexC.W, vertexD.W)

	// VR( ACB )
	if wABCD[3] < 0.0 && wACB[0] > 0.0 && wACB[1] > 0.0 && wACB[2] > 0.0 {
		// Reduce simplex
		simplex.Count = 3
		vs[0] = vertexA
		vs[1] = vertexC
		vs[2] = vertexB

		// Normalize
		divisor := wACB[3]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wACB[0] / divisor
		vs[1].A = wACB[1] / divisor
		vs[2].A = wACB[2] / divisor

		return true
	}

	// VR( ABD )
	if wABCD[2] < 0.0 && wABD[0] > 0.0 && wABD[1] > 0.0 && wABD[2] > 0.0 {
		// Reduce simplex
		simplex.Count = 3
		vs[0] = vertexA
		vs[1] = vertexB
		vs[2] = vertexD

		// Normalize
		divisor := wABD[3]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wABD[0] / divisor
		vs[1].A = wABD[1] / divisor
		vs[2].A = wABD[2] / divisor

		return true
	}

	// VR( ADC )
	if wABCD[1] < 0.0 && wADC[0] > 0.0 && wADC[1] > 0.0 && wADC[2] > 0.0 {
		// Reduce simplex
		simplex.Count = 3
		vs[0] = vertexA
		vs[1] = vertexD
		vs[2] = vertexC

		// Normalize
		divisor := wADC[3]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wADC[0] / divisor
		vs[1].A = wADC[1] / divisor
		vs[2].A = wADC[2] / divisor

		return true
	}

	// VR( BCD )
	if wABCD[0] < 0.0 && wBCD[0] > 0.0 && wBCD[1] > 0.0 && wBCD[2] > 0.0 {
		// Reduce simplex
		simplex.Count = 3
		vs[0] = vertexB
		vs[1] = vertexC
		vs[2] = vertexD

		// Normalize
		divisor := wBCD[3]
		if divisor <= 0.0 {
			return false
		}

		vs[0].A = wBCD[0] / divisor
		vs[1].A = wBCD[1] / divisor
		vs[2].A = wBCD[2] / divisor

		return true
	}

	// *** Inside tetrahedron ***
	divisor := wABCD[4]
	if divisor <= 0.0 {
		return false
	}

	// VR( ABCD )
	vs[0].A = wABCD[0] / divisor
	vs[1].A = wABCD[1] / divisor
	vs[2].A = wABCD[2] / divisor
	vs[3].A = wABCD[3] / divisor

	return true
}

func b3ComputeWitnessPoints(simplex *Simplex, vertexA, vertexB *Vec3) {
	vs := &simplex.Vertices
	count := simplex.Count
	b3Assert(1 <= count && count <= 4, "1 <= count && count <= 4")

	switch count {
	case 1:
		*vertexA = vs[0].WA
		*vertexB = vs[0].WB

	case 2:
		*vertexA = Blend2(vs[0].A, vs[0].WA, vs[1].A, vs[1].WA)
		*vertexB = Blend2(vs[0].A, vs[0].WB, vs[1].A, vs[1].WB)

	case 3:
		*vertexA = b3Blend3(vs[0].A, vs[0].WA, vs[1].A, vs[1].WA, vs[2].A, vs[2].WA)
		*vertexB = b3Blend3(vs[0].A, vs[0].WB, vs[1].A, vs[1].WB, vs[2].A, vs[2].WB)

	case 4:
		// Force identical points and *zero* distance
		sum := Add(
			Blend2(vs[0].A, vs[0].WA, vs[1].A, vs[1].WA),
			Blend2(vs[2].A, vs[2].WA, vs[3].A, vs[3].WA),
		)
		*vertexA = sum
		*vertexB = sum

	default:
		b3Assert(false, "Should never get here!")
	}
}

// ShapeDistance computes the closest points between two shapes represented as point clouds.
// SimplexCache is input/output; set cache.Count to zero on the first call.
// The query runs in frame A, so the witness points and normal are returned in frame A.
// Pass nil for simplexes if debug simplexes are not needed.
func ShapeDistance(input *DistanceInput, cache *SimplexCache, simplexes []Simplex) DistanceOutput {
	// The query runs in frame A using the relative pose of B in A.
	xf := input.Transform

	// Use matrices for faster math
	m := MakeMatrixFromQuat(xf.Q)
	mt := Transpose(m)

	proxyA := &input.ProxyA
	proxyB := &input.ProxyB

	// Compute initial simplex from cache
	b3Assert(cache.Count <= b3MaxSimplexVertices, "cache.Count <= b3MaxSimplexVertices")

	var simplex Simplex
	vs := &simplex.Vertices

	simplex.Count = int(cache.Count)
	for i := 0; i < int(cache.Count); i++ {
		index1 := int(cache.IndexA[i])
		index2 := int(cache.IndexB[i])

		b3Assert(0 <= index1 && index1 < len(proxyA.Points), "0 <= index1 < proxyA.count")
		b3Assert(0 <= index2 && index2 < len(proxyB.Points), "0 <= index2 < proxyB.count")

		vertex1 := proxyA.Points[index1]
		vertex2 := Add(MulMV(m, proxyB.Points[index2]), xf.P)

		vs[i].IndexA = index1
		vs[i].IndexB = index2
		vs[i].WA = vertex1
		vs[i].WB = vertex2
		vs[i].W = Sub(vertex2, vertex1)
		vs[i].A = 0.0
	}

	// Compute the new simplex metric, if it is substantially
	// different than the old metric flush the simplex.
	if simplex.Count > 0 {
		metric1 := cache.Metric
		metric2 := b3GetMetric(&simplex)

		// todo the tetrahedron metric can be negative
		if 2.0*metric1 < metric2 || metric2 < 0.5*metric1 || metric2 < fltEps {
			// Flush the simplex
			simplex.Count = 0
		}
	}

	// If the cache is invalid or empty
	if simplex.Count == 0 {
		vertex1 := proxyA.Points[0]
		vertex2 := Add(MulMV(m, proxyB.Points[0]), xf.P)

		simplex.Count = 1
		simplex.Vertices[0].IndexA = 0
		simplex.Vertices[0].IndexB = 0
		simplex.Vertices[0].WA = vertex1
		simplex.Vertices[0].WB = vertex2
		simplex.Vertices[0].W = Sub(vertex2, vertex1)
		simplex.Vertices[0].A = 0.0
	}

	var backup Simplex

	simplexIndex := 0
	simplexCapacity := len(simplexes)
	if simplexIndex < simplexCapacity {
		simplexes[simplexIndex] = simplex
		simplexIndex += 1
	}

	var distanceOutput DistanceOutput

	// Keep track of squared distance
	distanceSq := fltMax

	normal := Vec3Zero

	// Run GJK
	iteration := 0
	for ; iteration < b3MaxGJKIterations; iteration++ {
		// Solve simplex
		solved := false
		switch simplex.Count {
		case 1:
			simplex.Vertices[0].A = 1.0
			solved = true

		case 2:
			solved = b3SolveSimplex2(&simplex)

		case 3:
			solved = b3SolveSimplex3(&simplex)

		case 4:
			solved = b3SolveSimplex4(&simplex)

		default:
			b3Assert(false, "Should never get here!")
		}

		if !solved {
			// No progress - reconstruct last simplex
			b3Assert(backup.Count != 0, "backup.Count != 0")
			simplex = backup
			break
		}

		if simplexIndex < simplexCapacity {
			simplexes[simplexIndex] = simplex
			simplexIndex += 1
			distanceOutput.Iterations = iteration
			distanceOutput.SimplexCount = simplexIndex
		}

		if simplex.Count == b3MaxSimplexVertices {
			// Overlap
			var localPointA, localPointB Vec3
			b3ComputeWitnessPoints(&simplex, &localPointA, &localPointB)
			distanceOutput.PointA = localPointA
			distanceOutput.PointB = localPointB
			distanceOutput.Normal = Vec3Zero
			distanceOutput.Distance = 0.0
			distanceOutput.Iterations = iteration
			distanceOutput.SimplexCount = simplexIndex
			return distanceOutput
		}

		// Assure distance progression
		oldDistanceSq := distanceSq

		// Compute closest point
		var closestPoint Vec3

		switch simplex.Count {
		case 1:
			closestPoint = vs[0].W

		case 2:
			closestPoint = Blend2(vs[0].A, vs[0].W, vs[1].A, vs[1].W)

		case 3:
			closestPoint = b3Blend3(vs[0].A, vs[0].W, vs[1].A, vs[1].W, vs[2].A, vs[2].W)

		case 4:
			closestPoint = Add(
				Blend2(vs[0].A, vs[0].W, vs[1].A, vs[1].W),
				Blend2(vs[2].A, vs[2].W, vs[3].A, vs[3].W),
			)

		default:
			b3Assert(false, "Should never get here!")
		}

		distanceSq = Dot(closestPoint, closestPoint)

		if distanceSq >= oldDistanceSq {
			// No progress - reconstruct last simplex
			b3Assert(backup.Count != 0, "backup.Count != 0")
			simplex = backup
			break
		}

		// Build new tentative support point
		var searchDirection Vec3

		switch simplex.Count {
		case 1:
			// v = -A
			searchDirection = Neg(vs[0].W)

		case 2:
			// v = (AB x AO) x AB
			a := vs[0].W
			b := vs[1].W

			ab := Sub(b, a)

			searchDirection = Cross(Cross(ab, Neg(a)), ab)

		case 3:
			// v = AB x AC or v = AC x AB
			a := vs[0].W
			b := vs[1].W
			c := vs[2].W

			ab := Sub(b, a)
			ac := Sub(c, a)

			n := Cross(ab, ac)

			if Dot(n, a) < 0.0 {
				searchDirection = n
			} else {
				searchDirection = Neg(n)
			}

		default:
			b3Assert(false, "Should never get here!")
		}

		if LengthSquared(searchDirection) < 1000.0*fltMin {
			// The origin is probably contained by a line segment or triangle.
			// Thus the shapes are overlapped.
			var localPointA, localPointB Vec3
			b3ComputeWitnessPoints(&simplex, &localPointA, &localPointB)
			distanceOutput.PointA = localPointA
			distanceOutput.PointB = localPointB
			distanceOutput.Normal = Vec3Zero
			distanceOutput.Distance = 0.0
			distanceOutput.Iterations = iteration
			distanceOutput.SimplexCount = simplexIndex
			b3Validate(Distance(localPointA, localPointB) < fltEps, "Distance(localPointA, localPointB) < fltEps")
			return distanceOutput
		}

		normal = Neg(searchDirection)

		// Get new support points
		searchDirection1 := searchDirection
		indexA := b3GetProxySupport(&input.ProxyA, Neg(searchDirection1))
		supportA := input.ProxyA.Points[indexA]
		searchDirection2 := MulMV(mt, searchDirection)
		indexB := b3GetProxySupport(&input.ProxyB, searchDirection2)
		supportB := Add(MulMV(m, input.ProxyB.Points[indexB]), xf.P)

		// Save current simplex and add new vertex - this can fail if we detect cycling
		backup = simplex

		// Check for duplicate support points. This is the main termination criteria.
		duplicate := false
		for i := 0; i < simplex.Count; i++ {
			if vs[i].IndexA == indexA && vs[i].IndexB == indexB {
				duplicate = true
				break
			}
		}

		if duplicate {
			break
		}

		vs[simplex.Count].IndexA = indexA
		vs[simplex.Count].IndexB = indexB
		vs[simplex.Count].WA = supportA
		vs[simplex.Count].WB = supportB
		vs[simplex.Count].W = Sub(supportB, supportA)
		simplex.Count += 1
	}

	// Build witness points.
	var localPointA, localPointB Vec3
	b3ComputeWitnessPoints(&simplex, &localPointA, &localPointB)

	distanceOutput.PointA = localPointA
	distanceOutput.PointB = localPointB
	distanceOutput.Iterations = iteration
	distanceOutput.SimplexCount = simplexIndex

	normal = Normalize(normal)
	if !IsNormalized(normal) {
		// Treat as overlap
		distanceOutput.Distance = 0.0
		distanceOutput.Normal = Vec3Zero
		return distanceOutput
	}

	// Results stay in frame A
	distanceOutput.Distance = Distance(localPointA, localPointB)
	distanceOutput.Normal = normal

	// Apply radii if requested
	if input.UseRadii {
		rA := input.ProxyA.Radius
		rB := input.ProxyB.Radius
		distanceOutput.Distance = MaxFloat(0.0, distanceOutput.Distance-rA-rB)

		// Keep closest points on perimeter even if overlapped, this way the points move smoothly.
		distanceOutput.PointA = Add(distanceOutput.PointA, MulSV(rA, normal))
		distanceOutput.PointB = Sub(distanceOutput.PointB, MulSV(rB, normal))
	}

	// Simplex is useful, cache it.
	b3WriteCache(cache, &simplex)

	return distanceOutput
}

// Separation function:
// f(t) = (c2 + t * dp2 - c1 - t * dp1 ) * n

// Root finding : f(t) - target = 0
// (c2 + t * dp2 - c1 - t * dp1 ) * n - target = 0
// (c2 - c1) * n + t * (dp2 - dp1) * n - target = 0
// t = [target - (c2 - c1) * n] / [(dp2 - dp1) * n]
// t = (target - d) / [(dp2 - dp1) * n]

// ShapeCast performs a linear shape cast of shape B moving and shape A fixed.
// Determines the hit point, normal, and translation fraction in frame A.
func ShapeCast(input *ShapeCastPairInput) CastOutput {
	// Compute tolerance
	linearSlop := LinearSlop()
	totalRadius := input.ProxyA.Radius + input.ProxyB.Radius
	target := MaxFloat(linearSlop, totalRadius-linearSlop)
	tolerance := float32(float32(0.25) * linearSlop)

	b3Assert(target > tolerance, "target > tolerance")

	// Prepare input for distance query
	var cache SimplexCache

	alpha := float32(0.0)

	var distanceInput DistanceInput
	distanceInput.ProxyA = input.ProxyA
	distanceInput.ProxyB = input.ProxyB
	distanceInput.UseRadii = false

	// The whole cast runs in frame A. Advance the relative pose of B in float each iteration,
	// which keeps the math near the local origin and avoids re-relativizing world poses.
	distanceInput.Transform = input.Transform

	delta2 := input.TranslationB
	var distanceOutput DistanceOutput
	var output CastOutput
	output.TriangleIndex = NullIndex

	iteration := 0
	const maxIterations = 20

	for ; iteration < maxIterations; iteration++ {
		output.Iterations += 1

		distanceOutput = ShapeDistance(&distanceInput, &cache, nil)

		if distanceOutput.Distance < target+tolerance {
			if iteration == 0 {
				if input.CanEncroach && distanceOutput.Distance > 2.0*linearSlop {
					target = distanceOutput.Distance - linearSlop
				} else if input.CanEncroach && distanceOutput.Distance > 0.0 {
					// This is for box movers and can't normally be reached by capsule
					// movers or regular shape casts.

					// Near-target start without overlap: advance by first order while
					// retaining a rest separation. Sweeps that cannot consume the free
					// gap (receding, tangential, grazing) miss.
					retained := float32(float32(0.5) * linearSlop)
					needed := distanceOutput.Distance - retained
					approach := -Dot(delta2, distanceOutput.Normal)
					if approach <= MaxFloat(needed, 0.0) {
						// Moving away, no hit.
						return output
					}

					fraction := float32(0.0)
					if needed > 0.0 {
						fraction = needed / approach
					}
					if fraction >= input.MaxFraction {
						// Still no hit because the max fraction is small.
						return output
					}

					output.Fraction = fraction
					output.Point = MulAdd(distanceOutput.PointA, input.ProxyA.Radius, distanceOutput.Normal)
					output.Normal = distanceOutput.Normal
					output.Hit = true
					return output
				} else {
					// Initial overlap
					output.Hit = true

					// Compute a common point
					c1 := MulAdd(distanceOutput.PointA, input.ProxyA.Radius, distanceOutput.Normal)
					c2 := MulAdd(distanceOutput.PointB, -input.ProxyB.Radius, distanceOutput.Normal)
					output.Point = Lerp(c1, c2, 0.5)
					return output
				}
			} else {
				// Logging for bad input data
				if distanceOutput.Distance > 0.0 && !IsNormalized(distanceOutput.Normal) {
					for i := 0; i < len(input.ProxyA.Points); i++ {
						p := input.ProxyA.Points[i]
						b3Log("pointA[%d] = {%.9f, %.9f, %.9f}", i, p.X, p.Y, p.Z)
					}
					b3Log("radiusA = %.9f", input.ProxyA.Radius)

					for i := 0; i < len(input.ProxyB.Points); i++ {
						p := input.ProxyB.Points[i]
						b3Log("pointB[%d] = {%.9f, %.9f, %.9f}", i, p.X, p.Y, p.Z)
					}
					b3Log("radiusB = %.9f", input.ProxyB.Radius)

					{
						xf := input.Transform
						b3Log("transform = {{%.9f, %.9f, %.9f}, {{%.9f, %.9f, %.9f}, %.9f}", xf.P.X, xf.P.Y, xf.P.Z, xf.Q.V.X,
							xf.Q.V.Y, xf.Q.V.Z, xf.Q.S)
					}

					{
						t := input.TranslationB
						b3Log("t = {%.9f, %.9f, %.9f}", t.X, t.Y, t.Z)
					}

					b3Log("maxFraction = %.9f, canEncroach = %t", input.MaxFraction, input.CanEncroach)

					// Numerical problem. Likely extreme input.
					return output
				}

				output.Fraction = alpha
				output.Point = MulAdd(distanceOutput.PointA, input.ProxyA.Radius, distanceOutput.Normal)
				output.Normal = distanceOutput.Normal
				output.Hit = true
				return output
			}
		}

		b3Assert(distanceOutput.Distance > 0.0, "distanceOutput.Distance > 0.0")
		b3Assert(IsNormalized(distanceOutput.Normal), "IsNormalized(distanceOutput.Normal)")

		// Check if shapes are approaching each other
		denominator := Dot(delta2, distanceOutput.Normal)
		if denominator >= 0.0 {
			// Miss
			return output
		}

		// Advance sweep
		alpha += (target - distanceOutput.Distance) / denominator
		if alpha >= input.MaxFraction {
			// Success!
			return output
		}

		distanceInput.Transform.P = MulAdd(input.Transform.P, alpha, delta2)
	}

	// Failure!
	return output
}

// GetSweepTransform evaluates the transform sweep at a specific time.
func GetSweepTransform(sweep *Sweep, time float32) Transform {
	var transform Transform
	transform.Q = NLerp(sweep.Q1, sweep.Q2, time)
	transform.P = Sub(Lerp(sweep.C1, sweep.C2, time), RotateVector(transform.Q, sweep.LocalCenter))
	return transform
}

func b3GetFinalSweepTransform(sweep *Sweep) Transform {
	var transform Transform
	transform.Q = sweep.Q2
	transform.P = Sub(sweep.C2, RotateVector(transform.Q, sweep.LocalCenter))
	return transform
}

func b3UniqueCount(vertexCount int, vertices *[3]int) int {
	b3Assert(1 <= vertexCount && vertexCount <= 3, "1 <= vertexCount && vertexCount <= 3")

	switch vertexCount {
	case 1:
		return 1

	case 2:
		if vertices[0] != vertices[1] {
			return 2
		}
		return 1

	case 3:
		if vertices[0] != vertices[1] && vertices[0] != vertices[2] && vertices[1] != vertices[2] {
			// All different
			return 3
		}

		if vertices[0] == vertices[1] && vertices[0] == vertices[2] && vertices[1] == vertices[2] {
			// All equal
			return 1
		}

		return 2

	default:
		b3Assert(false, "Should never get here!")
	}

	return 0
}

// This checks if the cross product of two edges switches direction.
func b3CheckFastEdges(xfA Transform, localEdgeA Vec3, xfB Transform, localEdgeB Vec3, axis0 Vec3) bool {
	// By taking the local witness axes we make sure that we
	// get the correct orientations (e.g. if one axis was flipped)!
	edgeA := RotateVector(xfA.Q, localEdgeA)
	edgeB := RotateVector(xfB.Q, localEdgeB)
	axis := Cross(edgeA, edgeB)
	return Dot(axis, axis0) < 0.0
}

type b3SeparationType int

const (
	b3SeparationUnknown b3SeparationType = iota
	b3SeparationVertices
	b3SeparationEdges
	b3SeparationFaceA
	b3SeparationFaceB
)

type b3SeparationFunction struct {
	proxyA *ShapeProxy
	proxyB *ShapeProxy
	sweepA Sweep
	sweepB Sweep

	// These are associated with different bodies depending on the separation function type.
	// It could be two local vectors/points on the same body (for example, both on bodyA).
	witness1 Vec3
	witness2 Vec3

	sepType b3SeparationType
}

func b3MakeSeparationFunction(cache SimplexCache, proxyA *ShapeProxy, sweepA *Sweep, proxyB *ShapeProxy, sweepB *Sweep, worldNormal Vec3, t1 float32) b3SeparationFunction {
	b3Assert(1 <= cache.Count && cache.Count <= 3, "1 <= cache.Count && cache.Count <= 3")
	b3Validate(IsNormalized(worldNormal), "IsNormalized(worldNormal)")

	var fcn b3SeparationFunction
	fcn.proxyA = proxyA
	fcn.proxyB = proxyB
	fcn.sweepA = *sweepA
	fcn.sweepB = *sweepB
	fcn.sepType = b3SeparationUnknown

	indexA := [3]int{int(cache.IndexA[0]), int(cache.IndexA[1]), int(cache.IndexA[2])}
	indexB := [3]int{int(cache.IndexB[0]), int(cache.IndexB[1]), int(cache.IndexB[2])}

	uniqueCountA := b3UniqueCount(int(cache.Count), &indexA)
	uniqueCountB := b3UniqueCount(int(cache.Count), &indexB)

	xfA1 := GetSweepTransform(sweepA, t1)
	xfB1 := GetSweepTransform(sweepB, t1)

	qA := xfA1.Q
	qB := xfB1.Q

	// Minimize round-off
	deltaP := Sub(xfB1.P, xfA1.P)

	switch cache.Count {
	case 1:
		// Witness is the world space direction
		fcn.sepType = b3SeparationVertices
		fcn.witness1 = worldNormal

	case 2:
		if uniqueCountA == 2 && uniqueCountB == 2 {
			// Edge/Edge
			vA1 := proxyA.Points[indexA[0]]
			localEdgeA := Sub(proxyA.Points[indexA[1]], vA1)
			localEdgeA = Normalize(localEdgeA)
			edgeA := RotateVector(qA, localEdgeA)

			vB1 := proxyB.Points[indexB[0]]
			localEdgeB := Sub(proxyB.Points[indexB[1]], vB1)
			localEdgeB = Normalize(localEdgeB)
			edgeB := RotateVector(qB, localEdgeB)

			axis := Cross(edgeA, edgeB)
			lengthSquared := LengthSquared(axis)

			// Skip near parallel edges: |e1 x e1| = sin(alpha) * |e1| * |e2|
			const kToleranceSquared float32 = 0.05 * 0.05
			if lengthSquared < kToleranceSquared {
				// The axis is not safe to normalize so we use a world axis instead!
				fcn.sepType = b3SeparationVertices
				fcn.witness1 = worldNormal
			} else {
				delta := Add(Sub(RotateVector(qB, vB1), RotateVector(qA, vA1)), deltaP)
				if Dot(delta, axis) < 0.0 {
					// Make axis point from A to B
					axis = Neg(axis)
					localEdgeB = Neg(localEdgeB)
				}

				// Check for possible sign flip in edge/edge cross product
				xfA2 := b3GetFinalSweepTransform(sweepA)
				xfB2 := b3GetFinalSweepTransform(sweepB)
				fastEdges := b3CheckFastEdges(xfA2, localEdgeA, xfB2, localEdgeB, axis)
				if fastEdges {
					// Not safe to use local edges, fall back to initial world space axis instead
					fcn.sepType = b3SeparationVertices
					fcn.witness1 = Normalize(axis)
				} else {
					// Edge cross product is safe. This converges faster than a fixed axis.
					fcn.sepType = b3SeparationEdges
					fcn.witness1 = localEdgeA
					fcn.witness2 = localEdgeB
				}
			}
		} else {
			b3Validate(IsNormalized(worldNormal), "IsNormalized(worldNormal)")

			// Vertex versus edge, use world axis witness
			fcn.sepType = b3SeparationVertices
			fcn.witness1 = worldNormal
		}

	case 3:
		if uniqueCountA == 3 {
			vA1 := proxyA.Points[indexA[0]]
			vA2 := proxyA.Points[indexA[1]]
			vA3 := proxyA.Points[indexA[2]]
			localAxisA := Cross(Sub(vA2, vA1), Sub(vA3, vA1))
			localAxisA = Normalize(localAxisA)
			axisA := RotateVector(qA, localAxisA)

			localPointA := MulSV(float32(1.0)/float32(3.0), Add(Add(vA1, vA2), vA3))
			localPointB := proxyB.Points[indexB[0]]
			delta := Add(Sub(RotateVector(qB, localPointB), RotateVector(qA, localPointA)), deltaP)

			if Dot(delta, axisA) < 0.0 {
				// Make axis point from A to B
				localAxisA = Neg(localAxisA)
			}

			// Witness is the local plane of faceA
			fcn.sepType = b3SeparationFaceA
			fcn.witness1 = localAxisA
			fcn.witness2 = localPointA
		} else if uniqueCountB == 3 {
			vB1 := proxyB.Points[indexB[0]]
			vB2 := proxyB.Points[indexB[1]]
			vB3 := proxyB.Points[indexB[2]]
			localAxisB := Cross(Sub(vB2, vB1), Sub(vB3, vB1))
			localAxisB = Normalize(localAxisB)
			axisB := RotateVector(qB, localAxisB)

			localPointA := proxyA.Points[indexA[0]]
			localPointB := MulSV(float32(1.0)/float32(3.0), Add(Add(vB1, vB2), vB3))
			delta := Sub(Sub(RotateVector(qA, localPointA), RotateVector(qB, localPointB)), deltaP)

			if Dot(delta, axisB) < 0.0 {
				// Make axis point from B to A
				localAxisB = Neg(localAxisB)
			}

			// Witness is the local plane of faceB
			fcn.sepType = b3SeparationFaceB
			fcn.witness1 = localAxisB
			fcn.witness2 = localPointB
		} else {
			b3Assert(uniqueCountA == 2 && uniqueCountB == 2, "uniqueCountA == 2 && uniqueCountB == 2")

			if indexA[0] == indexA[1] {
				// Make first two indices are unique
				indexA[1] = indexA[2]
				b3Assert(indexA[0] != indexA[1], "indexA[0] != indexA[1]")
			}

			vA1 := proxyA.Points[indexA[0]]
			vA2 := proxyA.Points[indexA[1]]
			localEdgeA := Normalize(Sub(vA2, vA1))
			edgeA := RotateVector(qA, localEdgeA)

			if indexB[0] == indexB[1] {
				// Make first two indices are unique
				indexB[1] = indexB[2]
				b3Assert(indexB[0] != indexB[1], "indexB[0] != indexB[1]")
			}

			vB1 := proxyB.Points[indexB[0]]
			vB2 := proxyB.Points[indexB[1]]
			localEdgeB := Normalize(Sub(vB2, vB1))
			edgeB := RotateVector(qB, localEdgeB)

			axis := Cross(edgeA, edgeB)
			lengthSquared := LengthSquared(axis)

			// Skip near parallel edges: |e1 x e1| = sin(alpha) * |e1| * |e2|
			const kToleranceSquared float32 = 0.005 * 0.005
			if lengthSquared < kToleranceSquared {
				// The axis is not safe to normalize so we use a world axis instead!
				fcn.sepType = b3SeparationVertices
				fcn.witness1 = worldNormal
			} else {
				delta := Add(Sub(RotateVector(qB, vB1), RotateVector(qA, vA1)), deltaP)
				if Dot(delta, axis) < 0.0 {
					// Make axis point from A to B
					axis = Neg(axis)
					localEdgeB = Neg(localEdgeB)
				}

				// Check for possible sign flip in edge/edge cross product
				xfA2 := b3GetFinalSweepTransform(sweepA)
				xfB2 := b3GetFinalSweepTransform(sweepB)
				fastEdges := b3CheckFastEdges(xfA2, localEdgeA, xfB2, localEdgeB, axis)
				if fastEdges {
					// Not safe to use local edges, fall back to initial world space axis instead
					fcn.sepType = b3SeparationVertices
					fcn.witness1 = Normalize(axis)
				} else {
					// Edge cross product is safe. This converges faster than a fixed axis.
					fcn.sepType = b3SeparationEdges
					fcn.witness1 = localEdgeA
					fcn.witness2 = localEdgeB
				}
			}
		}

	default:
		b3Assert(false, "Should never get here!")
	}

	return fcn
}

func b3FindMinSeparation(fcn *b3SeparationFunction, indexA, indexB *int, t float32) float32 {
	xfA := GetSweepTransform(&fcn.sweepA, t)
	xfB := GetSweepTransform(&fcn.sweepB, t)

	switch fcn.sepType {
	case b3SeparationVertices:
		axis := fcn.witness1

		localAxisA := InvRotateVector(xfA.Q, axis)
		localAxisB := InvRotateVector(xfB.Q, Neg(axis))

		*indexA = b3GetPointSupport(fcn.proxyA.Points, localAxisA)
		*indexB = b3GetPointSupport(fcn.proxyB.Points, localAxisB)

		deltaP := Sub(xfB.P, xfA.P)
		localPointA := fcn.proxyA.Points[*indexA]
		localPointB := fcn.proxyB.Points[*indexB]
		delta := Add(Sub(RotateVector(xfB.Q, localPointB), RotateVector(xfA.Q, localPointA)), deltaP)
		return Dot(delta, axis)

	case b3SeparationEdges:
		edgeA := RotateVector(xfA.Q, fcn.witness1)
		edgeB := RotateVector(xfB.Q, fcn.witness2)
		axis := Cross(edgeA, edgeB)
		b3Assert(axis.X != 0.0 || axis.Y != 0.0 || axis.Z != 0.0, "axis != 0")
		axis = Normalize(axis)

		axisA := InvRotateVector(xfA.Q, axis)
		*indexA = b3GetPointSupport(fcn.proxyA.Points, axisA)

		axisB := InvRotateVector(xfB.Q, axis)
		*indexB = b3GetPointSupport(fcn.proxyB.Points, Neg(axisB))

		deltaP := Sub(xfB.P, xfA.P)
		localPointA := fcn.proxyA.Points[*indexA]
		localPointB := fcn.proxyB.Points[*indexB]
		delta := Add(Sub(RotateVector(xfB.Q, localPointB), RotateVector(xfA.Q, localPointA)), deltaP)

		return Dot(delta, axis)

	case b3SeparationFaceA:
		normal := RotateVector(xfA.Q, fcn.witness1)
		*indexA = -1
		pointA := TransformPoint(xfA, fcn.witness2)

		axisB := InvRotateVector(xfB.Q, normal)
		*indexB = b3GetPointSupport(fcn.proxyB.Points, Neg(axisB))
		pointB := TransformPoint(xfB, fcn.proxyB.Points[*indexB])

		return Dot(Sub(pointB, pointA), normal)

	case b3SeparationFaceB:
		normal := RotateVector(xfB.Q, fcn.witness1)

		axisA := InvRotateVector(xfA.Q, normal)
		*indexA = b3GetPointSupport(fcn.proxyA.Points, Neg(axisA))
		pointA := TransformPoint(xfA, fcn.proxyA.Points[*indexA])

		*indexB = -1
		pointB := TransformPoint(xfB, fcn.witness2)

		return Dot(Sub(pointA, pointB), normal)

	default:
		b3Assert(false, "Should never get here!")
	}

	return 0.0
}

func b3EvaluateSeparation(fcn *b3SeparationFunction, index1, index2 int, beta float32) float32 {
	transform1 := GetSweepTransform(&fcn.sweepA, beta)
	transform2 := GetSweepTransform(&fcn.sweepB, beta)

	switch fcn.sepType {
	case b3SeparationVertices:
		axis := fcn.witness1

		point1 := TransformPoint(transform1, fcn.proxyA.Points[index1])
		point2 := TransformPoint(transform2, fcn.proxyB.Points[index2])

		return Dot(Sub(point2, point1), axis)

	case b3SeparationEdges:
		edge1 := RotateVector(transform1.Q, fcn.witness1)
		edge2 := RotateVector(transform2.Q, fcn.witness2)
		axis := Cross(edge1, edge2)
		axis = Normalize(axis)

		point1 := TransformPoint(transform1, fcn.proxyA.Points[index1])
		point2 := TransformPoint(transform2, fcn.proxyB.Points[index2])

		return Dot(Sub(point2, point1), axis)

	case b3SeparationFaceA:
		axis := RotateVector(transform1.Q, fcn.witness1)

		point1 := TransformPoint(transform1, fcn.witness2)
		point2 := TransformPoint(transform2, fcn.proxyB.Points[index2])

		return Dot(Sub(point2, point1), axis)

	case b3SeparationFaceB:
		axis := RotateVector(transform2.Q, fcn.witness1)

		point1 := TransformPoint(transform1, fcn.proxyA.Points[index1])
		point2 := TransformPoint(transform2, fcn.witness2)

		return Dot(Sub(point1, point2), axis)

	default:
		b3Assert(false, "Should never get here!")
	}

	return 0.0
}

func b3ForceFixedAxis(fcn *b3SeparationFunction, beta float32) {
	b3Assert(fcn.sepType == b3SeparationEdges, "fcn.sepType == b3SeparationEdges")

	transform1 := GetSweepTransform(&fcn.sweepA, beta)
	transform2 := GetSweepTransform(&fcn.sweepB, beta)

	edge1 := RotateVector(transform1.Q, fcn.witness1)
	edge2 := RotateVector(transform2.Q, fcn.witness2)
	axis := Cross(edge1, edge2)
	axis = Normalize(axis)

	fcn.sepType = b3SeparationVertices
	fcn.witness1 = axis
	fcn.witness2 = Vec3Zero
}

// TimeOfImpact computes the upper bound on time before two shapes penetrate using root finding.
func TimeOfImpact(input *TOIInput) TOIOutput {
	var output TOIOutput

	// Set these to invalid values so they can be validated on exit
	output.State = TOIStateUnknown
	output.Fraction = -1.0

	sweepA := input.SweepA
	sweepB := input.SweepB

	// Shift to origin
	origin := sweepA.C1
	sweepA.C1 = Vec3Zero
	sweepA.C2 = Sub(sweepA.C2, origin)
	sweepB.C1 = Sub(sweepB.C1, origin)
	sweepB.C2 = Sub(sweepB.C2, origin)

	proxyA := input.ProxyA
	proxyB := input.ProxyB

	maxPushBackIterations := len(proxyA.Points) + len(proxyB.Points)
	tMax := input.MaxFraction

	// Setup target distance and tolerance
	linearSlop := LinearSlop()
	totalRadius := proxyA.Radius + proxyB.Radius

	// Bring it to just touch then the contact will be made rigid in the solver.
	target := MaxFloat(linearSlop, totalRadius)
	tolerance := float32(float32(0.25) * linearSlop)
	b3Assert(target > tolerance, "target > tolerance")

	t1 := float32(0.0)
	const maxIterations = 25
	distanceIterations := 0

	// Prepare input for distance query.
	var cache SimplexCache
	var distanceInput DistanceInput
	distanceInput.ProxyA = proxyA
	distanceInput.ProxyB = proxyB
	distanceInput.UseRadii = false

	// The outer loop progressively attempts to compute new separating axes.
	// This loop terminates when an axis is repeated (no progress is made).
	for {
		// Get the distance between shapes. We can also use the results to get a separating axis.
		xfA := GetSweepTransform(&sweepA, t1)
		xfB := GetSweepTransform(&sweepB, t1)
		distanceInput.Transform = InvMulTransforms(xfA, xfB)
		distanceOutput := ShapeDistance(&distanceInput, &cache, nil)
		output.Distance = distanceOutput.Distance

		// The distance query runs in frame A, project the witness data back to the shifted world
		worldNormal := RotateVector(xfA.Q, distanceOutput.Normal)
		worldPointA := TransformPoint(xfA, distanceOutput.PointA)
		worldPointB := TransformPoint(xfA, distanceOutput.PointB)

		output.DistanceIterations += 1
		distanceIterations += 1

		// If the shapes are overlapped, we give up on continuous collision.
		if distanceOutput.Distance <= 0.0 {
			output.State = TOIStateOverlapped
			output.Fraction = 0.0

			// Averaged hit point
			pA := MulAdd(worldPointA, proxyA.Radius, worldNormal)
			pB := MulAdd(worldPointB, -proxyB.Radius, worldNormal)
			output.Point = Lerp(pA, pB, 0.5)
			output.Point = Add(output.Point, origin)
			output.Normal = worldNormal

			break
		}

		if distanceOutput.Distance <= target+tolerance {
			// Success!
			output.State = TOIStateHit

			// Averaged hit point
			pA := MulAdd(worldPointA, proxyA.Radius, worldNormal)
			pB := MulAdd(worldPointB, -proxyB.Radius, worldNormal)
			output.Point = Lerp(pA, pB, 0.5)
			output.Point = Add(output.Point, origin)
			output.Normal = worldNormal
			output.Fraction = t1
			break
		}

		if distanceIterations == maxIterations {
			// Progress too slow. This can happen when a capsule rotates around a
			// triangle vertex.
			output.State = TOIStateFailed
			output.Fraction = t1

			// Averaged hit point
			pA := MulAdd(worldPointA, input.ProxyA.Radius, worldNormal)
			pB := MulAdd(worldPointB, -input.ProxyB.Radius, worldNormal)
			output.Point = Lerp(pA, pB, 0.5)
			output.Point = Add(output.Point, origin)
			output.Normal = worldNormal
			break
		}

		// Initialize the separating axis.
		function := b3MakeSeparationFunction(cache, &proxyA, &sweepA, &proxyB, &sweepB, worldNormal, t1)

		// Compute the TOI on the separating axis. We do this by successively resolving the deepest point.
		done := false
		t2 := tMax
		pushBackIterations := 0
		for {
			var indexA, indexB int
			s2 := b3FindMinSeparation(&function, &indexA, &indexB, t2)

			// Is the final configuration separated?
			if s2-target > tolerance {
				// Success!
				output.State = TOIStateSeparated
				output.Fraction = input.MaxFraction
				done = true
				break
			}

			// Has the separation reached tolerance?
			if s2 >= target-tolerance {
				// Advance the sweeps
				t1 = t2
				break
			}

			// Compute the initial separation of the witness points
			s1 := b3EvaluateSeparation(&function, indexA, indexB, t1)

			// Check for overlap. This might happen if the root finder runs out of iterations.
			if s1 < target-tolerance {
				// Failed!
				b3Validate(false, "s1 < target - tolerance")
				output.State = TOIStateFailed
				output.Fraction = t1
				done = true
				break
			}

			// Has the separation reached tolerance?
			if s1 <= target+tolerance {
				// Success! t1 should hold the TOI (could be 0.0)
				output.State = TOIStateHit
				output.Fraction = t1
				done = true
				break
			}

			// Compute 1D root of: f(x) - target = 0
			rootIterationCount := 0
			const maxRootIterations = 50
			a1 := t1
			a2 := t2
			for {
				// Use a mix of false position and bisection.
				var t float32
				if (rootIterationCount & 1) != 0 {
					// False position to improve convergence.
					t = a1 + (target-s1)*(a2-a1)/(s2-s1)
				} else {
					// Bisection to guarantee progress.
					t = 0.5 * (a1 + a2)
				}

				output.RootIterations += 1
				rootIterationCount += 1

				s := b3EvaluateSeparation(&function, indexA, indexB, t)

				// Has the separation reached tolerance?
				if AbsFloat(s-target) <= tolerance {
					// t2 holds a tentative value for t1
					t2 = t
					break
				}

				// Ensure we continue to bracket the root.
				if s > target {
					a1 = t
					s1 = s
				} else {
					a2 = t
					s2 = s
				}

				if rootIterationCount == maxRootIterations {
					b3Validate(false, "rootIterationCount == maxRootIterations")
					break
				}
			}

			// Restart the inner loop if we have a failing edge case.
			if rootIterationCount == maxRootIterations-1 && function.sepType == b3SeparationEdges {
				b3Validate(false, "edge separation root finder fallback")

				rootIterationCount = 0
				t2 = input.MaxFraction
				b3ForceFixedAxis(&function, t1)
				b3Assert(function.sepType != b3SeparationEdges, "function.sepType != b3SeparationEdges")
			}

			output.PushBackIterations += 1
			pushBackIterations += 1

			if pushBackIterations == maxPushBackIterations {
				break
			}
		}

		if done {
			// Averaged hit point
			pA := MulAdd(worldPointA, input.ProxyA.Radius, worldNormal)
			pB := MulAdd(worldPointB, -input.ProxyB.Radius, worldNormal)
			output.Point = Lerp(pA, pB, 0.5)
			output.Point = Add(output.Point, origin)
			output.Normal = worldNormal
			break
		}
	}

	// It is expected that the state and fraction are set before reaching this
	b3Assert(output.State != TOIStateUnknown, "output.State != TOIStateUnknown")
	b3Assert(output.Fraction >= 0.0, "output.Fraction >= 0.0")

	return output
}
