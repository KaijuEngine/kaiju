// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"testing"
	"unsafe"
)

// TestSIMDAssemblyLayouts verifies every struct size and field offset assumed by
// the amd64 and arm64 Plan 9 assembly SIMD kernels.
func TestSIMDAssemblyLayouts(t *testing.T) {
	check := func(name string, got, want uintptr) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %d, want %d", name, got, want)
		}
	}

	// b3BodyState (64 bytes, exact C17 layout)
	var bs b3BodyState
	check("sizeof(b3BodyState)", unsafe.Sizeof(bs), 64)
	check("b3BodyState.linearVelocity", unsafe.Offsetof(bs.linearVelocity), 0)
	check("b3BodyState.angularVelocity", unsafe.Offsetof(bs.angularVelocity), 16)
	check("b3BodyState.deltaPosition", unsafe.Offsetof(bs.deltaPosition), 32)
	check("b3BodyState.flags", unsafe.Offsetof(bs.flags), 44)
	check("b3BodyState.deltaRotation", unsafe.Offsetof(bs.deltaRotation), 48)

	// b3BodyStateW4 / W8
	var bs4 b3BodyStateW4
	check("sizeof(b3BodyStateW4)", unsafe.Sizeof(bs4), 208)
	check("b3BodyStateW4.v", unsafe.Offsetof(bs4.v), 0)
	check("b3BodyStateW4.w", unsafe.Offsetof(bs4.w), 48)
	check("b3BodyStateW4.dp", unsafe.Offsetof(bs4.dp), 96)
	check("b3BodyStateW4.dq", unsafe.Offsetof(bs4.dq), 144)

	var bs8 b3BodyStateW8
	check("sizeof(b3BodyStateW8)", unsafe.Sizeof(bs8), 416)
	check("b3BodyStateW8.v", unsafe.Offsetof(bs8.v), 0)
	check("b3BodyStateW8.w", unsafe.Offsetof(bs8.w), 96)
	check("b3BodyStateW8.dp", unsafe.Offsetof(bs8.dp), 192)
	check("b3BodyStateW8.dq", unsafe.Offsetof(bs8.dq), 288)

	// b3ContactConstraintPointWideW4 / W8
	var pt4 b3ContactConstraintPointWideW4
	check("sizeof(b3ContactConstraintPointWideW4)", unsafe.Sizeof(pt4), 208)
	check("pt4.anchorAs", unsafe.Offsetof(pt4.anchorAs), 0)
	check("pt4.anchorBs", unsafe.Offsetof(pt4.anchorBs), 48)
	check("pt4.baseSeparations", unsafe.Offsetof(pt4.baseSeparations), 96)
	check("pt4.normalImpulses", unsafe.Offsetof(pt4.normalImpulses), 112)
	check("pt4.totalNormalImpulses", unsafe.Offsetof(pt4.totalNormalImpulses), 128)
	check("pt4.normalMasses", unsafe.Offsetof(pt4.normalMasses), 144)
	check("pt4.leverArms", unsafe.Offsetof(pt4.leverArms), 160)
	check("pt4.relativeVelocities", unsafe.Offsetof(pt4.relativeVelocities), 176)
	check("pt4.restitutionImpulses", unsafe.Offsetof(pt4.restitutionImpulses), 192)

	var pt8 b3ContactConstraintPointWideW8
	check("sizeof(b3ContactConstraintPointWideW8)", unsafe.Sizeof(pt8), 416)
	check("pt8.anchorAs", unsafe.Offsetof(pt8.anchorAs), 0)
	check("pt8.anchorBs", unsafe.Offsetof(pt8.anchorBs), 96)
	check("pt8.baseSeparations", unsafe.Offsetof(pt8.baseSeparations), 192)
	check("pt8.normalImpulses", unsafe.Offsetof(pt8.normalImpulses), 224)
	check("pt8.totalNormalImpulses", unsafe.Offsetof(pt8.totalNormalImpulses), 256)
	check("pt8.normalMasses", unsafe.Offsetof(pt8.normalMasses), 288)
	check("pt8.leverArms", unsafe.Offsetof(pt8.leverArms), 320)
	check("pt8.relativeVelocities", unsafe.Offsetof(pt8.relativeVelocities), 352)
	check("pt8.restitutionImpulses", unsafe.Offsetof(pt8.restitutionImpulses), 384)

	// b3ContactManifoldWideW4 / W8
	var cm4 b3ContactManifoldWideW4
	check("sizeof(b3ContactManifoldWideW4)", unsafe.Sizeof(cm4), 1296)
	check("cm4.normal", unsafe.Offsetof(cm4.normal), 0)
	check("cm4.tangent1", unsafe.Offsetof(cm4.tangent1), 48)
	check("cm4.tangent2", unsafe.Offsetof(cm4.tangent2), 96)
	check("cm4.centerA", unsafe.Offsetof(cm4.centerA), 144)
	check("cm4.centerB", unsafe.Offsetof(cm4.centerB), 192)
	check("cm4.twistMass", unsafe.Offsetof(cm4.twistMass), 240)
	check("cm4.twistImpulse", unsafe.Offsetof(cm4.twistImpulse), 256)
	check("cm4.tangentMass", unsafe.Offsetof(cm4.tangentMass), 272)
	check("cm4.frictionImpulse", unsafe.Offsetof(cm4.frictionImpulse), 320)
	check("cm4.rollingImpulse", unsafe.Offsetof(cm4.rollingImpulse), 352)
	check("cm4.rollingMask", unsafe.Offsetof(cm4.rollingMask), 400)
	check("cm4.tangentVelocity1", unsafe.Offsetof(cm4.tangentVelocity1), 416)
	check("cm4.tangentVelocity2", unsafe.Offsetof(cm4.tangentVelocity2), 432)
	check("cm4.points", unsafe.Offsetof(cm4.points), 448)
	check("cm4.pointCount", unsafe.Offsetof(cm4.pointCount), 1280)

	var cm8 b3ContactManifoldWideW8
	check("sizeof(b3ContactManifoldWideW8)", unsafe.Sizeof(cm8), 2592)
	check("cm8.normal", unsafe.Offsetof(cm8.normal), 0)
	check("cm8.tangent1", unsafe.Offsetof(cm8.tangent1), 96)
	check("cm8.tangent2", unsafe.Offsetof(cm8.tangent2), 192)
	check("cm8.centerA", unsafe.Offsetof(cm8.centerA), 288)
	check("cm8.centerB", unsafe.Offsetof(cm8.centerB), 384)
	check("cm8.twistMass", unsafe.Offsetof(cm8.twistMass), 480)
	check("cm8.twistImpulse", unsafe.Offsetof(cm8.twistImpulse), 512)
	check("cm8.tangentMass", unsafe.Offsetof(cm8.tangentMass), 544)
	check("cm8.frictionImpulse", unsafe.Offsetof(cm8.frictionImpulse), 640)
	check("cm8.rollingImpulse", unsafe.Offsetof(cm8.rollingImpulse), 704)
	check("cm8.rollingMask", unsafe.Offsetof(cm8.rollingMask), 800)
	check("cm8.tangentVelocity1", unsafe.Offsetof(cm8.tangentVelocity1), 832)
	check("cm8.tangentVelocity2", unsafe.Offsetof(cm8.tangentVelocity2), 864)
	check("cm8.points", unsafe.Offsetof(cm8.points), 896)
	check("cm8.pointCount", unsafe.Offsetof(cm8.pointCount), 2560)

	// b3ContactConstraintWideW4 / W8
	var cc4 b3ContactConstraintWideW4
	check("cc4.indexA", unsafe.Offsetof(cc4.indexA), 0)
	check("cc4.indexB", unsafe.Offsetof(cc4.indexB), 16)
	check("cc4.invMassA", unsafe.Offsetof(cc4.invMassA), 32)
	check("cc4.invMassB", unsafe.Offsetof(cc4.invMassB), 48)
	check("cc4.invIA", unsafe.Offsetof(cc4.invIA), 64)
	check("cc4.invIB", unsafe.Offsetof(cc4.invIB), 160)
	check("cc4.rollingMass", unsafe.Offsetof(cc4.rollingMass), 256)
	check("cc4.friction", unsafe.Offsetof(cc4.friction), 352)
	check("cc4.rollingResistance", unsafe.Offsetof(cc4.rollingResistance), 368)
	check("cc4.restitution", unsafe.Offsetof(cc4.restitution), 384)
	check("cc4.manifoldCount", unsafe.Offsetof(cc4.manifoldCount), 400)

	var cc8 b3ContactConstraintWideW8
	check("cc8.indexA", unsafe.Offsetof(cc8.indexA), 0)
	check("cc8.indexB", unsafe.Offsetof(cc8.indexB), 32)
	check("cc8.invMassA", unsafe.Offsetof(cc8.invMassA), 64)
	check("cc8.invMassB", unsafe.Offsetof(cc8.invMassB), 96)
	check("cc8.invIA", unsafe.Offsetof(cc8.invIA), 128)
	check("cc8.invIB", unsafe.Offsetof(cc8.invIB), 320)
	check("cc8.rollingMass", unsafe.Offsetof(cc8.rollingMass), 512)
	check("cc8.friction", unsafe.Offsetof(cc8.friction), 704)
	check("cc8.rollingResistance", unsafe.Offsetof(cc8.rollingResistance), 736)
	check("cc8.restitution", unsafe.Offsetof(cc8.restitution), 768)
	check("cc8.manifoldCount", unsafe.Offsetof(cc8.manifoldCount), 800)

	// b3SATEdgeLoopParams (on 64-bit)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		var sat b3SATEdgeLoopParams
		check("sat.aN0x", unsafe.Offsetof(sat.aN0x), 0)
		check("sat.aTol", unsafe.Offsetof(sat.aTol), 96)
		check("sat.nC", unsafe.Offsetof(sat.nC), 104)
		check("sat.nD", unsafe.Offsetof(sat.nD), 116)
		check("sat.dc", unsafe.Offsetof(sat.dc), 128)
		check("sat.pB", unsafe.Offsetof(sat.pB), 140)
		check("sat.na", unsafe.Offsetof(sat.na), 152)
		check("sat.earlyReturn", unsafe.Offsetof(sat.earlyReturn), 156)
		check("sat.epsScalar", unsafe.Offsetof(sat.epsScalar), 160)
		check("sat.speculativeDistance", unsafe.Offsetof(sat.speculativeDistance), 164)
		check("sat.bestSep", unsafe.Offsetof(sat.bestSep), 168)
		check("sat.bestNormal", unsafe.Offsetof(sat.bestNormal), 172)
		check("sat.bestEdgeSlot", unsafe.Offsetof(sat.bestEdgeSlot), 184)
		check("sat.earlyOut", unsafe.Offsetof(sat.earlyOut), 188)
	}

	// b3MeshCullParams
	var mc b3MeshCullParams
	check("mc.m", unsafe.Offsetof(mc.m), 0)
	check("mc.p", unsafe.Offsetof(mc.p), 36)
	check("mc.hullLower", unsafe.Offsetof(mc.hullLower), 48)
	check("mc.hullUpper", unsafe.Offsetof(mc.hullUpper), 60)
	check("mc.margin", unsafe.Offsetof(mc.margin), 72)
	check("mc.hasHull", unsafe.Offsetof(mc.hasHull), 76)
	check("mc.lanes", unsafe.Offsetof(mc.lanes), 80)
	check("mc.outX", unsafe.Offsetof(mc.outX), 224)
	check("mc.outY", unsafe.Offsetof(mc.outY), 272)
	check("mc.outZ", unsafe.Offsetof(mc.outZ), 320)

	// b3Primitive (for bounds loops)
	var prim b3Primitive
	check("prim.aabb.LowerBound", unsafe.Offsetof(prim.aabb), 0)
	check("prim.center", unsafe.Offsetof(prim.center), 24)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		check("sizeof(b3Primitive)", unsafe.Sizeof(prim), 56)
	}

	// b3PushParams
	var pp b3PushParams
	check("pp.invH", unsafe.Offsetof(pp.invH), 0)
	check("pp.contactSpeed", unsafe.Offsetof(pp.contactSpeed), 4)
	check("pp.dynamicBiasRate", unsafe.Offsetof(pp.dynamicBiasRate), 8)
	check("pp.dynamicMassScale", unsafe.Offsetof(pp.dynamicMassScale), 12)
	check("pp.dynamicImpulseScale", unsafe.Offsetof(pp.dynamicImpulseScale), 16)
	check("pp.staticBiasRate", unsafe.Offsetof(pp.staticBiasRate), 20)
	check("pp.staticMassScale", unsafe.Offsetof(pp.staticMassScale), 24)
	check("pp.staticImpulseScale", unsafe.Offsetof(pp.staticImpulseScale), 28)

	// b3SolverScratchW4 / W8
	var sc4 b3SolverScratchW4
	check("sc4.bA", unsafe.Offsetof(sc4.bA), 0)
	check("sc4.bB", unsafe.Offsetof(sc4.bB), 208)
	check("sc4.t", unsafe.Offsetof(sc4.t), 416)

	var sc8 b3SolverScratchW8
	check("sc8.bA", unsafe.Offsetof(sc8.bA), 0)
	check("sc8.bB", unsafe.Offsetof(sc8.bB), 416)
	check("sc8.t", unsafe.Offsetof(sc8.t), 832)
}
