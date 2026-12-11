// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "math"

// ---- Wide SAT (src/convex_manifold_wide.inl with B3_SIMD_WIDTH = 4) ----

const (
	b3SIMDWidth4        = 4
	b3HullBitCount      = 7
	b3ParallelTol       = float32(1e-4)
	b3EdgeProbeMinTests = 10

	b3HullNE = MaxHullEdges + b3SIMDWidth4
	b3HullNF = MaxHullFaces + b3SIMDWidth4
	b3HullNV = MaxHullVertices + b3SIMDWidth4
)

func b3RoundUpToSIMDWidth4(count int) int {
	return (count + b3SIMDWidth4 - 1) &^ (b3SIMDWidth4 - 1)
}

func b3ConvexHullSoaStride(count int) int {
	return (count + 7) &^ 7
}

// b3NegativeTransformFromSoAW4Scalar is the pure-Go fallback for 4-wide SoA negative transform.
func b3NegativeTransformFromSoAW4Scalar(R Matrix3, p Vec3, inX, inY, inZ []float32, n int, outX, outY, outZ []float32, isPoint bool) {
	r0 := b3Vec3W4{b3SplatW4(R.CX.X), b3SplatW4(R.CY.X), b3SplatW4(R.CZ.X)}
	r1 := b3Vec3W4{b3SplatW4(R.CX.Y), b3SplatW4(R.CY.Y), b3SplatW4(R.CZ.Y)}
	r2 := b3Vec3W4{b3SplatW4(R.CX.Z), b3SplatW4(R.CY.Z), b3SplatW4(R.CZ.Z)}

	t := b3Vec3W4{b3ZeroW4(), b3ZeroW4(), b3ZeroW4()}
	if isPoint {
		t = b3SplatVW4(p)
	}

	for i := 0; i < n; i += b3SIMDWidth4 {
		v := b3LoadVW4(inX[i:], inY[i:], inZ[i:])

		out := b3Vec3W4{b3DotW4(r0, v), b3DotW4(r1, v), b3DotW4(r2, v)}

		if isPoint {
			out = b3AddVW4(out, t)
		}

		b3StoreVW4(outX[i:], outY[i:], outZ[i:], b3NegVW4(out))
	}
}

// b3GetSupportWideW4Scalar is the pure-Go fallback for 4-wide SoA support query.
func b3GetSupportWideW4Scalar(normal Vec3, vx, vy, vz []float32, n int, bias float32) int {
	normalW := b3SplatVW4(normal)
	biasV := b3SplatW4(bias)

	minValue := b3SplatW4(float32(math.Inf(1)))

	for i := 0; i < n; i += b3SIMDWidth4 {
		v := b3LoadVW4(vx[i:], vy[i:], vz[i:])
		d := b3DotW4(normalW, v)

		value := b3SubW4(biasV, d)
		augmentedValue := b3EmbedIndexW4(value, i, b3HullBitCount)
		minValue = b3MinW4(minValue, augmentedValue)
	}

	return b3MinIndexW4(minValue, b3HullBitCount)
}

// b3GetSupportWideW4 computes SIMD support point using a SoA vertex array padded with repeats of vertex 0.
func b3GetSupportWideW4(normal Vec3, vx, vy, vz []float32, n int, bias float32, support *float32, vertexIndex *int) {
	vi := b3GetSupportWideW4Idx(normal, vx, vy, vz, n, bias)
	*vertexIndex = vi
	*support = float32(normal.X*vx[vi]) + float32(normal.Y*vy[vi]) + float32(normal.Z*vz[vi])
}

func b3GetFaceSeparationW4(direction Vec3, planeSeparation float32, vx, vy, vz []float32, n int, center, extents Vec3, vertexIndex *int) float32 {
	bias := Dot(direction, center) + float32(1.0625*Dot(Abs(direction), extents))
	var support float32
	b3GetSupportWideW4(direction, vx, vy, vz, n, bias, &support, vertexIndex)
	return planeSeparation - support
}

// b3GetFaceDotsW4Scalar is the pure-Go fallback for 4-wide SoA face normal dots.
func b3GetFaceDotsW4Scalar(nx, ny, nz []float32, wideFaceCount int, d Vec3, dots []float32) {
	dW := b3SplatVW4(d)
	for i := 0; i < wideFaceCount; i += b3SIMDWidth4 {
		m := b3DotW4(b3LoadVW4(nx[i:], ny[i:], nz[i:]), dW)
		b3StoreW4(dots[i:], m)
	}
}

// b3GetFaceDotsW4 computes dot(n, d) for all face normals n of the hull, padded to the SIMD width.
func b3GetFaceDotsW4(hull *HullData, d Vec3, dots []float32) {
	faceStride := b3ConvexHullSoaStride(int(hull.FaceCount))
	soaNormals := GetHullSoaNormals(hull)
	nx := soaNormals[0:faceStride]
	ny := soaNormals[faceStride : 2*faceStride]
	nz := soaNormals[2*faceStride : 3*faceStride]

	wideFaceCount := b3RoundUpToSIMDWidth4(int(hull.FaceCount))
	b3GetFaceDotsSoAW4(nx, ny, nz, wideFaceCount, d, dots)
}

// b3TestEdgeCandidateSorted implements the inscribed sphere edge culling test.
func b3TestEdgeCandidateSorted(a1, a2, c, bound float32) int {
	hi := MaxFloat(a1, a2)
	lo := MinFloat(a1, a2)
	exterior := 0
	if hi >= bound {
		exterior = 1
	}

	u := lo - float32(c*hi)
	maxIsInterior := 0
	if u >= 0.0 {
		maxIsInterior = 1
	}

	s := 1.0 - float32(c*c)
	boundTerm := (bound - hi) * (bound + hi)
	lhs := u * u
	rhs := boundTerm * s
	maxBeatsBound := 0
	if lhs >= rhs {
		maxBeatsBound = 1
	}

	nearlyParallel := 0
	if s < b3ParallelTol {
		nearlyParallel = 1
	}

	interior := maxIsInterior & (maxBeatsBound | nearlyParallel)
	return exterior | interior
}

// b3GetFacePlaneSeparationsW4 computes dot(n, otherCenter) - offset for all faces of the hull.
func b3GetFacePlaneSeparationsW4(hull *HullData, otherCenter Vec3, separations []float32) {
	b3GetFaceDotsW4(hull, otherCenter, separations)

	planes := GetHullPlanes(hull)
	faceCount := int(hull.FaceCount)
	for i := 0; i < faceCount; i++ {
		separations[i] -= planes[i].Offset
	}
}

func b3FilterEdgeCandidates(hull *HullData, planeSeparations []float32, bound float32, edgeIndices []int, count int) int {
	halfEdges := GetHullEdges(hull)
	cosines := GetHullEdgeCosines(hull)
	keptCount := 0

	for k := 0; k < count; k++ {
		i := edgeIndices[k]
		i1 := int(halfEdges[i].Face)
		i2 := int(halfEdges[i+1].Face)
		c := cosines[i>>1]
		edgeIndices[keptCount] = i
		keptCount += b3TestEdgeCandidateSorted(planeSeparations[i1], planeSeparations[i2], c, bound)
	}

	return keptCount
}

