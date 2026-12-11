// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// amd64 SIMD kernel bindings (SSE2 4-wide + AVX2 8-wide Plan 9 assembly).

//go:build amd64

package box3d

// ---- Geometry 3-vector SSE2 assembly declarations (simd_geom_amd64.s) ----

//go:noescape
func b3OverlapAABBVAsm(a, b *AABB) bool

//go:noescape
func b3TestBoundsOverlapAsm(min1, max1, min2, max2 *Vec3) bool

//go:noescape
func b3TestBoundsRayOverlapAsm(nodeMin, nodeMax, rayStart, rayDelta *Vec3) bool

//go:noescape
func b3TestBoundsTriangleOverlapAsm(nodeCenter, nodeExtent, v1, v2, v3 *Vec3) bool

//go:noescape
func b3IntersectRayTriangleAsm(rayStart, rayDelta, v1, v2, v3 *Vec3) float32

func b3OverlapAABBV(a, b AABB) bool {
	return b3OverlapAABBVAsm(&a, &b)
}

func b3TestBoundsOverlap(nodeMin1, nodeMax1, nodeMin2, nodeMax2 b3V32) bool {
	return b3TestBoundsOverlapAsm(&nodeMin1, &nodeMax1, &nodeMin2, &nodeMax2)
}

func b3TestBoundsRayOverlap(nodeMin, nodeMax, rayStart, rayDelta b3V32) bool {
	return b3TestBoundsRayOverlapAsm(&nodeMin, &nodeMax, &rayStart, &rayDelta)
}

func b3TestBoundsTriangleOverlap(nodeCenter, nodeExtent, vertex1, vertex2, vertex3 b3V32) bool {
	return b3TestBoundsTriangleOverlapAsm(&nodeCenter, &nodeExtent, &vertex1, &vertex2, &vertex3)
}

func b3IntersectRayTriangle(rayStart, rayDelta, vertex1, vertex2, vertex3 b3V32) float32 {
	return b3IntersectRayTriangleAsm(&rayStart, &rayDelta, &vertex1, &vertex2, &vertex3)
}

// ---- SAT, Hull, and Mesh SSE2/AVX2 assembly declarations (simd_sat_amd64.s) ----

//go:noescape
func b3NegativeTransformFromSoAW4Asm(R *Matrix3, p *Vec3, inX, inY, inZ *float32, n int, outX, outY, outZ *float32, isPoint bool)

//go:noescape
func b3NegativeTransformFromSoAW8Asm(R *Matrix3, p *Vec3, inX, inY, inZ *float32, n int, outX, outY, outZ *float32, isPoint bool)

//go:noescape
func b3GetSupportWideW4Asm(normal *Vec3, vx, vy, vz *float32, n int, bias float32) int

//go:noescape
func b3GetSupportWideW8Asm(normal *Vec3, vx, vy, vz *float32, n int, bias float32) int

//go:noescape
func b3GetFaceDotsW4Asm(nx, ny, nz *float32, n int, d *Vec3, out *float32)

//go:noescape
func b3GetFaceDotsW8Asm(nx, ny, nz *float32, n int, d *Vec3, out *float32)

//go:noescape
func b3SATEdgeInnerLoopW4Asm(p *b3SATEdgeLoopParams)

//go:noescape
func b3SATEdgeInnerLoopW8Asm(p *b3SATEdgeLoopParams)

//go:noescape
func b3FindHullSupportVertexW4Asm(vx, vy, vz *float32, loopCount int, dir *Vec3) int

//go:noescape
func b3MeshEncodeRingEntriesW4Asm(xs, ys, zs *float32, count int)

//go:noescape
func b3MeshComputeDihedralAnglesW4Asm(ys, xs, lenSqs *float32, count int)

//go:noescape
func b3MeshPrimitiveBoundsW4Asm(prims *b3Primitive, count int, out *AABB)

