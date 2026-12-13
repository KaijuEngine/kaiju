/******************************************************************************/
/* transform_test.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

import "testing"

func TestTransformIsDirtyWhenParentMoves(t *testing.T) {
	parent := Transform{}
	parent.Initialize(nil)
	child := Transform{}
	child.Initialize(nil)
	child.SetParent(&parent)

	parent.ResetDirty()
	child.ResetDirty()

	parent.SetPosition(NewVec3(10, 0, 0))
	if !parent.IsDirty() {
		t.Fatalf("parent IsDirty() = false, want true")
	}
	if !child.IsDirty() {
		t.Fatalf("child IsDirty() = false after parent moved, want true")
	}

	parent.ResetDirty()
	child.ResetDirty()
	if parent.IsDirty() {
		t.Fatalf("parent IsDirty() = true after reset, want false")
	}
	if child.IsDirty() {
		t.Fatalf("child IsDirty() = true after reset, want false")
	}
}

// TestScaleWithoutChildrenKeepsChildWorldScale guards that scaling a parent
// leaves its children's world scale unchanged, rotated or not, and does so
// without allocating.
func TestScaleWithoutChildrenKeepsChildWorldScale(t *testing.T) {
	parent := Transform{}
	parent.Initialize(nil)
	parent.SetScale(NewVec3(200, 100, 1))
	// The last child is flipped like the select chevron.
	rotations := []Vec3{{}, {}, {0, 0, 180}}
	children := make([]Transform, len(rotations))
	want := make([]Vec3, len(children))
	for i := range children {
		children[i].Initialize(nil)
		children[i].SetParent(&parent)
		children[i].SetRotation(rotations[i])
		children[i].SetWorldScale(NewVec3(10*Float(i+1), 5, 1))
		want[i] = children[i].WorldScale()
	}
	scales := []Vec3{NewVec3(300, 50, 1), NewVec3(120, 80, 1)}
	call := 0
	allocs := testing.AllocsPerRun(10, func() {
		parent.ScaleWithoutChildren(scales[call%len(scales)])
		call++
	})
	if allocs != 0 {
		t.Errorf("ScaleWithoutChildren allocated %v times per call, want 0", allocs)
	}
	for i := range children {
		if got := children[i].WorldScale(); !Vec3ApproxTo(got, want[i], 0.001) {
			t.Errorf("child %d world scale = %v, want %v", i, got, want[i])
		}
	}
}

// TestInverseWorldMatrixFollowsChanges checks the lazily computed inverse:
// it must be recomputed after the transform or its parent changes.
func TestInverseWorldMatrixFollowsChanges(t *testing.T) {
	parent := Transform{}
	parent.Initialize(nil)
	child := Transform{}
	child.Initialize(nil)
	child.SetParent(&parent)
	check := func(step string) {
		t.Helper()
		product := Mat4Multiply(child.WorldMatrix(), child.InverseWorldMatrix())
		if !Mat4ApproxTo(product, Mat4Identity(), 0.0001) {
			t.Errorf("%s: world matrix times inverse = %v, want identity", step, product)
		}
	}
	child.SetPosition(NewVec3(3, -2, 1))
	child.SetScale(NewVec3(2, 4, 1))
	check("child moved and scaled")
	check("inverse reused")
	parent.SetPosition(NewVec3(-7, 5, 0))
	parent.SetRotation(NewVec3(0, 0, 30))
	check("parent moved and rotated")
}