// b3ComputeSeparatingAxisW4 performs the 4-wide SIMD separating axis test between two hulls.
func b3ComputeSeparatingAxisW4(hullA, hullB *HullData, xfB Transform, earlyReturn bool) b3AxisQuery {
	R := MakeMatrixFromQuat(xfB.Q)
	invR := Transpose(R)

	speculativeDistance := SpeculativeDistance()
	negInf := float32(math.Inf(-1))

	res := b3AxisQuery{
		faceA: b3SeparatingAxis{
			normal:     Vec3Zero,
			separation: negInf,
			indexA:     NullIndex,
			indexB:     NullIndex,
			axisType:   FaceAxisA,
		},
		faceB: b3SeparatingAxis{
			normal:     Vec3Zero,
			separation: negInf,
			indexA:     NullIndex,
			indexB:     NullIndex,
			axisType:   FaceAxisB,
		},
		edge: b3SeparatingAxis{
			normal:     Vec3Zero,
			separation: negInf,
			indexA:     NullIndex,
			indexB:     NullIndex,
			axisType:   EdgePairAxis,
		},
		separatedFeature: InvalidAxis,
	}

	faceCountA := int(hullA.FaceCount)
	planesA := GetHullPlanes(hullA)

	vertexStrideB := b3ConvexHullSoaStride(int(hullB.VertexCount))
	soaVertsB := GetHullSoaVertices(hullB)
	vxB := soaVertsB[0:vertexStrideB]
	vyB := soaVertsB[vertexStrideB : 2*vertexStrideB]
	vzB := soaVertsB[2*vertexStrideB : 3*vertexStrideB]
	wideVertexCountB := b3RoundUpToSIMDWidth4(int(hullB.VertexCount))

	cB := AABBCenter(hullB.AABB)
	hB := AABBExtents(hullB.AABB)

	deltaCenter := Sub(Add(MulMV(R, hullB.Center), xfB.P), hullA.Center)
	centerDistance := Length(deltaCenter)
	radius := hullA.InnerRadius + hullB.InnerRadius

	// Adjust the radius to ensure the best axis isn't skipped.
	radiusBound := radius - (LinearSlop() + float32(0.001*(centerDistance+radius)))

	// Compute dot(normalA, centerDelta) for all face normals of hullA.
	var dotA [b3HullNF]float32
	b3GetFaceDotsW4(hullA, deltaCenter, dotA[:])

	// Find the face of hullA that most aligns with centerDelta.
	seedIndexA := 0
	maxDotA := dotA[0]
	for i := 1; i < faceCountA; i++ {
		if dotA[i] > maxDotA {
			maxDotA = dotA[i]
			seedIndexA = i
		}
	}

	// Use the seed to get a lower bound on the separation for the faces of hullA.
	floorA := negInf
	seedSeparationA := negInf
	seedVertexB := 0
	if earlyReturn {
		plane := planesA[seedIndexA]
		direction := Neg(MulMV(invR, plane.Normal))
		planeSeparation := Dot(plane.Normal, xfB.P) - plane.Offset
		seedSeparationA = b3GetFaceSeparationW4(direction, planeSeparation, vxB, vyB, vzB, wideVertexCountB, cB, hB, &seedVertexB)
		floorA = MinFloat(seedSeparationA, speculativeDistance)
	}

	// Test A's face planes against B's vertices.
	for i := 0; i < faceCountA; i++ {
		if dotA[i]-radiusBound < MaxFloat(floorA, res.faceA.separation) {
			continue
		}

		plane := planesA[i]
		vertexIndex := seedVertexB
		separation := seedSeparationA

		if !earlyReturn || i != seedIndexA {
			direction := Neg(MulMV(invR, plane.Normal))
			planeSeparation := Dot(plane.Normal, xfB.P) - plane.Offset
			separation = b3GetFaceSeparationW4(direction, planeSeparation, vxB, vyB, vzB, wideVertexCountB, cB, hB, &vertexIndex)
		}

		if separation > res.faceA.separation {
			res.faceA.normal = plane.Normal
			res.faceA.separation = separation
			res.faceA.indexA = i
			res.faceA.indexB = vertexIndex
			if separation > speculativeDistance && earlyReturn {
				res.separatedFeature = FaceAxisA
				return res
			}
		}
	}

	b3Validate(res.faceA.indexA != NullIndex, "res.faceA.indexA != NullIndex")

	faceCountB := int(hullB.FaceCount)
	planesB := GetHullPlanes(hullB)

	vertexStrideA := b3ConvexHullSoaStride(int(hullA.VertexCount))
	soaVertsA := GetHullSoaVertices(hullA)
	vxA := soaVertsA[0:vertexStrideA]
	vyA := soaVertsA[vertexStrideA : 2*vertexStrideA]
	vzA := soaVertsA[2*vertexStrideA : 3*vertexStrideA]
	wideVertexCountA := b3RoundUpToSIMDWidth4(int(hullA.VertexCount))

	cA := AABBCenter(hullA.AABB)
	hA := AABBExtents(hullA.AABB)

	// Find the face of hullB that most aligns with the vector pointing from centerB to centerA.
	var dotB [b3HullNF]float32
	b3GetFaceDotsW4(hullB, Neg(MulMV(invR, deltaCenter)), dotB[:])

	seedIndexB := 0
	maxDotB := dotB[0]
	for i := 1; i < faceCountB; i++ {
		if dotB[i] > maxDotB {
			maxDotB = dotB[i]
			seedIndexB = i
		}
	}

	// Get a lower bound on the separation for the faces of hullB.
	floorB := negInf
	seedSeparationB := negInf
	seedVertexA := 0
	if earlyReturn {
		plane := planesB[seedIndexB]
		direction := Neg(MulMV(R, plane.Normal))
		planeSeparation := Dot(direction, xfB.P) - plane.Offset
		seedSeparationB = b3GetFaceSeparationW4(direction, planeSeparation, vxA, vyA, vzA, wideVertexCountA, cA, hA, &seedVertexA)

		floorB = MaxFloat(seedSeparationB, res.faceA.separation)
		floorB = MinFloat(floorB, speculativeDistance)
	}

	// Test B's face planes against A's vertices.
	for i := 0; i < faceCountB; i++ {
		if dotB[i]-radiusBound < MaxFloat(floorB, res.faceB.separation) {
			continue
		}

		plane := planesB[i]
		direction := Neg(MulMV(R, plane.Normal))
		vertexIndex := seedVertexA
		separation := seedSeparationB

		if !earlyReturn || i != seedIndexB {
			planeSeparation := Dot(direction, xfB.P) - plane.Offset
			separation = b3GetFaceSeparationW4(direction, planeSeparation, vxA, vyA, vzA, wideVertexCountA, cA, hA, &vertexIndex)
		}

		if separation > res.faceB.separation {
			res.faceB.normal = direction
			res.faceB.separation = separation
			res.faceB.indexA = vertexIndex
			res.faceB.indexB = i
			if separation > speculativeDistance && earlyReturn {
				res.separatedFeature = FaceAxisB
				return res
			}
		}
	}

	b3Validate(!earlyReturn || centerDistance >= MaxFloat(res.faceA.separation, res.faceB.separation)+radiusBound, "centerDistance bound")

	// Gather edges of A and B that can feasibly create a separating axis beating maxFaceSeparation.
	halfEdgeCountA := int(hullA.EdgeCount)
	halfEdgesA := GetHullEdges(hullA)
	var edgeIndicesA [b3HullNE]int
	na := 0

	halfEdgeCountB := int(hullB.EdgeCount)
	halfEdgesB := GetHullEdges(hullB)
	var edgeIndicesB [MaxHullEdges]int
	nb := 0

	maxFaceSeparation := MaxFloat(res.faceA.separation, res.faceB.separation)
	boundSlack := radius - radiusBound
	thresholdA := negInf
	thresholdB := negInf
	if earlyReturn {
		thresholdA = maxFaceSeparation + hullB.InnerRadius - boundSlack
		thresholdB = maxFaceSeparation + hullA.InnerRadius - boundSlack
	}

	centerBinA := Add(MulMV(R, hullB.Center), xfB.P)
	centerAinB := MulMV(invR, Sub(hullA.Center, xfB.P))

	var planeDotA [b3HullNF]float32
	var planeDotB [b3HullNF]float32
	b3GetFacePlaneSeparationsW4(hullA, centerBinA, planeDotA[:])
	b3GetFacePlaneSeparationsW4(hullB, centerAinB, planeDotB[:])

	cosinesA := GetHullEdgeCosines(hullA)
	cosinesB := GetHullEdgeCosines(hullB)

	for i := 0; i < halfEdgeCountA; i += 2 {
		i1 := int(halfEdgesA[i].Face)
		i2 := int(halfEdgesA[i+1].Face)
		c := cosinesA[i>>1]
		edgeIndicesA[na] = i
		na += b3TestEdgeCandidateSorted(planeDotA[i1], planeDotA[i2], c, thresholdA)
	}

	for i := 0; i < halfEdgeCountB; i += 2 {
		i1 := int(halfEdgesB[i].Face)
		i2 := int(halfEdgesB[i+1].Face)
		c := cosinesB[i>>1]
		edgeIndicesB[nb] = i
		nb += b3TestEdgeCandidateSorted(planeDotB[i1], planeDotB[i2], c, thresholdB)
	}

	if earlyReturn && nb*((na+3)>>2) >= b3EdgeProbeMinTests {
		probeBound := maxFaceSeparation - (float32(0.1*LinearSlop()) + float32(0.001*AbsFloat(centerDistance+radius)))

		vertexB := seedVertexB
		if res.faceA.indexB != NullIndex {
			vertexB = res.faceA.indexB
		}
		probeB := Vec3{vxB[vertexB], vyB[vertexB], vzB[vertexB]}
		b3GetFacePlaneSeparationsW4(hullA, Add(MulMV(R, probeB), xfB.P), planeDotA[:])
		na = b3FilterEdgeCandidates(hullA, planeDotA[:], probeBound, edgeIndicesA[:], na)

		vertexA := seedVertexA
		if res.faceB.indexA != NullIndex {
			vertexA = res.faceB.indexA
		}
		probeA := Vec3{vxA[vertexA], vyA[vertexA], vzA[vertexA]}
		b3GetFacePlaneSeparationsW4(hullB, MulMV(invR, Sub(probeA, xfB.P)), planeDotB[:])
		nb = b3FilterEdgeCandidates(hullB, planeDotB[:], probeBound, edgeIndicesB[:], nb)
	}

	if na == 0 || nb == 0 {
		return res
	}

	// B face normals in A space, negated.
	var bFNx, bFNy, bFNz [b3HullNF]float32
	// B vertices in A space, negated.
	var bWx, bWy, bWz [b3HullNV]float32

	faceStrideB := b3ConvexHullSoaStride(faceCountB)
	soaNormalsB := GetHullSoaNormals(hullB)
	nxB := soaNormalsB[0:faceStrideB]
	nyB := soaNormalsB[faceStrideB : 2*faceStrideB]
	nzB := soaNormalsB[2*faceStrideB : 3*faceStrideB]

	wideFaceCountB := b3RoundUpToSIMDWidth4(faceCountB)
	b3NegativeTransformFromSoAW4(R, xfB.P, nxB, nyB, nzB, wideFaceCountB, bFNx[:], bFNy[:], bFNz[:], false)
	b3NegativeTransformFromSoAW4(R, xfB.P, vxB, vyB, vzB, wideVertexCountB, bWx[:], bWy[:], bWz[:], true)

	// Per A edge data, already in A's space.
	var aN0x, aN0y, aN0z [b3HullNE]float32
	var aN1x, aN1y, aN1z [b3HullNE]float32
	var aDx, aDy, aDz [b3HullNE]float32
	var aV0x, aV0y, aV0z [b3HullNE]float32
	var aTol [b3HullNE]float32

	squaredTol := ParallelEdgeTol * ParallelEdgeTol
	for k := 0; k < na; k++ {
		ei := edgeIndicesA[k]
		edge := &halfEdgesA[ei]
		twin := &halfEdgesA[ei+1]

		A := planesA[edge.Face].Normal
		B := planesA[twin.Face].Normal
		aN0x[k] = A.X
		aN0y[k] = A.Y
		aN0z[k] = A.Z
		aN1x[k] = B.X
		aN1y[k] = B.Y
		aN1z[k] = B.Z

		v0 := int(edge.Origin)
		v1 := int(twin.Origin)

		aDx[k] = vxA[v1] - vxA[v0]
		aDy[k] = vyA[v1] - vyA[v0]
		aDz[k] = vzA[v1] - vzA[v0]
		aV0x[k] = vxA[v0]
		aV0y[k] = vyA[v0]
		aV0z[k] = vzA[v0]

		aTol[k] = squaredTol * (float32(aDx[k]*aDx[k]) + float32(aDy[k]*aDy[k]) + float32(aDz[k]*aDz[k]))
	}

	// Zero the tail lanes.
	zero := b3ZeroW4()
	zeroV := b3Vec3W4{zero, zero, zero}
	b3StoreVW4(aN0x[na:], aN0y[na:], aN0z[na:], zeroV)
	b3StoreVW4(aN1x[na:], aN1y[na:], aN1z[na:], zeroV)
	b3StoreVW4(aDx[na:], aDy[na:], aDz[na:], zeroV)
	b3StoreVW4(aV0x[na:], aV0y[na:], aV0z[na:], zeroV)
	b3StoreW4(aTol[na:], zero)

	linearSlop := LinearSlop()
	epsScalar := -linearSlop * linearSlop

	for j := 0; j < nb; j++ {
		ej := edgeIndicesB[j]
		edge := &halfEdgesB[ej]
		twin := &halfEdgesB[ej+1]
		f0 := int(edge.Face)
		f1 := int(twin.Face)
		v0 := int(edge.Origin)
		v1 := int(twin.Origin)

		nC := Vec3{bFNx[f0], bFNy[f0], bFNz[f0]}
		nD := Vec3{bFNx[f1], bFNy[f1], bFNz[f1]}
		pB := Vec3{bWx[v0], bWy[v0], bWz[v0]}
		qB := Vec3{bWx[v1], bWy[v1], bWz[v1]}
		dc := Sub(qB, pB)

		bestSep := res.edge.separation
		bestNormal := res.edge.normal
		bestEdgeSlot := -1
		earlyOut := b3SATEdgeInnerLoopW4(
			nC, nD, dc, pB,
			aN0x[:], aN0y[:], aN0z[:],
			aN1x[:], aN1y[:], aN1z[:],
			aDx[:], aDy[:], aDz[:],
			aV0x[:], aV0y[:], aV0z[:],
			aTol[:], na, epsScalar, speculativeDistance, earlyReturn,
			&bestSep, &bestNormal, &bestEdgeSlot,
		)
		if bestEdgeSlot >= 0 {
			res.edge.normal = bestNormal
			res.edge.separation = bestSep
			res.edge.indexA = edgeIndicesA[bestEdgeSlot]
			res.edge.indexB = ej
			if earlyOut {
				res.separatedFeature = EdgePairAxis
				return res
			}
		}
	}

	return res
}

