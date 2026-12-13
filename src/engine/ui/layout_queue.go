/******************************************************************************/
/* layout_queue.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"cmp"
	"slices"

	"kaijuengine.com/klib"
	"kaijuengine.com/platform/concurrent"
)

// Subtree layout
//
// An element is queued on its manager when it changes (UI.noteChange). The
// manager update then lays out, for each queued element, the smallest
// subtree whose layout covers the change, instead of searching every tree
// for dirty elements and laying out each dirty tree from its root:
//
//   - The subtree starts at the element's parent when the change is one the
//     parent's layout reads (uiBitsParentLayout, see UI.layoutChangeBits),
//     and at the element itself when only its own content or children
//     changed.
//   - It widens to the nearest layout boundary (see UI.isLayoutBoundary),
//     falling back to the whole tree for markup and CSS layout.
//   - After laying out the subtree, layout climbs to a larger one while the
//     result changes something an ancestor reads (see Manager.layoutFrom).
//
// Subtrees inside one laid out earlier in the same frame are skipped, and
// only the elements laid out are re-rendered and updated afterwards.

// layoutStart is a subtree that the manager update lays out: top and its
// descendants. root is the root of top's tree and depth the number of
// ancestors top has; starts are laid out root by root, shallowest first, so
// that a subtree laid out first can cover the starts inside it.
type layoutStart struct {
	top, root *UI
	depth     int
}

// queueChange adds elm to the elements to look at on the next update.
func (man *Manager) queueChange(elm *UI) {
	man.changeMu.Lock()
	defer man.changeMu.Unlock()
	if elm.flags&uiBitsQueued == 0 {
		elm.flags |= uiBitsQueued
		man.changes = append(man.changes, elm)
	}
}

// takeChanges returns the elements queued since it was last called. The
// slice is reused by the next call. Elements that change again from now on
// are queued for the next update.
func (man *Manager) takeChanges() []*UI {
	man.changeMu.Lock()
	defer man.changeMu.Unlock()
	taken := man.changes
	man.changes = klib.WipeSlice(man.changeWork)
	man.changeWork = taken
	for _, elm := range taken {
		elm.flags &^= uiBitsQueued
	}
	return taken
}

// layoutChanges lays out the subtrees that this frame's changes need, one
// worker per tree, and queues every element it lays out or that changed
// for an update.
func (man *Manager) layoutChanges(threads *concurrent.Threads) {
	starts := man.layoutStarts
	for _, elm := range man.takeChanges() {
		starts = man.planLayout(elm, starts)
	}
	if len(starts) == 0 {
		return
	}
	slices.SortFunc(starts, func(a, b layoutStart) int {
		return cmp.Or(cmp.Compare(a.root.poolId, b.root.poolId),
			cmp.Compare(a.root.id, b.root.id), cmp.Compare(a.depth, b.depth))
	})
	runs := append(man.layoutRuns[:0], 0)
	for i := 1; i < len(starts); i++ {
		if starts[i].root != starts[i-1].root {
			runs = append(runs, i)
		}
	}
	man.layoutStarts, man.layoutRuns = starts, append(runs, len(starts))
	man.cleanJob.Run(threads, len(man.layoutRuns)-1, 1, man.runLayoutsFn)
	for _, s := range starts {
		for u := s.top; u != nil; u = u.parentUI() {
			u.flags &^= uiBitsLayoutTop
		}
	}
	man.layoutStarts = klib.WipeSlice(starts)
}

// runLayouts lays out the starts of runs [start, end), one tree per run.
func (man *Manager) runLayouts(start, end, _ int) {
	for r := start; r < end; r++ {
		for _, s := range man.layoutStarts[man.layoutRuns[r]:man.layoutRuns[r+1]] {
			if s.top.IsValid() && !s.top.entity.IsDestroyed() && !s.top.layoutCovered() {
				man.layoutFrom(s.top)
			}
		}
	}
}

// planLayout decides what the change to elm needs. When it needs layout,
// planLayout appends the subtree to lay out to starts; otherwise elm is only
// queued for an update.
func (man *Manager) planLayout(elm *UI, starts []layoutStart) []layoutStart {
	if !elm.IsValid() || elm.entity.IsDestroyed() {
		return starts
	}
	if elm.entity.IsRoot() != (elm.flags&uiBitsCollectedRoot != 0) {
		man.membersChanged.Store(true)
	}
	root, shown := elm, true
	for p := elm.parentUI(); p != nil; p = p.parentUI() {
		root, shown = p, shown && p.IsActive()
	}
	owner := root.man.Value()
	if owner != man && owner != nil {
		// A rooted preview: the manager of the root lays out the tree.
		owner.queueChange(elm)
		uiChanges.Add(1)
		return starts
	}
	fullClean := elm.flags&uiBitsFullClean != 0
	elm.flags &^= uiBitsFullClean
	switch {
	case owner != man || !root.entity.IsRoot() || root.flags.dontClean() || !shown:
		// A manager lays out only its own trees with an entity root, and not
		// while their layout is paused or an ancestor is inactive. Resuming
		// layout checks the whole tree again, and activating the ancestor
		// lays out its subtree.
	case fullClean:
		if root.anyChildDirty() {
			return append(starts, layoutStart{top: root, root: root})
		}
	case elm.needsClean():
		top := root
		if _, restyle := elm.pendingStylizer(); !restyle {
			top = elm.layoutStartFor()
		}
		return append(starts, layoutStart{top: top, root: root, depth: top.depth()})
	}
	queueElementUpdates([]*UI{elm}, man)
	return starts
}

// layoutStartFor returns the top of the smallest subtree whose layout covers
// the change to ui: its parent when the change is one the parent's layout
// reads, otherwise ui itself, widened to the nearest layout boundary.
func (ui *UI) layoutStartFor() *UI {
	top := ui
	if parent := ui.parentUI(); parent != nil && ui.flags&uiBitsParentLayout != 0 {
		top = parent
	}
	return top.layoutBoundary()
}

// layoutBoundary returns the nearest of ui and its ancestors that is a
// layout boundary.
func (ui *UI) layoutBoundary() *UI {
	for !ui.isLayoutBoundary() {
		ui = ui.parentUI()
	}
	return ui
}

// isLayoutBoundary reports whether ui's subtree can be laid out on its own:
// its parent's layout reads nothing about it that can change without
// setting a change flag that makes layout climb (see Manager.layoutFrom).
//
// That holds when ui and its parent are native panels. Native layout reads
// a child's size, box edges, positioning, flex and grid settings and active
// state, and every setter of those dirties the child. A native stylizer runs
// again whenever its element is laid out and reads only the element it was
// given, normally an ancestor. Absolute, fixed and sticky native elements
// are placed from their parent's box and scroll, which a subtree pass
// includes whenever they change.
//
// CSS layout also reads state that changes without dirtying anything, such
// as preferred sizes, baselines, collapsed margins and table tracks, and a
// markup stylizer re-resolves an element's whole box, so markup elements are
// never boundaries and fall back to laying out the whole tree. So do labels,
// which a native parent measures through their text.
func (ui *UI) isLayoutBoundary() bool {
	parent := ui.parentUI()
	return parent == nil || ui.nativeLayout() && parent.nativeLayout()
}

// nativeLayout reports whether ui is a panel laid out by native rules only,
// without CSS display, CSS paint or a markup stylizer.
func (ui *UI) nativeLayout() bool {
	if !ui.IsValid() || ui.IsType(ElementTypeLabel) || ui.flags&uiBitsHasPaint != 0 {
		return false
	}
	if _, markup := ui.layout.Stylizer.(PendingLayoutStylizer); markup {
		return false
	}
	p := ui.ToPanel()
	return p.CSSDisplay() == CSSDisplayLegacy && !p.UsesCSSPaint()
}

// layoutFrom lays out the subtree at top, then larger subtrees for as long
// as the result changes something an ancestor reads:
//
//   - top's parent, when top changed in a way the parent's layout reads,
//     such as its size;
//   - the outermost native fit-content ancestor, once a size anywhere inside
//     changed, because Panel.boundsChildren sizes such a panel to fit every
//     descendant, not only its children.
//
// Each new top widens to the nearest layout boundary. The last top is
// marked so later starts inside it this frame are skipped.
func (man *Manager) layoutFrom(top *UI) {
	climbed, sizeChanged := false, false
	for {
		parentLayout, sized := top.layoutTree(man, climbed)
		climbed, sizeChanged = true, sizeChanged || sized
		var next *UI
		if parentLayout {
			next = top.parentUI()
		}
		if sizeChanged {
			if fit := top.outerFitAncestor(); fit != nil {
				next = fit
			}
		}
		if next == nil {
			top.flags |= uiBitsLayoutTop
			return
		}
		top = next.layoutBoundary()
	}
}

// layoutCovered reports whether ui or an ancestor was the top of a subtree
// laid out earlier this frame.
func (ui *UI) layoutCovered() bool {
	for u := ui; u != nil; u = u.parentUI() {
		if u.flags&uiBitsLayoutTop != 0 {
			return true
		}
	}
	return false
}

// outerFitAncestor returns the outermost ancestor of ui that native layout
// sizes to fit all of its descendants, or nil when there is none.
func (ui *UI) outerFitAncestor() *UI {
	var fit *UI
	for p := ui.parentUI(); p != nil; p = p.parentUI() {
		if p.IsValid() && !p.IsType(ElementTypeLabel) && p.ToPanel().FittingContent() &&
			p.ToPanel().CSSDisplay() == CSSDisplayLegacy {
			fit = p
		}
	}
	return fit
}

// parentUI returns the UI element of ui's parent entity, or nil when ui is
// the top of its UI tree.
func (ui *UI) parentUI() *UI {
	if ui.entity.Parent == nil {
		return nil
	}
	return FirstOnEntity(ui.entity.Parent)
}

// depth returns how many UI ancestors ui has.
func (ui *UI) depth() int {
	depth := 0
	for p := ui.parentUI(); p != nil; p = p.parentUI() {
		depth++
	}
	return depth
}
