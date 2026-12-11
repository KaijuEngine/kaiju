// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

//go:build amd64

package box3d

import (
	"bytes"
	"math"
	"testing"
	"unsafe"
)

func f32BitsEq(a, b float32) bool {
	return math.Float32bits(a) == math.Float32bits(b)
}

func TestSIMDGeometryAsmMatchesScalar(t *testing.T) {
	rng := uint32(0x12345678)
	nextF := func() float32 {
		rng = rng*1664525 + 1013904223
		return float32(int32(rng)>>8) * 1e-6
	}
	nextVec := func() Vec3 { return Vec3{nextF(), nextF(), nextF()} }

	for i := 0; i < 500; i++ {
		a1 := nextVec()
		a2 := Vec3{a1.X + AbsFloat(nextF()), a1.Y + AbsFloat(nextF()), a1.Z + AbsFloat(nextF())}
		b1 := nextVec()
		b2 := Vec3{b1.X + AbsFloat(nextF()), b1.Y + AbsFloat(nextF()), b1.Z + AbsFloat(nextF())}

		aa := AABB{LowerBound: a1, UpperBound: a2}
		bb := AABB{LowerBound: b1, UpperBound: b2}
		if got, want := b3OverlapAABBVAsm(&aa, &bb), b3OverlapAABBVScalar(aa, bb); got != want {
			t.Fatalf("i=%d OverlapAABBV: asm=%v scalar=%v", i, got, want)
		}
		if got, want := b3TestBoundsOverlapAsm(&a1, &a2, &b1, &b2), b3TestBoundsOverlapScalar(a1, a2, b1, b2); got != want {
			t.Fatalf("i=%d TestBoundsOverlap: asm=%v scalar=%v", i, got, want)
		}

		rs := nextVec()
		rd := nextVec()
		if got, want := b3TestBoundsRayOverlapAsm(&a1, &a2, &rs, &rd), b3TestBoundsRayOverlapScalar(a1, a2, rs, rd); got != want {
			t.Fatalf("i=%d TestBoundsRayOverlap: asm=%v scalar=%v", i, got, want)
		}

		nc := nextVec()
		ne := Vec3{AbsFloat(nextF()) + 0.1, AbsFloat(nextF()) + 0.1, AbsFloat(nextF()) + 0.1}
		v1, v2, v3 := nextVec(), nextVec(), nextVec()
		if got, want := b3TestBoundsTriangleOverlapAsm(&nc, &ne, &v1, &v2, &v3), b3TestBoundsTriangleOverlapScalar(nc, ne, v1, v2, v3); got != want {
			t.Fatalf("i=%d TestBoundsTriangleOverlap: asm=%v scalar=%v", i, got, want)
		}
		if got, want := b3IntersectRayTriangleAsm(&rs, &rd, &v1, &v2, &v3), b3IntersectRayTriangleScalar(rs, rd, v1, v2, v3); !f32BitsEq(got, want) {
			t.Fatalf("i=%d IntersectRayTriangle: asm=%g (%08x) scalar=%g (%08x)", i, got, math.Float32bits(got), want, math.Float32bits(want))
		}
	}
}