func b3SATEdgeInnerLoopW4Scalar(
	nC, nD, dc, pB Vec3,
	aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol []float32,
	na int, epsScalar, speculativeDistance float32, earlyReturn bool,
	bestSep *float32, bestNormal *Vec3, bestEdgeSlot *int,
) bool {
	C := b3SplatVW4(nC)
	D := b3SplatVW4(nD)
	DC := b3SplatVW4(dc)
	bv0 := b3SplatVW4(pB)
	EPS := b3SplatW4(epsScalar)
	INF := b3SplatW4(float32(math.Inf(1)))
	oneW := b3SplatW4(1.0)

	curBest := *bestSep

	for i := 0; i < na; i += b3SIMDWidth4 {
		n0 := b3LoadVW4(aN0x[i:], aN0y[i:], aN0z[i:])
		n1 := b3LoadVW4(aN1x[i:], aN1y[i:], aN1z[i:])
		d := b3LoadVW4(aDx[i:], aDy[i:], aDz[i:])
		av0 := b3LoadVW4(aV0x[i:], aV0y[i:], aV0z[i:])
		tol := b3LoadW4(aTol[i:])

		// CBA = C.dir, DBA = D.dir
		CBA := b3DotW4(C, d)
		DBA := b3DotW4(D, d)
		// ADC = n0.DC, BDC = n1.DC
		ADC := b3DotW4(n0, DC)
		BDC := b3DotW4(n1, DC)

		// Gauss map arc crossing test
		m1 := b3LessThanW4(b3MulW4(CBA, DBA), EPS)
		m2 := b3LessThanW4(b3MulW4(ADC, BDC), EPS)
		m3 := b3LessThanW4(b3MulW4(CBA, BDC), EPS)

		// Reject near parallel edges
		maxCD := b3MaxW4(b3MulW4(CBA, CBA), b3MulW4(DBA, DBA))
		notParallel := b3GreaterThanW4(maxCD, tol)
		mask := b3AndW4(b3AndW4(m1, m2), b3AndW4(m3, notParallel))

		if !b3AnyTrueW4(mask) {
			continue
		}

		// t = -CBA / (DBA - CBA)
		t := b3DivW4(b3NegW4(CBA), b3SubW4(DBA, CBA))

		// normal = lerp(t, C, D) = C + (D-C)*t
		n := b3MulAddSVW4(C, t, b3SubVW4(D, C))

		// normalize
		len2 := b3DotW4(n, n)
		inv := b3DivW4(oneW, b3SqrtW4(len2))
		n = b3MulSVW4(inv, n)

		// support = dot(normal, av0 + bv0)
		support := b3DotW4(b3AddVW4(av0, bv0), n)

		// Lanes that fail the Gauss test can never win.
		support = b3BlendW4(INF, support, mask)
		separation := b3NegW4(support)

		improves := b3GreaterThanW4(separation, b3SplatW4(curBest))
		if !b3AnyTrueW4(improves) {
			continue
		}

		var sA, nxA, nyA, nzA [b3SIMDWidth4]float32
		b3StoreW4(sA[:], separation)
		b3StoreVW4(nxA[:], nyA[:], nzA[:], n)

		for lane := 0; lane < b3SIMDWidth4; lane++ {
			s := sA[lane]
			if s > curBest {
				curBest = s
				*bestSep = s
				*bestNormal = Vec3{nxA[lane], nyA[lane], nzA[lane]}
				*bestEdgeSlot = i + lane
				if s > speculativeDistance && earlyReturn {
					return true
				}
			}
		}
	}

	return false
}

// ---- Convex Manifold Generation (src/convex_manifold.c) ----

func b3ClipSegment(segment *[2]b3ClipVertex, plane Plane) int {
	vertexCount := 0
	vertex1 := segment[0]
	vertex2 := segment[1]

	distance1 := b3PlaneSeparation(plane, vertex1.position)
	distance2 := b3PlaneSeparation(plane, vertex2.position)

	if distance1 <= 0.0 {
		segment[vertexCount] = vertex1
		vertexCount++
	}
	if distance2 <= 0.0 {
		segment[vertexCount] = vertex2
		vertexCount++
	}

	if distance1*distance2 < 0.0 {
		t := distance1 / (distance1 - distance2)
		segment[vertexCount].position = Add(MulSV(1.0-t, vertex1.position), MulSV(t, vertex2.position))
		if distance1 > 0.0 {
			segment[vertexCount].pair = vertex1.pair
		} else {
			segment[vertexCount].pair = vertex2.pair
		}
		vertexCount++
	}

	return vertexCount
}