//go:noescape
func b3MeshPrimitiveCenterBoundsW4Asm(prims *b3Primitive, count int, out *AABB)

//go:noescape
func b3MeshTransformCull4Asm(p *b3MeshCullParams) uint32

func b3FindHullSupportVertexW4(vx, vy, vz []float32, loopCount int, direction Vec3) int {
	if loopCount <= 0 {
		return NullIndex
	}
	return b3FindHullSupportVertexW4Asm(&vx[0], &vy[0], &vz[0], loopCount, &direction)
}

func b3MeshPrimitiveBoundsW4(primitives []b3Primitive) AABB {
	if len(primitives) == 0 {
		return AABB{LowerBound: Vec3{fltMax, fltMax, fltMax}, UpperBound: Vec3{-fltMax, -fltMax, -fltMax}}
	}
	var out AABB
	b3MeshPrimitiveBoundsW4Asm(&primitives[0], len(primitives), &out)
	return out
}

func b3MeshPrimitiveCenterBoundsW4(primitives []b3Primitive) AABB {
	var out AABB
	b3MeshPrimitiveCenterBoundsW4Asm(&primitives[0], len(primitives), &out)
	return out
}

func b3MeshEncodeRingEntriesW4(xs, ys, zs []float32, count int) {
	if count <= 0 {
		return
	}
	b3MeshEncodeRingEntriesW4Asm(&xs[0], &ys[0], &zs[0], count)
}

func b3MeshComputeDihedralAnglesW4(ys, xs, lenSqs []float32, count int) {
	if count <= 0 {
		return
	}
	b3MeshComputeDihedralAnglesW4Asm(&ys[0], &xs[0], &lenSqs[0], count)
}

func b3MeshTransformCull4(p *b3MeshCullParams) uint32 {
	return b3MeshTransformCull4Asm(p)
}

func b3NegativeTransformFromSoAW4(R Matrix3, p Vec3, inX, inY, inZ []float32, n int, outX, outY, outZ []float32, isPoint bool) {
	if n <= 0 {
		return
	}
	b3NegativeTransformFromSoAW4Asm(&R, &p, &inX[0], &inY[0], &inZ[0], n, &outX[0], &outY[0], &outZ[0], isPoint)
}

func b3NegativeTransformFromSoAW8(R Matrix3, p Vec3, inX, inY, inZ []float32, n int, outX, outY, outZ []float32, isPoint bool) {
	if n <= 0 {
		return
	}
	if b3HasAVX2 {
		b3NegativeTransformFromSoAW8Asm(&R, &p, &inX[0], &inY[0], &inZ[0], n, &outX[0], &outY[0], &outZ[0], isPoint)
		return
	}
	b3NegativeTransformFromSoAW8Scalar(R, p, inX, inY, inZ, n, outX, outY, outZ, isPoint)
}

func b3GetSupportWideW4Idx(normal Vec3, vx, vy, vz []float32, n int, bias float32) int {
	if n <= 0 {
		return 0
	}
	return b3GetSupportWideW4Asm(&normal, &vx[0], &vy[0], &vz[0], n, bias)
}

func b3GetSupportWideW8(normal Vec3, vx, vy, vz []float32, n int, bias float32) int {
	if n <= 0 {
		return 0
	}
	if b3HasAVX2 {
		return b3GetSupportWideW8Asm(&normal, &vx[0], &vy[0], &vz[0], n, bias)
	}
	return b3GetSupportWideW8Scalar(normal, vx, vy, vz, n, bias)
}

func b3GetFaceDotsSoAW4(nx, ny, nz []float32, wideFaceCount int, d Vec3, dots []float32) {
	if wideFaceCount <= 0 {
		return
	}
	b3GetFaceDotsW4Asm(&nx[0], &ny[0], &nz[0], wideFaceCount, &d, &dots[0])
}

