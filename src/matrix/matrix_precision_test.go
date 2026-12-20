// Copyright (c) 2015-present Brent Farris. MIT License.

package matrix

import (
	"math/rand/v2"
	"testing"
)

// The assembly kernels may group their sums differently from scalar Go.
// Bound error by the sum of absolute products so cancellation is covered.
func checkDot(t *testing.T, operation string, lane int, got Float, a, b Vec4) {
	t.Helper()
	var want, magnitude Float
	for i := range a {
		term := a[i] * b[i]
		want += term
		magnitude += Abs(term)
	}
	if !(Abs(got-want) <= 8*FloatEpsilon*magnitude) {
		t.Fatalf("%s lane %d = %g, want %g for %v dot %v", operation, lane, got, want, a, b)
	}
}

func TestMatrixProductsRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(17, 43))
	random := func() Float { return Float(rng.Float64()*200 - 100) }
	for range 512 {
		var a, b Mat4
		var v Vec4
		for i := range a {
			a[i], b[i] = random(), random()
		}
		for i := range v {
			v[i] = random()
		}
		ab := Mat4Multiply(a, b)
		av := Mat4MultiplyVec4(a, v)
		va := Vec4MultiplyMat4(v, a)
		for i := range 4 {
			for j := range 4 {
				checkDot(t, "Mat4Multiply", 4*i+j, ab[4*i+j], a.RowVector(i), b.ColumnVector(j))
			}
			checkDot(t, "Mat4MultiplyVec4", i, av[i], a.ColumnVector(i), v)
			checkDot(t, "Vec4MultiplyMat4", i, va[i], a.RowVector(i), v)
		}
	}
}

func TestMatrixProductsPreservePrecision(t *testing.T) {
	// The low-order terms are smaller than one float32 step at this
	// magnitude in F64 builds. Use exact binary fractions for both widths.
	base := Float(1 << 20)
	step := base * FloatEpsilon
	v := Vec4{base + step, -base - 2*step, base + 3*step, -base - 4*step}
	m := Mat4Identity()
	m.SetTranslation(Vec3{v[0], v[1], v[2]})
	if got := Mat4Multiply(m, Mat4Identity()); got != m {
		t.Fatalf("matrix product lost precision: got %v, want %v", got, m)
	}
	if got := Mat4MultiplyVec4(Mat4Identity(), v); got != v {
		t.Fatalf("column product lost precision: got %v, want %v", got, v)
	}
	if got := Vec4MultiplyMat4(v, Mat4Identity()); got != v {
		t.Fatalf("row product lost precision: got %v, want %v", got, v)
	}
}

func TestTransformHierarchyPreservesSmallOffsets(t *testing.T) {
	// At 2^30 a single float32 step is 128. Keep the offsets exact in
	// binary so even a temporary conversion to float32 loses the test.
	base := Float(1 << 10)
	if FloatBits == 64 {
		base = 1 << 30
	}
	var root, child Transform
	root.Initialize(nil)
	child.Initialize(nil)
	child.SetParent(&root)
	root.SetWorldPosition(Vec3{base, -base, base})
	child.SetLocalPosition(Vec3{.125, -.0625, .25})
	if got, want := child.WorldPosition(), (Vec3{base + .125, -base - .0625, base + .25}); got != want {
		t.Fatalf("composed world position %v, want %v", got, want)
	}
	child.SetWorldPosition(Vec3{base - .25, -base + .125, base + .5})
	root.SetWorldPosition(Vec3Zero())
	if got, want := child.WorldPosition(), (Vec3{-.25, .125, .5}); got != want {
		t.Fatalf("offset after moving parent %v, want %v", got, want)
	}
}

func TestQuaternionApproxRounding(t *testing.T) {
	q := QuaternionIdentity()
	near, far := q, q
	near[Qw] += FloatEpsilon
	far[Qw] += 16 * FloatEpsilon
	if !QuaternionApprox(q, near) || QuaternionApprox(q, far) {
		t.Fatal("quaternion comparison failed to distinguish rounding from a larger change")
	}
	if (Quaternion{FloatEpsilon}).IsZero() {
		t.Fatal("IsZero must test for exact zero")
	}
}
