package ui

import (
	"bytes"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"
	"weak"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Retained paint
//
// A full paint walk visits every element and writes every CSS primitive. It
// only runs when the paint structure may have changed: what the walk visits,
// in what order, or how many primitives an element emits. On other frames
// only the elements whose paint inputs changed are painted again, in place:
// each keeps the paint orders, view, root Z and slots it had in the last full
// walk (see elementPaint). An idle frame paints nothing.
//
// Two kinds of marks drive this:
//
//   - paintChanged queues one element for a repaint, after a move, a new
//     size, color, texture, scissor, CSS transform or new glyphs, or after
//     it was shown or hidden. Layout marks every element it renders, and
//     SetDirty marks the element it is called on, so most changes arrive
//     this way.
//   - paintStructureChanged asks for a full walk, after an element was
//     added, removed or reordered, or the modal layer or window changed.
//
// A repaint checks that the element still fits its record: it uses as many
// slots, and nothing that decides its place in paint order changed (see
// paintStacking). Otherwise the frame falls back to a full walk. Every slot
// takes one paint order, even a glyph culled by its clip that has no
// primitive, so a glyph scrolling into view can be painted in place.
// Primitives are marked changed for the renderer only when the bytes it
// copies or their placement differ, so even a full walk that changes nothing
// uploads nothing.

// elementPaint is what the last full walk painted for one element, so a
// repaint can rewrite the same primitives at the same place in paint order.
type elementPaint struct {
	// slots holds the element's primitives by paint slot, nil or culled
	// where it paints nothing, such as a glyph outside its clip.
	slots []*nativePrimitive
	view  *rendering.RenderView
	rootZ float32
	// order is the paint order before the element's first slot. Slot i
	// paints at order+i+1.
	order uint64
	// count is how many slots the element used.
	count int
	// frame is the full walk that last painted the element.
	frame    uint64
	stacking paintStacking
	// hidden is set while the element is inactive and its primitives are
	// deactivated in place (see hide).
	hidden bool
}

func (rec *elementPaint) destroy() {
	for _, p := range rec.slots {
		if p != nil {
			p.instance.Destroy()
		}
	}
}

// hide stops the renderer drawing the element's primitives while it is
// inactive, keeping their slots and paint orders for when it is shown again.
func (rec *elementPaint) hide() {
	if rec.hidden {
		return
	}
	rec.hidden = true
	for _, p := range rec.slots {
		if p != nil {
			p.instance.Base().Deactivate()
			p.instance.Base().MarkDataChanged()
		}
	}
}

func (rec *elementPaint) show() {
	if !rec.hidden {
		return
	}
	rec.hidden = false
	for _, p := range rec.slots {
		if p != nil && !p.culled {
			p.instance.Base().Activate()
			p.instance.Base().MarkDataChanged()
		}
	}
}

// dropUnpainted destroys the primitives that the full walk frame did not
// paint, so the slots left hold exactly what the element painted.
func (rec *elementPaint) dropUnpainted(frame uint64) {
	for i, p := range rec.slots {
		if p != nil && p.frame != frame {
			p.instance.Destroy()
			rec.slots[i] = nil
		}
	}
	end := min(len(rec.slots), rec.count)
	clear(rec.slots[end:])
	rec.slots = rec.slots[:end]
}

// paintedRoot is a root that the last full walk painted, with the root Z it
// painted at.
type paintedRoot struct {
	ui *UI
	z  float32
}

// paintStacking is what decides where an element's primitives go in paint
// order and whether they paint into a layer of their own. A repaint keeps
// the element's place, so it must find these unchanged.
type paintStacking struct {
	parent *UI
	// children is a hash of the element's children in order, so a repaint
	// notices children added, removed or reordered behind the panel's back.
	children                     uint64
	sortKey, opacity, ownOpacity float32
	zIndex                       int
	positioning                  Positioning
	hasState, hasZIndex          bool
	filtered, transform          bool
	clipEmpty, stackingParent    bool
	selectable, decorated        bool
}

func (u *UI) paintStacking() paintStacking {
	k := paintStacking{parent: u.parentUI()}
	if u.IsType(ElementTypeLabel) {
		d := u.ToLabel().LabelData()
		k.sortKey, k.selectable, k.decorated = d.sortKey, d.selectable, d.decoration != nil
		return k
	}
	p := u.ToPanel()
	k.sortKey, k.positioning = p.SortKey(), u.layout.Positioning()
	k.children = childrenHash(u)
	if s := p.paintState(false); s != nil {
		k.hasState = true
		k.opacity, k.filtered = s.compositingOpacity()
		k.ownOpacity, k.zIndex, k.hasZIndex = s.opacity, s.zIndex, s.hasZIndex
		k.transform, k.clipEmpty = s.hasTransform(), s.clipEmpty || s.legacyClipEmpty
	}
	// A z-index stacks the children of flex and grid containers.
	if k.parent != nil && !k.parent.IsType(ElementTypeLabel) {
		k.stackingParent = k.parent.ToPanel().IsFlex() || k.parent.ToPanel().IsGrid()
	}
	return k
}

// childrenHash returns an FNV-1a hash of the addresses of u's children in
// order. It only has to tell one child list of u from the next.
func childrenHash(u *UI) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range u.entity.Children {
		h = (h ^ uint64(uintptr(unsafe.Pointer(c)))) * 1099511628211
	}
	return h
}