func b3GetFaceDotsSoAW8(nx, ny, nz []float32, wideFaceCount int, d Vec3, dots []float32) {
	if wideFaceCount <= 0 {
		return
	}
	if b3HasAVX2 {
		b3GetFaceDotsW8Asm(&nx[0], &ny[0], &nz[0], wideFaceCount, &d, &dots[0])
		return
	}
	b3GetFaceDotsW8Scalar(nx, ny, nz, wideFaceCount, d, dots)
}

func b3SATEdgeInnerLoopW4(
	nC, nD, dc, pB Vec3,
	aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol []float32,
	na int, epsScalar, speculativeDistance float32, earlyReturn bool,
	bestSep *float32, bestNormal *Vec3, bestEdgeSlot *int,
) bool {
	if na <= 0 {
		return false
	}
	er := int32(0)
	if earlyReturn {
		er = 1
	}
	params := b3SATEdgeLoopParams{
		aN0x:                &aN0x[0],
		aN0y:                &aN0y[0],
		aN0z:                &aN0z[0],
		aN1x:                &aN1x[0],
		aN1y:                &aN1y[0],
		aN1z:                &aN1z[0],
		aDx:                 &aDx[0],
		aDy:                 &aDy[0],
		aDz:                 &aDz[0],
		aV0x:                &aV0x[0],
		aV0y:                &aV0y[0],
		aV0z:                &aV0z[0],
		aTol:                &aTol[0],
		nC:                  nC,
		nD:                  nD,
		dc:                  dc,
		pB:                  pB,
		na:                  int32(na),
		earlyReturn:         er,
		epsScalar:           epsScalar,
		speculativeDistance: speculativeDistance,
		bestSep:             *bestSep,
		bestNormal:          *bestNormal,
		bestEdgeSlot:        -1,
	}
	b3SATEdgeInnerLoopW4Asm(&params)
	if params.bestEdgeSlot >= 0 {
		*bestSep = params.bestSep
		*bestNormal = params.bestNormal
		*bestEdgeSlot = int(params.bestEdgeSlot)
	}
	return params.earlyOut != 0
}

func b3SATEdgeInnerLoopW8(
	nC, nD, dc, pB Vec3,
	aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol []float32,
	na int, epsScalar, speculativeDistance float32, earlyReturn bool,
	bestSep *float32, bestNormal *Vec3, bestEdgeSlot *int,
) bool {
	if na <= 0 {
		return false
	}
	if !b3HasAVX2 {
		return b3SATEdgeInnerLoopW8Scalar(
			nC, nD, dc, pB,
			aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol,
			na, epsScalar, speculativeDistance, earlyReturn,
			bestSep, bestNormal, bestEdgeSlot,
		)
	}
	er := int32(0)
	if earlyReturn {
		er = 1
	}
	params := b3SATEdgeLoopParams{
		aN0x:                &aN0x[0],
		aN0y:                &aN0y[0],
		aN0z:                &aN0z[0],
		aN1x:                &aN1x[0],
		aN1y:                &aN1y[0],
		aN1z:                &aN1z[0],
		aDx:                 &aDx[0],
		aDy:                 &aDy[0],
		aDz:                 &aDz[0],
		aV0x:                &aV0x[0],
		aV0y:                &aV0y[0],
		aV0z:                &aV0z[0],
		aTol:                &aTol[0],
		nC:                  nC,
		nD:                  nD,
		dc:                  dc,
		pB:                  pB,
		na:                  int32(na),
		earlyReturn:         er,
		epsScalar:           epsScalar,
		speculativeDistance: speculativeDistance,
		bestSep:             *bestSep,
		bestNormal:          *bestNormal,
		bestEdgeSlot:        -1,
	}
	b3SATEdgeInnerLoopW8Asm(&params)
	if params.bestEdgeSlot >= 0 {
		*bestSep = params.bestSep
		*bestNormal = params.bestNormal
		*bestEdgeSlot = int(params.bestEdgeSlot)
	}
	return params.earlyOut != 0
}