func TestSIMDSATAndMeshAsmMatchesScalar(t *testing.T) {
	rng := uint32(0xdeadbeef)
	nextF := func() float32 {
		rng = rng*1664525 + 1013904223
		return float32(int32(rng)>>8) * 1e-6
	}

	// 1. NegativeTransformFromSoA W4 & W8
	R := MakeMatrixFromQuat(NormalizeQuat(Quat{V: Vec3{0.2, -0.5, 0.3}, S: 0.8}))
	p := Vec3{1.5, -2.25, 0.75}
	const n = 24
	inX, inY, inZ := make([]float32, n), make([]float32, n), make([]float32, n)
	for i := 0; i < n; i++ {
		inX[i], inY[i], inZ[i] = nextF(), nextF(), nextF()
	}
	for _, isPoint := range []bool{false, true} {
		oX1, oY1, oZ1 := make([]float32, n), make([]float32, n), make([]float32, n)
		oX2, oY2, oZ2 := make([]float32, n), make([]float32, n), make([]float32, n)
		b3NegativeTransformFromSoAW4Asm(&R, &p, &inX[0], &inY[0], &inZ[0], n, &oX1[0], &oY1[0], &oZ1[0], isPoint)
		b3NegativeTransformFromSoAW4Scalar(R, p, inX, inY, inZ, n, oX2, oY2, oZ2, isPoint)
		for i := 0; i < n; i++ {
			if !f32BitsEq(oX1[i], oX2[i]) || !f32BitsEq(oY1[i], oY2[i]) || !f32BitsEq(oZ1[i], oZ2[i]) {
				t.Fatalf("NegTransformW4(isPoint=%v) idx=%d mismatch", isPoint, i)
			}
		}
		if b3HasAVX2 {
			b3NegativeTransformFromSoAW8Asm(&R, &p, &inX[0], &inY[0], &inZ[0], n, &oX1[0], &oY1[0], &oZ1[0], isPoint)
			b3NegativeTransformFromSoAW8Scalar(R, p, inX, inY, inZ, n, oX2, oY2, oZ2, isPoint)
			for i := 0; i < n; i++ {
				if !f32BitsEq(oX1[i], oX2[i]) || !f32BitsEq(oY1[i], oY2[i]) || !f32BitsEq(oZ1[i], oZ2[i]) {
					t.Fatalf("NegTransformW8(isPoint=%v) idx=%d mismatch", isPoint, i)
				}
			}
		}
	}

	// 2. GetSupportWide W4 & W8
	dir := Normalize(Vec3{0.3, -0.7, 0.5})
	bias := float32(100.0)
	if got, want := b3GetSupportWideW4Asm(&dir, &inX[0], &inY[0], &inZ[0], n, bias), b3GetSupportWideW4Scalar(dir, inX, inY, inZ, n, bias); got != want {
		t.Fatalf("GetSupportWideW4: asm=%d scalar=%d", got, want)
	}
	if b3HasAVX2 {
		if got, want := b3GetSupportWideW8Asm(&dir, &inX[0], &inY[0], &inZ[0], n, bias), b3GetSupportWideW8Scalar(dir, inX, inY, inZ, n, bias); got != want {
			t.Fatalf("GetSupportWideW8: asm=%d scalar=%d", got, want)
		}
	}

	// 3. GetFaceDots W4 & W8
	d1, d2 := make([]float32, n), make([]float32, n)
	b3GetFaceDotsW4Asm(&inX[0], &inY[0], &inZ[0], n, &dir, &d1[0])
	b3GetFaceDotsW4Scalar(inX, inY, inZ, n, dir, d2)
	for i := 0; i < n; i++ {
		if !f32BitsEq(d1[i], d2[i]) {
			t.Fatalf("GetFaceDotsW4[%d]: asm=%g scalar=%g", i, d1[i], d2[i])
		}
	}
	if b3HasAVX2 {
		b3GetFaceDotsW8Asm(&inX[0], &inY[0], &inZ[0], n, &dir, &d1[0])
		b3GetFaceDotsW8Scalar(inX, inY, inZ, n, dir, d2)
		for i := 0; i < n; i++ {
			if !f32BitsEq(d1[i], d2[i]) {
				t.Fatalf("GetFaceDotsW8[%d]: asm=%g scalar=%g", i, d1[i], d2[i])
			}
		}
	}

	// 4. FindHullSupportVertex W4
	if got, want := b3FindHullSupportVertexW4Asm(&inX[0], &inY[0], &inZ[0], n, &dir), b3FindHullSupportVertexScalar(inX, inY, inZ, n, dir); got != want {
		t.Fatalf("FindHullSupportVertexW4: asm=%d scalar=%d", got, want)
	}

	// 5. MeshEncodeRingEntries W4
	rx1, ry1, rz1 := append([]float32(nil), inX...), append([]float32(nil), inY...), append([]float32(nil), inZ...)
	rx2, ry2, rz2 := append([]float32(nil), inX...), append([]float32(nil), inY...), append([]float32(nil), inZ...)
	b3MeshEncodeRingEntriesW4Asm(&rx1[0], &ry1[0], &rz1[0], n)
	b3MeshEncodeRingEntriesW4Scalar(rx2, ry2, rz2, n)
	for i := 0; i < n; i++ {
		if !f32BitsEq(rx1[i], rx2[i]) || !f32BitsEq(ry1[i], ry2[i]) {
			t.Fatalf("EncodeRingEntriesW4[%d]: asm=(%g,%g) scalar=(%g,%g)", i, rx1[i], ry1[i], rx2[i], ry2[i])
		}
	}

	// 6. MeshComputeDihedralAngles W4
	ay1, ax1, al1 := make([]float32, n), make([]float32, n), make([]float32, n)
	for i := 0; i < n; i++ {
		ay1[i] = nextF()
		ax1[i] = nextF()
		al1[i] = AbsFloat(nextF()) + 0.01
	}
	ay2 := append([]float32(nil), ay1...)
	b3MeshComputeDihedralAnglesW4Asm(&ay1[0], &ax1[0], &al1[0], n)
	b3MeshComputeDihedralAnglesW4Scalar(ay2, ax1, al1, n)
	for i := 0; i < n; i++ {
		if !f32BitsEq(ay1[i], ay2[i]) {
			t.Fatalf("ComputeDihedralAnglesW4[%d]: asm=%g (%08x) scalar=%g (%08x)",
				i, ay1[i], math.Float32bits(ay1[i]), ay2[i], math.Float32bits(ay2[i]))
		}
	}

	// 7. PrimitiveBounds & PrimitiveCenterBounds W4
	prims := make([]b3Primitive, 17)
	for i := range prims {
		lo := Vec3{nextF(), nextF(), nextF()}
		hi := Vec3{lo.X + AbsFloat(nextF()), lo.Y + AbsFloat(nextF()), lo.Z + AbsFloat(nextF())}
		prims[i].aabb = AABB{LowerBound: lo, UpperBound: hi}
		prims[i].center = MulSV(0.5, Add(lo, hi))
	}
	var pbAsm AABB
	b3MeshPrimitiveBoundsW4Asm(&prims[0], len(prims), &pbAsm)
	pbSc := b3PrimitiveBoundsScalar(prims)
	if pbAsm != pbSc {
		t.Fatalf("PrimitiveBoundsW4: asm=%+v scalar=%+v", pbAsm, pbSc)
	}
	var pcbAsm AABB
	b3MeshPrimitiveCenterBoundsW4Asm(&prims[0], len(prims), &pcbAsm)
	pcbSc := b3PrimitiveCenterBoundsScalar(prims)
	if pcbAsm != pcbSc {
		t.Fatalf("PrimitiveCenterBoundsW4: asm=%+v scalar=%+v", pcbAsm, pcbSc)
	}

	// 8. MeshTransformCull4
	var cp1, cp2 b3MeshCullParams
	cp1.m = R
	cp1.p = p
	cp1.hullLower = Vec3{-2, -2, -2}
	cp1.hullUpper = Vec3{2, 2, 2}
	cp1.margin = 0.05
	cp1.hasHull = 1
	for k := 0; k < 3; k++ {
		for l := 0; l < 4; l++ {
			cp1.lanes[k][l] = Vec3{nextF() * 3, nextF() * 3, nextF() * 3}
		}
	}
	cp2 = cp1
	m1 := b3MeshTransformCull4Asm(&cp1)
	m2 := b3MeshTransformCull4Scalar(&cp2)
	if m1 != m2 || cp1.outX != cp2.outX || cp1.outY != cp2.outY || cp1.outZ != cp2.outZ {
		t.Fatalf("MeshTransformCull4: mask asm=%x scalar=%x", m1, m2)
	}

	// 9. SATEdgeInnerLoop W4 & W8
	aN0x, aN0y, aN0z := make([]float32, n), make([]float32, n), make([]float32, n)
	aN1x, aN1y, aN1z := make([]float32, n), make([]float32, n), make([]float32, n)
	aDx, aDy, aDz := make([]float32, n), make([]float32, n), make([]float32, n)
	aV0x, aV0y, aV0z := make([]float32, n), make([]float32, n), make([]float32, n)
	aTol := make([]float32, n)
	for i := 0; i < n; i++ {
		n0 := Normalize(Vec3{nextF(), nextF(), nextF()})
		n1 := Normalize(Vec3{nextF(), nextF(), nextF()})
		d := Normalize(Vec3{nextF(), nextF(), nextF()})
		aN0x[i], aN0y[i], aN0z[i] = n0.X, n0.Y, n0.Z
		aN1x[i], aN1y[i], aN1z[i] = n1.X, n1.Y, n1.Z
		aDx[i], aDy[i], aDz[i] = d.X, d.Y, d.Z
		aV0x[i], aV0y[i], aV0z[i] = nextF(), nextF(), nextF()
		aTol[i] = 0.001 + AbsFloat(nextF())*0.01
	}
	nC := Normalize(Vec3{0.2, 0.9, -0.3})
	nD := Normalize(Vec3{-0.4, 0.7, 0.5})
	dc := Normalize(Vec3{0.6, -0.1, 0.8})
	pB := Vec3{0.1, 0.2, -0.3}
	for _, earlyRet := range []bool{false, true} {
		s1, s2 := float32(-1e9), float32(-1e9)
		bn1, bn2 := Vec3{}, Vec3{}
		es1, es2 := -1, -1
		r1 := b3SATEdgeInnerLoopW4(nC, nD, dc, pB, aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol, n, 1e-6, 0.05, earlyRet, &s1, &bn1, &es1)
		r2 := b3SATEdgeInnerLoopW4Scalar(nC, nD, dc, pB, aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol, n, 1e-6, 0.05, earlyRet, &s2, &bn2, &es2)
		if r1 != r2 || es1 != es2 || !f32BitsEq(s1, s2) || !f32BitsEq(bn1.X, bn2.X) || !f32BitsEq(bn1.Y, bn2.Y) || !f32BitsEq(bn1.Z, bn2.Z) {
			t.Fatalf("SATEdgeInnerLoopW4(early=%v): asm=(%v,%d,%08x,%v) scalar=(%v,%d,%08x,%v)",
				earlyRet, r1, es1, math.Float32bits(s1), bn1, r2, es2, math.Float32bits(s2), bn2)
		}
		if b3HasAVX2 {
			s1, s2 = float32(-1e9), float32(-1e9)
			bn1, bn2 = Vec3{}, Vec3{}
			es1, es2 = -1, -1
			r1 = b3SATEdgeInnerLoopW8(nC, nD, dc, pB, aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol, n, 1e-6, 0.05, earlyRet, &s1, &bn1, &es1)
			r2 = b3SATEdgeInnerLoopW8Scalar(nC, nD, dc, pB, aN0x, aN0y, aN0z, aN1x, aN1y, aN1z, aDx, aDy, aDz, aV0x, aV0y, aV0z, aTol, n, 1e-6, 0.05, earlyRet, &s2, &bn2, &es2)
			if r1 != r2 || es1 != es2 || !f32BitsEq(s1, s2) || !f32BitsEq(bn1.X, bn2.X) || !f32BitsEq(bn1.Y, bn2.Y) || !f32BitsEq(bn1.Z, bn2.Z) {
				t.Fatalf("SATEdgeInnerLoopW8(early=%v): asm=(%v,%d,%08x,%v) scalar=(%v,%d,%08x,%v)",
					earlyRet, r1, es1, math.Float32bits(s1), bn1, r2, es2, math.Float32bits(s2), bn2)
			}
		}
	}
}

