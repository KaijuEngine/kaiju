// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// 8-wide SAT separating axis test (src/convex_manifold_wide.inl with B3_SIMD_WIDTH = 8).

package box3d

import "math"

const (
	b3HullNE8 = MaxHullEdges + b3SIMDWidth8
	b3HullNF8 = MaxHullFaces + b3SIMDWidth8
	b3HullNV8 = MaxHullVertices + b3SIMDWidth8
)

func b3RoundUpToSIMDWidth8(count int) int {
	return (count + b3SIMDWidth8 - 1) &^ (b3SIMDWidth8 - 1)
}

// b3NegativeTransformFromSoAW8Scalar is the pure-Go fallback for 8-wide SoA negative transform.
func b3NegativeTransformFromSoAW8Scalar(R Matrix3, p Vec3, inX, inY, inZ []float32, n int, outX, outY, outZ []float32, isPoint bool) {
	r0 := b3Vec3W8{b3SplatW8(R.CX.X), b3SplatW8(R.CY.X), b3SplatW8(R.CZ.X)}
	r1 := b3Vec3W8{b3SplatW8(R.CX.Y), b3SplatW8(R.CY.Y), b3SplatW8(R.CZ.Y)}
	r2 := b3Vec3W8{b3SplatW8(R.CX.Z), b3SplatW8(R.CY.Z), b3SplatW8(R.CZ.Z)}

	t := b3Vec3W8{b3ZeroW8(), b3ZeroW8(), b3ZeroW8()}
	if isPoint {
		t = b3SplatVW8(p)
	}

	for i := 0; i < n; i += b3SIMDWidth8 {
		v := b3LoadVW8(inX[i:], inY[i:], inZ[i:])
		out := b3Vec3W8{b3DotW8(r0, v), b3DotW8(r1, v), b3DotW8(r2, v)}
		if isPoint {
			out = b3AddVW8(out, t)
		}
		b3StoreVW8(outX[i:], outY[i:], outZ[i:], b3NegVW8(out))
	}
}

// b3GetSupportWideW8Scalar is the pure-Go fallback for 8-wide SoA support query.
func b3GetSupportWideW8Scalar(normal Vec3, vx, vy, vz []float32, n int, bias float32) int {
	normalW := b3SplatVW8(normal)
	biasV := b3SplatW8(bias)
	minValue := b3SplatW8(float32(math.Inf(1)))

	for i := 0; i < n; i += b3SIMDWidth8 {
		v := b3LoadVW8(vx[i:], vy[i:], vz[i:])
		d := b3DotW8(normalW, v)
		value := b3SubW8(biasV, d)
		augmentedValue := b3EmbedIndexW8(value, i, b3HullBitCount)
		minValue = b3MinW8(minValue, augmentedValue)
	}
	return b3MinIndexW8(minValue, b3HullBitCount)
}

// b3GetFaceDotsW8Scalar is the pure-Go fallback for 8-wide SoA face normal dots.
func b3GetFaceDotsW8Scalar(nx, ny, nz []float32, wideFaceCount int, d Vec3, dots []float32) {
	dW := b3SplatVW8(d)
	for i := 0; i < wideFaceCount; i += b3SIMDWidth8 {
		m := b3DotW8(b3LoadVW8(nx[i:], ny[i:], nz[i:]), dW)
		b3StoreW8(dots[i:], m)
	}
}

func b3GetFaceSeparationW8(direction Vec3, planeSeparation float32, vx, vy, vz []float32, n int, center, extents Vec3, vertexIndex *int) float32 {
	bias := Dot(direction, center) + float32(1.0625*Dot(Abs(direction), extents))
	vi := b3GetSupportWideW8(direction, vx, vy, vz, n, bias)
	*vertexIndex = vi
	support := float32(direction.X*vx[vi]) + float32(direction.Y*vy[vi]) + float32(direction.Z*vz[vi])
	return planeSeparation - support
}

func b3GetFaceDotsW8(hull *HullData, d Vec3, dots []float32) {
	faceStride := b3ConvexHullSoaStride(int(hull.FaceCount))
	soaNormals := GetHullSoaNormals(hull)
	nx := soaNormals[0:faceStride]
	ny := soaNormals[faceStride : 2*faceStride]
	nz := soaNormals[2*faceStride : 3*faceStride]
	wideFaceCount := b3RoundUpToSIMDWidth8(int(hull.FaceCount))
	b3GetFaceDotsSoAW8(nx, ny, nz, wideFaceCount, d, dots)
}

func b3GetFacePlaneSeparationsW8(hull *HullData, otherCenter Vec3, separations []float32) {
	b3GetFaceDotsW8(hull, otherCenter, separations)
	planes := GetHullPlanes(hull)
	faceCount := int(hull.FaceCount)
	for i := 0; i < faceCount; i++ {
		separations[i] -= planes[i].Offset
	}
}