// ---- Contact Solver SSE2/AVX2 assembly declarations (simd_solver_amd64.s) ----

//go:noescape
func b3WarmStartConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, sc *b3SolverScratchW4)

//go:noescape
func b3WarmStartConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, sc *b3SolverScratchW8)

//go:noescape
func b3PushConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, p *b3PushParams, sc *b3SolverScratchW4)

//go:noescape
func b3PushConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, p *b3PushParams, sc *b3SolverScratchW8)

//go:noescape
func b3SolveConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, invH float32, sc *b3SolverScratchW4)

//go:noescape
func b3SolveConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, invH float32, sc *b3SolverScratchW8)

//go:noescape
func b3ApplyRestitutionConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, invH, negThreshold float32, propagate bool, sc *b3SolverScratchW4)

//go:noescape
func b3ApplyRestitutionConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, invH, negThreshold float32, propagate bool, sc *b3SolverScratchW8)

func b3WarmStartConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState) {
	if manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3WarmStartConstraintW4Scalar(c, manifolds, manifoldCount, states)
		return
	}
	var sc b3SolverScratchW4
	b3WarmStartConstraintW4Asm(c, &manifolds[0], manifoldCount, &states[0], &sc)
}

func b3PushConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState, p *b3PushParams) {
	if manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3PushConstraintW4Scalar(c, manifolds, manifoldCount, states, p)
		return
	}
	var sc b3SolverScratchW4
	b3PushConstraintW4Asm(c, &manifolds[0], manifoldCount, &states[0], p, &sc)
}

func b3SolveConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState, invH float32) {
	if manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3SolveConstraintW4Scalar(c, manifolds, manifoldCount, states, invH)
		return
	}
	var sc b3SolverScratchW4
	b3SolveConstraintW4Asm(c, &manifolds[0], manifoldCount, &states[0], invH, &sc)
}

func b3ApplyRestitutionConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState, invH, negThreshold float32, propagate bool) {
	if manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3ApplyRestitutionConstraintW4Scalar(c, manifolds, manifoldCount, states, invH, negThreshold, propagate)
		return
	}
	var sc b3SolverScratchW4
	b3ApplyRestitutionConstraintW4Asm(c, &manifolds[0], manifoldCount, &states[0], invH, negThreshold, propagate, &sc)
}

func b3WarmStartConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState) {
	if !b3HasAVX2 || manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3WarmStartConstraintW8Scalar(c, manifolds, manifoldCount, states)
		return
	}
	var sc b3SolverScratchW8
	b3WarmStartConstraintW8Asm(c, &manifolds[0], manifoldCount, &states[0], &sc)
}

func b3PushConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState, p *b3PushParams) {
	if !b3HasAVX2 || manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3PushConstraintW8Scalar(c, manifolds, manifoldCount, states, p)
		return
	}
	var sc b3SolverScratchW8
	b3PushConstraintW8Asm(c, &manifolds[0], manifoldCount, &states[0], p, &sc)
}

func b3SolveConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState, invH float32) {
	if !b3HasAVX2 || manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3SolveConstraintW8Scalar(c, manifolds, manifoldCount, states, invH)
		return
	}
	var sc b3SolverScratchW8
	b3SolveConstraintW8Asm(c, &manifolds[0], manifoldCount, &states[0], invH, &sc)
}

func b3ApplyRestitutionConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState, invH, negThreshold float32, propagate bool) {
	if !b3HasAVX2 || manifoldCount <= 0 || len(manifolds) == 0 || len(states) == 0 {
		b3ApplyRestitutionConstraintW8Scalar(c, manifolds, manifoldCount, states, invH, negThreshold, propagate)
		return
	}
	var sc b3SolverScratchW8
	b3ApplyRestitutionConstraintW8Asm(c, &manifolds[0], manifoldCount, &states[0], invH, negThreshold, propagate, &sc)
}