func b3ClipSegmentToHullFace(segment *[2]b3ClipVertex, hull *HullData, refFace int) int {
	faces := GetHullFaces(hull)
	planes := GetHullPlanes(hull)
	edges := GetHullEdges(hull)
	points := GetHullPoints(hull)

	refPlane := planes[refFace]
	face := &faces[refFace]

	startEdge := int(face.Edge)
	edgeIndex := startEdge

	for {
		edge := &edges[edgeIndex]
		nextEdgeIndex := int(edge.Next)
		next := &edges[nextEdgeIndex]

		vertex1 := points[edge.Origin]
		vertex2 := points[next.Origin]
		tangent := Normalize(Sub(vertex2, vertex1))
		binormal := Cross(tangent, refPlane.Normal)

		pointCount := b3ClipSegment(segment, b3MakePlaneFromNormalAndPoint(binormal, vertex1))
		if pointCount < 2 {
			return 0
		}

		edgeIndex = nextEdgeIndex
		if edgeIndex == startEdge {
			break
		}
	}

	return 2
}

func b3QueryFaceDirectionHullAndCapsule(hull *HullData, capsule *Capsule, capsuleTransform Transform) b3SeparatingAxis {
	maxFaceIndex := -1
	maxVertexIndex := -1
	maxFaceSeparation := -fltMax
	planes := GetHullPlanes(hull)

	capsulePoints := [2]Vec3{
		TransformPoint(capsuleTransform, capsule.Center1),
		TransformPoint(capsuleTransform, capsule.Center2),
	}

	for faceIndex := 0; faceIndex < int(hull.FaceCount); faceIndex++ {
		plane := planes[faceIndex]

		vertexIndex := b3GetPointSupport(capsulePoints[:], Neg(plane.Normal))
		support := capsulePoints[vertexIndex]
		separation := b3PlaneSeparation(plane, support)
		if separation > maxFaceSeparation {
			maxVertexIndex = vertexIndex
			maxFaceIndex = faceIndex
			maxFaceSeparation = separation
		}
	}

	return b3SeparatingAxis{
		normal:     planes[maxFaceIndex].Normal,
		separation: maxFaceSeparation,
		indexA:     int(uint8(maxFaceIndex)),
		indexB:     int(uint8(maxVertexIndex)),
	}
}

func b3QueryEdgeDirectionHullAndCapsule(hull *HullData, capsule *Capsule, capsuleTransform Transform) b3SeparatingAxis {
	maxNormal := Vec3Zero
	maxSeparation := -fltMax
	maxIndexA := NullIndex
	maxIndexB := NullIndex

	pA := TransformPoint(capsuleTransform, capsule.Center1)
	qA := TransformPoint(capsuleTransform, capsule.Center2)
	eA := Sub(qA, pA)

	edges := GetHullEdges(hull)
	points := GetHullPoints(hull)
	planes := GetHullPlanes(hull)
	squaredTolerance := ParallelEdgeTol * ParallelEdgeTol

	for index := 0; index < int(hull.EdgeCount); index += 2 {
		edge := &edges[index]
		twin := &edges[index+1]
		b3Assert(int(edge.Twin) == index+1 && int(twin.Twin) == index, "edge twin pair")

		qB := points[twin.Origin]
		uB := planes[edge.Face].Normal
		vB := planes[twin.Face].Normal

		cba := Dot(uB, eA)
		dba := Dot(vB, eA)

		if cba*dba < 0.0 {
			if MaxFloat(cba*cba, dba*dba) < squaredTolerance*LengthSquared(eA) {
				continue
			}

			t := cba / (cba - dba)
			axis := Lerp(uB, vB, t)
			b3Validate(LengthSquared(axis) > 1000.0*fltMin, "LengthSquared(axis) > 1000 * fltMin")
			axis = Normalize(axis)
			separation := Dot(axis, Sub(qA, qB))

			if separation > maxSeparation {
				maxNormal = axis
				maxSeparation = separation
				maxIndexA = 0
				maxIndexB = index
			}
		}
	}

	return b3SeparatingAxis{
		normal:     maxNormal,
		separation: maxSeparation,
		indexA:     maxIndexA,
		indexB:     maxIndexB,
	}
}

// CollideSpheres computes the contact manifold between two spheres in frame A.
func CollideSpheres(manifold *LocalManifold, capacity int, sphereA, sphereB *Sphere, transformBtoA Transform) {
	manifold.PointCount = 0

	if capacity == 0 {
		return
	}

	center1 := sphereA.Center
	center2 := TransformPoint(transformBtoA, sphereB.Center)

	totalRadius := sphereA.Radius + sphereB.Radius
	maxDistance := totalRadius + SpeculativeDistance()
	offset := Sub(center2, center1)
	distanceSq := LengthSquared(offset)

	if distanceSq > maxDistance*maxDistance {
		return
	}

	normal := Vec3{0.0, 1.0, 0.0}
	distance := b3Sqrtf(distanceSq)
	if distance*distance > 1000.0*fltMin {
		normal = MulSV(1.0/distance, offset)
	}

	// Contact at the midpoint: 0.5 * ( ((c1 + rA*n) + c2) - rB*n )
	point := MulSV(0.5, MulSub(Add(MulAdd(center1, sphereA.Radius, normal), center2), sphereB.Radius, normal))

	manifold.Normal = normal
	manifold.PointCount = 1

	pt := &manifold.Points[0]
	pt.Point = point
	pt.Separation = distance - totalRadius
	pt.Pair = b3FeaturePairSingle
}

// CollideCapsuleAndSphere computes the contact manifold between a capsule and a sphere in frame A.
func CollideCapsuleAndSphere(manifold *LocalManifold, capacity int, capsuleA *Capsule, sphereB *Sphere, transformBtoA Transform) {
	manifold.PointCount = 0

	if capacity < 1 {
		return
	}

	center := TransformPoint(transformBtoA, sphereB.Center)
	center1 := capsuleA.Center1
	center2 := capsuleA.Center2

	totalRadius := sphereB.Radius + capsuleA.Radius
	maxDistance := totalRadius + SpeculativeDistance()

	closestPoint := PointToSegmentDistance(center1, center2, center)
	offset := Sub(center, closestPoint)
	distanceSq := LengthSquared(offset)

	if distanceSq > maxDistance*maxDistance {
		return
	}

	normal := Vec3{0.0, 1.0, 0.0}
	distance := b3Sqrtf(distanceSq)
	if distance*distance > 1000.0*fltMin {
		normal = MulSV(1.0/distance, offset)
	}

	// Contact at the midpoint: 0.5 * (((center - sB*n) + closestPoint) + cA*n)
	point := MulSV(0.5, MulAdd(Add(MulSub(center, sphereB.Radius, normal), closestPoint), capsuleA.Radius, normal))

	manifold.Normal = normal
	manifold.PointCount = 1

	pt := &manifold.Points[0]
	pt.Point = point
	pt.Separation = distance - totalRadius
	pt.Pair = b3FeaturePairSingle
}

// CollideHullAndSphere computes the contact manifold between a convex hull and a sphere in frame A.
func CollideHullAndSphere(manifold *LocalManifold, capacity int, hullA *HullData, sphereB *Sphere, transformBtoA Transform, cache *SimplexCache) {
	manifold.PointCount = 0

	if capacity == 0 {
		return
	}

	center := TransformPoint(transformBtoA, sphereB.Center)
	speculativeDistance := SpeculativeDistance()

	centerPts := [1]Vec3{center}
	distanceInput := DistanceInput{
		ProxyA:    ShapeProxy{Points: GetHullPoints(hullA), Radius: 0.0},
		ProxyB:    ShapeProxy{Points: centerPts[:], Radius: 0.0},
		Transform: TransformIdentity,
		UseRadii:  false,
	}

	radiusA := float32(0.0)
	radiusB := sphereB.Radius
	radius := radiusA + radiusB

	distanceOutput := ShapeDistance(&distanceInput, cache, nil)

	if distanceOutput.Distance > radius+speculativeDistance {
		*cache = SimplexCache{}
		return
	}

	if distanceOutput.Distance > 100.0*fltEps {
		// Shallow penetration
		normal := Normalize(Sub(distanceOutput.PointB, distanceOutput.PointA))

		cA := MulAdd(center, radiusA-Dot(Sub(center, distanceOutput.PointA), normal), normal)
		cB := MulSub(center, radiusB, normal)
		point := Lerp(cA, cB, 0.5)

		manifold.Normal = normal
		manifold.PointCount = 1

		pt := &manifold.Points[0]
		pt.Point = point
		pt.Separation = distanceOutput.Distance - radius
		pt.Pair = b3FeaturePairSingle
	} else {
		// Deep penetration
		bestIndex := -1
		bestDistance := -fltMax
		planes := GetHullPlanes(hullA)

		for index := 0; index < int(hullA.FaceCount); index++ {
			plane := planes[index]

			distance := b3PlaneSeparation(plane, center)
			if distance > bestDistance {
				bestIndex = index
				bestDistance = distance
			}
		}
		b3Assert(bestIndex >= 0, "bestIndex >= 0")

		normal := planes[bestIndex].Normal

		cA := MulAdd(center, radiusA-Dot(Sub(center, distanceOutput.PointA), normal), normal)
		cB := MulSub(center, radiusB, normal)
		point := Lerp(cA, cB, 0.5)

		manifold.Normal = normal
		manifold.PointCount = 1

		pt := &manifold.Points[0]
		pt.Point = point
		pt.Separation = bestDistance - radius
		pt.Pair = b3FeaturePairSingle
	}
}

