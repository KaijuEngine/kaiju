/******************************************************************************/
/* transform_test.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

import (
	"math/rand/v2"
	"sync"
	"testing"

	"kaijuengine.com/platform/concurrent"
)

func TestTransformCopyPreservesHierarchy(t *testing.T) {
	var parent, source, otherParent, dst, child Transform
	var wg concurrent.WorkGroup
	wg.Init()
	parent.Initialize(nil)
	source.Initialize(nil)
	source.SetParent(&parent)
	parent.SetScale(Vec3{2, 2, 2})
	source.SetLocalPosition(Vec3{1, 2, 3})
	source.SetRotation(Vec3{0, 0, 30})
	source.SetScale(Vec3{3, 4, 5})

	otherParent.Initialize(nil)
	otherParent.SetPosition(Vec3{10, 0, 0})
	dst.Initialize(&wg)
	dst.SetParent(&otherParent)
	child.Initialize(nil)
	child.SetParent(&dst)
	child.ResetDirty()
	dst.Copy(&source)
	if dst.Parent() != &otherParent || dst.workGroup != &wg || child.Parent() != &dst || !child.IsDirty() {
		t.Fatal("copy must preserve the destination hierarchy and invalidate descendants")
	}
	if dst.Position() != source.LocalPosition() || dst.Rotation() != source.Rotation() || dst.Scale() != source.Scale() {
		t.Fatal("parented copy must use the source's local values")
	}
	source.SetLocalPosition(Vec3Zero())
	if got := dst.WorldPosition(); got != (Vec3{11, 2, 3}) {
		t.Fatalf("copy moved with its source: %v", got)
	}
}

func TestTransformCopyConcurrentWorldReaders(t *testing.T) {
	var parent, source Transform
	parent.Initialize(nil)
	source.Initialize(nil)
	source.SetParent(&parent)
	parent.SetPosition(Vec3{10, 0, 0})
	source.SetLocalPosition(Vec3{1, 2, 3})
	source.SetRotation(Vec3{0, 0, 30})
	source.SetScale(Vec3{3, 4, 5})

	// Reading the dirty source refreshes its cached matrices. Each reader
	// owns a separate destination and must synchronize on the same source.
	var readers sync.WaitGroup
	for range 8 {
		readers.Go(func() {
			var root Transform
			root.Initialize(nil)
			root.Copy(&source)
			if !Mat4ApproxTo(root.WorldMatrix(), source.WorldMatrix(), 0.001) {
				t.Error("root copy did not preserve the source world pose")
			}
		})
	}
	readers.Wait()
}

func TestTransformLookAtDirections(t *testing.T) {
	var tr Transform
	tr.Initialize(nil)
	tr.SetPosition(Vec3{1, 2, 3})
	for _, d := range []Vec3{Vec3Left(), Vec3Right(), Vec3Up(), Vec3Down(), {1, 2, -3}} {
		tr.LookAt(tr.Position().Add(d))
		if got := tr.Forward(); !Vec3Approx(got, d.Normal()) {
			t.Errorf("looking along %v gave forward %v", d, got)
		}
	}
}

func TestTransformSetWorldScaleRotatedChild(t *testing.T) {
	var parent, child Transform
	parent.Initialize(nil)
	child.Initialize(nil)
	parent.SetScale(Vec3{2, 3, 1})
	child.SetParent(&parent)
	child.SetRotation(Vec3{0, 0, 90})
	want := Vec3{4, 5, 1}
	child.SetWorldScale(want)
	if got := child.WorldScale(); !Vec3Approx(got, want) {
		t.Errorf("world scale = %v, want %v", got, want)
	}
}

func TestTransformParentMirroredScale(t *testing.T) {
	for _, scale := range []Vec3{{-4, 2, 1}, {2, -4, 1}, {2, 1, -4}, {-1, 2, 4}} {
		var parent, child Transform
		parent.Initialize(nil)
		child.Initialize(nil)
		parent.SetScale(scale)
		child.SetParent(&parent)
		if got := child.WorldMatrix(); !Mat4ApproxTo(got, Mat4Identity(), Tiny) {
			t.Errorf("parenting to scale %v changed the child's world matrix to %v", scale, got)
		}
	}
}

func TestTransformMirroredBounds(t *testing.T) {
	var tr Transform
	tr.Initialize(nil)
	tr.SetPosition(Vec3{1, 2, 3})
	for _, scale := range []Vec3{{-4, 2, 2}, {2, -4, 2}, {2, 2, -4}} {
		tr.SetScale(scale)
		if !tr.ContainsPoint(Vec3{2, 3, 4}) || !tr.ContainsPoint2D(Vec2{2, 3}) {
			t.Errorf("scale %v excluded a point inside the mirrored bounds", scale)
		}
		if tr.ContainsPoint(Vec3{4, 2, 3}) || tr.ContainsPoint2D(Vec2{4, 2}) {
			t.Errorf("scale %v included a point outside the mirrored bounds", scale)
		}
	}
}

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
			if tr.pending() && !c.pending() {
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
			if tr.pending() || tr.IsDirty() {
				t.Fatalf("frame %d: transform %d is still dirty after the work groups ran", frame, i)
			}
			if want := wantWorld(tr); !Mat4ApproxTo(tr.worldMatrix, want, 0.001) {
				t.Fatalf("frame %d: transform %d world matrix\n%v\nwant\n%v", frame, i, tr.worldMatrix, want)
			}
		}
	}
}

// requireStaleDescendants fails unless every descendant of a dirty
// transform is stale, which SetDirty relies on to stop at dirty children,
// every transform that is not stale holds the right world matrix, and every
// transform knows whether an ancestor defers its children's changes.
func (f transformForest) requireStaleDescendants(t *testing.T, step int) {
	t.Helper()
	var below func(tr *Transform) bool
	below = func(tr *Transform) bool {
		for _, c := range tr.children {
			if !c.stale() || !below(c) {
				return false
			}
		}
		return true
	}
	for i, tr := range f {
		if want := tr.parent != nil && tr.parent.defersBelow(); tr.isDeferred() != want {
			t.Fatalf("step %d: transform %d is below a deferring transform: %v, want %v", step, i, tr.isDeferred(), want)
		}
		if tr.pending() && !below(tr) {
			t.Fatalf("step %d: transform %d is dirty but a descendant is not stale", step, i)
		}
		if !tr.stale() && !Mat4ApproxTo(tr.worldMatrix, wantWorld(tr), 0.001) {
			t.Fatalf("step %d: transform %d is not stale but holds the world matrix\n%v\nwant\n%v", step, i, tr.worldMatrix, wantWorld(tr))
		}
	}
}

// TestDeferredChildMovesKeepWorldMatrices runs random changes, lazy reads,
// resets, reparenting and deferral toggles on random trees, and checks after
// every step that every world matrix read matches one composed from scratch,
// that the descendants of a dirty transform are stale, and that scopes
// follow the tree.
func TestDeferredChildMovesKeepWorldMatrices(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	f := newTransformForest(40, rng, nil)
	for _, tr := range f[:8] {
		tr.DeferChildMoves(true)
	}
	for step := range 20000 {
		tr := f[rng.IntN(len(f))]
		switch rng.IntN(9) {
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
		case 5:
			tr.DeferChildMoves(rng.IntN(2) == 0)
		default:
			if got, want := tr.WorldMatrix(), wantWorld(tr); !Mat4ApproxTo(got, want, 0.001) {
				t.Fatalf("step %d: world matrix\n%v\nwant\n%v", step, got, want)
			}
			want := wantWorld(tr)
			want.Inverse()
			if got := tr.InverseWorldMatrix(); !Mat4ApproxTo(got, want, 0.001) {
				t.Fatalf("step %d: inverse world matrix\n%v\nwant\n%v", step, got, want)
			}
		}
		f.requireStaleDescendants(t, step)
	}
}

// TestDeferredChildMoveStopsAtTheChild guards what a scroll relies on: a
// change of a child of a deferring transform marks the child alone, does
// not allocate, and leaves the world matrices below it right when read.
func TestDeferredChildMoveStopsAtTheChild(t *testing.T) {
	var scroller, content Transform
	scroller.Initialize(nil)
	content.Initialize(nil)
	content.SetParent(&scroller)
	rows := make([]Transform, 100)
	all := []*Transform{&scroller, &content}
	for i := range rows {
		rows[i].Initialize(nil)
		rows[i].SetParent(&content)
		rows[i].SetPosition(NewVec3(0, Float(-20*i), 0))
		all = append(all, &rows[i])
	}
	scroller.SetPosition(NewVec3(5, 7, 0))
	scroller.DeferChildMoves(true)
	reset := func() {
		for _, tr := range all {
			tr.ResetDirty()
		}
	}
	reset()
	y := Float(0)
	allocs := testing.AllocsPerRun(20, func() {
		y += 40
		content.SetPosition(NewVec3(0, y, 0))
		if !content.IsDirty() {
			t.Fatal("the moved child is not dirty")
		}
		for i := range rows {
			if rows[i].IsDirty() {
				t.Fatalf("row %d was marked by its parent's move", i)
			}
		}
		if got, want := rows[50].WorldPosition(), NewVec3(5, 7+y-1000, 0); !Vec3ApproxTo(got, want, 0.001) {
			t.Fatalf("row 50 is at %v, want %v", got, want)
		}
		reset()
	})
	if allocs != 0 {
		t.Errorf("moving a deferred child allocated %v times, want 0", allocs)
	}
	scroller.SetPosition(NewVec3(-3, 2, 0))
	if got, want := rows[1].WorldPosition(), NewVec3(-3, 2+y-20, 0); !Vec3ApproxTo(got, want, 0.001) {
		t.Errorf("after the scroller moved, row 1 is at %v, want %v", got, want)
	}
	scroller.DeferChildMoves(false)
	for i := range rows {
		if !rows[i].IsDirty() {
			t.Fatalf("row %d is not dirty once deferral is turned off", i)
		}
	}
}

// TestDeferredChildMovesInWorkGroups runs frames like the host over random
// trees with deferring transforms: the update work group recomputes the
// dirty transforms concurrently, each recomputing the stale ancestors it
// reads, and the reset work group clears them. Afterwards no transform is
// dirty and every world matrix read matches one composed from scratch.
func TestDeferredChildMovesInWorkGroups(t *testing.T) {
	var wg concurrent.WorkGroup
	wg.Init()
	var threads concurrent.Threads
	threads.Initialize()
	threads.Start()
	defer threads.Stop()
	rng := rand.New(rand.NewPCG(7, 8))
	f := newTransformForest(500, rng, &wg)
	for _, tr := range f[:40] {
		tr.DeferChildMoves(true)
	}
	for frame := range 50 {
		for range 40 {
			tr := f[rng.IntN(len(f))]
			if rng.IntN(3) == 0 {
				tr.WorldMatrix()
			} else {
				tr.SetPosition(randomVec3(rng))
			}
		}
		f.requireStaleDescendants(t, frame)
		wg.Execute(TransformWorkGroup, &threads)
		wg.Execute(TransformResetWorkGroup, &threads)
		for i, tr := range f {
			if tr.pending() || tr.IsDirty() {
				t.Fatalf("frame %d: transform %d is still dirty after the work groups ran", frame, i)
			}
		}
		for i, tr := range f {
			if got, want := tr.WorldMatrix(), wantWorld(tr); !Mat4ApproxTo(got, want, 0.001) {
				t.Fatalf("frame %d: transform %d world matrix\n%v\nwant\n%v", frame, i, got, want)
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

// A child can reach its parent's world matrix while another worker
// updates the parent. Keep enough siblings to cross several work chunks.
func TestTransformWorkersPublishParentBeforeChild(t *testing.T) {
	var threads concurrent.Threads
	threads.Initialize()
	threads.Start()
	defer threads.Stop()
	var group concurrent.WorkGroup
	group.Init()
	var parent Transform
	parent.Initialize(&group)
	children := make([]Transform, 256)
	for i := range children {
		child := &children[i]
		child.Initialize(&group)
		child.SetParent(&parent)
		child.SetLocalPosition(Vec3{Float(i), 0, 1})
	}
	for frame := 1; frame <= 16; frame++ {
		parent.SetPosition(Vec3{Float(frame), 2, 3})
		if frame == 2 {
			// An explicit reset does not cancel queued work. A second
			// change queues the same transforms for reset twice.
			for i := range children {
				children[i].ResetDirty()
				children[i].SetDirty()
			}
		}
		// Share the parent's lazy inverse between work chunks too.
		for range children {
			group.Add(TransformWorkGroup, func() {
				if p := parent.InverseWorldMatrix().TransformPoint(Vec3{Float(frame), 2, 3}); p != Vec3Zero() {
					t.Errorf("frame %d: inverse mapped the parent position to %v", frame, p)
				}
			})
		}
		group.Execute(TransformWorkGroup, &threads)
		for i := range children {
			child := &children[i]
			want := Vec3{Float(frame + i), 2, 4}
			if got := child.WorldMatrix().ExtractPosition(); got != want || child.InverseWorldMatrix().TransformPoint(want) != Vec3Zero() || !child.IsDirty() {
				t.Fatalf("frame %d child %d position %v, want %v", frame, i, got, want)
			}
		}
		group.Execute(TransformResetWorkGroup, &threads)
		if parent.IsDirty() || children[0].IsDirty() {
			t.Fatal("dirty after reset")
		}
	}
}