// paintMarks collects the paint changes since the last paint. Layout runs
// on several workers at once, so the repaint list is locked.
type paintMarks struct {
	structure atomic.Bool
	mu        sync.Mutex
	// dirty lists the marked elements. One list is reused frame after
	// frame, so it stops growing once it fits the largest change.
	dirty []*UI
}

func (m *paintMarks) add(u *UI) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u.flags&uiBitsPaintDirty == 0 {
		u.flags |= uiBitsPaintDirty
		m.dirty = append(m.dirty, u)
	}
}

// take returns the elements queued for a repaint and clears their marks, so
// changes from now on queue them again. They stay listed, with new marks
// after them, until done(len(taken)) drops them.
func (m *paintMarks) take() []*UI {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.dirty {
		u.flags &^= uiBitsPaintDirty
	}
	return m.dirty[:len(m.dirty):len(m.dirty)]
}

// done drops the first n listed elements, which a repaint took.
func (m *paintMarks) done(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	left := copy(m.dirty, m.dirty[n:])
	clear(m.dirty[left:])
	m.dirty = m.dirty[:left]
}

// discard drops every mark, when there is nothing to paint.
func (m *paintMarks) discard() { m.done(len(m.take())) }

// Rooted previews can move between managers. Record the manager that
// painted the element, even if it detached before the frame was captured.
func (u *UI) paintManager() *weak.Pointer[Manager] {
	if label, ok := u.elmData.(*labelData); ok {
		return &label.paintManager
	}
	return &u.elmData.innerPanelData().paintManager
}

// A host updater can change visibility after the UI paint pass and before
// the renderer captures the frame. Keep the last paint in step with the
// entity until the next paint updates its contents and order.
func (u *UI) syncPaintVisibility() {
	if !u.IsValid() {
		return
	}
	man := u.paintManager().Value()
	if man == nil {
		return
	}
	rec := man.native.records[u]
	if rec == nil {
		// Suspend and full walks retire hidden elements. A native element
		// can use its own drawings until paint replaces them again.
		if u.IsActive() && u.cssPaintOwner() == nil {
			u.restoreNativePaint()
		}
		return
	}
	l := man.native.layers[u]
	if u.IsActive() {
		rec.show()
		if l != nil && l.composite != nil {
			l.composite.uncull()
		}
	} else {
		rec.hide()
		if l != nil && l.composite != nil {
			l.composite.cull()
		}
	}
}

// paintChanged queues ui for a repaint by its manager's next paint, after a
// change to what it paints: it moved or resized, has a new color, texture,
// scissor or glyphs, or was shown or hidden.
func (ui *UI) paintChanged() {
	if ui.flags&uiBitsPaintDirty == 0 {
		if man := ui.man.Value(); man != nil {
			man.native.marks.add(ui)
		}
	}
}

// paintSubtreeChanged queues ui and its descendants for a repaint, after a
// change to a paint value they inherit, such as the foreground color.
func (ui *UI) paintSubtreeChanged() {
	ui.paintChanged()
	for _, child := range ui.entity.Children {
		if c := FirstOnEntity(child); c != nil {
			c.paintSubtreeChanged()
		}
	}
}

// paintStructureChanged makes the next paint of ui's manager a full walk,
// after a change to which elements paint or in what order.
func (ui *UI) paintStructureChanged() {
	if man := ui.man.Value(); man != nil {
		man.native.marks.structure.Store(true)
	}
}