// CollideCapsules computes the contact manifold between two capsules in frame A.
func CollideCapsules(manifold *LocalManifold, capacity int, capsuleA, capsuleB *Capsule, transformBtoA Transform) {
	manifold.PointCount = 0

	if capacity < 2 {
		return
	}

	centerA1 := capsuleA.Center1
	centerA2 := capsuleA.Center2
	centerB1 := TransformPoint(transformBtoA, capsuleB.Center1)
	centerB2 := TransformPoint(transformBtoA, capsuleB.Center2)

	radius := capsuleA.Radius + capsuleB.Radius
	maxDistance := radius + SpeculativeDistance()

	result := SegmentDistance(centerA1, centerA2, centerB1, centerB2)
	offset := Sub(result.Point2, result.Point1)
	distanceSquared := LengthSquared(offset)
	linearSlop := LinearSlop()
	minDistance := 0.01 * linearSlop

	if distanceSquared > maxDistance*maxDistance || distanceSquared < minDistance*minDistance {
		return
	}

	var lengthA float32
	segmentA := Sub(centerA2, centerA1)
	edgeA := GetLengthAndNormalize(&lengthA, segmentA)
	if lengthA < MinCapsuleLength() {
		return
	}

	var lengthB float32
	segmentB := Sub(centerB2, centerB1)
	edgeB := GetLengthAndNormalize(&lengthB, segmentB)
	if lengthB < MinCapsuleLength() {
		return
	}

	// Parallel edges: |eA x eB| = sin(alpha)
	const alphaTol = float32(0.05)
	const alphaTolSqr = alphaTol * alphaTol
	axis := Cross(edgeA, edgeB)

	// Try to create two contact points if the capsules are nearly parallel
	if LengthSquared(axis) < alphaTolSqr {
		var planesA [2]Plane
		planesA[0].Normal = Neg(edgeA)
		planesA[0].Offset = -Dot(edgeA, capsuleA.Center1)
		planesA[1].Normal = edgeA
		planesA[1].Offset = Dot(edgeA, capsuleA.Center2)

		var verticesB [2]b3ClipVertex
		verticesB[0].position = centerB1
		verticesB[0].separation = 0.0
		verticesB[0].pair = b3MakeFeaturePair(b3FeatureShapeA, 0, b3FeatureShapeA, 0)
		verticesB[1].position = centerB2
		verticesB[1].separation = 0.0
		verticesB[1].pair = b3MakeFeaturePair(b3FeatureShapeA, 1, b3FeatureShapeA, 1)

		pointCount := b3ClipSegment(&verticesB, planesA[0])
		if pointCount == 2 {
			pointCount = b3ClipSegment(&verticesB, planesA[1])
		}

		if pointCount == 2 {
			closestPoint1 := PointToSegmentDistance(centerA1, centerA2, verticesB[0].position)
			closestPoint2 := PointToSegmentDistance(centerA1, centerA2, verticesB[1].position)

			distance1 := Distance(closestPoint1, verticesB[0].position)
			distance2 := Distance(closestPoint2, verticesB[1].position)
			if distance1 <= radius && distance2 <= radius {
				if distance1 < minDistance || distance2 < minDistance {
					return
				}

				normal1 := MulSV(1.0/distance1, Sub(verticesB[0].position, closestPoint1))
				normal2 := MulSV(1.0/distance2, Sub(verticesB[1].position, closestPoint2))
				normal := Normalize(Add(normal1, normal2))
				radiusA := capsuleA.Radius
				radiusB := capsuleB.Radius

				point1 := MulSV(0.5, MulSub(Add(MulAdd(verticesB[0].position, radiusA, normal1), closestPoint1), radiusB, normal))
				point2 := MulSV(0.5, MulSub(Add(MulAdd(verticesB[1].position, radiusA, normal2), closestPoint2), radiusB, normal))

				manifold.Normal = normal
				manifold.PointCount = 2

				pt1 := &manifold.Points[0]
				pt1.Point = point1
				pt1.Separation = distance1 - radius
				pt1.Pair = verticesB[0].pair

				pt2 := &manifold.Points[1]
				pt2.Point = point2
				pt2.Separation = distance2 - radius
				pt2.Pair = verticesB[1].pair

				return
			}
		}
	}

	var distance float32
	normal := GetLengthAndNormalize(&distance, offset)
	point := MulSV(0.5, MulSub(Add(MulAdd(result.Point1, capsuleA.Radius, normal), result.Point2), capsuleB.Radius, normal))

	manifold.Normal = normal
	manifold.PointCount = 1

	pt := &manifold.Points[0]
	pt.Point = point
	pt.Separation = distance - radius
	pt.Pair = b3FeaturePairSingle
}

func b3BuildHullFaceAndCapsuleContact(manifold *LocalManifold, hullA *HullData, capsuleB *Capsule, transformBtoA Transform, query b3SeparatingAxis) bool {
	planes := GetHullPlanes(hullA)

	refFace := query.indexA
	refPlane := planes[refFace]

	var segmentB [2]b3ClipVertex
	segmentB[0].position = TransformPoint(transformBtoA, capsuleB.Center1)
	segmentB[0].separation = 0.0
	segmentB[0].pair = b3MakeFeaturePair(b3FeatureShapeA, 0, b3FeatureShapeA, 0)
	segmentB[1].position = TransformPoint(transformBtoA, capsuleB.Center2)
	segmentB[1].separation = 0.0
	segmentB[1].pair = b3MakeFeaturePair(b3FeatureShapeA, 1, b3FeatureShapeA, 1)

	pointCount := b3ClipSegmentToHullFace(&segmentB, hullA, refFace)
	if pointCount < 2 {
		return false
	}

	distance1 := b3PlaneSeparation(refPlane, segmentB[0].position)
	distance2 := b3PlaneSeparation(refPlane, segmentB[1].position)
	speculativeDistance := SpeculativeDistance()

	if distance1 <= speculativeDistance || distance2 <= speculativeDistance {
		normal := refPlane.Normal
		point1 := MulSub(segmentB[0].position, 0.5*(distance1+capsuleB.Radius), normal)
		point2 := MulSub(segmentB[1].position, 0.5*(distance2+capsuleB.Radius), normal)

		manifold.Normal = normal
		manifold.PointCount = 2

		pt1 := &manifold.Points[0]
		pt1.Point = point1
		pt1.Separation = distance1 - capsuleB.Radius
		pt1.Pair = segmentB[0].pair

		pt2 := &manifold.Points[1]
		pt2.Point = point2
		pt2.Separation = distance2 - capsuleB.Radius
		pt2.Pair = segmentB[1].pair

		return true
	}

	return false
}

func b3BuildHullAndCapsuleEdgeContact(manifold *LocalManifold, capacity int, hullA *HullData, capsuleB *Capsule, transformBtoA Transform, query b3SeparatingAxis) bool {
	if capacity < 1 {
		return false
	}

	pc := TransformPoint(transformBtoA, capsuleB.Center1)
	qc := TransformPoint(transformBtoA, capsuleB.Center2)
	ec := Sub(qc, pc)

	edges := GetHullEdges(hullA)
	points := GetHullPoints(hullA)

	edge2 := &edges[query.indexB]
	twin2 := &edges[edge2.Twin]
	ph := points[edge2.Origin]
	qh := points[twin2.Origin]
	eh := Sub(qh, ph)

	normal := query.normal

	result := LineDistance(ph, eh, pc, ec)
	if !b3IsWithinSegments(&result) {
		return false
	}

	point := MulSV(0.5, Add(MulSub(result.Point1, capsuleB.Radius, normal), result.Point2))
	separation := Dot(normal, Sub(result.Point2, result.Point1))
	b3Validate(AbsFloat(separation-query.separation) < LinearSlop(), "separation matches query")

	manifold.Normal = normal
	manifold.PointCount = 1

	pt := &manifold.Points[0]
	pt.Point = point
	pt.Separation = separation - capsuleB.Radius
	pt.Pair = b3MakeFeaturePair(b3FeatureShapeA, query.indexA, b3FeatureShapeB, query.indexB)
	return true
}

