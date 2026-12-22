package ui

import (
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

// Snap box edges in CSS paint coordinates, before the compositor applies
// device scale. Adjacent backgrounds then share an edge at every density.
func snapCSSBox(center, size, viewport matrix.Float) (matrix.Float, matrix.Float) {
	snap := func(value matrix.Float) matrix.Float {
		// Stabilize half-pixel ties after composing nested matrix.Float transforms.
		return matrix.Floor(matrix.Round(value*64)/64 + 0.5)
	}
	start := snap((viewport-size)/2 + center)
	end := snap((viewport+size)/2 + center)
	return (start + end - viewport) / 2, end - start
}

func snapPaintBox(center *matrix.Vec3, size *matrix.Vec2, w *windowing.Window) {
	center[0], size[0] = snapCSSBox(center[0], size[0], matrix.Float(w.GameWidth()))
	top, height := snapCSSBox(-center[1], size[1], matrix.Float(w.GameHeight()))
	center[1], size[1] = -top, height
}

func (p *Panel) SetPaintScale(scale matrix.Vec2) {
	if s := p.paintState(true); s != nil && s.scale != scale {
		s.scale = scale
		p.Base().SetDirty(DirtyTypeColorChange)
	}
}

// Even an identity transform establishes a CSS containing block and stacking
// context. Preserve the difference between transform: none and scale(1).
func (p *Panel) SetCSSTransform(scale, offset matrix.Vec2, active bool) {
	p.SetCSSAffine([6]float64{float64(scale[0]), 0, 0, float64(scale[1]), float64(offset[0]), float64(offset[1])}, active)
}

// SetCSSAffine accepts the six coefficients in CSS matrix() order, in the
// CSS coordinate system (+Y down). Entity layout remains in world space.
type TransformComponent uint8

const (
	CSSIndividualTranslate TransformComponent = iota
	CSSIndividualRotate
	CSSIndividualScale
	cssTransformList
)

type cssTransformComponents struct {
	values [4]matrix.Affine2D
	active uint8
}

func (p *Panel) SetCSSAffine(m [6]float64, active bool) {
	p.SetCSSComponent(cssTransformList, m, active)
}

// SetCSSComponent composes independent properties in CSS order, followed by
// the authored transform list. The extra storage is allocated on first use.
func (p *Panel) SetCSSComponent(which TransformComponent, m matrix.Affine2D, active bool) {
	if which > cssTransformList {
		return
	}
	s := p.paintState(true)
	if s == nil {
		return
	}
	if s.components == nil && which != cssTransformList {
		if !active {
			return
		}
		s.components = &cssTransformComponents{}
		if s.cssTransform {
			s.components.values[cssTransformList] = matrix.Affine2D{float64(s.scale[0]), float64(s.shear[0]), float64(s.shear[1]), float64(s.scale[1]), float64(s.translation[0]), float64(s.translation[1])}
			s.components.active = 1 << cssTransformList
		}
	}
	if parts := s.components; parts != nil {
		bit := uint8(1 << which)
		parts.values[which] = m
		if active {
			parts.active |= bit
		} else {
			parts.active &^= bit
		}
		active = parts.active != 0
		m = matrix.Affine2D{1, 0, 0, 1, 0, 0}
		for i, v := range parts.values {
			if parts.active&(1<<i) != 0 {
				m = m.Mul(v)
			}
		}
	}
	scale := matrix.NewVec2(m[0], m[3])
	shear := matrix.NewVec2(m[1], m[2])
	translation := matrix.NewVec2(m[4], m[5])
	if s.scale == scale && s.shear == shear && s.translation == translation && s.cssTransform == active {
		return
	}
	dirty := DirtyTypeColorChange
	if s.cssTransform != active {
		dirty = DirtyTypeLayout
	}
	if (s.shear == (matrix.Vec2{})) != (shear == (matrix.Vec2{})) {
		if shear == (matrix.Vec2{}) {
			p.man.Value().paint.rotated.Add(-1)
		} else {
			p.man.Value().paint.rotated.Add(1)
		}
	}
	s.scale, s.shear, s.translation, s.cssTransform = scale, shear, translation, active
	p.Base().SetDirty(dirty)
}

func (p *Panel) CSSAffine() [6]float32 {
	if s := p.paintState(false); s != nil {
		return [6]float32{float32(s.scale[0]), float32(s.shear[0]), float32(s.shear[1]), float32(s.scale[1]), float32(s.translation[0]), float32(s.translation[1])}
	}
	return [6]float32{1, 0, 0, 1, 0, 0}
}

func (s *paintState) hasTransform() bool {
	return s.cssTransform || s.scale != (matrix.Vec2{1, 1}) || s.translation != (matrix.Vec2{})
}
func (p *Panel) SetPaintOrigin(origin matrix.Vec2) {
	p.SetCSSOrigin(origin, matrix.Vec2{})
}
func (p *Panel) SetCSSOrigin(origin, offset matrix.Vec2) {
	if s := p.paintState(true); s != nil && (s.origin != origin || s.originOffset != offset) {
		s.origin, s.originOffset = origin, offset
		p.Base().SetDirty(DirtyTypeColorChange)
	}
}
func (p *Panel) SetPaintTranslation(offset matrix.Vec2) {
	if s := p.paintState(true); s != nil && s.translation != offset {
		s.translation = offset
		p.Base().SetDirty(DirtyTypeColorChange)
	}
}
func (u *UI) applyPaintTransform(model matrix.Mat4) matrix.Mat4 {
	for target := u; target != nil; {
		if step, ok := target.paintTransformStep(); ok {
			model = step.apply(model)
		}
		if target.entity.Parent == nil {
			break
		}
		target = FirstOnEntity(target.entity.Parent)
	}
	return model
}

// paintTransformStep is the CSS transform of one element with a paint
// state, about its transform origin, as applyPaintTransform applies it.
type paintTransformStep struct {
	ox, oy, a, b, c, d, tx, ty matrix.Float
}

func (u *UI) paintTransformStep() (paintTransformStep, bool) {
	if u.IsType(ElementTypeLabel) {
		return paintTransformStep{}, false
	}
	s := u.ToPanel().paintState(false)
	// An identity transform changes nothing; skipping it also avoids the
	// rounding of moving to the origin and back.
	if s == nil || (s.scale == matrix.Vec2{1, 1} && s.shear == matrix.Vec2{} && s.translation == matrix.Vec2{}) {
		return paintTransformStep{}, false
	}
	position := u.entity.Transform.WorldPosition()
	size := u.layout.PixelSize()
	return paintTransformStep{
		ox: position.X() + (s.origin.X()-.5)*size.X() + s.originOffset.X(),
		oy: position.Y() + (.5-s.origin.Y())*size.Y() - s.originOffset.Y(),
		a:  s.scale.X(), b: -s.shear.X(), c: -s.shear.Y(), d: s.scale.Y(),
		tx: s.translation.X(), ty: -s.translation.Y(),
	}, true
}

func (s paintTransformStep) apply(model matrix.Mat4) matrix.Mat4 {
	for _, i := range [...]int{0, 4, 8} {
		x, y := model[i], model[i+1]
		model[i], model[i+1] = s.a*x+s.c*y, s.b*x+s.d*y
	}
	x, y := model[12]-s.ox, model[13]-s.oy
	model[12], model[13] = s.a*x+s.c*y+s.ox+s.tx, s.b*x+s.d*y+s.oy+s.ty
	return model
}

// paintTransformSteps appends the steps applyPaintTransform applies to u's
// paint, nearest first, so many models can share one walk of the ancestors.
func (u *UI) paintTransformSteps(steps []paintTransformStep) []paintTransformStep {
	for target := u; target != nil; {
		if step, ok := target.paintTransformStep(); ok {
			steps = append(steps, step)
		}
		if target.entity.Parent == nil {
			break
		}
		target = FirstOnEntity(target.entity.Parent)
	}
	return steps
}

// applyPaintTransformSteps is applyPaintTransform with steps from
// paintTransformSteps.
func applyPaintTransformSteps(model matrix.Mat4, steps []paintTransformStep) matrix.Mat4 {
	for _, step := range steps {
		model = step.apply(model)
	}
	return model
}

func (u *UI) paintBoxModel() matrix.Mat4 {
	m := matrix.Mat4Identity()
	size := u.layout.PixelSize()
	center := u.entity.Transform.WorldPosition()
	if !u.IsType(ElementTypeLabel) && u.elmData != nil {
		height, offset := u.ToPanel().inlinePaintBounds(float32(size.Y()))
		size.SetY(matrix.Float(height))
		center[1] += matrix.Float(offset)
	}
	m.Scale(matrix.Vec3{size.X(), size.Y(), 1})
	m.Translate(center)
	return u.applyPaintTransform(m)
}

// childClipModel keeps the input's own paint and hit box at full size.
func (u *UI) childClipModel() matrix.Mat4 {
	if !u.IsType(ElementTypeInput) {
		return u.paintBoxModel()
	}
	b := u.ToInput().contentBounds()
	m := matrix.Mat4Identity()
	m[0], m[5] = b[2]-b[0], b[3]-b[1]
	m[12], m[13] = (b[0]+b[2])/2, (b[1]+b[3])/2
	return u.applyPaintTransform(m)
}

func (u *UI) PaintModel() matrix.Mat4 { return u.paintBoxModel() }
func (p *Panel) PaintTransform() (matrix.Vec2, matrix.Vec2) {
	if s := p.paintState(false); s != nil {
		return s.scale, s.translation
	}
	return matrix.Vec2{1, 1}, matrix.Vec2{}
}

// CursorPositionInBox returns the cursor relative to the painted border box.
// The top left is (0, 0) and the bottom right is (1, 1). Drags can extend
// outside the box. A non-invertible transform has no local cursor position.
func (u *UI) CursorPositionInBox() (matrix.Vec2, bool) {
	point := u.cursorPos(&u.Host().Window.Cursor)
	x, y, ok := localPaintPoint(u.paintBoxModel(), point)
	return matrix.Vec2{x + 0.5, 0.5 - y}, ok
}

// PaintContainsPoint tests the inverse world transform and each clipping ancestor.
// Visual shadow/outset ink never enlarges this border-box hit region.
func (u *UI) PaintContainsPoint(point matrix.Vec2) bool {
	if man := u.man.Value(); man != nil && man.modal != nil && u != man.backdrop {
		root := u.entity.Parent
		for root != nil && root != man.modal.Entity() {
			root = root.Parent
		}
		if u != man.modal && root == nil {
			return false
		}
	}
	if u.cssPaintOwner() == nil {
		return u.containsPoint(point)
	}
	pointerSet := false
	for target := u; target != nil; {
		if !target.IsType(ElementTypeLabel) {
			if s := target.ToPanel().paintState(false); s != nil {
				if (s.clipEmpty || s.legacyClipEmpty) || (!pointerSet && s.pointerEvents < 0) {
					return false
				}
				pointerSet = pointerSet || s.pointerEvents > 0
			}
		}
		if target.entity.Parent == nil {
			break
		}
		target = FirstOnEntity(target.entity.Parent)
	}
	x, y, ok := localPaintPoint(u.paintBoxModel(), point)
	if !ok || math.Abs(float64(x)) > .5 || math.Abs(float64(y)) > .5 {
		return false
	}
	for p := u.entity.Parent; p != nil; p = p.Parent {
		panel := FirstPanelOnEntity(p)
		if panel == nil {
			continue
		}
		cx, cy := panel.clipsPaintAxes()
		if !cx && !cy {
			continue
		}
		x, y, ok = localPaintPoint(panel.Base().childClipModel(), point)
		if !ok || cx && math.Abs(float64(x)) > .5 || cy && math.Abs(float64(y)) > .5 {
			return false
		}
	}
	return true
}

func localPaintPoint(m matrix.Mat4, p matrix.Vec2) (matrix.Float, matrix.Float, bool) {
	det := m[0]*m[5] - m[1]*m[4]
	if math.Abs(float64(det)) < 1e-8 {
		return 0, 0, false
	}
	x, y := p[0]-m[12], p[1]-m[13]
	return (m[5]*x - m[4]*y) / det, (m[0]*y - m[1]*x) / det, true
}