func TestSIMDSolverAsmMatchesScalar(t *testing.T) {
	rng := uint32(0x2468ace1)
	nextF := func() float32 {
		rng = rng*1664525 + 1013904223
		return float32(int32(rng)>>9) * 1e-6
	}
	randVec := func() Vec3 { return Vec3{nextF(), nextF(), nextF()} }
	makeBasis := func(n Vec3) (Vec3, Vec3) {
		up := Vec3{0, 1, 0}
		if AbsFloat(n.Y) > 0.9 {
			up = Vec3{1, 0, 0}
		}
		t1 := Normalize(Cross(n, up))
		t2 := Cross(n, t1)
		return t1, t2
	}
	randSym3 := func() (cxx, cxy, cxz, cyy, cyz, czz float32) {
		return 0.5 + AbsFloat(nextF()), nextF() * 0.1, nextF() * 0.1, 0.5 + AbsFloat(nextF()), nextF() * 0.1, 0.5 + AbsFloat(nextF())
	}

	makeStates := func() []b3BodyState {
		st := make([]b3BodyState, 16)
		for i := range st {
			flags := uint32(b3DynamicFlag)
			if i%5 == 0 {
				flags = 0 // non-dynamic body
			}
			st[i] = b3BodyState{
				linearVelocity:  randVec(),
				angularVelocity: randVec(),
				deltaPosition:   randVec(),
				flags:           flags,
				deltaRotation:   NormalizeQuat(Quat{V: randVec(), S: 0.9}),
			}
		}
		return st
	}

	assertStatesEq := func(label string, a, b []b3BodyState) {
		t.Helper()
		for i := range a {
			sa, sb := &a[i], &b[i]
			if !f32BitsEq(sa.linearVelocity.X, sb.linearVelocity.X) ||
				!f32BitsEq(sa.linearVelocity.Y, sb.linearVelocity.Y) ||
				!f32BitsEq(sa.linearVelocity.Z, sb.linearVelocity.Z) ||
				!f32BitsEq(sa.angularVelocity.X, sb.angularVelocity.X) ||
				!f32BitsEq(sa.angularVelocity.Y, sb.angularVelocity.Y) ||
				!f32BitsEq(sa.angularVelocity.Z, sb.angularVelocity.Z) {
				t.Fatalf("%s state[%d] mismatch:\n  asm=(v=%v, w=%v)\n  sca=(v=%v, w=%v)",
					label, i, sa.linearVelocity, sa.angularVelocity, sb.linearVelocity, sb.angularVelocity)
			}
		}
	}

	pushParams := b3PushParams{
		invH:                60.0,
		contactSpeed:        -5.0,
		dynamicBiasRate:     12.0,
		dynamicMassScale:    0.9,
		dynamicImpulseScale: 0.85,
		staticBiasRate:      24.0,
		staticMassScale:     0.95,
		staticImpulseScale:  0.8,
	}

	// ---- W4 (SSE2) ----
	setW4 := func(f *b3FloatW4, l int, v float32) {
		(*[4]float32)(unsafe.Pointer(f))[l] = v
	}
	var c4 b3ContactConstraintWideW4
	c4.indexA = [4]int32{0, 1, 3, 6} // lane 0 = static ground
	c4.indexB = [4]int32{2, 4, 5, 8} // lane 2 -> index 5 (1-based index 5 => st[4], non-dynamic when i%5==0!)
	for l := 0; l < 4; l++ {
		if l > 0 {
			setW4(&c4.invMassA, l, 0.5+AbsFloat(nextF()))
			cxx, cxy, cxz, cyy, cyz, czz := randSym3()
			setW4(&c4.invIA.CXX, l, cxx)
			setW4(&c4.invIA.CXY, l, cxy)
			setW4(&c4.invIA.CXZ, l, cxz)
			setW4(&c4.invIA.CYY, l, cyy)
			setW4(&c4.invIA.CYZ, l, cyz)
			setW4(&c4.invIA.CZZ, l, czz)
		}
		setW4(&c4.invMassB, l, 0.5+AbsFloat(nextF()))
		cxx, cxy, cxz, cyy, cyz, czz := randSym3()
		setW4(&c4.invIB.CXX, l, cxx)
		setW4(&c4.invIB.CXY, l, cxy)
		setW4(&c4.invIB.CXZ, l, cxz)
		setW4(&c4.invIB.CYY, l, cyy)
		setW4(&c4.invIB.CYZ, l, cyz)
		setW4(&c4.invIB.CZZ, l, czz)
		cxx, cxy, cxz, cyy, cyz, czz = randSym3()
		setW4(&c4.rollingMass.CXX, l, cxx)
		setW4(&c4.rollingMass.CXY, l, cxy)
		setW4(&c4.rollingMass.CXZ, l, cxz)
		setW4(&c4.rollingMass.CYY, l, cyy)
		setW4(&c4.rollingMass.CYZ, l, cyz)
		setW4(&c4.rollingMass.CZZ, l, czz)
		setW4(&c4.friction, l, 0.4+AbsFloat(nextF())*0.3)
		setW4(&c4.rollingResistance, l, 0.1*float32(l%2))
		setW4(&c4.restitution, l, 0.5*float32(l%3))
	}
	c4.manifoldCount = 2

	makeManifoldsW4 := func() []b3ContactManifoldWideW4 {
		ms := make([]b3ContactManifoldWideW4, 2)
		for mi := range ms {
			cm := &ms[mi]
			cm.pointCount = 3
			for l := 0; l < 4; l++ {
				n := Normalize(randVec())
				t1, t2 := makeBasis(n)
				setW4(&cm.normal.X, l, n.X)
				setW4(&cm.normal.Y, l, n.Y)
				setW4(&cm.normal.Z, l, n.Z)
				setW4(&cm.tangent1.X, l, t1.X)
				setW4(&cm.tangent1.Y, l, t1.Y)
				setW4(&cm.tangent1.Z, l, t1.Z)
				setW4(&cm.tangent2.X, l, t2.X)
				setW4(&cm.tangent2.Y, l, t2.Y)
				setW4(&cm.tangent2.Z, l, t2.Z)
				setW4(&cm.centerA.X, l, nextF()*0.2)
				setW4(&cm.centerA.Y, l, nextF()*0.2)
				setW4(&cm.centerA.Z, l, nextF()*0.2)
				setW4(&cm.centerB.X, l, nextF()*0.2)
				setW4(&cm.centerB.Y, l, nextF()*0.2)

				setW4(&cm.centerB.Z, l, nextF()*0.2)
				setW4(&cm.twistMass, l, 0.8+AbsFloat(nextF()))
				setW4(&cm.twistImpulse, l, nextF()*0.1)
				setW4(&cm.tangentMass.CXX, l, 0.6+AbsFloat(nextF()))
				setW4(&cm.tangentMass.CXY, l, nextF()*0.05)
				setW4(&cm.tangentMass.CYY, l, 0.6+AbsFloat(nextF()))
				setW4(&cm.frictionImpulse.X, l, nextF()*0.1)
				setW4(&cm.frictionImpulse.Y, l, nextF()*0.1)
				setW4(&cm.rollingImpulse.X, l, nextF()*0.05)
				setW4(&cm.rollingImpulse.Y, l, nextF()*0.05)
				setW4(&cm.rollingImpulse.Z, l, nextF()*0.05)
				if l%2 == 0 {
					setW4(&cm.rollingMask, l, 1.0)
				}
				setW4(&cm.tangentVelocity1, l, nextF()*0.2)
				setW4(&cm.tangentVelocity2, l, nextF()*0.2)
				for pi := 0; pi < 3; pi++ {
					cp := &cm.points[pi]
					setW4(&cp.anchorAs.X, l, nextF()*0.3)
					setW4(&cp.anchorAs.Y, l, nextF()*0.3)
					setW4(&cp.anchorAs.Z, l, nextF()*0.3)
					setW4(&cp.anchorBs.X, l, nextF()*0.3)
					setW4(&cp.anchorBs.Y, l, nextF()*0.3)
					setW4(&cp.anchorBs.Z, l, nextF()*0.3)
					setW4(&cp.baseSeparations, l, nextF()*0.1)
					ni := AbsFloat(nextF()) + 0.1
					setW4(&cp.normalImpulses, l, ni)
					setW4(&cp.totalNormalImpulses, l, ni+0.2)
					setW4(&cp.normalMasses, l, 0.5+AbsFloat(nextF()))
					setW4(&cp.leverArms, l, AbsFloat(nextF()))
					setW4(&cp.relativeVelocities, l, -2.5+nextF())
					setW4(&cp.restitutionImpulses, l, AbsFloat(nextF())*0.05)
				}
			}
		}
		return ms
	}

	assertManifoldsW4Eq := func(label string, a, b []b3ContactManifoldWideW4) {
		t.Helper()
		sz := int(unsafe.Sizeof(b3ContactManifoldWideW4{}))
		for i := range a {
			ba := unsafe.Slice((*byte)(unsafe.Pointer(&a[i])), sz)
			bb := unsafe.Slice((*byte)(unsafe.Pointer(&b[i])), sz)
			if !bytes.Equal(ba, bb) {
				t.Fatalf("%s manifold[%d] mismatch", label, i)
			}
		}
	}

	baseStates := makeStates()
	baseM4 := makeManifoldsW4()

	// WarmStart W4
	st1 := append([]b3BodyState(nil), baseStates...)
	st2 := append([]b3BodyState(nil), baseStates...)
	m4a := append([]b3ContactManifoldWideW4(nil), baseM4...)
	m4b := append([]b3ContactManifoldWideW4(nil), baseM4...)
	var sc4 b3SolverScratchW4
	b3WarmStartConstraintW4Asm(&c4, &m4a[0], 2, &st1[0], &sc4)
	b3WarmStartConstraintW4Scalar(&c4, m4b, 2, st2)
	assertStatesEq("WarmStartW4", st1, st2)
	assertManifoldsW4Eq("WarmStartW4", m4a, m4b)

	// Push W4
	st1 = append([]b3BodyState(nil), baseStates...)
	st2 = append([]b3BodyState(nil), baseStates...)
	m4a = append([]b3ContactManifoldWideW4(nil), baseM4...)
	m4b = append([]b3ContactManifoldWideW4(nil), baseM4...)
	b3PushConstraintW4Asm(&c4, &m4a[0], 2, &st1[0], &pushParams, &sc4)
	b3PushConstraintW4Scalar(&c4, m4b, 2, st2, &pushParams)
	assertStatesEq("PushW4", st1, st2)
	assertManifoldsW4Eq("PushW4", m4a, m4b)

	// Solve W4
	st1 = append([]b3BodyState(nil), baseStates...)
	st2 = append([]b3BodyState(nil), baseStates...)
	m4a = append([]b3ContactManifoldWideW4(nil), baseM4...)
	m4b = append([]b3ContactManifoldWideW4(nil), baseM4...)
	b3SolveConstraintW4Asm(&c4, &m4a[0], 2, &st1[0], 60.0, &sc4)
	b3SolveConstraintW4Scalar(&c4, m4b, 2, st2, 60.0)
	assertStatesEq("SolveW4", st1, st2)
	assertManifoldsW4Eq("SolveW4", m4a, m4b)

	// ApplyRestitution W4
	for _, prop := range []bool{false, true} {
		st1 = append([]b3BodyState(nil), baseStates...)
		st2 = append([]b3BodyState(nil), baseStates...)
		m4a = append([]b3ContactManifoldWideW4(nil), baseM4...)
		m4b = append([]b3ContactManifoldWideW4(nil), baseM4...)
		b3ApplyRestitutionConstraintW4Asm(&c4, &m4a[0], 2, &st1[0], 60.0, -1.0, prop, &sc4)
		b3ApplyRestitutionConstraintW4Scalar(&c4, m4b, 2, st2, 60.0, -1.0, prop)
		assertStatesEq("RestitutionW4", st1, st2)
		assertManifoldsW4Eq("RestitutionW4", m4a, m4b)
	}

	if b3HasAVX2 {
		var c8 b3ContactConstraintWideW8
		c8.indexA = [8]int32{0, 1, 3, 6, 7, 9, 10, 11}
		c8.indexB = [8]int32{2, 4, 5, 8, 12, 13, 14, 15}
		for l := 0; l < 8; l++ {
			if l > 0 {
				c8.invMassA[l] = 0.5 + AbsFloat(nextF())
				c8.invIA.CXX[l], c8.invIA.CXY[l], c8.invIA.CXZ[l], c8.invIA.CYY[l], c8.invIA.CYZ[l], c8.invIA.CZZ[l] = randSym3()
			}
			c8.invMassB[l] = 0.5 + AbsFloat(nextF())
			c8.invIB.CXX[l], c8.invIB.CXY[l], c8.invIB.CXZ[l], c8.invIB.CYY[l], c8.invIB.CYZ[l], c8.invIB.CZZ[l] = randSym3()
			c8.rollingMass.CXX[l], c8.rollingMass.CXY[l], c8.rollingMass.CXZ[l], c8.rollingMass.CYY[l], c8.rollingMass.CYZ[l], c8.rollingMass.CZZ[l] = randSym3()
			c8.friction[l] = 0.4 + AbsFloat(nextF())*0.3
			c8.rollingResistance[l] = 0.1 * float32(l%2)
			c8.restitution[l] = 0.5 * float32(l%3)
		}
		c8.manifoldCount = 2

		baseM8 := make([]b3ContactManifoldWideW8, 2)
		for mi := range baseM8 {
			cm := &baseM8[mi]
			cm.pointCount = 3
			for l := 0; l < 8; l++ {
				n := Normalize(randVec())
				t1, t2 := makeBasis(n)
				cm.normal.X[l], cm.normal.Y[l], cm.normal.Z[l] = n.X, n.Y, n.Z
				cm.tangent1.X[l], cm.tangent1.Y[l], cm.tangent1.Z[l] = t1.X, t1.Y, t1.Z
				cm.tangent2.X[l], cm.tangent2.Y[l], cm.tangent2.Z[l] = t2.X, t2.Y, t2.Z
				cm.centerA.X[l], cm.centerA.Y[l], cm.centerA.Z[l] = nextF()*0.2, nextF()*0.2, nextF()*0.2
				cm.centerB.X[l], cm.centerB.Y[l], cm.centerB.Z[l] = nextF()*0.2, nextF()*0.2, nextF()*0.2
				cm.twistMass[l] = 0.8 + AbsFloat(nextF())
				cm.twistImpulse[l] = nextF() * 0.1
				cm.tangentMass.CXX[l] = 0.6 + AbsFloat(nextF())
				cm.tangentMass.CXY[l] = nextF() * 0.05
				cm.tangentMass.CYY[l] = 0.6 + AbsFloat(nextF())
				cm.frictionImpulse.X[l] = nextF() * 0.1
				cm.frictionImpulse.Y[l] = nextF() * 0.1
				cm.rollingImpulse.X[l] = nextF() * 0.05
				cm.rollingImpulse.Y[l] = nextF() * 0.05
				cm.rollingImpulse.Z[l] = nextF() * 0.05
				if l%2 == 0 {
					cm.rollingMask[l] = 1.0
				}
				cm.tangentVelocity1[l] = nextF() * 0.2
				cm.tangentVelocity2[l] = nextF() * 0.2
				for pi := 0; pi < 3; pi++ {
					cp := &cm.points[pi]
					cp.anchorAs.X[l], cp.anchorAs.Y[l], cp.anchorAs.Z[l] = nextF()*0.3, nextF()*0.3, nextF()*0.3
					cp.anchorBs.X[l], cp.anchorBs.Y[l], cp.anchorBs.Z[l] = nextF()*0.3, nextF()*0.3, nextF()*0.3
					cp.baseSeparations[l] = nextF() * 0.1
					cp.normalImpulses[l] = AbsFloat(nextF()) + 0.1
					cp.totalNormalImpulses[l] = cp.normalImpulses[l] + 0.2
					cp.normalMasses[l] = 0.5 + AbsFloat(nextF())
					cp.leverArms[l] = AbsFloat(nextF())
					cp.relativeVelocities[l] = -2.5 + nextF()
					cp.restitutionImpulses[l] = AbsFloat(nextF()) * 0.05
				}
			}
		}

		assertManifoldsW8Eq := func(label string, a, b []b3ContactManifoldWideW8) {
			t.Helper()
			sz := int(unsafe.Sizeof(b3ContactManifoldWideW8{}))
			for i := range a {
				ba := unsafe.Slice((*byte)(unsafe.Pointer(&a[i])), sz)
				bb := unsafe.Slice((*byte)(unsafe.Pointer(&b[i])), sz)
				if !bytes.Equal(ba, bb) {
					t.Fatalf("%s manifold[%d] mismatch", label, i)
				}
			}
		}

		var sc8 b3SolverScratchW8
		st1 = append([]b3BodyState(nil), baseStates...)
		st2 = append([]b3BodyState(nil), baseStates...)
		m8a := append([]b3ContactManifoldWideW8(nil), baseM8...)
		m8b := append([]b3ContactManifoldWideW8(nil), baseM8...)
		b3WarmStartConstraintW8Asm(&c8, &m8a[0], 2, &st1[0], &sc8)
		b3WarmStartConstraintW8Scalar(&c8, m8b, 2, st2)
		assertStatesEq("WarmStartW8", st1, st2)
		assertManifoldsW8Eq("WarmStartW8", m8a, m8b)

		st1 = append([]b3BodyState(nil), baseStates...)
		st2 = append([]b3BodyState(nil), baseStates...)
		m8a = append([]b3ContactManifoldWideW8(nil), baseM8...)
		m8b = append([]b3ContactManifoldWideW8(nil), baseM8...)
		b3PushConstraintW8Asm(&c8, &m8a[0], 2, &st1[0], &pushParams, &sc8)
		b3PushConstraintW8Scalar(&c8, m8b, 2, st2, &pushParams)
		assertStatesEq("PushW8", st1, st2)
		assertManifoldsW8Eq("PushW8", m8a, m8b)

		st1 = append([]b3BodyState(nil), baseStates...)
		st2 = append([]b3BodyState(nil), baseStates...)
		m8a = append([]b3ContactManifoldWideW8(nil), baseM8...)
		m8b = append([]b3ContactManifoldWideW8(nil), baseM8...)
		b3SolveConstraintW8Asm(&c8, &m8a[0], 2, &st1[0], 60.0, &sc8)
		b3SolveConstraintW8Scalar(&c8, m8b, 2, st2, 60.0)
		assertStatesEq("SolveW8", st1, st2)
		assertManifoldsW8Eq("SolveW8", m8a, m8b)

		for _, prop := range []bool{false, true} {
			st1 = append([]b3BodyState(nil), baseStates...)
			st2 = append([]b3BodyState(nil), baseStates...)
			m8a = append([]b3ContactManifoldWideW8(nil), baseM8...)
			m8b = append([]b3ContactManifoldWideW8(nil), baseM8...)
			b3ApplyRestitutionConstraintW8Asm(&c8, &m8a[0], 2, &st1[0], 60.0, -1.0, prop, &sc8)
			b3ApplyRestitutionConstraintW8Scalar(&c8, m8b, 2, st2, 60.0, -1.0, prop)
			assertStatesEq("RestitutionW8", st1, st2)
			assertManifoldsW8Eq("RestitutionW8", m8a, m8b)
		}
	}

	// Edge cases: indexB==0, anyRolling==false, zero initial impulses, restitution==0, manifoldCount==1, pointCount==1/4
	edgeStates := make([]b3BodyState, 16)
	for i := range edgeStates {
		edgeStates[i] = b3BodyState{
			linearVelocity:  randVec(),
			angularVelocity: randVec(),
			deltaPosition:   randVec(),
			flags:           b3DynamicFlag,
			deltaRotation:   NormalizeQuat(Quat{V: randVec(), S: 0.9}),
		}
	}
	var ce4 b3ContactConstraintWideW4
	ce4.indexA = [4]int32{1, 2, 0, 3}
	ce4.indexB = [4]int32{0, 4, 5, 6} // lane 0 has indexB==0!
	for l := 0; l < 4; l++ {
		if ce4.indexA[l] != 0 {
			setW4(&ce4.invMassA, l, 0.5+AbsFloat(nextF()))
			cxx, cxy, cxz, cyy, cyz, czz := randSym3()
			setW4(&ce4.invIA.CXX, l, cxx); setW4(&ce4.invIA.CXY, l, cxy); setW4(&ce4.invIA.CXZ, l, cxz)
			setW4(&ce4.invIA.CYY, l, cyy); setW4(&ce4.invIA.CYZ, l, cyz); setW4(&ce4.invIA.CZZ, l, czz)
		}
		if ce4.indexB[l] != 0 {
			setW4(&ce4.invMassB, l, 0.5+AbsFloat(nextF()))
			cxx, cxy, cxz, cyy, cyz, czz := randSym3()
			setW4(&ce4.invIB.CXX, l, cxx); setW4(&ce4.invIB.CXY, l, cxy); setW4(&ce4.invIB.CXZ, l, cxz)
			setW4(&ce4.invIB.CYY, l, cyy); setW4(&ce4.invIB.CYZ, l, cyz); setW4(&ce4.invIB.CZZ, l, czz)
		}
		setW4(&ce4.friction, l, 0.5)
	}
	ce4.manifoldCount = 1
	edgeM4 := make([]b3ContactManifoldWideW4, 1)
	edgeM4[0].pointCount = 4
	for l := 0; l < 4; l++ {
		n := Normalize(randVec())
		t1, t2 := makeBasis(n)
		setW4(&edgeM4[0].normal.X, l, n.X); setW4(&edgeM4[0].normal.Y, l, n.Y); setW4(&edgeM4[0].normal.Z, l, n.Z)
		setW4(&edgeM4[0].tangent1.X, l, t1.X); setW4(&edgeM4[0].tangent1.Y, l, t1.Y); setW4(&edgeM4[0].tangent1.Z, l, t1.Z)
		setW4(&edgeM4[0].tangent2.X, l, t2.X); setW4(&edgeM4[0].tangent2.Y, l, t2.Y); setW4(&edgeM4[0].tangent2.Z, l, t2.Z)
		setW4(&edgeM4[0].centerA.X, l, nextF()*0.2); setW4(&edgeM4[0].centerA.Y, l, nextF()*0.2); setW4(&edgeM4[0].centerA.Z, l, nextF()*0.2)
		setW4(&edgeM4[0].centerB.X, l, nextF()*0.2); setW4(&edgeM4[0].centerB.Y, l, nextF()*0.2); setW4(&edgeM4[0].centerB.Z, l, nextF()*0.2)
		setW4(&edgeM4[0].twistMass, l, 1.0)
		setW4(&edgeM4[0].tangentMass.CXX, l, 0.7); setW4(&edgeM4[0].tangentMass.CYY, l, 0.7)
		for pi := 0; pi < 4; pi++ {
			cp := &edgeM4[0].points[pi]
			setW4(&cp.anchorAs.X, l, nextF()*0.3); setW4(&cp.anchorAs.Y, l, nextF()*0.3); setW4(&cp.anchorAs.Z, l, nextF()*0.3)
			setW4(&cp.anchorBs.X, l, nextF()*0.3); setW4(&cp.anchorBs.Y, l, nextF()*0.3); setW4(&cp.anchorBs.Z, l, nextF()*0.3)
			setW4(&cp.baseSeparations, l, -0.01*float32(pi+1))
			setW4(&cp.normalMasses, l, 0.6)
			setW4(&cp.leverArms, l, 0.2)
			setW4(&cp.relativeVelocities, l, -2.0)
		}
	}
	st1 = append([]b3BodyState(nil), edgeStates...)
	st2 = append([]b3BodyState(nil), edgeStates...)
	m4a = append([]b3ContactManifoldWideW4(nil), edgeM4...)
	m4b = append([]b3ContactManifoldWideW4(nil), edgeM4...)
	b3WarmStartConstraintW4Asm(&ce4, &m4a[0], 1, &st1[0], &sc4)
	b3WarmStartConstraintW4Scalar(&ce4, m4b, 1, st2)
	assertStatesEq("EdgeWarmStartW4", st1, st2)
	assertManifoldsW4Eq("EdgeWarmStartW4", m4a, m4b)

	st1 = append([]b3BodyState(nil), edgeStates...)
	st2 = append([]b3BodyState(nil), edgeStates...)
	m4a = append([]b3ContactManifoldWideW4(nil), edgeM4...)
	m4b = append([]b3ContactManifoldWideW4(nil), edgeM4...)
	b3PushConstraintW4Asm(&ce4, &m4a[0], 1, &st1[0], &pushParams, &sc4)
	b3PushConstraintW4Scalar(&ce4, m4b, 1, st2, &pushParams)
	assertStatesEq("EdgePushW4", st1, st2)
	assertManifoldsW4Eq("EdgePushW4", m4a, m4b)

	st1 = append([]b3BodyState(nil), edgeStates...)
	st2 = append([]b3BodyState(nil), edgeStates...)
	m4a = append([]b3ContactManifoldWideW4(nil), edgeM4...)
	m4b = append([]b3ContactManifoldWideW4(nil), edgeM4...)
	b3SolveConstraintW4Asm(&ce4, &m4a[0], 1, &st1[0], 60.0, &sc4)
	b3SolveConstraintW4Scalar(&ce4, m4b, 1, st2, 60.0)
	assertStatesEq("EdgeSolveW4", st1, st2)
	assertManifoldsW4Eq("EdgeSolveW4", m4a, m4b)

	for _, prop := range []bool{false, true} {
		st1 = append([]b3BodyState(nil), edgeStates...)
		st2 = append([]b3BodyState(nil), edgeStates...)
		m4a = append([]b3ContactManifoldWideW4(nil), edgeM4...)
		m4b = append([]b3ContactManifoldWideW4(nil), edgeM4...)
		b3ApplyRestitutionConstraintW4Asm(&ce4, &m4a[0], 1, &st1[0], 60.0, -1.0, prop, &sc4)
		b3ApplyRestitutionConstraintW4Scalar(&ce4, m4b, 1, st2, 60.0, -1.0, prop)
		assertStatesEq("EdgeRestitutionW4", st1, st2)
		assertManifoldsW4Eq("EdgeRestitutionW4", m4a, m4b)
	}
}