// CollideHullAndCapsule computes the contact manifold between a convex hull and a capsule in frame A.
func CollideHullAndCapsule(manifold *LocalManifold, capacity int, hullA *HullData, capsuleB *Capsule, transformBtoA Transform, cache *SimplexCache) {
	manifold.PointCount = 0

	if capacity < 2 {
		return
	}

	capsulePts := [2]Vec3{capsuleB.Center1, capsuleB.Center2}
	distanceInput := DistanceInput{
		ProxyA:    ShapeProxy{Points: GetHullPoints(hullA), Radius: 0.0},
		ProxyB:    ShapeProxy{Points: capsulePts[:], Radius: 0.0},
		Transform: transformBtoA,
		UseRadii:  false,
	}

	distanceOutput := ShapeDistance(&distanceInput, cache, nil)
	speculativeDistance := SpeculativeDistance()

	if distanceOutput.Distance > capsuleB.Radius+speculativeDistance {
		*cache = SimplexCache{}
		return
	}

	if distanceOutput.Distance > 100.0*fltEps {
		planes := GetHullPlanes(hullA)

		delta := distanceOutput.Normal
		refFace := b3FindHullSupportFace(hullA, delta)
		refPlane := planes[refFace]

		const kTolerance = float32(0.998)
		if AbsFloat(Dot(refPlane.Normal, delta)) > kTolerance {
			var verticesB [2]b3ClipVertex
			verticesB[0].position = TransformPoint(transformBtoA, capsuleB.Center1)
			verticesB[0].separation = 0.0
			verticesB[0].pair = b3MakeFeaturePair(b3FeatureShapeA, 0, b3FeatureShapeA, 0)
			verticesB[1].position = TransformPoint(transformBtoA, capsuleB.Center2)
			verticesB[1].separation = 0.0
			verticesB[1].pair = b3MakeFeaturePair(b3FeatureShapeA, 1, b3FeatureShapeA, 1)

			pointCount := b3ClipSegmentToHullFace(&verticesB, hullA, refFace)

			if pointCount == 2 {
				distance1 := b3PlaneSeparation(refPlane, verticesB[0].position)
				distance2 := b3PlaneSeparation(refPlane, verticesB[1].position)
				if distance1 <= capsuleB.Radius+speculativeDistance || distance2 <= capsuleB.Radius+speculativeDistance {
					normal := refPlane.Normal
					point1 := MulSub(verticesB[0].position, 0.5*(capsuleB.Radius+distance1), normal)
					point2 := MulSub(verticesB[1].position, 0.5*(capsuleB.Radius+distance2), normal)

					manifold.Normal = normal
					manifold.PointCount = 2

					pt1 := &manifold.Points[0]
					pt1.Point = point1
					pt1.Separation = distance1 - capsuleB.Radius
					pt1.Pair = verticesB[0].pair

					pt2 := &manifold.Points[1]
					pt2.Point = point2
					pt2.Separation = distance2 - capsuleB.Radius
					pt2.Pair = verticesB[1].pair

					return
				}
			}
		}

		// Create contact from closest points
		point := MulSV(0.5, Add(MulSub(distanceOutput.PointA, capsuleB.Radius, delta), distanceOutput.PointB))

		manifold.Normal = delta
		manifold.PointCount = 1

		pt := &manifold.Points[0]
		pt.Point = point
		pt.Separation = distanceOutput.Distance - capsuleB.Radius
		pt.Pair = b3FeaturePairSingle
		return
	}

	// Deep penetration
	faceQuery := b3QueryFaceDirectionHullAndCapsule(hullA, capsuleB, transformBtoA)
	if faceQuery.separation > capsuleB.Radius {
		return
	}

	edgeQuery := b3QueryEdgeDirectionHullAndCapsule(hullA, capsuleB, transformBtoA)
	if edgeQuery.separation > capsuleB.Radius {
		return
	}

	faceSeparation := faceQuery.separation - capsuleB.Radius
	b3BuildHullFaceAndCapsuleContact(manifold, hullA, capsuleB, transformBtoA, faceQuery)
	b3Validate(manifold.PointCount == 0 || manifold.PointCount == 2, "pointCount == 0 || pointCount == 2")
	if manifold.PointCount == 2 {
		faceSeparation = MinFloat(manifold.Points[0].Separation, manifold.Points[1].Separation)
	}

	if edgeQuery.indexA == NullIndex {
		return
	}

	linearSlop := LinearSlop()
	edgeSeparation := edgeQuery.separation - capsuleB.Radius
	if manifold.PointCount == 0 || edgeSeparation > faceSeparation+linearSlop {
		b3BuildHullAndCapsuleEdgeContact(manifold, capacity, hullA, capsuleB, transformBtoA, edgeQuery)
	}
}

// b3ReduceManifoldPoints reduces manifold points to a maximum of 4 points (MaxManifoldPoints == 4).
// Note: this modifies the input points slice to improve performance.
func b3ReduceManifoldPoints(manifold *LocalManifold, capacity int, points []LocalManifoldPoint, count int) {
	if capacity < 4 {
		return
	}

	if count <= 4 {
		for i := 0; i < count; i++ {
			manifold.Points[i] = points[i]
		}

		manifold.PointCount = count
		return
	}

	normal := manifold.Normal
	speculativeDistance := SpeculativeDistance()
	tolSqr := speculativeDistance * speculativeDistance

	// This bias is very important for contact point consistency across time steps.
	bias := float32(0.95)

	// Step 1: find extreme point that is touching
	bestIndex := NullIndex
	bestScore := -fltMax

	searchDirection := b3ArbitraryPerp(normal)
	for index := 0; index < count; index++ {
		pt := &points[index]

		if pt.Separation > speculativeDistance {
			continue
		}

		score := -pt.Separation + Dot(searchDirection, pt.Point)
		if bias*score > bestScore {
			bestIndex = index
			bestScore = score
		}
	}

	b3Validate(0 <= bestIndex && bestIndex < count, "valid bestIndex")
	if bestIndex == NullIndex {
		manifold.PointCount = 0
		return
	}

	manifold.Points[0] = points[bestIndex]
	manifold.PointCount = 1

	points[bestIndex] = points[count-1]
	count--

	a := manifold.Points[0].Point

	// Step 2: Find farthest point in 2D
	bestScore = 0.0
	bestIndex = NullIndex

	for index := 0; index < count; index++ {
		p := points[index].Point
		d := Sub(p, a)
		v := MulSub(d, Dot(d, normal), normal)
		distanceSquared := LengthSquared(v)
		separation := MaxFloat(0.0, -points[index].Separation)
		score := distanceSquared + float32(4.0*separation*separation)
		if bias*score > bestScore {
			bestScore = score
			bestIndex = index
		}
	}

	if bestScore < tolSqr {
		return
	}

	b3Assert(0 <= bestIndex && bestIndex < count, "valid bestIndex")
	manifold.Points[1] = points[bestIndex]
	manifold.PointCount = 2

	points[bestIndex] = points[count-1]
	count--

	b := manifold.Points[1].Point

	// Step 3: Find the point with the maximum triangular area
	bestScore = tolSqr
	bestIndex = NullIndex
	bestSignedArea := float32(0.0)
	ba := Sub(b, a)
	for index := 0; index < count; index++ {
		p := points[index].Point
		signedArea := Dot(normal, Cross(ba, Sub(p, a)))
		score := AbsFloat(signedArea)
		if bias*score >= bestScore {
			bestScore = score
			bestIndex = index
			bestSignedArea = signedArea
		}
	}

	if bestIndex == NullIndex {
		return
	}

	b3Assert(bestIndex != NullIndex, "bestIndex != NullIndex")

	manifold.Points[2] = points[bestIndex]
	manifold.PointCount = 3
	points[bestIndex] = points[count-1]
	count--

	c := manifold.Points[2].Point

	// Step 4: get the point that adds the most area outside the current triangle
	bestScore = tolSqr
	bestIndex = NullIndex
	sign := float32(1.0)
	if bestSignedArea < 0.0 {
		sign = -1.0
	}
	for index := 0; index < count; index++ {
		p := points[index].Point
		u1 := sign * Dot(normal, Cross(Sub(p, a), ba))
		u2 := sign * Dot(normal, Cross(Sub(p, b), Sub(c, b)))
		u3 := sign * Dot(normal, Cross(Sub(p, c), Sub(a, c)))
		score := MaxFloat(u1, MaxFloat(u2, u3))

		if bias*score > bestScore {
			bestScore = score
			bestIndex = index
		}
	}

	if bestIndex != NullIndex {
		manifold.Points[manifold.PointCount] = points[bestIndex]
		manifold.PointCount++
	}
}

func b3BuildPolygon(out []b3ClipVertex, transform Transform, hull *HullData, incFace int, refPlane Plane) int {
	faces := GetHullFaces(hull)
	edges := GetHullEdges(hull)
	points := GetHullPoints(hull)

	face := &faces[incFace]
	startEdge := int(face.Edge)
	edgeIndex := startEdge
	b3Assert(int(edges[edgeIndex].Face) == incFace, "edges[edgeIndex].Face == incFace")

	outCount := 0
	matrix := MakeMatrixFromQuat(transform.Q)

	for {
		edge := &edges[edgeIndex]
		nextEdgeIndex := int(edge.Next)
		next := &edges[nextEdgeIndex]

		var vertex b3ClipVertex
		vertex.position = Add(MulMV(matrix, points[next.Origin]), transform.P)
		vertex.separation = b3PlaneSeparation(refPlane, vertex.position)
		vertex.pair = b3MakeFeaturePair(b3FeatureShapeB, edgeIndex, b3FeatureShapeB, nextEdgeIndex)

		out[outCount] = vertex
		outCount++

		edgeIndex = nextEdgeIndex
		if edgeIndex == startEdge || outCount >= b3MaxClipPoints {
			break
		}
	}

	b3Validate(b3ValidatePolygon(out, outCount), "b3ValidatePolygon(out, outCount)")

	return outCount
}

