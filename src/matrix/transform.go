/******************************************************************************/
/* transform.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

import (
	"slices"
	"sync"
	"sync/atomic"

	"kaijuengine.com/klib"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/platform/profiler/tracing"
)

const (
	TransformWorkGroup      = "transform"
	TransformResetWorkGroup = "transformReset"
)

type Transform struct {
	localMatrix               Mat4
	worldMatrix               Mat4
	invWorldMatrix            Mat4
	parent                    *Transform
	children                  []*Transform
	workGroup                 *concurrent.WorkGroup
	position, rotation, scale Vec3
	relativePosition          Vec3
	flags                     atomic.Uint32
	// movesSeen is the count of deferred changes (see deferredMoves) when
	// worldMatrix was last computed, or 0 when no ancestor defers its
	// children's changes (see DeferChildMoves).
	movesSeen atomic.Uint32
	mutex     sync.Mutex
}

// Two workers can reach the same parent through different children. Publish
// the parent's matrices before clearing transformPending. Keep these
// bits in one word so Transform fits the pooled UI's existing stride.
const (
	// A lazy read updates the matrices but leaves IsDirty true for the frame.
	frameDirty uint32 = 1 << iota
	transformPending
	// The inverse is computed only on first use.
	invWorldValid
	// childrenOrdered keeps the order of the other children on removal.
	childrenOrdered
	// childMovesDeferred is set by DeferChildMoves.
	childMovesDeferred
)

// deferredMoves counts the changes of children whose parents defer them
// (see DeferChildMoves), across all transforms. It is never 0, which
// movesSeen keeps for transforms that no ancestor defers.
var deferredMoves atomic.Uint32

func init() { deferredMoves.Store(1) }

// countDeferredMove counts a change of a child whose parent defers it,
// which leaves every transform below a deferring one stale (see stale).
func countDeferredMove() {
	if deferredMoves.Add(1) == 0 {
		deferredMoves.Add(1)
	}
}

func (t *Transform) setup() {
	t.localMatrix = Mat4Identity()
	t.worldMatrix = Mat4Identity()
	t.invWorldMatrix = Mat4Identity()
	t.position = Vec3Zero()
	t.rotation = Vec3Zero()
	t.scale = Vec3One()
	t.SetDirty()
}

func (t *Transform) Initialize(workGroup *concurrent.WorkGroup) {
	defer tracing.NewRegion("matrix.Initialize").End()
	t.workGroup = workGroup
	t.setup()
}

func (t *Transform) SetupRawTransform() { t.setup() }

// transformUpdateTask and transformResetTask queue a Transform on a
// work group as a concurrent.Task. Converting the pointer type stores the
// Transform itself in the queue, where a method value would allocate a
// closure every time a transform became dirty.
type transformUpdateTask Transform
type transformResetTask Transform

func (t *transformUpdateTask) Run() { (*Transform)(t).updateMatrices() }
func (t *transformResetTask) Run()  { (*Transform)(t).ResetDirty() }

func (t *Transform) SetChildrenOrdered()   { t.flags.Or(childrenOrdered) }
func (t *Transform) SetChildrenUnordered() { t.flags.And(^childrenOrdered) }

func (t *Transform) LocalPosition() Vec3 { return t.position }
func (t *Transform) Rotation() Vec3      { return t.rotation }
func (t *Transform) Scale() Vec3         { return t.scale }
func (t *Transform) Parent() *Transform  { return t.parent }
func (t *Transform) Position() Vec3      { return t.relativePosition }

// IsDirty reports whether the transform changed this frame, or one of its
// ancestors did. Below a child of a transform that defers its children's
// changes (see DeferChildMoves), it does not report a change of that child
// or of the transforms above it.
func (t *Transform) IsDirty() bool {
	return t.flags.Load()&frameDirty != 0
}

func (t *Transform) Right() Vec3 {
	t.updateMatrices()
	return t.localMatrix.Right().Normal()
}

func (t *Transform) Up() Vec3 {
	t.updateMatrices()
	return t.localMatrix.Up().Normal()
}

// Deprecated: Use ModelForward or PositiveZ for the same parent-space direction.
func (t *Transform) Forward() Vec3 { return t.ModelForward() }

// PositiveZ returns the local +Z direction in parent space, like Right and Up.
// Use WorldMatrix().PositiveZ().Normal() to include ancestor transforms.
func (t *Transform) PositiveZ() Vec3 {
	t.updateMatrices()
	return t.localMatrix.PositiveZ().Normal()
}

func (t *Transform) NegativeZ() Vec3    { return t.PositiveZ().Negative() }
func (t *Transform) ModelForward() Vec3 { return t.PositiveZ() }
func (t *Transform) ViewForward() Vec3  { return t.NegativeZ() }

func (t *Transform) removeChild(child *Transform) {
	for i, c := range t.children {
		if c == child {
			if t.flags.Load()&childrenOrdered != 0 {
				t.children = slices.Delete(t.children, i, i+1)
			} else {
				t.children = klib.RemoveUnordered(t.children, i)
			}
			break
		}
	}
}

// SetParent moves the transform under parent, keeping its world transform.
// Doing so reads parent's world matrix, which cleans parent and its
// ancestors, so the transform may stay clean under parent without breaking
// SetDirty's rule that the descendants of a dirty transform are stale. A
// move into or out of the reach of a transform that defers its children's
// changes marks the transform and the descendants it takes along dirty
// (see setDeferred).
func (t *Transform) SetParent(parent *Transform) {
	if t.parent == parent {
		return
	}
	pos, rot, scale := t.WorldTransform()
	if t.parent != nil {
		t.parent.removeChild(t)
	}
	t.parent = parent
	if t.parent != nil {
		t.parent.children = append(t.parent.children, t)
	}
	t.setDeferred(parent != nil && parent.defersBelow())
	t.SetWorldPosition(pos)
	t.SetWorldRotation(rot)
	t.SetWorldScale(scale)
}

// SetDirty marks the transform and its descendants for their matrices to be
// recomputed. It skips the subtree of a child that is already dirty, since
// the descendants of a dirty transform are always stale (see stale): this
// walk marks them, or stops where the change is deferred, and a transform
// is only cleaned once its ancestors are, because computing its world
// matrix first computes its parent's (see updateWorldMatrix). SetParent
// keeps this too, see there.
//
// The walk stops at a child of a transform that defers its children's
// changes. The change is counted instead, and the child's descendants find
// it when they are read (see DeferChildMoves).
func (t *Transform) SetDirty() {
	t.markDirty()
	if t.parent != nil && t.parent.flags.Load()&childMovesDeferred != 0 {
		countDeferredMove()
		return
	}
	for _, child := range t.children {
		if !child.pending() {
			child.SetDirty()
		}
	}
}

// markDirty marks the transform alone, and queues it on its work group the
// first time it changes in a frame.
func (t *Transform) markDirty() {
	flags := t.flags.Load()
	if flags&transformPending != 0 {
		return
	}
	if flags&frameDirty == 0 && t.workGroup != nil {
		t.workGroup.AddTaskPair(TransformWorkGroup, (*transformUpdateTask)(t),
			TransformResetWorkGroup, (*transformResetTask)(t))
	}
	t.flags.Store(flags | frameDirty | transformPending)
}

// DeferChildMoves sets whether a change of one of the transform's children
// leaves the child's descendants to find it when they are read, rather
// than walking them to mark them dirty (see SetDirty). A UI scroll
// container defers: a scroll moves its children, and then costs the same
// however much they hold.
//
// World matrices stay right for every reader. Deferred changes are counted
// together, for all transforms, and a transform below a deferring one
// recomputes its world matrix when it is read after the count has changed
// (see stale). So a deferred change anywhere costs each such transform one
// matrix product when it is next read. What deferring changes is IsDirty,
// which no longer reports those changes below the children, and the work
// groups, which no longer recompute those transforms. Defer only where
// nothing below the children reads IsDirty, such as content that the UI
// paints itself.
//
// Turning it on or off marks the descendants whose reach it changes dirty.
func (t *Transform) DeferChildMoves(deferred bool) {
	if (t.flags.Load()&childMovesDeferred != 0) == deferred {
		return
	}
	if deferred {
		t.flags.Or(childMovesDeferred)
	} else {
		t.flags.And(^childMovesDeferred)
	}
	if t.isDeferred() {
		return // The children stay in the reach of an ancestor.
	}
	for _, child := range t.children {
		child.setDeferred(deferred)
	}
}

// isDeferred reports whether an ancestor defers its children's changes.
func (t *Transform) isDeferred() bool { return t.movesSeen.Load() != 0 }

// defersBelow reports whether the children are in the reach of a transform
// that defers its children's changes: this one or an ancestor.
func (t *Transform) defersBelow() bool {
	return t.flags.Load()&childMovesDeferred != 0 || t.isDeferred()
}

// setDeferred puts the transform, and the descendants it takes along, into
// or out of the reach of a transform that defers its children's changes,
// and marks those it moves dirty: one that left may have missed a change,
// and one that came has no count to check against.
func (t *Transform) setDeferred(deferred bool) {
	if t.isDeferred() == deferred {
		return
	}
	if deferred {
		t.movesSeen.Store(deferredMoves.Load())
	} else {
		t.movesSeen.Store(0)
	}
	t.markDirty()
	if t.flags.Load()&childMovesDeferred != 0 {
		// The descendants stay in this transform's reach. Counting a change
		// leaves them stale, as the descendants of a dirty transform must be.
		countDeferredMove()
		return
	}
	for _, child := range t.children {
		child.setDeferred(deferred)
	}
}

func (t *Transform) pending() bool { return t.flags.Load()&transformPending != 0 }

// stale reports whether the world matrix must be recomputed: the transform
// is dirty, or it is below a deferring transform and a change was deferred
// since the world matrix was computed.
func (t *Transform) stale() bool {
	return t.pending() || t.deferredStale()
}

func (t *Transform) deferredStale() bool {
	seen := t.movesSeen.Load()
	return seen != 0 && seen != deferredMoves.Load()
}

func (t *Transform) ResetDirty() {
	if t.pending() {
		t.refresh(true)
	} else {
		t.flags.And(^frameDirty)
	}
}

func (t *Transform) SetLocalPosition(position Vec3) {
	if !t.position.Equals(position) {
		t.position = position
		if t.parent != nil {
			wm := t.parent.WorldMatrix()
			worldChild := wm.TransformPoint(position)
			worldParent := t.parent.WorldPosition()
			t.relativePosition = worldChild.Subtract(worldParent)
		} else {
			t.relativePosition = position
		}
		t.SetDirty()
	}
}

func (t *Transform) SetPosition(position Vec3) {
	if t.parent == nil {
		t.SetLocalPosition(position)
		return
	}
	desiredWorld := t.parent.WorldPosition().Add(position)
	localPos := t.parent.InverseWorldMatrix().TransformPoint(desiredWorld)
	if !t.position.Equals(localPos) {
		t.position = localPos
		t.relativePosition = position
		t.SetDirty()
	}
}

func (t *Transform) SetRotation(rotation Vec3) {
	if !t.rotation.Equals(rotation) {
		t.rotation = rotation
		t.SetDirty()
	}
}

func (t *Transform) SetScale(scale Vec3) {
	if !t.scale.Equals(scale) {
		t.scale = scale
		t.SetDirty()
	}
}

func (t *Transform) updateMatrix() { t.localMatrix = t.composeLocalMatrix() }

// composeLocalMatrix builds the local matrix without storing it. Skip
// identity scales and rotations, which are common during UI layout.
func (t *Transform) composeLocalMatrix() Mat4 {
	m := Mat4Identity()
	if t.scale != Vec3One() {
		m.Scale(t.scale)
	}
	if t.rotation != (Vec3{}) {
		m.Rotate(t.rotation)
	}
	m.Translate(t.position)
	return m
}

// updateWorldMatrix recomputes the world matrix from the local matrix and
// the parent's world matrix. The count of deferred changes is read before
// the parent's matrix, so a change counted meanwhile leaves the transform
// stale rather than wrongly clean, and stored after the world matrix, so a
// reader that finds it current also finds the matrix.
func (t *Transform) updateWorldMatrix() {
	deferred := t.isDeferred()
	var moves uint32
	if deferred {
		moves = deferredMoves.Load()
	}
	if t.parent != nil {
		t.worldMatrix = t.localMatrix
		t.worldMatrix.MultiplyAssign(t.parent.WorldMatrix())
	} else {
		t.worldMatrix = t.localMatrix
	}
	if deferred {
		t.movesSeen.Store(moves)
	}
}

func (t *Transform) updateMatrices() {
	t.refresh(false)
}

// refresh publishes both matrices together. A reset that has to compute
// them can go straight to clean, even if a child got to this update first.
func (t *Transform) refresh(reset bool) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	flags := t.flags.Load()
	// Only a change of the transform itself changes its local matrix.
	if flags&transformPending == 0 {
		// A deferred move can overlap ResetDirty's fast path. Leave
		// its frame flag alone while invalidating the inverse.
		if t.deferredStale() {
			t.updateWorldMatrix()
			t.flags.And(^invWorldValid)
		}
		if reset {
			t.flags.And(^frameDirty)
		}
		return
	}
	t.updateMatrix()
	t.updateWorldMatrix()
	flags &^= transformPending | invWorldValid
	if reset {
		flags &^= frameDirty
	}
	t.flags.Store(flags)
}

func (t *Transform) Matrix() Mat4 {
	if t.pending() {
		t.updateMatrices()
	}
	return t.localMatrix
}

func (t *Transform) WorldMatrix() Mat4 {
	if t.stale() {
		t.updateMatrices()
	}
	return t.worldMatrix
}

func (t *Transform) InverseWorldMatrix() Mat4 {
	// A sibling may have just computed this parent's inverse. Its state
	// is published after the matrix. Deferred changes can invalidate
	// it without first marking this transform pending.
	if !t.isDeferred() && t.flags.Load()&(transformPending|invWorldValid) == invWorldValid {
		return t.invWorldMatrix
	}

	if t.stale() {
		t.updateMatrices()
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.flags.Load()&invWorldValid == 0 {
		t.invWorldMatrix = t.worldMatrix
		t.invWorldMatrix.Inverse()
		t.flags.Or(invWorldValid)
	}
	return t.invWorldMatrix
}

// Copy takes the source's world pose for a root or its local pose for a
// parented receiver. The receiver keeps its hierarchy and work group.
func (t *Transform) Copy(other *Transform) {
	var p, r, s Vec3
	if t.parent == nil {
		p, r, s = other.WorldTransform()
	} else {
		p, r, s = other.position, other.rotation, other.scale
	}
	t.SetPosition(p)
	t.SetRotation(r)
	t.SetScale(s)
}

func (t *Transform) WorldTransform() (Vec3, Vec3, Vec3) {
	wm := t.WorldMatrix()
	return wm.ExtractPosition(), wm.ExtractRotation().ToEuler(), wm.ExtractScale()
}

func (t *Transform) WorldPosition() Vec3 {
	if t.parent == nil {
		return t.position
	}
	return t.WorldMatrix().ExtractPosition()
}

func (t *Transform) WorldRotation() Vec3 {
	if t.parent == nil {
		return t.rotation
	}
	return t.WorldMatrix().ExtractRotation().ToEuler()
}

func (t *Transform) WorldScale() Vec3 {
	if t.parent == nil {
		return t.scale
	}
	return t.WorldMatrix().ExtractScale()
}

func (t *Transform) SetWorldPosition(position Vec3) {
	if t.parent == nil {
		t.SetLocalPosition(position)
		return
	}
	t.SetLocalPosition(t.parent.InverseWorldMatrix().TransformPoint(position))
}

func (t *Transform) SetWorldRotation(rotation Vec3) {
	if t.parent == nil {
		t.SetRotation(rotation)
		return
	}
	desiredMat := Mat4Identity()
	desiredMat.Rotate(rotation)
	desiredQuat := desiredMat.ExtractRotation()
	parentQuat := t.parent.WorldMatrix().ExtractRotation()
	parentQuat.Inverse()
	localQuat := parentQuat.Multiply(desiredQuat)
	t.SetRotation(localQuat.ToEuler())
}

func (t *Transform) SetWorldScale(scale Vec3) {
	if t.parent == nil {
		t.SetScale(scale)
		return
	}
	rotMat := Mat4Identity()
	rotMat.Rotate(t.rotation)
	parentWM := t.parent.WorldMatrix()
	// Use the same signed scale as WorldTransform so a reflected parent
	// can be cancelled when preserving a child's world transform.
	inherited := Mat4Multiply(rotMat, parentWM).ExtractScale()
	localScale := Vec3Zero()
	for axis, factor := range inherited {
		if Abs(factor) > FloatSmallestNonzero {
			localScale[axis] = scale[axis] / factor
		}
	}
	t.SetScale(localScale)
}

// uses centered coordinates
// ContainsPoint2D reports whether point lies inside the transform's world
// rectangle in X and Y, ignoring rotation.
func (t *Transform) ContainsPoint2D(point Vec2) bool {
	wm := t.WorldMatrix()
	p, s := wm.ExtractPosition(), wm.ExtractScale().Abs()
	l := p.X() - (s.X() * 0.5)
	r := p.X() + (s.X() * 0.5)
	u := p.Y() + (s.Y() * 0.5)
	d := p.Y() - (s.Y() * 0.5)
	return point.X() >= l && point.X() <= r && point.Y() >= d && point.Y() <= u
}

// ContainsPoint reports whether point lies inside the transform's world box,
// ignoring rotation.
func (t *Transform) ContainsPoint(point Vec3) bool {
	wm := t.WorldMatrix()
	p, s := wm.ExtractPosition(), wm.ExtractScale().Abs()
	l := p.X() - (s.X() * 0.5)
	r := p.X() + (s.X() * 0.5)
	u := p.Y() + (s.Y() * 0.5)
	d := p.Y() - (s.Y() * 0.5)
	f := p.Z() - (s.Z() * 0.5)
	b := p.Z() + (s.Z() * 0.5)
	return point.X() >= l && point.X() <= r && point.Y() >= d &&
		point.Y() <= u && point.Z() >= f && point.Z() <= b
}

// Deprecated: Use LookAtModel to aim local +Z or LookAtView to aim local -Z.
func (t *Transform) LookAt(point Vec3) { t.LookAtModel(point) }

// LookAtModel aims local +Z at a world point, keeping world Y up.
func (t *Transform) LookAtModel(point Vec3) {
	t.SetWorldRotation(QuaternionFromMat4(Mat4LookAt(point, t.WorldPosition(), Vec3Up()).Transpose()).ToEuler())
}

// LookAtView aims local -Z at a world point, keeping world Y up.
func (t *Transform) LookAtView(point Vec3) {
	t.SetWorldRotation(QuaternionFromMat4(Mat4LookAt(t.WorldPosition(), point, Vec3Up()).Transpose()).ToEuler())
}

// ScaleWithoutChildren will scale a transform without changing the world scale
// of the children of this transform. That is to say, it will update all the
// child transform scales to return to their original world scale after scaling
// this transform.
func (t *Transform) ScaleWithoutChildren(scale Vec3) {
	if len(t.children) == 0 {
		t.SetScale(scale)
		return
	}
	// Each child's original world scale is measured against a copy of this
	// world matrix from before the change, so no per-child storage is needed.
	before := t.WorldMatrix()
	t.SetScale(scale)
	for _, child := range t.children {
		world := child.composeLocalMatrix()
		world.MultiplyAssign(before)
		child.SetWorldScale(world.ExtractScale())
	}
}

func (t *Transform) AddPosition(add Vec3) { t.SetPosition(t.relativePosition.Add(add)) }
func (t *Transform) AddRotation(add Vec3) { t.SetRotation(t.rotation.Add(add)) }
func (t *Transform) AddScale(add Vec3)    { t.SetScale(t.scale.Add(add)) }