// paintsWithoutRecord reports whether u, which the last full walk did not
// paint, may have to be painted now: it is shown, and it is under CSS paint
// or would paint on its own. A full walk decides.
func (u *UI) paintsWithoutRecord() bool {
	if !u.canPaint() {
		return false
	}
	if u.cssPaintOwner() != nil {
		return true
	}
	if u.IsType(ElementTypeLabel) {
		d := u.ToLabel().LabelData()
		return d.selectable || d.decoration != nil || d.sortKey != 0
	}
	return u.ToPanel().SortKey() != 0
}

// walkNeeded reports whether this frame needs a full walk: the paint
// structure may have changed, or something the last walk depended on outside
// the marked elements did.
func (man *Manager) walkNeeded() bool {
	n := &man.native
	// A painter with elements of other managers gets no marks for them.
	if n.records == nil || n.marks.structure.Load() || n.foreign {
		return true
	}
	if w := man.Host.Window; w.GameWidth() != n.width || w.GameHeight() != n.height {
		return true
	}
	for _, r := range n.roots {
		if !r.ui.canPaint() || man.rootPaintZ(r.ui) != r.z {
			return true
		}
	}
	// The renderer realizes a layer's texture, and resizes it, later.
	for _, l := range n.layers {
		if tex, _ := l.target.Texture(rendering.RenderTargetOutputColor); tex != l.texture {
			return true
		}
	}
	return false
}

// rootPaintZ returns the root Z that root's tree paints at.
func (man *Manager) rootPaintZ(root *UI) float32 {
	if root == man.modal || root == man.backdrop {
		return math.MaxFloat32
	}
	return float32(root.entity.Transform.WorldPosition().Z())
}

// repaint paints each element of dirty again in place. It reports false,
// leaving the rest, as soon as one no longer fits what the last full walk
// recorded for it: the frame then needs a full walk.
func (man *Manager) repaint(dirty []*UI) bool {
	n := &man.native
	for _, u := range dirty {
		rec := n.records[u]
		switch {
		case rec == nil:
			if u.paintsWithoutRecord() {
				return false
			}
		case u.hiddenFromPaint():
			// A layer would still composite its subtree.
			if n.layers[u] != nil {
				return false
			}
			rec.hide()
		case !man.repaintBox(u, rec):
			return false
		}
	}
	return true
}

// hiddenFromPaint reports whether u is a live element that is inactive.
func (u *UI) hiddenFromPaint() bool {
	return u.IsValid() && !u.entity.IsDestroyed() && !u.IsActive()
}

func (man *Manager) repaintBox(u *UI, rec *elementPaint) bool {
	if !u.canPaint() || u.paintStacking() != rec.stacking {
		return false
	}
	n := &man.native
	n.view, n.rootZ, n.order = rec.view, rec.rootZ, rec.order
	n.box, n.repainting = rec, true
	u.paintBox(man)
	n.repainting = false
	return !n.grew && n.slot == rec.count
}

// beginBox starts the full walk's record of what u paints.
func (n *nativePaint) beginBox(u *UI) *elementPaint {
	*u.paintManager() = n.self
	rec := n.records[u]
	if rec == nil {
		rec = &elementPaint{}
		n.records[u] = rec
	}
	if u.man != n.self {
		n.foreign = true
	}
	rec.frame, rec.view, rec.rootZ, rec.order = n.frame, n.view, n.rootZ, n.order
	rec.stacking = u.paintStacking()
	n.box = rec
	return rec
}

// nextSlot moves to the next slot of the element being painted and its
// paint order, and returns where the slot's primitive is kept. A repaint
// gets nil past the slots the last full walk used: the element now paints
// more.
func (n *nativePaint) nextSlot() **nativePrimitive {
	slot := n.slot
	n.slot++
	n.order++
	rec := n.box
	if n.repainting && slot >= rec.count {
		n.grew = true
		return nil
	}
	for len(rec.slots) <= slot {
		rec.slots = append(rec.slots, nil)
	}
	return &rec.slots[slot]
}

// skipSlot keeps a slot, and its paint order, for a primitive that paints
// nothing this time, such as a glyph outside its clip. A primitive already
// in the slot is culled, not destroyed; the next full walk drops it.
func (n *nativePaint) skipSlot() {
	if at := n.nextSlot(); at != nil && *at != nil {
		(*at).cull()
	}
}

