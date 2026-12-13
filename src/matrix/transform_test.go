/******************************************************************************/
/* transform_test.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

import (
	"math/rand/v2"
	"testing"

	"kaijuengine.com/platform/concurrent"
)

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

// transformForest is a set of transforms in random trees, for tests of the
// dirty flags. Every transform is initialized with the same work group.
type transformForest []*Transform

func newTransformForest(n int, rng *rand.Rand, wg *concurrent.WorkGroup) transformForest {
	f := make(transformForest, n)
	for i := range f {
		f[i] = &Transform{}
		f[i].Initialize(wg)
		// A parent from earlier in the slice cannot form a cycle.
		if i > 0 && rng.IntN(4) != 0 {
			f[i].SetParent(f[rng.IntN(i)])
		}
	}
	return f
}

// wantWorld composes t's world matrix from its local transforms without
// touching any dirty flags or cached matrices.
func wantWorld(t *Transform) Mat4 {
	m := t.composeLocalMatrix()
	if t.parent != nil {
		m.MultiplyAssign(wantWorld(t.parent))
	}
	return m
}

// isAncestor reports whether a is t or one of its ancestors.
func isAncestor(a, t *Transform) bool {
	for ; t != nil; t = t.parent {
		if t == a {
			return true
		}
	}
	return false
}

// requireDirtyDescendants fails unless every child of a dirty transform is
// dirty, which SetDirty relies on to stop at dirty children.
func (f transformForest) requireDirtyDescendants(t *testing.T, step int) {
	t.Helper()
	for i, tr := range f {
		for _, c := range tr.children {
			if tr.isDirty && !c.isDirty {
				t.Fatalf("step %d: transform %d is dirty but its child is not", step, i)
			}
		}
	}
}

func randomVec3(rng *rand.Rand) Vec3 {
	return NewVec3(Float(rng.IntN(21)-10), Float(rng.IntN(21)-10), Float(rng.IntN(21)-10))
}

// TestTransformDirtyDescendantsInvariant runs random changes, lazy reads,
// resets and reparenting on random trees, checks after every step that a
// dirty transform has only dirty descendants, and that every world matrix
// read matches one composed from scratch. Rotations are quarter turns about
// Z and scales stay 1, so reparenting keeps world transforms exact.
func TestTransformDirtyDescendantsInvariant(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	f := newTransformForest(40, rng, nil)
	for step := range 5000 {
		tr := f[rng.IntN(len(f))]
		switch rng.IntN(7) {
		case 0:
			tr.SetPosition(randomVec3(rng))
		case 1:
			tr.SetRotation(NewVec3(0, 0, Float(90*rng.IntN(4))))
		case 2:
			tr.SetDirty()
		case 3:
			tr.ResetDirty()
		case 4:
			parent := f[rng.IntN(len(f))]
			switch {
			case rng.IntN(5) == 0:
				tr.SetParent(nil)
			case !isAncestor(tr, parent):
				tr.SetParent(parent)
			}
		default:
			if got, want := tr.WorldMatrix(), wantWorld(tr); !Mat4ApproxTo(got, want, 0.001) {
				t.Fatalf("step %d: world matrix\n%v\nwant\n%v", step, got, want)
			}
		}
		f.requireDirtyDescendants(t, step)
	}
}

// TestTransformWorkGroupsUpdateEveryTransform runs frames like the host:
// transforms change, some are read during the frame, then the update work
// group recomputes the dirty ones concurrently and the reset work group
// clears their flags in no particular order. Afterwards every transform must
// be clean with the world matrix composed from scratch.
func TestTransformWorkGroupsUpdateEveryTransform(t *testing.T) {
	var wg concurrent.WorkGroup
	wg.Init()
	var threads concurrent.Threads
	threads.Initialize()
	threads.Start()
	defer threads.Stop()
	rng := rand.New(rand.NewPCG(3, 4))
	f := newTransformForest(500, rng, &wg)
	for frame := range 50 {
		for range 40 {
			tr := f[rng.IntN(len(f))]
			if rng.IntN(3) == 0 {
				tr.WorldMatrix()
			} else {
				tr.SetPosition(randomVec3(rng))
			}
		}
		f.requireDirtyDescendants(t, frame)
		wg.Execute(TransformWorkGroup, &threads)
		wg.Execute(TransformResetWorkGroup, &threads)
		for i, tr := range f {
			if tr.isDirty || tr.frameDirty {
				t.Fatalf("frame %d: transform %d is still dirty after the work groups ran", frame, i)
			}
			if want := wantWorld(tr); !Mat4ApproxTo(tr.worldMatrix, want, 0.001) {
				t.Fatalf("frame %d: transform %d world matrix\n%v\nwant\n%v", frame, i, tr.worldMatrix, want)
			}
		}
	}
}

// BenchmarkTransformLayoutPass sets the position of every transform in a
// tree from the top down, as a UI layout pass does, then resets them as the
// end of a frame does. Each change dirties the subtree below it.
func BenchmarkTransformLayoutPass(b *testing.B) {
	var order []*Transform
	var grow func(parent *Transform, depth int)
	grow = func(parent *Transform, depth int) {
		t := &Transform{}
		t.Initialize(nil)
		t.SetParent(parent)
		order = append(order, t)
		if depth < 4 {
			for range 10 {
				grow(t, depth+1)
			}
		}
	}
	grow(nil, 0)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		for _, t := range order {
			t.SetPosition(NewVec3(Float(i&1), 0, 0))
		}
		for _, t := range order {
			t.ResetDirty()
		}
	}
}