func b3BuildFaceAContact(manifold *LocalManifold, capacity int, hullA, hullB *HullData, transformBtoA Transform, query b3SeparatingAxis, cache *SATCache) bool {
	b3Assert(capacity > 0, "capacity > 0")
	b3Validate(query.axisType == FaceAxisA, "query.axisType == FaceAxisA")
	b3Validate(0 <= query.indexA && query.indexA < int(hullA.FaceCount), "valid indexA")
	b3Validate(0 <= query.indexB && query.indexB < int(hullB.VertexCount), "valid indexB")

	facesA := GetHullFaces(hullA)
	edgesA := GetHullEdges(hullA)
	planesA := GetHullPlanes(hullA)
	pointsA := GetHullPoints(hullA)

	// Reference face
	refFace := query.indexA
	refPlane := planesA[refFace]

	// Find incident face
	refNormalInB := InvRotateVector(transformBtoA.Q, refPlane.Normal)
	incFace := b3FindIncidentFace(hullB, refNormalInB, query.indexB)

	// Build clip polygon from incident face in frame A
	var buffer1, buffer2 [b3MaxClipPoints]b3ClipVertex
	pointCount := b3BuildPolygon(buffer1[:], transformBtoA, hullB, incFace, refPlane)

	// Clip incident face against side planes of reference face
	input := buffer1[:]
	output := buffer2[:]

	face := &facesA[refFace]
	startEdge := int(face.Edge)
	edgeIndex := startEdge

	for {
		edge := &edgesA[edgeIndex]
		nextEdgeIndex := int(edge.Next)
		next := &edgesA[nextEdgeIndex]
		vertex1 := pointsA[edge.Origin]
		vertex2 := pointsA[next.Origin]
		tangent := Normalize(Sub(vertex2, vertex1))
		binormal := Cross(tangent, refPlane.Normal)

		clipPlane := b3MakePlaneFromNormalAndPoint(binormal, vertex1)

		pointCount = b3ClipPolygon(output, input, pointCount, clipPlane, edgeIndex, refPlane)
		b3Assert(pointCount <= b3MaxClipPoints, "pointCount <= b3MaxClipPoints")

		output, input = input, output

		if pointCount < 3 {
			*cache = SATCache{}
			return false
		}

		edgeIndex = nextEdgeIndex
		if edgeIndex == startEdge {
			break
		}
	}

	pointCount = MinInt(pointCount, b3MaxClipPoints)

	var points [b3MaxClipPoints]LocalManifoldPoint
	minSeparation := fltMax

	manifold.Normal = refPlane.Normal

	for i := 0; i < pointCount; i++ {
		clipPoint := &input[i]
		pt := &points[i]
		*pt = LocalManifoldPoint{}

		// Using the half-way point keeps the points in the same position when swapping reference face from A to B.
		point := MulSub(clipPoint.position, 0.5*clipPoint.separation, refPlane.Normal)

		pt.Point = point
		pt.Separation = clipPoint.separation
		pt.Pair = clipPoint.pair

		minSeparation = MinFloat(minSeparation, clipPoint.separation)
	}

	if minSeparation >= SpeculativeDistance() {
		*cache = SATCache{}
		return false
	}

	b3ReduceManifoldPoints(manifold, capacity, points[:], pointCount)

	cache.Separation = minSeparation
	cache.Type = uint8(FaceAxisA)
	cache.IndexA = uint8(query.indexA)
	cache.IndexB = uint8(query.indexB)

	return true
}

func b3BuildFaceBContact(manifold *LocalManifold, capacity int, hullA, hullB *HullData, transformBtoA Transform, query b3SeparatingAxis, cache *SATCache) bool {
	b3Validate(query.axisType == FaceAxisB, "query.axisType == FaceAxisB")

	transformAtoB := InvertTransform(transformBtoA)
	flippedQuery := b3SeparatingAxis{
		normal:     Neg(query.normal),
		separation: query.separation,
		indexA:     query.indexB,
		indexB:     query.indexA,
		axisType:   FaceAxisA,
	}

	touching := b3BuildFaceAContact(manifold, capacity, hullB, hullA, transformAtoB, flippedQuery, cache)
	if !touching {
		*cache = SATCache{}
		return false
	}

	matrix := MakeMatrixFromQuat(transformBtoA.Q)

	// Transform and flip normal so it points from A to B, even though B has the reference face.
	manifold.Normal = Neg(MulMV(matrix, manifold.Normal))

	// Transform points from frame B to frame A and flip feature pairs.
	for i := 0; i < manifold.PointCount; i++ {
		pt := &manifold.Points[i]
		pt.Point = Add(MulMV(matrix, pt.Point), transformBtoA.P)
		pt.Pair = b3FlipPair(pt.Pair)
	}

	cache.Type = uint8(FaceAxisB)
	cache.IndexA = uint8(query.indexA)
	cache.IndexB = uint8(query.indexB)

	return true
}

func b3BuildEdgeContact(manifold *LocalManifold, hullA, hullB *HullData, transformBtoA Transform, query b3SeparatingAxis, cache *SATCache) bool {
	b3Validate(query.axisType == EdgePairAxis, "query.axisType == EdgePairAxis")
	b3Validate(0 <= query.indexA && query.indexA < int(hullA.EdgeCount), "valid indexA")
	b3Validate(0 <= query.indexB && query.indexB < int(hullB.EdgeCount), "valid indexB")

	edgesA := GetHullEdges(hullA)
	pointsA := GetHullPoints(hullA)
	edgesB := GetHullEdges(hullB)
	pointsB := GetHullPoints(hullB)

	edgeA := &edgesA[query.indexA]
	twinA := &edgesA[edgeA.Twin]
	pA := pointsA[edgeA.Origin]
	qA := pointsA[twinA.Origin]
	eA := Sub(qA, pA)

	edgeB := &edgesB[query.indexB]
	twinB := &edgesB[edgeB.Twin]
	pB := TransformPoint(transformBtoA, pointsB[edgeB.Origin])
	qB := TransformPoint(transformBtoA, pointsB[twinB.Origin])
	eB := Sub(qB, pB)

	normal := query.normal
	result := LineDistance(pA, eA, pB, eB)

	if !b3IsWithinSegments(&result) {
		*cache = SATCache{}
		return false
	}

	separation := Dot(normal, Sub(result.Point2, result.Point1))
	point := MulSV(0.5, Add(result.Point1, result.Point2))

	manifold.Normal = normal
	manifold.PointCount = 1

	pt := &manifold.Points[0]
	pt.Point = point
	pt.Separation = separation
	pt.Pair = b3MakeFeaturePair(b3FeatureShapeA, query.indexA, b3FeatureShapeB, query.indexB)

	cache.Separation = separation
	cache.Type = uint8(EdgePairAxis)
	cache.IndexA = uint8(query.indexA)
	cache.IndexB = uint8(query.indexB)

	return true
}

func b3ComputeSeparatingAxisAtWidth(hullA, hullB *HullData, xfB Transform, earlyReturn bool, simdWidth int) b3AxisQuery {
	if simdWidth == b3SIMDWidth8 {
		return b3ComputeSeparatingAxisW8(hullA, hullB, xfB, earlyReturn)
	}
	return b3ComputeSeparatingAxisW4(hullA, hullB, xfB, earlyReturn)
}

func b3ComputeSeparatingAxis(hullA, hullB *HullData, xfB Transform, earlyReturn bool) b3AxisQuery {
	return b3ComputeSeparatingAxisAtWidth(hullA, hullB, xfB, earlyReturn, b3GetSIMDWidth())
}

