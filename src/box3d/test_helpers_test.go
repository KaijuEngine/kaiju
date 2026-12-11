// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"math"
	"runtime"
	"testing"
)

func testGetNumberOfCores() int {
	return runtime.NumCPU()
}

func testRandomIntRange(lo, hi int) int {
	return lo + testRandomInt()%(hi-lo+1)
}

func testRandomFloatRange(lo, hi float32) float32 {
	r := float32(testRandomInt() & testRandLimit)
	r /= testRandLimit
	r = float32((hi-lo)*r) + lo
	return r
}

func testRandomVec3(lo, hi Vec3) Vec3 {
	return Vec3{
		X: testRandomFloatRange(lo.X, hi.X),
		Y: testRandomFloatRange(lo.Y, hi.Y),
		Z: testRandomFloatRange(lo.Z, hi.Z),
	}
}

func testRandomPos(lo, hi Vec3) Pos {
	return Pos{
		X: testRandomFloatRange(lo.X, hi.X),
		Y: testRandomFloatRange(lo.Y, hi.Y),
		Z: testRandomFloatRange(lo.Z, hi.Z),
	}
}

func testRandomVec3Uniform(lo, hi float32) Vec3 {
	return Vec3{
		X: testRandomFloatRange(lo, hi),
		Y: testRandomFloatRange(lo, hi),
		Z: testRandomFloatRange(lo, hi),
	}
}

func testRandomUnitVector() Vec3 {
	u1 := testRandomFloatRange(0.0, 1.0)
	u2 := testRandomFloatRange(0.0, 2.0*PI)
	u3 := testRandomFloatRange(0.0, 2.0*PI)

	sqrt1MinusU1 := b3Sqrtf(1.0 - u1)
	sqrtU1 := b3Sqrtf(u1)

	cs2 := ComputeCosSin(u2)
	cs3 := ComputeCosSin(u3)

	return Vec3{
		X: sqrt1MinusU1 * cs2.Sine,
		Y: sqrt1MinusU1 * cs2.Cosine,
		Z: sqrtU1 * cs3.Sine,
	}
}

func testRandomQuat() Quat {
	u1 := testRandomFloatRange(0.0, 1.0)
	u2 := testRandomFloatRange(0.0, 2.0*PI)
	u3 := testRandomFloatRange(0.0, 2.0*PI)

	sqrt1MinusU1 := b3Sqrtf(1.0 - u1)
	sqrtU1 := b3Sqrtf(u1)

	cs2 := ComputeCosSin(u2)
	cs3 := ComputeCosSin(u3)

	return Quat{
		V: Vec3{
			X: sqrt1MinusU1 * cs2.Sine,
			Y: sqrt1MinusU1 * cs2.Cosine,
			Z: sqrtU1 * cs3.Sine,
		},
		S: sqrtU1 * cs3.Cosine,
	}
}

// testHashWorldTransform hashes a WorldTransform using the exact 28-byte C17 layout
// { Pos(x,y,z), Quat(vx,vy,vz,s) } so determinism hashes match C17 bit-for-bit.
func testHashWorldTransform(hash uint32, xf WorldTransform) uint32 {
	var b [28]byte
	le := binary.LittleEndian
	le.PutUint32(b[0:4], math.Float32bits(xf.P.X))
	le.PutUint32(b[4:8], math.Float32bits(xf.P.Y))
	le.PutUint32(b[8:12], math.Float32bits(xf.P.Z))
	le.PutUint32(b[12:16], math.Float32bits(xf.Q.V.X))
	le.PutUint32(b[16:20], math.Float32bits(xf.Q.V.Y))
	le.PutUint32(b[20:24], math.Float32bits(xf.Q.V.Z))
	le.PutUint32(b[24:28], math.Float32bits(xf.Q.S))
	return Hash(hash, b[:])
}

func testHashPos(hash uint32, p Pos) uint32 {
	var b [12]byte
	le := binary.LittleEndian
	le.PutUint32(b[0:4], math.Float32bits(p.X))
	le.PutUint32(b[4:8], math.Float32bits(p.Y))
	le.PutUint32(b[8:12], math.Float32bits(p.Z))
	return Hash(hash, b[:])
}

func testHashVec3(hash uint32, v Vec3) uint32 {
	var b [12]byte
	le := binary.LittleEndian
	le.PutUint32(b[0:4], math.Float32bits(v.X))
	le.PutUint32(b[4:8], math.Float32bits(v.Y))
	le.PutUint32(b[8:12], math.Float32bits(v.Z))
	return Hash(hash, b[:])
}

func testEnsure(t *testing.T, cond bool, msg string) {
	t.Helper()
	if !cond {
		t.Fatalf("ENSURE failed: %s", msg)
	}
}
