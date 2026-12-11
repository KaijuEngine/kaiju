// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// Shared flat parameter and scratch structs with fixed, test-verified layouts for SIMD assembly kernels.

package box3d

// b3SATEdgeLoopParams holds all inputs and outputs for the SAT edge-pair inner loop
// (4-wide SSE2/NEON and 8-wide AVX2). All fields have fixed offsets verified by simd_layout_test.go.
type b3SATEdgeLoopParams struct {
	// Pointers to SoA A-edge arrays (offsets 0..103, 13 pointers * 8 = 104 bytes on 64-bit)
	aN0x *float32 // 0
	aN0y *float32 // 8
	aN0z *float32 // 16
	aN1x *float32 // 24
	aN1y *float32 // 32
	aN1z *float32 // 40
	aDx  *float32 // 48
	aDy  *float32 // 56
	aDz  *float32 // 64
	aV0x *float32 // 72
	aV0y *float32 // 80
	aV0z *float32 // 88
	aTol *float32 // 96

	// B-edge vectors (offsets 104..151, 4 * 12 = 48 bytes)
	nC Vec3 // 104
	nD Vec3 // 116
	dc Vec3 // 128
	pB Vec3 // 140

	// Scalars & outputs (offsets 152..191)
	na                  int32   // 152
	earlyReturn         int32   // 156 (0 or 1)
	epsScalar           float32 // 160
	speculativeDistance float32 // 164
	bestSep             float32 // 168 (in/out)
	bestNormal          Vec3    // 172 (in/out)
	bestEdgeSlot        int32   // 184 (out, -1 if not improved)
	earlyOut            int32   // 188 (out, 0 or 1)
}

// b3MeshCullParams holds inputs and outputs for 4-wide mesh triangle transform + AABB culling.
type b3MeshCullParams struct {
	// Relative transform A->B (offsets 0..47)
	m Matrix3 // 0..35
	p Vec3    // 36..47

	// Hull bounds and margin (offsets 48..75)
	hullLower Vec3    // 48..59
	hullUpper Vec3    // 60..71
	margin    float32 // 72..75
	hasHull   int32   // 76..79 (0 or 1)

	// Input 3 vertices * 4 lanes in AoS Vec3 (offsets 80..223: 12 * 12 = 144 bytes)
	lanes [3][4]Vec3 // 80..223

	// Output transformed SoA coordinates (offsets 224..367: 9 * 16 = 144 bytes)
	outX [3][4]float32 // 224..271
	outY [3][4]float32 // 272..319
	outZ [3][4]float32 // 320..367
}

// b3MeshTransformCull4Scalar is the pure-Go scalar fallback for 4-wide mesh triangle transform + AABB cull.
func b3MeshTransformCull4Scalar(p *b3MeshCullParams) uint32 {
	cxx := b3SplatW4(p.m.CX.X)
	cxy := b3SplatW4(p.m.CX.Y)
	cxz := b3SplatW4(p.m.CX.Z)
	cyx := b3SplatW4(p.m.CY.X)
	cyy := b3SplatW4(p.m.CY.Y)
	cyz := b3SplatW4(p.m.CY.Z)
	czx := b3SplatW4(p.m.CZ.X)
	czy := b3SplatW4(p.m.CZ.Y)
	czz := b3SplatW4(p.m.CZ.Z)
	px := b3SplatW4(p.p.X)
	py := b3SplatW4(p.p.Y)
	pz := b3SplatW4(p.p.Z)

	var vx, vy, vz [3]b3FloatW4
	for k := 0; k < 3; k++ {
		ax := b3SetW4(p.lanes[k][0].X, p.lanes[k][1].X, p.lanes[k][2].X, p.lanes[k][3].X)
		ay := b3SetW4(p.lanes[k][0].Y, p.lanes[k][1].Y, p.lanes[k][2].Y, p.lanes[k][3].Y)
		az := b3SetW4(p.lanes[k][0].Z, p.lanes[k][1].Z, p.lanes[k][2].Z, p.lanes[k][3].Z)

		vx[k] = b3AddW4(b3AddW4(b3AddW4(b3MulW4(cxx, ax), b3MulW4(cyx, ay)), b3MulW4(czx, az)), px)
		vy[k] = b3AddW4(b3AddW4(b3AddW4(b3MulW4(cxy, ax), b3MulW4(cyy, ay)), b3MulW4(czy, az)), py)
		vz[k] = b3AddW4(b3AddW4(b3AddW4(b3MulW4(cxz, ax), b3MulW4(cyz, ay)), b3MulW4(czz, az)), pz)

		b3StoreW4(p.outX[k][:], vx[k])
		b3StoreW4(p.outY[k][:], vy[k])
		b3StoreW4(p.outZ[k][:], vz[k])
	}

	if p.hasHull == 0 {
		return 0
	}

	marginW := b3SplatW4(p.margin)
	hullLowerX := b3SplatW4(p.hullLower.X)
	hullLowerY := b3SplatW4(p.hullLower.Y)
	hullLowerZ := b3SplatW4(p.hullLower.Z)
	hullUpperX := b3SplatW4(p.hullUpper.X)
	hullUpperY := b3SplatW4(p.hullUpper.Y)
	hullUpperZ := b3SplatW4(p.hullUpper.Z)

	lowerX := b3SubW4(b3MinW4(vx[0], b3MinW4(vx[1], vx[2])), marginW)
	lowerY := b3SubW4(b3MinW4(vy[0], b3MinW4(vy[1], vy[2])), marginW)
	lowerZ := b3SubW4(b3MinW4(vz[0], b3MinW4(vz[1], vz[2])), marginW)
	upperX := b3AddW4(b3MaxW4(vx[0], b3MaxW4(vx[1], vx[2])), marginW)
	upperY := b3AddW4(b3MaxW4(vy[0], b3MaxW4(vy[1], vy[2])), marginW)
	upperZ := b3AddW4(b3MaxW4(vz[0], b3MaxW4(vz[1], vz[2])), marginW)

	separated := b3OrW4(b3LessThanW4(upperX, hullLowerX), b3GreaterThanW4(lowerX, hullUpperX))
	separated = b3OrW4(separated, b3OrW4(b3LessThanW4(upperY, hullLowerY), b3GreaterThanW4(lowerY, hullUpperY)))
	separated = b3OrW4(separated, b3OrW4(b3LessThanW4(upperZ, hullLowerZ), b3GreaterThanW4(lowerZ, hullUpperZ)))

	return uint32(b3MoveMaskW4(separated))
}

// b3SolverScratchW4 is caller-stack-allocated workspace for W4 contact solver assembly kernels
// so all assembly routines stay NOSPLIT with zero heap allocation.
type b3SolverScratchW4 struct {
	bA b3BodyStateW4 // offset 0 (208 bytes)
	bB b3BodyStateW4 // offset 208 (208 bytes)
	// Scratch vectors (offsets 416..895: 30 * 16 = 480 bytes)
	t [30]b3FloatW4
}

// b3SolverScratchW8 is caller-stack-allocated workspace for W8 AVX2 contact solver assembly kernels.
type b3SolverScratchW8 struct {
	bA b3BodyStateW8 // offset 0 (416 bytes)
	bB b3BodyStateW8 // offset 416 (416 bytes)
	// Scratch vectors (offsets 832..1791: 30 * 32 = 960 bytes)
	t [30]b3FloatW8
}
