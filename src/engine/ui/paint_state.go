package ui

import (
	"slices"
	"sync"
	"sync/atomic"

	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// PaintHandle is cold state identity; zero retains the native UI fast path.
type PaintHandle uint64
type paintState struct {
	cornerRadii                   *[4]cornerRadius
	adjoiningTop, adjoiningBottom float32
	overflowAxes                  [2]string
	legacyClipEmpty               bool
	autoOutline                   bool
	shadows                       []paint.Shadow
	foreground                    matrix.Color
	hasForeground                 bool
	backgroundColor               matrix.Color
	backgroundImage               *cssBackgroundImage
	backgroundMultiply            bool
	backgroundSliceScale          float32
	accent                        matrix.Color
	hasAccent, autoAccent         bool
	checkMaterial                 *rendering.Material
	components                    *cssTransformComponents
	originOffset                  matrix.Vec2
	shear                         matrix.Vec2
	scale                         matrix.Vec2
	origin                        matrix.Vec2
	translation                   matrix.Vec2
	effects                       [2]paintEffect
	borderImage                   *paint.BorderImage
	borderEffect                  paintEffect
	gradient                      *gradientBackground
	backgroundClip                string
	objectFit                     string
	clipEmpty, nativeHidden       bool
	obliqueClip                   *paintClip
	cssTransform                  bool
	pointerEvents                 int8
	opacity                       float32
	filter                        opacityFilter

	zIndex                            int
	hasZIndex                         bool
	listStyle                         string
	listItem, markerInside            bool
	markerEm                          float32
	marker                            paintEffect
	lineHeight, descent, lastBaseline float32
	lineLeading                       float32
	verticalAlign, textAlign          string
	staticDialogPosition              bool
}
type paintSlot struct {
	generation uint32
	state      *paintState
}

// livePaintStates counts the CSS paint states held by every manager. While
// it is zero no element has one, so hit tests skip looking for a paint owner.
var livePaintStates atomic.Int64

type paintStore struct {
	rotated atomic.Int32
	rasters paint.EffectCache
	mu      sync.Mutex
	slots   []paintSlot
	free    []uint32
}

func (s *paintStore) allocate() PaintHandle {
	s.mu.Lock()
	defer s.mu.Unlock()
	var i uint32
	if n := len(s.free); n > 0 {
		i = s.free[n-1]
		s.free = s.free[:n-1]
	} else {
		i = uint32(len(s.slots))
		s.slots = append(s.slots, paintSlot{generation: 1})
	}
	slot := &s.slots[i]
	slot.state = &paintState{scale: matrix.Vec2{1, 1}, origin: matrix.Vec2{.5, .5}, opacity: 1}
	livePaintStates.Add(1)
	return PaintHandle(uint64(slot.generation)<<32 | uint64(i+1))
}
func (s *paintStore) release(h PaintHandle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h == 0 {
		return
	}
	i := uint32(h) - 1
	if int(i) >= len(s.slots) {
		return
	}
	slot := &s.slots[i]
	if slot.generation != uint32(uint64(h)>>32) || slot.state == nil {
		return
	}
	if slot.state.shear != (matrix.Vec2{}) {
		s.rotated.Add(-1)
	}
	slot.state = nil
	slot.generation++
	s.free = append(s.free, i)
	livePaintStates.Add(-1)
}
func (s *paintStore) get(h PaintHandle) *paintState {
	if h == 0 {
		return nil
	}
	i := uint32(h) - 1
	s.mu.Lock()
	defer s.mu.Unlock()
	if int(i) >= len(s.slots) || s.slots[i].generation != uint32(uint64(h)>>32) {
		return nil
	}
	return s.slots[i].state
}
func (p *Panel) paintState(create bool) *paintState {
	if p.Base().IsType(ElementTypeLabel) || p.elmData == nil {
		return nil
	}
	pd := p.PanelData()
	if pd.paintPtr != nil || !create {
		return pd.paintPtr
	}
	man := p.man.Value()
	if man == nil {
		return nil
	}
	pd.paint = man.paint.allocate()
	pd.paintPtr = man.paint.get(pd.paint)
	p.flags |= uiBitsHasPaint
	// The panel and its subtree now paint through CSS paint.
	p.Base().paintStructureChanged()
	return pd.paintPtr
}
func (p *Panel) SetCSSOverflowAxis(axis int, value string) {
	if s := p.paintState(false); s != nil && axis >= 0 && axis < len(s.overflowAxes) {
		s.overflowAxes[axis] = value
	}
}

func (p *Panel) CSSOverflowAxis(axis int) string {
	if s := p.paintState(false); s != nil && axis >= 0 && axis < len(s.overflowAxes) && s.overflowAxes[axis] != "" {
		return s.overflowAxes[axis]
	}
	return "visible"
}

func (p *Panel) clipsPaintAxes() (bool, bool) {
	s := p.paintState(false)
	if s == nil || s.overflowAxes == ([2]string{}) {
		clip := p.Overflow() != OverflowVisible
		return clip, clip
	}
	x, y := s.overflowAxes[0], s.overflowAxes[1]
	scrolls := func(v string) bool { return v == "hidden" || v == "scroll" || v == "auto" }
	// Visible computes to auto when the other axis establishes a scroll container.
	return x == "clip" || scrolls(x) || scrolls(y), y == "clip" || scrolls(y) || scrolls(x)
}

func (p *Panel) EnableCSSPaint() {
	p.paintState(true)
	pd := p.PanelData()
	pd.cssPaint, pd.useBlending = true, true
	p.Base().paintChanged()
}

func (p *Panel) UsesCSSPaint() bool { return p.PanelData().cssPaint }

// Markup text and fills share painter order, including in documents using the
// legacy game theme and its original sizing and default widget backgrounds.
func (p *Panel) EnableMarkupOrder() {
	p.paintState(true)
	pd := p.PanelData()
	pd.useBlending = true
}

func (p *Panel) SetPaintClipEmpty(empty bool) {
	if s := p.paintState(true); s != nil {
		s.clipEmpty = empty
		p.Base().paintChanged()
	}
}
func (p *Panel) SetPointerEvents(mode int8) {
	if s := p.paintState(true); s != nil {
		s.pointerEvents = mode
	}
}
func (p *Panel) SetNativeAppearance(visible bool) {
	if s := p.paintState(true); s != nil {
		s.nativeHidden = !visible
		p.Base().paintChanged()
		if p.Base().IsType(ElementTypeSelect) {
			p.Base().ToSelect().SetNativeArrow(visible)
		}
	}
}

// Checkboxes and radios have an intrinsic atlas. Its tint is independent of
// the CSS fill used when the native appearance is suppressed.
func (p *Panel) SetCheckBackground(color matrix.Color) {
	p.SetCSSBackgroundColor(color)
}

// Store the CSS backdrop independently of a texture's white modulation.
// Either declaration can be applied first or change on hover.
func (p *Panel) SetCSSBackgroundColor(color matrix.Color) {
	if s := p.paintState(true); s != nil && s.backgroundColor != color {
		s.backgroundColor = color
		p.Base().paintChanged()
	}
}

func (p *Panel) SetCSSAutoOutline(auto bool) {
	if s := p.paintState(auto); s != nil {
		s.autoOutline = auto
		p.Base().paintChanged()
	}
}

func (p *Panel) CSSBackgroundColor() matrix.Color {
	if s := p.paintState(false); s != nil && (s.backgroundImage != nil || p.Base().IsType(ElementTypeCheckbox)) {
		return s.backgroundColor
	}
	if p.HasBackground() {
		return p.Color()
	}
	return matrix.Color{}
}
func (p *Panel) SetCSSOpacity(value float32) {
	if s := p.paintState(true); s != nil {
		s.opacity = value
		p.Base().paintChanged()
	}
}
func (p *Panel) CSSOpacity() float32 {
	if s := p.paintState(false); s != nil {
		return s.opacity
	}
	return 1
}

// The inherited filter follows the DOM parent's computed value, even when
// its box is reparented for modal painting or its style changes on hover.
type opacityFilter struct {
	factor    float32
	active    bool
	inherited *opacityFilter
}

func (s *paintState) compositingOpacity() (float32, bool) {
	f := &s.filter
	for f.inherited != nil {
		f = f.inherited
	}
	if f.active {
		return s.opacity * f.factor, true
	}
	return s.opacity, false
}

func (p *Panel) SetCSSFilterOpacity(factor float32, active bool) {
	if s := p.paintState(active); s != nil {
		_, wasActive := s.compositingOpacity()
		next := opacityFilter{factor: factor, active: active}
		if s.filter != next {
			// Descendants inherit the filter into their layer opacity.
			p.Base().paintStructureChanged()
		}
		s.filter = next
		if wasActive != active {
			p.Base().SetDirty(DirtyTypeLayout)
		}
	}
}

func (p *Panel) InheritCSSFilter(parent *Panel) {
	if s := p.paintState(true); s != nil {
		if inherited := parent.paintState(true); inherited != nil {
			_, wasActive := s.compositingOpacity()
			next := opacityFilter{inherited: &inherited.filter}
			if s.filter != next {
				p.Base().paintStructureChanged()
			}
			s.filter = next
			if _, active := s.compositingOpacity(); wasActive != active {
				p.Base().SetDirty(DirtyTypeLayout)
			}
		}
	}
}

func (p *Panel) BorderImage() paint.BorderImage {
	if s := p.paintState(false); s != nil && s.borderImage != nil {
		return *s.borderImage
	}
	return paint.DefaultBorderImage()
}
func (p *Panel) SetBorderImage(b paint.BorderImage) {
	s := p.paintState(true)
	if s == nil {
		return
	}
	if s.borderImage != nil && *s.borderImage == b {
		return
	}
	s.borderImage = &b
	s.borderEffect = paintEffect{}
	p.Base().SetDirty(DirtyTypeColorChange)
}

// cssPaintOwner returns the nearest of u and its ancestors that has a CSS
// paint state, or nil when none does.
func (u *UI) cssPaintOwner() *UI {
	if livePaintStates.Load() == 0 {
		return nil
	}
	// Hover workers can update an ancestor's flags at the same time.
	// Its panel data stays stable for the duration of the update.
	for target := u; target != nil; {
		if target.ToPanel().paintState(false) != nil {
			return target
		}
		if target.entity.Parent == nil {
			break
		}
		target = FirstOnEntity(target.entity.Parent)
	}
	return nil
}
func (p *Panel) SetBoxShadows(next []paint.Shadow) {
	s := p.paintState(true)
	if s == nil || slices.Equal(s.shadows, next) {
		return
	}
	s.shadows = append(s.shadows[:0], next...)
	s.effects = [2]paintEffect{}
	p.Base().SetDirty(DirtyTypeColorChange)
}
func (p *Panel) BoxShadows() []paint.Shadow {
	if s := p.paintState(false); s != nil {
		return slices.Clone(s.shadows)
	}
	return nil
}
func (p *Panel) SetForegroundColor(c matrix.Color) {
	s := p.paintState(true)
	if s != nil && (s.foreground != c || !s.hasForeground) {
		s.foreground = c
		s.hasForeground = true
		p.Base().paintSubtreeChanged() // Descendants inherit it.
	}
}
func (p *Panel) ForegroundColor() matrix.Color {
	for u := p.Base(); u != nil; {
		if !u.IsType(ElementTypeLabel) {
			if s := u.ToPanel().paintState(false); s != nil && s.hasForeground {
				return s.foreground
			}
		}
		if u.entity.Parent == nil {
			break
		}
		u = FirstOnEntity(u.entity.Parent)
	}
	return matrix.ColorBlack()
}

func (p *Panel) SetLegacyClipEmpty(v bool) {
	if s := p.paintState(true); s != nil {
		s.legacyClipEmpty = v
		p.Base().paintChanged()
	}
}