// b3ComputeSeparatingAxisW8 performs the 8-wide SIMD separating axis test between two hulls.
func b3ComputeSeparatingAxisW8(hullA, hullB *HullData, xfB Transform, earlyReturn bool) b3AxisQuery {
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
	wideVertexCountB := b3RoundUpToSIMDWidth8(int(hullB.VertexCount))

	cB := AABBCenter(hullB.AABB)
	hB := AABBExtents(hullB.AABB)

	deltaCenter := Sub(Add(MulMV(R, hullB.Center), xfB.P), hullA.Center)
	centerDistance := Length(deltaCenter)
	radius := hullA.InnerRadius + hullB.InnerRadius
	radiusBound := radius - (LinearSlop() + float32(0.001*(centerDistance+radius)))

	var dotA [b3HullNF8]float32
	b3GetFaceDotsW8(hullA, deltaCenter, dotA[:])

	seedIndexA := 0
	maxDotA := dotA[0]
	for i := 1; i < faceCountA; i++ {
		if dotA[i] > maxDotA {
			maxDotA = dotA[i]
			seedIndexA = i
		}
	}

	floorA := negInf
	seedSeparationA := negInf
	seedVertexB := 0
	if earlyReturn {
		plane := planesA[seedIndexA]
		direction := Neg(MulMV(invR, plane.Normal))
		planeSeparation := Dot(plane.Normal, xfB.P) - plane.Offset
		seedSeparationA = b3GetFaceSeparationW8(direction, planeSeparation, vxB, vyB, vzB, wideVertexCountB, cB, hB, &seedVertexB)
		floorA = MinFloat(seedSeparationA, speculativeDistance)
	}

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
			separation = b3GetFaceSeparationW8(direction, planeSeparation, vxB, vyB, vzB, wideVertexCountB, cB, hB, &vertexIndex)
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
	wideVertexCountA := b3RoundUpToSIMDWidth8(int(hullA.VertexCount))

	cA := AABBCenter(hullA.AABB)
	hA := AABBExtents(hullA.AABB)

	var dotB [b3HullNF8]float32
	b3GetFaceDotsW8(hullB, Neg(MulMV(invR, deltaCenter)), dotB[:])

	seedIndexB := 0
	maxDotB := dotB[0]
	for i := 1; i < faceCountB; i++ {
		if dotB[i] > maxDotB {
			maxDotB = dotB[i]
			seedIndexB = i
		}
	}

	floorB := negInf
	seedSeparationB := negInf
	seedVertexA := 0
	if earlyReturn {
		plane := planesB[seedIndexB]
		direction := Neg(MulMV(R, plane.Normal))
		planeSeparation := Dot(direction, xfB.P) - plane.Offset
		seedSeparationB = b3GetFaceSeparationW8(direction, planeSeparation, vxA, vyA, vzA, wideVertexCountA, cA, hA, &seedVertexA)
		floorB = MaxFloat(seedSeparationB, res.faceA.separation)
		floorB = MinFloat(floorB, speculativeDistance)
	}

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
			separation = b3GetFaceSeparationW8(direction, planeSeparation, vxA, vyA, vzA, wideVertexCountA, cA, hA, &vertexIndex)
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

	halfEdgeCountA := int(hullA.EdgeCount)
	halfEdgesA := GetHullEdges(hullA)
	var edgeIndicesA [b3HullNE8]int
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

	var planeDotA [b3HullNF8]float32
	var planeDotB [b3HullNF8]float32
	b3GetFacePlaneSeparationsW8(hullA, centerBinA, planeDotA[:])
	b3GetFacePlaneSeparationsW8(hullB, centerAinB, planeDotB[:])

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
		b3GetFacePlaneSeparationsW8(hullA, Add(MulMV(R, probeB), xfB.P), planeDotA[:])
		na = b3FilterEdgeCandidates(hullA, planeDotA[:], probeBound, edgeIndicesA[:], na)

		vertexA := seedVertexA
		if res.faceB.indexA != NullIndex {
			vertexA = res.faceB.indexA
		}
		probeA := Vec3{vxA[vertexA], vyA[vertexA], vzA[vertexA]}
		b3GetFacePlaneSeparationsW8(hullB, MulMV(invR, Sub(probeA, xfB.P)), planeDotB[:])
		nb = b3FilterEdgeCandidates(hullB, planeDotB[:], probeBound, edgeIndicesB[:], nb)
	}

	if na == 0 || nb == 0 {
		return res
	}

	var bFNx, bFNy, bFNz [b3HullNF8]float32
	var bWx, bWy, bWz [b3HullNV8]float32

	faceStrideB := b3ConvexHullSoaStride(faceCountB)
	soaNormalsB := GetHullSoaNormals(hullB)
	nxB := soaNormalsB[0:faceStrideB]
	nyB := soaNormalsB[faceStrideB : 2*faceStrideB]
	nzB := soaNormalsB[2*faceStrideB : 3*faceStrideB]

	wideFaceCountB := b3RoundUpToSIMDWidth8(faceCountB)
	b3NegativeTransformFromSoAW8(R, xfB.P, nxB, nyB, nzB, wideFaceCountB, bFNx[:], bFNy[:], bFNz[:], false)
	b3NegativeTransformFromSoAW8(R, xfB.P, vxB, vyB, vzB, wideVertexCountB, bWx[:], bWy[:], bWz[:], true)

	var aN0x, aN0y, aN0z [b3HullNE8]float32
	var aN1x, aN1y, aN1z [b3HullNE8]float32
	var aDx, aDy, aDz [b3HullNE8]float32
	var aV0x, aV0y, aV0z [b3HullNE8]float32
	var aTol [b3HullNE8]float32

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
	zero := b3ZeroW8()
	zeroV := b3Vec3W8{zero, zero, zero}
	b3StoreVW8(aN0x[na:], aN0y[na:], aN0z[na:], zeroV)
	b3StoreVW8(aN1x[na:], aN1y[na:], aN1z[na:], zeroV)
	b3StoreVW8(aDx[na:], aDy[na:], aDz[na:], zeroV)
	b3StoreVW8(aV0x[na:], aV0y[na:], aV0z[na:], zeroV)
	b3StoreW8(aTol[na:], zero)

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
		earlyOut := b3SATEdgeInnerLoopW8(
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

func b3SATEdgeInnerLoopW8Scalar(
	nC, nD, dc, pB Vec3,
	aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol []float32,
	na int, epsScalar, speculativeDistance float32, earlyReturn bool,
	bestSep *float32, bestNormal *Vec3, bestEdgeSlot *int,
) bool {
	C := b3SplatVW8(nC)
	D := b3SplatVW8(nD)
	DC := b3SplatVW8(dc)
	bv0 := b3SplatVW8(pB)
	EPS := b3SplatW8(epsScalar)
	INF := b3SplatW8(float32(math.Inf(1)))
	oneW := b3SplatW8(1.0)

	curBest := *bestSep

	for i := 0; i < na; i += b3SIMDWidth8 {
		n0 := b3LoadVW8(aN0x[i:], aN0y[i:], aN0z[i:])
		n1 := b3LoadVW8(aN1x[i:], aN1y[i:], aN1z[i:])
		d := b3LoadVW8(aDx[i:], aDy[i:], aDz[i:])
		av0 := b3LoadVW8(aV0x[i:], aV0y[i:], aV0z[i:])
		tol := b3LoadW8(aTol[i:])

		CBA := b3DotW8(C, d)
		DBA := b3DotW8(D, d)
		ADC := b3DotW8(n0, DC)
		BDC := b3DotW8(n1, DC)

		m1 := b3LessThanW8(b3MulW8(CBA, DBA), EPS)
		m2 := b3LessThanW8(b3MulW8(ADC, BDC), EPS)
		m3 := b3LessThanW8(b3MulW8(CBA, BDC), EPS)

		maxCD := b3MaxW8(b3MulW8(CBA, CBA), b3MulW8(DBA, DBA))
		notParallel := b3GreaterThanW8(maxCD, tol)
		mask := b3AndW8(b3AndW8(m1, m2), b3AndW8(m3, notParallel))

		if !b3AnyTrueW8(mask) {
			continue
		}

		t := b3DivW8(b3NegW8(CBA), b3SubW8(DBA, CBA))
		n := b3MulAddSVW8(C, t, b3SubVW8(D, C))
		len2 := b3DotW8(n, n)
		inv := b3DivW8(oneW, b3SqrtW8(len2))
		n = b3MulSVW8(inv, n)

		support := b3DotW8(b3AddVW8(av0, bv0), n)
		support = b3BlendW8(INF, support, mask)
		separation := b3NegW8(support)

		improves := b3GreaterThanW8(separation, b3SplatW8(curBest))
		if !b3AnyTrueW8(improves) {
			continue
		}

		for lane := 0; lane < b3SIMDWidth8; lane++ {
			s := separation[lane]
			if s > curBest {
				curBest = s
				*bestSep = s
				*bestNormal = Vec3{n.X[lane], n.Y[lane], n.Z[lane]}
				*bestEdgeSlot = i + lane
				if s > speculativeDistance && earlyReturn {
					return true
				}
			}
		}
	}
	return false
}