func b3CollideHullsAtWidth(manifold *LocalManifold, capacity int, hullA, hullB *HullData, transformBtoA Transform, cache *SATCache, simdWidth int) {
	manifold.PointCount = 0

	if capacity < 4 {
		return
	}

	speculativeDistance := SpeculativeDistance()
	linearSlop := LinearSlop()

	edgesA := GetHullEdges(hullA)
	planesA := GetHullPlanes(hullA)
	pointsA := GetHullPoints(hullA)

	edgesB := GetHullEdges(hullB)
	planesB := GetHullPlanes(hullB)
	pointsB := GetHullPoints(hullB)

	cache.Hit = 0

	// Attempt to use the cache to speed up collision
	switch SeparatingFeature(cache.Type) {
	case InvalidAxis:
		break

	case FaceAxisA:
		b3Assert(int(cache.IndexA) < int(hullA.FaceCount), "cache.IndexA < hullA.FaceCount")

		plane := planesA[cache.IndexA]
		searchDirectionInB := Neg(InvRotateVector(transformBtoA.Q, plane.Normal))

		vertexIndex := b3FindHullSupportVertex(hullB, searchDirectionInB)
		support := TransformPoint(transformBtoA, pointsB[vertexIndex])
		separation := b3PlaneSeparation(plane, support)

		if separation >= speculativeDistance {
			cache.Hit = 1
			return
		}

		faceQuery := b3SeparatingAxis{
			normal:     plane.Normal,
			separation: 0.0,
			indexA:     int(cache.IndexA),
			indexB:     vertexIndex,
			axisType:   FaceAxisA,
		}

		var localCache SATCache
		touching := b3BuildFaceAContact(manifold, capacity, hullA, hullB, transformBtoA, faceQuery, &localCache)
		if touching && AbsFloat(cache.Separation-localCache.Separation) < linearSlop {
			cache.Hit = 1
			return
		}

	case FaceAxisB:
		b3Assert(int(cache.IndexB) < int(hullB.FaceCount), "cache.IndexB < hullB.FaceCount")

		plane := planesB[cache.IndexB]
		searchDirectionInA := Neg(RotateVector(transformBtoA.Q, plane.Normal))

		vertexIndex := b3FindHullSupportVertex(hullA, searchDirectionInA)
		support := InvTransformPoint(transformBtoA, pointsA[vertexIndex])
		separation := b3PlaneSeparation(plane, support)

		if separation >= speculativeDistance {
			cache.Hit = 1
			return
		}

		faceQuery := b3SeparatingAxis{
			normal:     Neg(plane.Normal),
			separation: 0.0,
			indexA:     vertexIndex,
			indexB:     int(cache.IndexB),
			axisType:   FaceAxisB,
		}

		var localCache SATCache
		touching := b3BuildFaceBContact(manifold, capacity, hullA, hullB, transformBtoA, faceQuery, &localCache)
		if touching && AbsFloat(cache.Separation-localCache.Separation) < linearSlop {
			cache.Hit = 1
			return
		}

	case EdgePairAxis:
		indexA := int(cache.IndexA)
		edge1 := &edgesA[indexA]
		twin1 := &edgesA[indexA+1]
		b3Assert(int(edge1.Twin) == indexA+1 && int(twin1.Twin) == indexA, "edge1 twin pair")

		pA := pointsA[edge1.Origin]
		qA := pointsA[twin1.Origin]
		eA := Sub(qA, pA)

		uA := planesA[edge1.Face].Normal
		vA := planesA[twin1.Face].Normal

		indexB := int(cache.IndexB)
		edge2 := &edgesB[indexB]
		twin2 := &edgesB[indexB+1]
		b3Assert(int(edge2.Twin) == indexB+1 && int(twin2.Twin) == indexB, "edge2 twin pair")

		pB := TransformPoint(transformBtoA, pointsB[edge2.Origin])
		qB := TransformPoint(transformBtoA, pointsB[twin2.Origin])
		eB := Sub(qB, pB)

		uB := RotateVector(transformBtoA.Q, planesB[edge2.Face].Normal)
		vB := RotateVector(transformBtoA.Q, planesB[twin2.Face].Normal)

		cba := Dot(uB, eA)
		dba := Dot(vB, eA)
		adc := -Dot(uA, eB)
		bdc := -Dot(vA, eB)

		if cba*dba < 0.0 && adc*bdc < 0.0 && cba*bdc > 0.0 {
			squaredTolerance := ParallelEdgeTol * ParallelEdgeTol
			if MaxFloat(cba*cba, dba*dba) >= squaredTolerance*LengthSquared(eA) {
				t := cba / (cba - dba)
				axis := Lerp(uB, vB, t)
				b3Validate(LengthSquared(axis) > 1000.0*fltMin, "LengthSquared(axis) > 1000 * fltMin")
				axis = Normalize(axis)
				separation := Dot(axis, Sub(qA, qB))

				if separation > speculativeDistance {
					cache.Hit = 1
					return
				}

				edgeQuery := b3SeparatingAxis{
					normal:     Neg(axis),
					separation: 0.0,
					indexA:     int(cache.IndexA),
					indexB:     int(cache.IndexB),
					axisType:   EdgePairAxis,
				}

				var localCache SATCache
				touching := b3BuildEdgeContact(manifold, hullA, hullB, transformBtoA, edgeQuery, &localCache)
				if touching && AbsFloat(cache.Separation-localCache.Separation) < linearSlop {
					cache.Hit = 1
					return
				}
			}
		}

	case ManualFaceAxisA:
		axisQuery := b3ComputeSeparatingAxisAtWidth(hullA, hullB, transformBtoA, false, simdWidth)
		b3BuildFaceAContact(manifold, capacity, hullA, hullB, transformBtoA, axisQuery.faceA, cache)
		return

	case ManualFaceAxisB:
		axisQuery := b3ComputeSeparatingAxisAtWidth(hullA, hullB, transformBtoA, false, simdWidth)
		b3BuildFaceBContact(manifold, capacity, hullA, hullB, transformBtoA, axisQuery.faceB, cache)
		return

	case ManualEdgePairAxis:
		axisQuery := b3ComputeSeparatingAxisAtWidth(hullA, hullB, transformBtoA, false, simdWidth)
		if axisQuery.edge.indexA != NullIndex {
			b3BuildEdgeContact(manifold, hullA, hullB, transformBtoA, axisQuery.edge, cache)
		}
		return

	default:
		b3Assert(false, "invalid SATCache type")
	}

	manifold.PointCount = 0
	*cache = SATCache{}

	axisQuery := b3ComputeSeparatingAxisAtWidth(hullA, hullB, transformBtoA, true, simdWidth)

	if axisQuery.separatedFeature != InvalidAxis {
		cache.Type = uint8(axisQuery.separatedFeature)

		if axisQuery.separatedFeature == FaceAxisA {
			b3Validate(axisQuery.faceA.separation > speculativeDistance, "faceA separated")
			cache.Separation = axisQuery.faceA.separation
			cache.IndexA = uint8(axisQuery.faceA.indexA)
			cache.IndexB = uint8(axisQuery.faceA.indexB)
		} else if axisQuery.separatedFeature == FaceAxisB {
			b3Validate(axisQuery.faceB.separation > speculativeDistance, "faceB separated")
			cache.Separation = axisQuery.faceB.separation
			cache.IndexA = uint8(axisQuery.faceB.indexA)
			cache.IndexB = uint8(axisQuery.faceB.indexB)
		} else {
			b3Assert(axisQuery.separatedFeature == EdgePairAxis, "EdgePairAxis")
			b3Validate(axisQuery.edge.separation > speculativeDistance, "edge separated")
			cache.Separation = axisQuery.edge.separation
			cache.IndexA = uint8(axisQuery.edge.indexA)
			cache.IndexB = uint8(axisQuery.edge.indexB)
		}
		return
	}

	b3Validate(axisQuery.faceA.separation <= speculativeDistance || axisQuery.faceB.separation <= speculativeDistance || axisQuery.edge.separation <= speculativeDistance, "not separated")

	if axisQuery.faceA.separation > axisQuery.faceB.separation {
		faceQuery := axisQuery.faceA
		b3Validate(0 <= faceQuery.indexA && faceQuery.indexA < int(hullA.FaceCount), "valid faceA indexA")
		b3Validate(0 <= faceQuery.indexB && faceQuery.indexB < int(hullB.VertexCount), "valid faceA indexB")

		b3BuildFaceAContact(manifold, capacity, hullA, hullB, transformBtoA, faceQuery, cache)

		b3Validate(int(cache.IndexA) < int(hullA.FaceCount), "cache.IndexA < hullA.FaceCount")
		b3Validate(int(cache.IndexB) < int(hullB.VertexCount), "cache.IndexB < hullB.VertexCount")
	} else {
		faceQuery := axisQuery.faceB
		b3Validate(0 <= faceQuery.indexA && faceQuery.indexA < int(hullA.VertexCount), "valid faceB indexA")
		b3Validate(0 <= faceQuery.indexB && faceQuery.indexB < int(hullB.FaceCount), "valid faceB indexB")

		b3BuildFaceBContact(manifold, capacity, hullA, hullB, transformBtoA, faceQuery, cache)

		b3Validate(int(cache.IndexA) < int(hullA.VertexCount), "cache.IndexA < hullA.VertexCount")
		b3Validate(int(cache.IndexB) < int(hullB.FaceCount), "cache.IndexB < hullB.FaceCount")
	}

	edgeQuery := axisQuery.edge
	if edgeQuery.indexA == NullIndex {
		return
	}

	faceSeparation := MaxFloat(axisQuery.faceA.separation, axisQuery.faceB.separation)
	clipSeparation := cache.Separation
	edgeTol := linearSlop

	if (manifold.PointCount == 0 && edgeQuery.separation > faceSeparation) ||
		edgeQuery.separation > clipSeparation+edgeTol {
		b3Assert(0 <= edgeQuery.indexA && edgeQuery.indexA < int(hullA.EdgeCount), "valid edge indexA")
		b3Assert(0 <= edgeQuery.indexB && edgeQuery.indexB < int(hullB.EdgeCount), "valid edge indexB")

		var edgePoints [1]LocalManifoldPoint
		edgeManifold := LocalManifold{
			Points: edgePoints[:],
		}

		var edgeCache SATCache
		b3BuildEdgeContact(&edgeManifold, hullA, hullB, transformBtoA, edgeQuery, &edgeCache)

		if edgeManifold.PointCount == 1 {
			points := manifold.Points
			*manifold = edgeManifold
			manifold.Points = points
			manifold.Points[0] = edgePoints[0]
			*cache = edgeCache
		}
	}
}

// CollideHulls computes the contact manifold between two convex hulls in frame A.
func CollideHulls(manifold *LocalManifold, capacity int, hullA, hullB *HullData, transformBtoA Transform, cache *SATCache) {
	b3CollideHullsAtWidth(manifold, capacity, hullA, hullB, transformBtoA, cache, b3GetSIMDWidth())
}
