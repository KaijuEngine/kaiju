/******************************************************************************/
/* transform.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

import (
	"slices"
	"sync"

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
	isDirty                   bool
	frameDirty                bool
	orderedChildren           bool
	// invWorldValid reports whether invWorldMatrix matches worldMatrix. The
	// inverse is computed on first use rather than with every world matrix,
	// since most transforms (every leaf UI element) never need it.
	invWorldValid bool
	mutex         sync.Mutex
}

func (t *Transform) setup() {
	t.localMatrix = Mat4Identity()
	t.worldMatrix = Mat4Identity()
	t.invWorldMatrix = Mat4Identity()
	t.invWorldValid = true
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

func (t *Transform) SetChildrenOrdered()   { t.orderedChildren = true }
func (t *Transform) SetChildrenUnordered() { t.orderedChildren = false }

func (t *Transform) LocalPosition() Vec3 { return t.position }
func (t *Transform) Rotation() Vec3      { return t.rotation }
func (t *Transform) Scale() Vec3         { return t.scale }
func (t *Transform) Parent() *Transform  { return t.parent }
func (t *Transform) Position() Vec3      { return t.relativePosition }

func (t *Transform) IsDirty() bool {
	return t.frameDirty
}

func (t *Transform) Right() Vec3 {
	t.updateMatrices()
	return t.localMatrix.Right().Normal()
}

func (t *Transform) Up() Vec3 {
	t.updateMatrices()
	return t.localMatrix.Up().Normal()
}

func (t *Transform) Forward() Vec3 {
	t.updateMatrices()
	return t.localMatrix.Forward().Normal()
}

func (t *Transform) removeChild(child *Transform) {
	for i, c := range t.children {
		if c == child {
			if t.orderedChildren {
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
// SetDirty's rule that a dirty transform has only dirty descendants.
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
	t.SetWorldPosition(pos)
	t.SetWorldRotation(rot)
	t.SetWorldScale(scale)
}

// SetDirty marks the transform and its descendants for their matrices to be
// recomputed. It skips the subtree of a child that is already dirty, since
// the descendants of a dirty transform are always dirty: this walk dirties
// them all, and a transform is only cleaned once its ancestors are, because
// computing its world matrix first computes its parent's (see
// updateWorldMatrix). SetParent keeps this too, see there.
func (t *Transform) SetDirty() {
	if !t.isDirty {
		if !t.frameDirty && t.workGroup != nil {
			t.workGroup.AddTask(TransformWorkGroup, (*transformUpdateTask)(t))
			t.workGroup.AddTask(TransformResetWorkGroup, (*transformResetTask)(t))
		}
		t.isDirty = true
		t.frameDirty = true
	}
	for _, child := range t.children {
		if !child.isDirty {
			child.SetDirty()
		}
	}
}

func (t *Transform) ResetDirty() {
	if t.isDirty {
		t.updateMatrices()
		t.isDirty = false
	}
	t.frameDirty = false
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

// composeLocalMatrix builds the local matrix from the position, rotation and
// scale without storing it. A zero rotation is the identity, so it is skipped
// rather than built from trigonometry; UI transforms almost never rotate.
func (t *Transform) composeLocalMatrix() Mat4 {
	m := Mat4Identity()
	m.Scale(t.scale)
	if t.rotation != (Vec3{}) {
		m.Rotate(t.rotation)
	}
	m.Translate(t.position)
	return m
}

func (t *Transform) updateWorldMatrix() {
	if t.parent != nil {
		t.worldMatrix = t.localMatrix
		t.worldMatrix.MultiplyAssign(t.parent.WorldMatrix())
	} else {
		t.worldMatrix = t.localMatrix
	}
	t.invWorldValid = false
}

func (t *Transform) updateMatrices() {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if !t.isDirty {
		return
	}
	t.updateMatrix()
	t.updateWorldMatrix()
	t.isDirty = false
}

func (t *Transform) Matrix() Mat4 {
	if t.isDirty {
		t.updateMatrices()
	}
	return t.localMatrix
}

func (t *Transform) WorldMatrix() Mat4 {
	if t.isDirty {
		t.updateMatrices()
	}
	return t.worldMatrix
}

func (t *Transform) InverseWorldMatrix() Mat4 {
	if t.isDirty {
		t.updateMatrices()
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if !t.invWorldValid {
		t.invWorldMatrix = t.worldMatrix
		t.invWorldMatrix.Inverse()
		t.invWorldValid = true
	}
	return t.invWorldMatrix
}

func (t *Transform) Copy(other Transform) {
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
	temp := Mat4Multiply(parentWM, rotMat)
	localScale := Vec3Zero()
	denomX := temp.Right().Length()
	if Abs(denomX) > FloatSmallestNonzero {
		localScale.SetX(scale.X() / denomX)
	}
	denomY := temp.Up().Length()
	if Abs(denomY) > FloatSmallestNonzero {
		localScale.SetY(scale.Y() / denomY)
	}
	denomZ := temp.Forward().Length()
	if Abs(denomZ) > FloatSmallestNonzero {
		localScale.SetZ(scale.Z() / denomZ)
	}
	t.SetScale(localScale)
}

// uses centered coordinates
// ContainsPoint2D reports whether point lies inside the transform's world
// rectangle in X and Y, ignoring rotation.
func (t *Transform) ContainsPoint2D(point Vec2) bool {
	wm := t.WorldMatrix()
	p, s := wm.ExtractPosition(), wm.ExtractScale()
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
	p, s := wm.ExtractPosition(), wm.ExtractScale()
	l := p.X() - (s.X() * 0.5)
	r := p.X() + (s.X() * 0.5)
	u := p.Y() + (s.Y() * 0.5)
	d := p.Y() - (s.Y() * 0.5)
	f := p.Z() - (s.Z() * 0.5)
	b := p.Z() + (s.Z() * 0.5)
	return point.X() >= l && point.X() <= r && point.Y() >= d &&
		point.Y() <= u && point.Z() >= f && point.Z() <= b
}

func (t *Transform) LookAt(point Vec3) {
	eye := t.WorldPosition()
	rot := Mat4LookAt(point, eye, Vec3Up())
	q := QuaternionFromMat4(rot)
	r := q.ToEuler()
	t.SetWorldRotation(r)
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
