// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// The ARM64 NEON kernels use assembler instructions introduced in Go 1.27.

//go:build !amd64 && (!arm64 || !go1.27)

package box3d

// Geometry 3-vector kernels
func b3OverlapAABBV(a, b AABB) bool { return b3OverlapAABBVScalar(a, b) }
func b3TestBoundsOverlap(nodeMin1, nodeMax1, nodeMin2, nodeMax2 b3V32) bool {
	return b3TestBoundsOverlapScalar(nodeMin1, nodeMax1, nodeMin2, nodeMax2)
}
func b3TestBoundsRayOverlap(nodeMin, nodeMax, rayStart, rayDelta b3V32) bool {
	return b3TestBoundsRayOverlapScalar(nodeMin, nodeMax, rayStart, rayDelta)
}
func b3TestBoundsTriangleOverlap(nodeCenter, nodeExtent, vertex1, vertex2, vertex3 b3V32) bool {
	return b3TestBoundsTriangleOverlapScalar(nodeCenter, nodeExtent, vertex1, vertex2, vertex3)
}
func b3IntersectRayTriangle(rayStart, rayDelta, vertex1, vertex2, vertex3 b3V32) float32 {
	return b3IntersectRayTriangleScalar(rayStart, rayDelta, vertex1, vertex2, vertex3)
}

// Hull & Mesh 4-wide kernels
func b3FindHullSupportVertexW4(vx, vy, vz []float32, loopCount int, direction Vec3) int {
	return b3FindHullSupportVertexScalar(vx, vy, vz, loopCount, direction)
}
func b3MeshPrimitiveBoundsW4(primitives []b3Primitive) AABB {
	return b3PrimitiveBoundsScalar(primitives)
}
func b3MeshPrimitiveCenterBoundsW4(primitives []b3Primitive) AABB {
	return b3PrimitiveCenterBoundsScalar(primitives)
}
func b3MeshEncodeRingEntriesW4(xs, ys, zs []float32, count int) {
	b3MeshEncodeRingEntriesW4Scalar(xs, ys, zs, count)
}
func b3MeshComputeDihedralAnglesW4(ys, xs, lenSqs []float32, count int) {
	b3MeshComputeDihedralAnglesW4Scalar(ys, xs, lenSqs, count)
}
func b3MeshTransformCull4(p *b3MeshCullParams) uint32 {
	return b3MeshTransformCull4Scalar(p)
}

// Convex SAT kernels
func b3NegativeTransformFromSoAW4(R Matrix3, p Vec3, inX, inY, inZ []float32, n int, outX, outY, outZ []float32, isPoint bool) {
	b3NegativeTransformFromSoAW4Scalar(R, p, inX, inY, inZ, n, outX, outY, outZ, isPoint)
}
func b3NegativeTransformFromSoAW8(R Matrix3, p Vec3, inX, inY, inZ []float32, n int, outX, outY, outZ []float32, isPoint bool) {
	b3NegativeTransformFromSoAW8Scalar(R, p, inX, inY, inZ, n, outX, outY, outZ, isPoint)
}
func b3GetSupportWideW4Idx(normal Vec3, vx, vy, vz []float32, n int, bias float32) int {
	return b3GetSupportWideW4Scalar(normal, vx, vy, vz, n, bias)
}
func b3GetSupportWideW8(normal Vec3, vx, vy, vz []float32, n int, bias float32) int {
	return b3GetSupportWideW8Scalar(normal, vx, vy, vz, n, bias)
}
func b3GetFaceDotsSoAW4(nx, ny, nz []float32, wideFaceCount int, d Vec3, dots []float32) {
	b3GetFaceDotsW4Scalar(nx, ny, nz, wideFaceCount, d, dots)
}
func b3GetFaceDotsSoAW8(nx, ny, nz []float32, wideFaceCount int, d Vec3, dots []float32) {
	b3GetFaceDotsW8Scalar(nx, ny, nz, wideFaceCount, d, dots)
}
func b3SATEdgeInnerLoopW4(
	nC, nD, dc, pB Vec3,
	aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol []float32,
	na int, epsScalar, speculativeDistance float32, earlyReturn bool,
	bestSep *float32, bestNormal *Vec3, bestEdgeSlot *int,
) bool {
	return b3SATEdgeInnerLoopW4Scalar(
		nC, nD, dc, pB,
		aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol,
		na, epsScalar, speculativeDistance, earlyReturn,
		bestSep, bestNormal, bestEdgeSlot,
	)
}
func b3SATEdgeInnerLoopW8(
	nC, nD, dc, pB Vec3,
	aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol []float32,
	na int, epsScalar, speculativeDistance float32, earlyReturn bool,
	bestSep *float32, bestNormal *Vec3, bestEdgeSlot *int,
) bool {
	return b3SATEdgeInnerLoopW8Scalar(
		nC, nD, dc, pB,
		aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol,
		na, epsScalar, speculativeDistance, earlyReturn,
		bestSep, bestNormal, bestEdgeSlot,
	)
}

// Contact Solver kernels
func b3WarmStartConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState) {
	b3WarmStartConstraintW4Scalar(c, manifolds, manifoldCount, states)
}
func b3PushConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState, p *b3PushParams) {
	b3PushConstraintW4Scalar(c, manifolds, manifoldCount, states, p)
}
func b3SolveConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState, invH float32) {
	b3SolveConstraintW4Scalar(c, manifolds, manifoldCount, states, invH)
}
func b3ApplyRestitutionConstraintW4(c *b3ContactConstraintWideW4, manifolds []b3ContactManifoldWideW4, manifoldCount int, states []b3BodyState, invH, negThreshold float32, propagate bool) {
	b3ApplyRestitutionConstraintW4Scalar(c, manifolds, manifoldCount, states, invH, negThreshold, propagate)
}
func b3WarmStartConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState) {
	b3WarmStartConstraintW8Scalar(c, manifolds, manifoldCount, states)
}
func b3PushConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState, p *b3PushParams) {
	b3PushConstraintW8Scalar(c, manifolds, manifoldCount, states, p)
}
func b3SolveConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState, invH float32) {
	b3SolveConstraintW8Scalar(c, manifolds, manifoldCount, states, invH)
}
func b3ApplyRestitutionConstraintW8(c *b3ContactConstraintWideW8, manifolds []b3ContactManifoldWideW8, manifoldCount int, states []b3BodyState, invH, negThreshold float32, propagate bool) {
	b3ApplyRestitutionConstraintW8Scalar(c, manifolds, manifoldCount, states, invH, negThreshold, propagate)
}