func BenchmarkSIMDSolverW4AsmVsScalar(b *testing.B) {
	st := make([]b3BodyState, 8)
	for i := range st {
		st[i] = b3BodyState{
			linearVelocity:  Vec3{0.1, -0.5, 0.2},
			angularVelocity: Vec3{0.05, 0.1, -0.05},
			deltaPosition:   Vec3{0, -0.001, 0},
			flags:           b3DynamicFlag,
			deltaRotation:   QuatIdentity,
		}
	}
	var c b3ContactConstraintWideW4
	c.indexA = [4]int32{1, 2, 3, 4}
	c.indexB = [4]int32{5, 6, 7, 8}
	c.invMassA = b3SplatW4(1.0)
	c.invMassB = b3SplatW4(1.0)
	c.friction = b3SplatW4(0.5)
	c.rollingResistance = b3SplatW4(0.05)
	c.manifoldCount = 1
	m := make([]b3ContactManifoldWideW4, 1)
	m[0].pointCount = 4
	m[0].normal = b3Vec3W4{Y: b3SplatW4(1.0)}
	m[0].tangent1 = b3Vec3W4{X: b3SplatW4(1.0)}
	m[0].tangent2 = b3Vec3W4{Z: b3SplatW4(1.0)}
	var sc b3SolverScratchW4

	b.Run("Asm", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			b3SolveConstraintW4Asm(&c, &m[0], 1, &st[0], 60.0, &sc)
		}
	})
	b.Run("Scalar", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			b3SolveConstraintW4Scalar(&c, m, 1, st, 60.0)
		}
	})
}

