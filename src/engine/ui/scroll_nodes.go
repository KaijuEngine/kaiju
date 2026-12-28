/******************************************************************************/
/* scroll_nodes.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Scroll nodes
//
// A CSS-painted scroll container is a scroll node: the renderer moves and
// clips its content (see rendering.UINodeTable), so a scroll changes one
// node, and the nodes nested in it, instead of every element it moves.
//
//   - What a node scrolls is painted in the node's content space: where it
//     would be if the node and the nodes around it were not scrolled. Paint
//     still works in world space and moves each primitive by the node's
//     offset as it writes it (see Manager.writePanel), so the offset is the
//     only thing about a primitive that depends on the scroll.
//   - A primitive's scissor holds only the clips between it and its node.
//     The node's clip holds the node's own clip and those around it, in
//     world space, and the renderer cuts the scissor to it. Glyphs are
//     culled against the scissor alone, so culling does not depend on the
//     scroll either.
//   - Transforms still move on a scroll, so world positions stay right for
//     the code that reads them. What a scroll does not touch is everything
//     derived from them: scissors, paint, glyphs and hit index entries (see
//     Panel.scrollsInPlace).
//   - A node's transform defers its children's moves (see
//     matrix.Transform.DeferChildMoves): a scroll marks the moved children
//     alone, and the transforms below them recompute their world matrices
//     when read. Nothing below a node reads Transform.IsDirty, which
//     deferring changes: the UI paint draws all of it.
//   - Such a scroll is applied without looking below the node's children
//     (see Panel.scrollsAlone): it moves the children and places the scroll
//     bars, and leaves any other change below the node to the layout start
//     queued for it. Layout records which nodes hold content that a scroll
//     must still walk (see panelBitsScrollWalks), so a scroll does not
//     search for it.
//
// A node's offset is the sum of the scroll of the node and the nodes around
// it (see Panel.contentOffset). Its clip and offset are written to the
// renderer's table before each paint that may have moved them (see
// Manager.syncScrollNodes).

// noPaintClip is a clip that clips nothing.
var noPaintClip = matrix.Vec4{-matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax, matrix.FloatMax}

// scrollNode is a scroll container whose content the renderer moves.
type scrollNode struct {
	panel *Panel
	id    uint32 // in the renderer's rendering.UINodeTable
	// placed is what the table last got for the node.
	placed rendering.UINode
	// custom is set when a primitive inside the node has a custom shader,
	// which cannot read the node's offset (see Manager.writePanel). Such a
	// node repaints its content when it scrolls. A full walk clears it.
	custom bool
}

// paintSpace is where the element being painted is placed: the node whose
// content space its primitives are in, nil for world space, that node's
// offset, and the clip of the element's ancestors below the node, in world
// space.
type paintSpace struct {
	node   *scrollNode
	offset matrix.Vec2
	clip   matrix.Vec4
}

// isScrollNode reports whether p is a scroll node: a CSS-painted panel
// that can scroll and that a scroll moves without layout (see
// Panel.invalidateScroll and Panel.scrollChildren).
func (p *Panel) isScrollNode() bool {
	base := p.Base()
	if !base.IsType(ElementTypePanel) || p.PanelData().scrollDirection == PanelScrollDirectionNone {
		return false
	}
	return (p.usesHTMLFlow() || p.usesNativeFlow()) && base.cssPaintOwner() != nil
}

// scrollsChild reports whether p's scroll moves child, one of its children.
// Scroll bars and fixed children stay pinned. Native flow panels can opt
// in to scrolling absolute children alongside their rows.
func (p *Panel) scrollsChild(child *UI) bool {
	if child == nil || p.isScrollBar(child) {
		return false
	}
	switch child.layout.Positioning() {
	case PositioningFixed:
		return false
	case PositioningAbsolute:
		if p.PanelData().laidOutAbsoluteChildren {
			return true
		}
		if child.IsType(ElementTypeLabel) {
			return false
		}
		if s := child.ToPanel().paintState(false); s == nil || !s.staticDialogPosition {
			return false
		}
	}
	return !p.usesNativeFlow() || legacyFlowChild(&child.entity) != nil
}

// isScrollBar reports whether child is one of p's scroll bars.
func (p *Panel) isScrollBar(child *UI) bool {
	pd := p.PanelData()
	return child.ToPanel() == pd.scrollBarX || child.ToPanel() == pd.scrollBarY
}

// scrollOffset is how far p's scroll, as last laid out, moved its content
// in world space (see Panel.scrollChildren).
func (p *Panel) scrollOffset() matrix.Vec2 {
	s := p.PanelData().layoutScroll
	return matrix.Vec2{-s.X(), -s.Y()}
}

// scrollDelta returns how far, in layout space, the scrolled children move
// to show pd.scroll instead of the scroll they were last placed at.
func (pd *panelData) scrollDelta() matrix.Vec2 {
	delta := pd.scroll.Subtract(pd.layoutScroll)
	delta[0] = -delta[0]
	return delta
}

// nodeAbove returns the scroll node whose content child, an entity below
// from, is in, walking up from from: the first scroll node that scrolls the
// element below it on the way. It returns nil when there is none.
// below is from's child on the path to the element.
func nodeAbove(from, below *engine.Entity) *Panel {
	for e := from; e != nil; below, e = e, e.Parent {
		if p := FirstPanelOnEntity(e); p != nil && p.isScrollNode() && p.scrollsChild(FirstOnEntity(below)) {
			return p
		}
	}
	return nil
}

// contentOffset returns the offset of p's content space: how far p and the
// scroll nodes around it moved what p scrolls.
func (p *Panel) contentOffset() matrix.Vec2 {
	offset := p.scrollOffset()
	for n := nodeAbove(p.entity.Parent, &p.entity); n != nil; n = nodeAbove(n.entity.Parent, &n.entity) {
		offset.AddAssign(n.scrollOffset())
	}
	return offset
}

// scrollContentOffset returns the offset of the content space that u is
// painted in, zero for world space.
func (u *UI) scrollContentOffset() matrix.Vec2 {
	if n := nodeAbove(u.entity.Parent, &u.entity); n != nil {
		return n.contentOffset()
	}
	return matrix.Vec2{}
}

// nodeClip returns the world clip of p's content: p's own clip and those of
// its ancestors.
func (p *Panel) nodeClip() matrix.Vec4 {
	clip := noPaintClip
	for e := &p.entity; e != nil; e = e.Parent {
		if q := FirstPanelOnEntity(e); q != nil {
			clip = clipToPaintBox(clip, q)
		}
	}
	return clip
}

// clipToPaintBox returns clip cut to the axes that p clips its descendants
// on. A rotated box clips with axes in the shader as well (see
// UI.obliqueAncestorClip); here it only cuts to its bounds when it clips on
// both axes.
func clipToPaintBox(clip matrix.Vec4, p *Panel) matrix.Vec4 {
	clipX, clipY := p.clipsPaintAxes()
	if !clipX && !clipY {
		return clip
	}
	model := p.Base().childClipModel()
	if model[0] == 0 && model[5] == 0 {
		clipX, clipY = clipY, clipX
		model[0], model[5] = model[4], model[1]
	} else if model[1] != 0 || model[4] != 0 {
		if clipX && clipY {
			x := (matrix.Abs(model[0]) + matrix.Abs(model[4])) / 2
			y := (matrix.Abs(model[1]) + matrix.Abs(model[5])) / 2
			clip[0], clip[1], clip[2], clip[3] = max(clip[0], model[12]-x), max(clip[1], model[13]-y), min(clip[2], model[12]+x), min(clip[3], model[13]+y)
		}
		return clip
	}
	halfX := matrix.Abs(model[0]) / 2
	halfY := matrix.Abs(model[5]) / 2
	if clipX {
		clip[0] = max(clip[0], model[12]-halfX)
		clip[2] = min(clip[2], model[12]+halfX)
	}
	if clipY {
		clip[1] = max(clip[1], model[13]-halfY)
		clip[3] = min(clip[3], model[13]+halfY)
	}
	return clip
}

// paintSpace returns the space that u's primitives are painted in, and
// registers its node with the renderer the first time it is painted.
func (man *Manager) paintSpace(u *UI) paintSpace {
	clip := noPaintClip
	below := &u.entity
	for e := u.entity.Parent; e != nil; below, e = e, e.Parent {
		p := FirstPanelOnEntity(e)
		if p == nil {
			continue
		}
		if p.isScrollNode() && p.scrollsChild(FirstOnEntity(below)) {
			if node := man.scrollNode(p); node != nil {
				return paintSpace{node: node, offset: node.placed.Offset, clip: clip}
			}
		}
		clip = clipToPaintBox(clip, p)
	}
	return paintSpace{clip: clip}
}

// worldSpace is the space of primitives that no node moves.
func worldSpace() paintSpace { return paintSpace{clip: noPaintClip} }

// toContentSpace moves a world model and scissor into a content space with
// the given offset. The renderer adds the offset back to the model's
// translation, which restores it exactly for the whole-pixel offsets of
// scrolled content.
func toContentSpace(model *matrix.Mat4, scissor *matrix.Vec4, offset matrix.Vec2) {
	if offset == (matrix.Vec2{}) {
		return
	}
	model[12] -= offset.X()
	model[13] -= offset.Y()
	scissor[0] -= offset.X()
	scissor[1] -= offset.Y()
	scissor[2] -= offset.X()
	scissor[3] -= offset.Y()
}

// paintBounds returns what a primitive drawing mesh with model, scissor and
// an outline grown by outset can draw on, in the space they are in (see
// rendering.UIPaintPlacement.Bounds). The renderer skips the runs that
// their node clips away, and draws primitives whose bounds are apart in
// either order, so the bounds must hold every pixel the primitive can
// touch: the box of the mesh moved by model, grown by the outline that the
// CSS panel's vertex shader adds, cut to the scissor and grown by
// paintBoundsMargin. Fragments, and so borders, shadows, anti-aliased
// edges and a glyph's distance field spread, stay inside the mesh. A
// projective model, or one that gives NaN, has unknown bounds.
func paintBounds(model *matrix.Mat4, mesh *rendering.Mesh, scissor matrix.Vec4, outset float32) matrix.Vec4 {
	if model[3] != 0 || model[7] != 0 || model[15] != 1 {
		return matrix.Vec4{}
	}
	local := mesh.Bounds()
	c, e := local.Center, local.Extent
	x := model[0]*c.X() + model[4]*c.Y() + model[8]*c.Z() + model[12]
	y := model[1]*c.X() + model[5]*c.Y() + model[9]*c.Z() + model[13]
	hx := matrix.Abs(model[0])*e.X() + matrix.Abs(model[4])*e.Y() + matrix.Abs(model[8])*e.Z() + matrix.Float(outset)
	hy := matrix.Abs(model[1])*e.X() + matrix.Abs(model[5])*e.Y() + matrix.Abs(model[9])*e.Z() + matrix.Float(outset)
	b := intersectClips(matrix.Vec4{x - hx, y - hy, x + hx, y + hy}, scissor)
	b[0] -= matrix.Float(paintBoundsMargin(float32(b[0])))
	b[1] -= matrix.Float(paintBoundsMargin(float32(b[1])))
	b[2] += matrix.Float(paintBoundsMargin(float32(b[2])))
	b[3] += matrix.Float(paintBoundsMargin(float32(b[3])))
	for _, v := range b {
		if !(matrix.Abs(v) <= matrix.FloatMax) { // NaN or infinite
			return matrix.Vec4{}
		}
	}
	return b
}

// paintBoundsMargin is how far a bounds edge at v is moved out so that
// what the GPU draws stays inside it: an absolute quarter pixel for the
// rasterizer's sub-pixel snapping, and a part of v for the float rounding
// of large content-space positions, such as the rows far down a long list.
func paintBoundsMargin(v float32) float32 {
	return 0.25 + matrix.Abs(v)*(1.0/(1<<18))
}

// intersectClips returns the overlap of two clips.
func intersectClips(a, b matrix.Vec4) matrix.Vec4 {
	return matrix.Vec4{max(a[0], b[0]), max(a[1], b[1]), min(a[2], b[2]), min(a[3], b[3])}
}

// scrollNode returns p's node, registering it with the renderer first when
// p has none.
func (man *Manager) scrollNode(p *Panel) *scrollNode {
	pd := p.PanelData()
	if pd.scrollNode != nil {
		return pd.scrollNode
	}
	n := &man.native
	node := &scrollNode{panel: p, id: man.Host.Drawings.UINodes().Allocate()}
	pd.scrollNode = node
	n.nodes = append(n.nodes, node)
	p.entity.Transform.DeferChildMoves(true)
	man.placeScrollNode(node)
	if n.repainting {
		// What the node scrolls was painted in another space, and a full
		// walk paints all of it in the node's.
		n.marks.structure.Store(true)
	}
	return node
}

// placeScrollNode writes node's offset and clip to the renderer's table
// when they changed.
func (man *Manager) placeScrollNode(node *scrollNode) {
	placed := rendering.UINode{Offset: node.panel.contentOffset(), Clip: node.panel.nodeClip()}
	if placed != node.placed {
		node.placed = placed
		man.Host.Drawings.UINodes().Set(node.id, placed)
	}
}

// syncScrollNodes brings every node's offset and clip up to date before a
// paint, and releases the nodes of panels that are gone or no longer
// scroll nodes. Releasing one asks for a full walk, which paints its
// content in its new space.
func (man *Manager) syncScrollNodes() {
	n := &man.native
	kept := n.nodes[:0]
	for _, node := range n.nodes {
		p := node.panel
		if !p.Base().IsValid() || p.entity.IsDestroyed() || p.elmData == nil ||
			p.PanelData().scrollNode != node || !p.isScrollNode() {
			man.releaseScrollNode(node)
			n.marks.structure.Store(true)
			continue
		}
		man.placeScrollNode(node)
		kept = append(kept, node)
	}
	clear(n.nodes[len(kept):])
	n.nodes = kept
}

// releaseScrollNodes gives every node back to the renderer, when the
// manager's paint is cleared.
func (man *Manager) releaseScrollNodes() {
	n := &man.native
	for _, node := range n.nodes {
		man.releaseScrollNode(node)
	}
	clear(n.nodes)
	n.nodes = n.nodes[:0]
}

// releaseScrollNode gives node back to the renderer, and, unless its panel
// has another node or is gone, stops its panel's transform deferring its
// children's moves.
func (man *Manager) releaseScrollNode(node *scrollNode) {
	man.Host.Drawings.UINodes().Release(node.id)
	p := node.panel
	if p.elmData != nil {
		switch p.PanelData().scrollNode {
		case node:
			p.PanelData().scrollNode = nil
		case nil:
		default:
			return
		}
	}
	if !p.entity.IsDestroyed() {
		p.entity.Transform.DeferChildMoves(false)
	}
}

// collectUpdates lists the elements of s.tree to update after a pass that
// scrolled content in place: all of them except that content, unless an
// element of it also changed (see collectMoves). Nothing an update or the
// hit index reads from the rest moved: its scissors, paint and hit index
// entries are in its node's content space. It must run before the changed
// elements are rendered, which clears their uiBitsPaintTarget.
func (s *cleanScratch) collectUpdates() {
	if len(s.inPlace) == 0 {
		return
	}
	updates := s.updates[:0]
	var content *engine.Entity // the root of the scrolled subtree being skipped
	for _, t := range s.tree {
		if content != nil && !t.entity.HasParent(content) {
			content = nil
		}
		if content == nil && t.IsActive() {
			if p := t.parentUI(); p != nil && slices.Contains(s.inPlace, p.ToPanel()) && p.ToPanel().scrollsChild(t) {
				content = &t.entity
			}
		}
		if content == nil || t.flags&uiBitsPaintTarget != 0 {
			updates = append(updates, t)
		}
	}
	s.updates = updates
}

// updatedElements returns the elements of s.tree to queue for an update
// after the pass (see collectUpdates).
func (s *cleanScratch) updatedElements() []*UI {
	if len(s.inPlace) == 0 {
		return s.tree
	}
	return s.updates
}

// noteCustomPrimitive records that the element being painted has a
// primitive with a custom shader, in world space, inside its node and the
// nodes around it (see scrollNode.custom).
func (man *Manager) noteCustomPrimitive(u *UI) {
	if man.native.space.node == nil {
		return
	}
	for e := u.entity.Parent; e != nil; e = e.Parent {
		if p := FirstPanelOnEntity(e); p != nil && p.Base().IsType(ElementTypePanel) && p.PanelData().scrollNode != nil {
			p.PanelData().scrollNode.custom = true
		}
	}
}

// scrollsInPlace reports whether p's content can scroll by delta without
// being refreshed: the renderer moves it by p's node, and it would paint
// the same in its content space. That needs p's node to be registered and
// free of custom shaders, a move by whole pixels, which keeps text snapped
// to the same pixel grid, and no rotated boxes or CSS transforms that the
// move would change (oblique clip axes are in world space, and a CSS
// transform at or above p would move the content by more or less than
// delta).
func (p *Panel) scrollsInPlace(delta matrix.Vec2) bool {
	node := p.PanelData().scrollNode
	if node == nil || node.custom || !p.isScrollNode() {
		return false
	}
	if matrix.Round(delta.X()) != delta.X() || matrix.Round(delta.Y()) != delta.Y() {
		return false
	}
	man := p.man.Value()
	if man == nil || man.paint.rotated.Load() != 0 {
		return false
	}
	for u := p.Base(); u != nil; u = u.parentUI() {
		if _, ok := u.paintTransformStep(); ok {
			return false
		}
	}
	return true
}

// scrollsAlone reports whether a pass can apply p's change, which
// planLayout found to be only a move or a scroll (see UI.onlyMoved), by
// moving p's children alone: the change is a scroll, the renderer moves
// what it scrolls (see scrollsInPlace), and nothing below p's children
// needs the scroll to walk them (see panelBitsScrollWalks). Any other
// change below p is in its manager's change queue, or below an element in
// it, so it has a layout start of its own and the pass need not look for
// it.
func (p *Panel) scrollsAlone() bool {
	base := p.Base()
	if base.flags&(uiBitsScrollPending|uiBitsMoved) != uiBitsScrollPending || !base.IsType(ElementTypePanel) {
		return false
	}
	pd := p.PanelData()
	if pd.flags.scrollWalks() {
		return false
	}
	pd.resolveScroll()
	return p.scrollsInPlace(pd.scrollDelta())
}

// scrollInPlace applies p's scroll once scrollsAlone reports true: it moves
// p's children and places its scroll bars (see scrollChildren), renders the
// scroll bars, and queues p and its scroll bars for an update. What p
// scrolls is not walked: the renderer moves it by p's node, and its
// scissors, paint and hit index entries are in the node's content space.
// p is not marked as the top of a subtree laid out this frame, so the
// changes queued below it are handled by their own layout starts.
func (p *Panel) scrollInPlace(by *Manager) {
	scratch := cleanScratches.get()
	defer scratch.release()
	pd := p.PanelData()
	tree := append(scratch.tree, p.Base())
	for _, bar := range [...]*Panel{pd.scrollBarX, pd.scrollBarY} {
		if bar != nil && bar.entity.Parent == &p.entity {
			tree = appendUITree(append(tree, bar.Base()), &bar.entity)
		}
	}
	scratch.tree = tree
	beginClean(tree)
	p.scrollChildren()
	markLayoutChanged(tree)
	renderPaintTargets(tree)
	endClean(tree)
	queueElementUpdates(tree, by)
}

// noteScrollWalks records, on the panels in and above tree, whether their
// content holds an element that a scroll of theirs must walk (see
// panelBitsScrollWalks). tree is a subtree that was just laid out, in
// pre-order and with every element below its top, so each of its panels is
// cleared before the elements below it mark it. The panels above its top
// are only marked, since the rest of their content was not looked at.
func noteScrollWalks(tree []*UI) {
	for _, t := range tree {
		if t.IsValid() && !t.IsType(ElementTypeLabel) {
			t.ToPanel().PanelData().flags.resetScrollWalks()
		}
		t.markScrollWalks()
	}
}

// markScrollWalks marks the panels above ui whose scroll must walk their
// content because of ui (see panelBitsScrollWalks):
//
//   - A scroll that carries ui along although ui is placed from outside
//     the scroller's content must lay ui out (see UI.anchoredOutside, which
//     this matches). That holds for the panels above ui's parent, which
//     places ui itself on a scroll, up to ui's containing block, or up to
//     the top for fixed and sticky elements.
//   - An element of another manager than its parent, a rooted preview,
//     moves with the content of every scroller above it, and its manager
//     must check hover again (see markLayoutChanged).
func (ui *UI) markScrollWalks() {
	parent := ui.parentUI()
	if parent == nil || !ui.IsValid() {
		return
	}
	// Mark from first up to last, or up to the top when last is nil.
	first, last := parent, (*UI)(nil)
	if ui.man == parent.man {
		if ui.IsType(ElementTypeLabel) {
			return
		}
		switch ui.layout.Positioning() {
		case PositioningFixed, PositioningSticky:
		case PositioningAbsolute:
			if !ui.ToPanel().UsesCSSPaint() {
				return
			}
			if block := ui.ToPanel().CSSAbsoluteContainingBlock(); block != nil {
				last = block.Base()
			}
		default:
			return
		}
		if last == parent {
			return
		}
		first = parent.parentUI()
	}
	for q := first; q != nil; q = q.parentUI() {
		if q.IsValid() && !q.IsType(ElementTypeLabel) {
			q.ToPanel().PanelData().flags.setScrollWalks()
		}
		if q == last {
			return
		}
	}
}