// sweepPaint destroys, after a full walk, the primitives and layers that it
// did not paint.
func (man *Manager) sweepPaint() {
	n := &man.native
	for u, rec := range n.records {
		if rec.frame != n.frame {
			rec.destroy()
			delete(n.records, u)
		} else {
			rec.dropUnpainted(n.frame)
		}
	}
	for u, l := range n.layers {
		if l.frame != n.frame {
			man.releaseLayer(l)
			delete(n.layers, u)
		} else if l.composite != nil && l.composite.frame != n.frame {
			l.composite.instance.Destroy()
			l.composite = nil
		}
	}
}

// Compare all CPU-side instance fields from the model through the last
// shader attribute. F64 builds pack these to a smaller GPU stride later.
func panelBytes(d *ShaderData) []byte {
	const size = unsafe.Sizeof(matrix.Mat4{}) + unsafe.Offsetof(d.BgAtlas) - unsafe.Offsetof(d.UVs)
	return unsafe.Slice((*byte)(d.DataPointer()), size)
}

func glyphBytes(d *rendering.TextShaderData) []byte {
	const size = unsafe.Sizeof(matrix.Mat4{}) + unsafe.Offsetof(d.PxRange) + unsafe.Sizeof(d.PxRange) - unsafe.Offsetof(d.UVs)
	return unsafe.Slice((*byte)(d.DataPointer()), size)
}

// writePanel stores data, model and the current placement in inst, which
// draws mesh, and marks inst changed when the renderer would see a
// difference. model and the scissor are in world space; inst gets them in
// the content space of the element's scroll node. A custom shader cannot
// read the node, so its primitive stays in world space, clipped by the node
// too.
func (man *Manager) writePanel(u *UI, inst *orderedPanel, mesh *rendering.Mesh, data *ShaderData, model matrix.Mat4, customShader bool) {
	next := *data
	next.ShaderDataBase = inst.ShaderDataBase
	if space := &man.native.space; customShader && space.node != nil {
		next.Scissor = intersectClips(next.Scissor, space.node.placed.Clip)
		man.noteCustomPrimitive(u)
	} else {
		toContentSpace(&model, &next.Scissor, space.offset)
	}
	next.SetModel(model)
	changed := !bytes.Equal(panelBytes(&next), panelBytes(&inst.ShaderData))
	inst.ShaderData = next
	at, extra := u.placement(man, customShader)
	if !customShader {
		// A custom vertex shader can draw anywhere: its bounds stay unknown.
		at.Bounds = paintBounds(&model, mesh, next.Scissor, float32(max(0, next.OutlineSize.X()+next.OutlineSize.Y())))
	}
	place(&inst.placement, at, extra, changed, inst.Base())
}

// writeGlyph is writePanel for a glyph of a label.
func (man *Manager) writeGlyph(u *UI, inst *orderedGlyph, mesh *rendering.Mesh, sd *rendering.TextShaderData, transparentBG bool, model matrix.Mat4, clip matrix.Vec4) {
	next := *sd
	next.ShaderDataBase = inst.ShaderDataBase
	if transparentBG {
		next.BgColor = matrix.ColorTransparent()
	}
	toContentSpace(&model, &clip, man.native.space.offset)
	next.SetModel(model)
	next.Scissor = clip
	changed := !bytes.Equal(glyphBytes(&next), glyphBytes(&inst.TextShaderData))
	inst.TextShaderData = next
	at, extra := u.placement(man, false)
	at.Bounds = paintBounds(&model, mesh, clip, 0)
	place(&inst.placement, at, extra, changed, inst.Base())
}

// place stores next, with the extra clip axes, in dst and marks base
// changed when the data or the placement changed. The renderer keeps the
// extra axes, so an unchanged list keeps its slice and a new one gets its
// own.
func place(dst *rendering.UIPaintPlacement, next rendering.UIPaintPlacement, extra []matrix.Vec4, changed bool, base *rendering.ShaderDataBase) {
	switch {
	case slices.Equal(dst.ExtraAxes, extra):
		next.ExtraAxes = dst.ExtraAxes
	case len(extra) == 0:
		next.ExtraAxes = nil
	default:
		next.ExtraAxes = slices.Clone(extra)
	}
	if changed || !placementEqual(dst, &next) {
		*dst = next
		base.MarkDataChanged()
	}
}

func placementEqual(a, b *rendering.UIPaintPlacement) bool {
	return a.View == b.View && a.RootZ == b.RootZ && a.Manager == b.Manager &&
		a.Order == b.Order && a.Node == b.Node && a.Axes == b.Axes && slices.Equal(a.ExtraAxes, b.ExtraAxes) &&
		a.Bounds == b.Bounds
}