func BenchmarkSIMDSolverW8AsmVsScalar(b *testing.B) {
	if !b3HasAVX2 {
		b.Skip("AVX2 unavailable")
	}
	st := make([]b3BodyState, 16)
	for i := range st {
		st[i] = b3BodyState{
			linearVelocity:  Vec3{0.1, -0.5, 0.2},
			angularVelocity: Vec3{0.05, 0.1, -0.05},
			deltaPosition:   Vec3{0, -0.001, 0},
			flags:           b3DynamicFlag,
			deltaRotation:   QuatIdentity,
		}
	}
	var c b3ContactConstraintWideW8
	c.indexA = [8]int32{1, 2, 3, 4, 5, 6, 7, 8}
	c.indexB = [8]int32{9, 10, 11, 12, 13, 14, 15, 16}
	c.invMassA = b3SplatW8(1.0)
	c.invMassB = b3SplatW8(1.0)
	c.friction = b3SplatW8(0.5)
	c.rollingResistance = b3SplatW8(0.05)
	c.manifoldCount = 1
	m := make([]b3ContactManifoldWideW8, 1)
	m[0].pointCount = 4
	m[0].normal = b3Vec3W8{Y: b3SplatW8(1.0)}
	m[0].tangent1 = b3Vec3W8{X: b3SplatW8(1.0)}
	m[0].tangent2 = b3Vec3W8{Z: b3SplatW8(1.0)}
	var sc b3SolverScratchW8

	b.Run("Asm", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			b3SolveConstraintW8Asm(&c, &m[0], 1, &st[0], 60.0, &sc)
		}
	})
	b.Run("Scalar", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			b3SolveConstraintW8Scalar(&c, m, 1, st, 60.0)
		}
	})
}
