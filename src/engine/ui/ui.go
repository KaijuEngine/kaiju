/******************************************************************************/
/* ui.go                                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"log/slog"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"weak"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

// uiDiagEnabled gates the temporary layout-convergence diagnostics. Enable with
// KAIJU_UI_DIAG=1 to log slow / non-converging UI.Clean passes and the elements
// that stay dirty. TEMP: remove once the layout perf issue is resolved.
var uiDiagEnabled = os.Getenv("KAIJU_UI_DIAG") != "" && build.Debug
var uiDiagCount atomic.Int64

// diagCapturing/diagDirtyCounts capture WHICH call site re-dirties each element
// during the one instrumented settle-pass in uiCleanDiag. Single-root use only
// (the gallery has one UI root) so the plain map needs no synchronization.
var diagCapturing atomic.Bool
var diagDirtyCounts map[string]int

// diagDirtySource walks the stack past the dirty plumbing (SetDirty/
// layoutChanged/setDirtyInternal) to the real setter that requested the dirty,
// returning "shortFunc:line". TEMP diagnostic (uiDiagEnabled).
func diagDirtySource() string {
	var pcs [16]uintptr
	n := runtime.Callers(3, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	for {
		f, more := frames.Next()
		nm := f.Function
		if strings.Contains(nm, "layoutChanged") || strings.HasSuffix(nm, ".SetDirty") ||
			strings.Contains(nm, "setDirtyInternal") || strings.Contains(nm, "diagDirtySource") {
			if !more {
				break
			}
			continue
		}
		if idx := strings.LastIndexByte(nm, '/'); idx >= 0 {
			nm = nm[idx+1:]
		}
		return nm + ":" + strconv.Itoa(f.Line)
	}
	return "?"
}

func diagRecord(ui *UI, dirtyType DirtyType) {
	if diagDirtyCounts == nil {
		return
	}
	diagDirtyCounts[diagAncestry(ui)+" elm="+strconv.Itoa(int(ui.elmType))+
		" dirty="+strconv.Itoa(dirtyType)+" <- "+diagDirtySource()]++
}

// diagAncestry returns the chain of up to 6 ancestor entity names (· for an
// unnamed entity), nearest first, to locate otherwise-unnamed elements in the
// tree. TEMP diagnostic (uiDiagEnabled).
func diagAncestry(t *UI) string {
	var b strings.Builder
	e := &t.entity
	for i := 0; i < 6 && e != nil; i++ {
		if i > 0 {
			b.WriteByte('<')
		}
		if nm := e.Name(); nm != "" {
			b.WriteString(nm)
		} else {
			b.WriteByte('*') // unnamed entity
		}
		e = e.Parent
	}
	return b.String()
}

type DirtyType = int
type ElementType = uint8
type uiBits uint32

const (
	DirtyTypeNone = iota
	DirtyTypeLayout
	DirtyTypeResize
	DirtyTypeGenerated
	DirtyTypeColorChange
	DirtyTypeScissor
	DirtyTypeParent
	DirtyTypeParentLayout
	DirtyTypeParentResize
	DirtyTypeParentGenerated
	DirtyTypeParentReGenerated
	DirtyTypeParentColorChange
	DirtyTypeParentScissor
)

const (
	ElementTypeLabel = ElementType(iota)
	ElementTypePanel
	ElementTypeButton
	ElementTypeCheckbox
	ElementTypeImage
	ElementTypeInput
	ElementTypeProgressBar
	ElementTypeSelect
	ElementTypeSlider
	ElementTypeTextArea
	ElementTypeVirtualList
)

const (
	uiBitsScrollPending uiBits = 1 << iota
	uiBitsHovering
	uiBitsCantMiss
	uiBitsIsDown
	uiBitsIsRightDown
	uiBitsDrag
	uiBitsLastActive
	uiBitsDontClean
	uiBitsDisabled
	uiBitsHidden
	uiBitsCSSDisplayHidden
	uiBitsCSSVisibilityHidden
	uiBitsDisclosureHidden
	uiBitsDocumentHidden
	// uiBitsPaintTarget marks an element that a scroll-only Clean must
	// re-render. Clean sets and clears it within one pass.
	uiBitsPaintTarget
	// uiBitsCleaning marks an element whose tree Clean is laying out right
	// now, so the changes layout makes to it are not counted as new changes
	// (see noteChange). Clean sets and clears it within one pass.
	uiBitsCleaning
	// uiBitsHasPaint is set when the element gets a CSS paint state, so
	// cssPaintOwner can skip ancestors without one by reading only their
	// flags. Elements keep their paint state until they are destroyed.
	uiBitsHasPaint
	// uiBitsTicking marks an element registered with Manager.addTicker. A
	// pooled UI that is reused starts without it, so a stale registration is
	// dropped instead of ticking the new element.
	uiBitsTicking
)

// uiChanges counts changes that can leave a UI tree needing Clean or its
// elements needing an update: an element was dirtied, scrolled, restyled,
// activated, deactivated or destroyed. Each manager compares it with the
// count it last handled, so frames where nothing changed skip per-element
// work. It is shared by all managers because rooted previews can place one
// manager's elements in another manager's tree.
var uiChanges atomic.Uint64

// noteChange records that ui changed, unless ui is in a tree that Clean is
// laying out right now: that Clean handles the change itself (see endClean).
func (ui *UI) noteChange() {
	if ui.flags&uiBitsCleaning == 0 {
		uiChanges.Add(1)
	}
}

// StyleChanged tells the UI that its layout stylizer has a new pending style
// (see PendingLayoutStylizer), so the next manager update cleans its tree.
func (ui *UI) StyleChanged() { ui.noteChange() }

type UIElementData interface {
	innerPanelData() *panelData
}

type UI struct {
	man weak.Pointer[Manager]
	// host is cached from the manager when the element is created. The manager
	// pointer stays weak so a dropped Manager can still be cleaned up, but the
	// host outlives every manager, so hot paths can read it directly.
	host             *engine.Host
	entity           engine.Entity
	elmData          UIElementData
	events           [EventTypeEnd]events.Event
	postLayoutUpdate func()
	render           func()
	layout           Layout
	dragStartPos     matrix.Vec3
	downPos          matrix.Vec2
	// The small fields are grouped here so they pack without padding.
	flags   uiBits
	elmType ElementType
	id      pooling.PoolIndex
	// dirtyType holds a DirtyType. Its values fit in a byte, which keeps the
	// pooled UI small.
	dirtyType   uint8
	shaderData  *ShaderData
	textureSize matrix.Vec2
	lastClick   float64
	poolId      pooling.PoolGroupId
}

func (b uiBits) hovering() bool    { return b&uiBitsHovering != 0 }
func (b uiBits) cantMiss() bool    { return b&uiBitsCantMiss != 0 }
func (b uiBits) isDown() bool      { return b&uiBitsIsDown != 0 }
func (b uiBits) isRightDown() bool { return b&uiBitsIsRightDown != 0 }
func (b uiBits) drag() bool        { return b&uiBitsDrag != 0 }
func (b uiBits) lastActive() bool  { return b&uiBitsLastActive != 0 }
func (b uiBits) dontClean() bool   { return b&uiBitsDontClean != 0 }
func (b uiBits) disabled() bool    { return b&uiBitsDisabled != 0 }
func (b uiBits) hidden() bool      { return b&uiBitsHidden != 0 }
func (b uiBits) cssDisplayHidden() bool {
	return b&uiBitsCSSDisplayHidden != 0
}
func (b uiBits) cssVisibilityHidden() bool {
	return b&uiBitsCSSVisibilityHidden != 0
}
func (b *uiBits) setHovering()    { *b |= uiBitsHovering }
func (b *uiBits) setCantMiss()    { *b |= uiBitsCantMiss }
func (b *uiBits) setIsDown()      { *b |= uiBitsIsDown }
func (b *uiBits) setIsRightDown() { *b |= uiBitsIsRightDown }
func (b *uiBits) setDrag()        { *b |= uiBitsDrag }
func (b *uiBits) setLastActive()  { *b |= uiBitsLastActive }
func (b *uiBits) setDontClean()   { *b |= uiBitsDontClean }
func (b *uiBits) setDisabled()    { *b |= uiBitsDisabled }
func (b *uiBits) setHidden()      { *b |= uiBitsHidden }
func (b *uiBits) setCSSDisplayHidden() {
	*b |= uiBitsCSSDisplayHidden
}
func (b *uiBits) setCSSVisibilityHidden() {
	*b |= uiBitsCSSVisibilityHidden
}
func (b *uiBits) resetHovering()    { *b &= ^uiBitsHovering }
func (b *uiBits) resetCantMiss()    { *b &= ^uiBitsCantMiss }
func (b *uiBits) resetIsDown()      { *b &= ^uiBitsIsDown }
func (b *uiBits) resetIsRightDown() { *b &= ^uiBitsIsRightDown }
func (b *uiBits) resetDrag()        { *b &= ^uiBitsDrag }
func (b *uiBits) resetLastActive()  { *b &= ^uiBitsLastActive }
func (b *uiBits) resetDontClean()   { *b &= ^uiBitsDontClean }
func (b *uiBits) resetDisabled()    { *b &= ^uiBitsDisabled }
func (b *uiBits) resetHidden()      { *b &= ^uiBitsHidden }
func (b *uiBits) resetCSSDisplayHidden() {
	*b &= ^uiBitsCSSDisplayHidden
}
func (b *uiBits) resetCSSVisibilityHidden() {
	*b &= ^uiBitsCSSVisibilityHidden
}

func (ui *UI) IsActive() bool { return ui.entity.IsActive() }
func (ui *UI) IsDown() bool   { return ui.flags.isDown() }
func (ui *UI) IsValid() bool  { return ui.elmData != nil }

func (ui *UI) init(textureSize matrix.Vec2) {
	defer tracing.NewRegion("UI.init").End()
	if ui.postLayoutUpdate == nil {
		ui.postLayoutUpdate = func() {}
	}
	if ui.render == nil {
		ui.render = func() { ui.events[EventTypeRender].Execute() }
	}
	ui.shaderData = &ShaderData{
		ShaderDataBase: rendering.NewShaderDataBase(),
	}
	// Entity activation remains public and some callers use it directly. Keep
	// that path represented in the UI visibility layer so a later CSS refresh
	// cannot accidentally undo an application-requested deactivation.
	ui.entity.OnActivate.Add(func() {
		ui.flags.resetHidden()
		ui.noteChange()
	})
	ui.entity.OnDeactivate.Add(func() {
		if !ui.flags.locallyHidden() && !ui.hasInactiveParent() {
			ui.flags.setHidden()
		}
		ui.noteChange()
	})
	ui.shaderData.Scissor = matrix.Vec4{-matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax, matrix.FloatMax}
	ui.entity.SetOwner(ui)
	ui.entity.AddNamedData(EntityDataName, ui)
	ui.textureSize = textureSize
	ui.layout.initialize(ui)
	// Window resizes are handled once per manager (Manager.onWindowResize).
	ui.entity.OnDestroy.Add(func() {
		ui.noteChange()
		ui.flags &^= uiBitsHasPaint
		ui.shaderData.Destroy()
		ui.events[EventTypeDestroy].Execute()
		ui.elmData = nil
		ui.postLayoutUpdate = nil
		ui.render = nil
		ui.layout.ui = nil
		ui.layout.Stylizer = nil
		for i := range ui.events {
			ui.events[i].Clear()
		}
		if ui.man.Value() != nil {
			ui.man.Value().Remove(ui)
		}
	})
}

func (ui *UI) Entity() *engine.Entity          { return &ui.entity }
func (ui *UI) Layout() *Layout                 { return &ui.layout }
func (ui *UI) hasScissor() bool                { return ui.shaderData.Scissor.X() > -matrix.FloatMax }
func (ui *UI) selfScissor() matrix.Vec4        { return ui.shaderData.Scissor }
func (ui *UI) dirty() DirtyType                { return DirtyType(ui.dirtyType) }
func (ui *UI) ShaderData() *ShaderData         { return ui.shaderData }
func (ui *UI) IsType(elmType ElementType) bool { return ui.elmType == elmType }
func (ui *UI) Type() ElementType               { return ui.elmType }

func (ui *UI) Host() *engine.Host {
	if ui.host != nil {
		return ui.host
	}
	if man := ui.man.Value(); man != nil {
		return man.Host
	}
	return nil
}

// SetDontClean stops (true) or resumes (false) layout of the tree rooted at
// ui. Resuming records a change, so a tree dirtied meanwhile is cleaned.
func (ui *UI) SetDontClean(val bool) {
	if val {
		ui.flags.setDontClean()
	} else {
		ui.flags.resetDontClean()
		ui.noteChange()
	}
}

func (ui *UI) IsDisabled() bool {
	return ui.flags.disabled()
}

func (ui *UI) SetDisabled(disabled bool) {
	if ui.IsDisabled() == disabled {
		return
	}
	if disabled {
		ui.flags.setDisabled()
		ui.flags.resetIsDown()
		ui.flags.resetIsRightDown()
		ui.flags.resetDrag()
		ui.flags.resetCantMiss()
		ui.flags.resetHovering()
		if man := ui.man.Value(); man != nil && man.Host != nil && man.Host.Window != nil {
			man.Host.Window.CursorStandard()
		}
		switch ui.Type() {
		case ElementTypeInput:
			ui.ToInput().removeFocusWithoutEvents()
		case ElementTypeTextArea:
			ui.ToTextArea().removeFocusWithoutEvents()
		case ElementTypeSelect:
			ui.ToSelect().collapse()
		}
	} else {
		ui.flags.resetDisabled()
	}
	if ui.IsValid() {
		if ui.IsType(ElementTypeCheckbox) {
			ui.ToCheckbox().updateAppearance()
		}
		ui.SetDirty(DirtyTypeColorChange)
	}
}

func (ui *UI) disabledBlocksEvent(evtType EventType) bool {
	if !ui.IsDisabled() {
		return false
	}
	switch evtType {
	case EventTypeRender, EventTypeDestroy:
		return false
	case EventTypeEnter, EventTypeMove, EventTypeExit, EventTypeClick,
		EventTypeRightClick, EventTypeDoubleClick, EventTypeDown, EventTypeUp,
		EventTypeRightDown, EventTypeRightUp, EventTypeMiss, EventTypeDragStart,
		EventTypeDrop, EventTypeDropEnter, EventTypeDropExit, EventTypeDragEnd,
		EventTypeScroll, EventTypeFocus, EventTypeBlur, EventTypeSubmit,
		EventTypeChange, EventTypeKeyDown, EventTypeKeyUp:
		return true
	default:
		return true
	}
}

func (ui *UI) ExecuteEvent(evtType EventType) bool {
	defer tracing.NewFineRegion("UI.ExecuteEvent").End()
	ui.events[evtType].Execute()
	return !ui.events[evtType].IsEmpty()
}

func (ui *UI) disabledEventBlocksSiblings(evtType EventType) bool {
	switch evtType {
	case EventTypeEnter, EventTypeMove, EventTypeClick, EventTypeRightClick,
		EventTypeDoubleClick, EventTypeDown, EventTypeUp, EventTypeRightDown,
		EventTypeRightUp, EventTypeDragStart, EventTypeDrop, EventTypeDropEnter,
		EventTypeDragEnd, EventTypeScroll:
		return true
	default:
		return false
	}
}

func (ui *UI) AddEvent(evtType EventType, evt func()) events.Id {
	return ui.events[evtType].Add(evt)
}

func (ui *UI) RemoveEvent(evtType EventType, evtId events.Id) {
	if evtId != 0 {
		ui.events[evtType].Remove(evtId)
	}
}

func (ui *UI) Event(evtType EventType) *events.Event {
	return &ui.events[evtType]
}

func (ui *UI) cleanDirty() { ui.dirtyType = DirtyTypeNone }

func labelDirtyRequiresRender(dirtyType DirtyType) bool {
	switch dirtyType {
	case DirtyTypeResize, DirtyTypeGenerated,
		DirtyTypeParentResize, DirtyTypeParentGenerated,
		DirtyTypeParentReGenerated:
		return true
	default:
		return false
	}
}

func dirtyRequiresLayout(dirtyType DirtyType) bool {
	switch dirtyType {
	case DirtyTypeNone, DirtyTypeColorChange, DirtyTypeParentColorChange:
		return false
	default:
		return true
	}
}

func (ui *UI) pendingStylizer() (PendingLayoutStylizer, bool) {
	stylizer, ok := ui.layout.Stylizer.(PendingLayoutStylizer)
	return stylizer, ok && stylizer.HasPendingStyle()
}

func (ui *UI) setDirtyInternal(dirtyType DirtyType) {
	defer tracing.NewFineRegion("UI.setDirtyInternal").End()
	if ui.IsType(ElementTypeLabel) {
		if labelDirtyRequiresRender(dirtyType) {
			ui.ToLabel().LabelData().renderRequired = true
		}
	} else {
		ui.ToPanel().PanelData().flags.setWasDirtied()
	}
	if ui.dirtyType == DirtyTypeNone || ui.dirtyType >= DirtyTypeParent || dirtyType == DirtyTypeGenerated ||
		(ui.dirtyType == DirtyTypeColorChange && dirtyRequiresLayout(dirtyType)) {
		ui.dirtyType = uint8(dirtyType)
		for i := 0; i < len(ui.entity.Children); i++ {
			if cui := FirstOnEntity(ui.entity.Children[i]); cui != nil {
				if cui.dirty() == DirtyTypeNone || cui.dirty() > DirtyTypeParent {
					// TODO:  Let it know it was from the parent and what type
					if ui.dirty() < DirtyTypeParent {
						cui.setDirtyInternal(DirtyTypeParent + ui.dirty())
					} else {
						cui.setDirtyInternal(ui.dirty())
					}
				}
			}
		}
	}
}

func (ui *UI) SetDirty(dirtyType DirtyType) {
	defer tracing.NewFineRegion("UI.SetDirty").End()
	if uiDiagEnabled && diagCapturing.Load() {
		diagRecord(ui, dirtyType)
	}
	ui.setDirtyInternal(dirtyType)
	ui.noteChange()
}

func (ui *UI) rootUI() *UI {
	defer tracing.NewFineRegion("UI.rootUI").End()
	root := &ui.entity
	var rootUI *UI = FirstOnEntity(root)
	for root.Parent != nil {
		if pui := FirstOnEntity(root.Parent); pui != nil {
			root = root.Parent
			rootUI = pui
		} else {
			break
		}
	}
	return rootUI
}

func (ui *UI) Clean() {
	defer tracing.NewRegion("UI.Clean").End()
	if ui.flags.dontClean() {
		return
	}
	var diagStart time.Time
	if uiDiagEnabled {
		diagStart = time.Now()
	}
	root := ui.rootUI()
	scratch := cleanScratches.get()
	defer scratch.release()
	scratch.tree = appendUITree(append(scratch.tree, root), root.Entity())
	tree := scratch.tree
	beginClean(tree)
	defer endClean(tree)
	for i := range tree {
		if stylizer, ok := tree[i].pendingStylizer(); ok {
			stylizer.ProcessPendingStyle(tree[i].Layout())
			tree[i].flags |= uiBitsPaintTarget
		}
	}
	requiresLayout := false
	for i := range tree {
		if !tree[i].IsActive() {
			continue
		}
		if tree[i].flags&uiBitsScrollPending != 0 {
			scratch.scrollers = append(scratch.scrollers, tree[i].ToPanel())
		}
		if tree[i].dirty() != DirtyTypeNone {
			tree[i].flags |= uiBitsPaintTarget
			requiresLayout = requiresLayout || dirtyRequiresLayout(tree[i].dirty())
		}
	}
	scrollers := scratch.scrollers
	if !requiresLayout && len(scrollers) > 0 {
		requiresLayout = scrollNeedsLayout(tree, scrollers)
	}
	if !requiresLayout {
		if len(scrollers) > 0 {
			markLayoutChanged(tree)
		}
		for _, panel := range scrollers {
			panel.scrollHTMLChildren()
		}
		for i := range tree {
			tree[i].cleanDirty()
		}
		for _, t := range tree {
			if t.flags&uiBitsPaintTarget != 0 {
				t.flags &^= uiBitsPaintTarget
				if t.IsActive() {
					t.render()
				}
			}
		}
		return
	}
	stabilized := false
	maxIterations := 100
	iterations := 0
	// Convergence guard. Most layouts settle in 1-4 iterations. A few flex
	// subtrees never fully settle: they oscillate by a tiny amount forever
	// (the flex main-axis fit-content interaction plus the world<->local matrix
	// round-trip accumulating sub-pixel error across deep nesting). Without a
	// guard that burns all 100 iterations every frame. The rendered result is
	// already pixel-accurate, so after a minimum number of passes we stop once
	// the layout is only jittering below settleEpsilon, or once it is clearly
	// oscillating (the largest per-pass size change has stopped decreasing)
	// rather than converging.
	const settleEpsilon = 1.0
	const minGuardIterations = 10 // 10% of maxIterations
	prevMaxDelta := float32(-1)
	stalls := 0
	for !stabilized && maxIterations > 0 {
		stabilized = true
		maxDelta := float32(0)
		for i := range tree {
			if !tree[i].IsActive() {
				continue
			}
			before := tree[i].Layout().PixelSize()
			tree[i].cleanDirty()
			tree[i].Layout().update()
			tree[i].postLayoutUpdate()
			after := tree[i].Layout().PixelSize()
			if d := after.X() - before.X(); d > maxDelta {
				maxDelta = d
			} else if -d > maxDelta {
				maxDelta = -d
			}
			if d := after.Y() - before.Y(); d > maxDelta {
				maxDelta = d
			} else if -d > maxDelta {
				maxDelta = -d
			}
			stabilized = stabilized && tree[i].dirty() == DirtyTypeNone
		}
		maxIterations--
		iterations++
		if stabilized {
			break
		}
		if iterations >= minGuardIterations {
			if maxDelta < settleEpsilon {
				break // only sub-pixel jitter remains; accept it
			}
			if prevMaxDelta >= 0 && maxDelta >= prevMaxDelta*0.95 {
				// Not shrinking pass-over-pass -> oscillating, not converging.
				stalls++
				if stalls >= 2 {
					break
				}
			} else {
				stalls = 0
			}
		}
		prevMaxDelta = maxDelta
	}
	if uiDiagEnabled {
		if elapsed := time.Since(diagStart); !stabilized || elapsed > 30*time.Millisecond {
			uiCleanDiag(root, tree, iterations, elapsed, stabilized)
		}
	}
	markLayoutChanged(tree)
	for _, t := range tree {
		t.flags &^= uiBitsPaintTarget // a full layout re-renders everything
		if !t.IsActive() {
			continue
		}
		t.GenerateScissor()
		t.render()
	}
}

// cleanScratch is the reusable working memory of one Clean pass. Roots are
// cleaned on several UI workers at once, so each pass borrows its own.
type cleanScratch struct {
	tree      []*UI
	scrollers []*Panel
}

var cleanScratches scratchList[cleanScratch]

// release drops the element references, keeps the storage, and returns the
// scratch for the next pass.
func (s *cleanScratch) release() {
	clear(s.tree)
	clear(s.scrollers)
	s.tree, s.scrollers = s.tree[:0], s.scrollers[:0]
	cleanScratches.put(s)
}

// appendUITree appends the UI elements below target to tree in depth-first
// pre-order, the order Clean lays elements out in.
func appendUITree(tree []*UI, target *engine.Entity) []*UI {
	for _, child := range target.Children {
		if cui := FirstOnEntity(child); cui != nil {
			tree = append(tree, cui)
			tree = appendUITree(tree, child)
		}
	}
	return tree
}

// beginClean marks the elements of tree as being laid out, so the changes
// layout makes to them are not counted as new changes (see noteChange).
func beginClean(tree []*UI) {
	for _, t := range tree {
		t.flags |= uiBitsCleaning
	}
}

// endClean clears the marks from beginClean. If an element still needs
// cleaning, such as a layout that did not settle, it records a change so the
// next manager update cleans the tree again.
func endClean(tree []*UI) {
	pending := false
	for _, t := range tree {
		t.flags &^= uiBitsCleaning
		pending = pending || t.needsClean()
	}
	if pending {
		uiChanges.Add(1)
	}
}

// markLayoutChanged tells each manager that owns an element in tree that
// positions may have moved, so its next update re-runs hover checks even when
// the cursor is still. Trees normally belong to one manager, but rooted
// previews can mix managers, so only dereference when the owner changes.
func markLayoutChanged(tree []*UI) {
	var last weak.Pointer[Manager]
	for _, t := range tree {
		if t.man == last {
			continue
		}
		last = t.man
		if man := last.Value(); man != nil {
			man.layoutChanged.Store(true)
		}
	}
}

// uiCleanDiag logs why a Clean() pass was slow or failed to converge, naming the
// elements still dirty after the iteration cap so the oscillating subtree can be
// identified (dirty type, own size, parent size). TEMP diagnostic (uiDiagEnabled).
func uiCleanDiag(root *UI, tree []*UI, iterations int, elapsed time.Duration, stabilized bool) {
	n := uiDiagCount.Add(1)
	if n > 3 && n%60 != 0 {
		return // a few immediate samples, then throttle to limit log spam
	}
	// layoutMode: 0=Flow(block), 1=Grid, 2=Flex; -1=label/none.
	layoutModeOf := func(u *UI) int {
		if u == nil || u.IsType(ElementTypeLabel) {
			return -1
		}
		return u.ToPanel().PanelData().layoutMode
	}
	parentOf := func(t *UI) (string, int) {
		if p := t.entity.Parent; p != nil {
			pname := p.Name()
			if pu := FirstOnEntity(p); pu != nil {
				return pname, layoutModeOf(pu)
			}
			return pname, -1
		}
		return "<root>", -1
	}
	// 1) End-state stuck nodes (dirty != None after the 100-iteration cap) with
	// their own and their parent's layout mode (confirms flow vs flex).
	logged := 0
	for i := range tree {
		t := tree[i]
		if !t.IsActive() || t.dirty() == DirtyTypeNone || logged >= 12 {
			continue
		}
		logged++
		ps := t.Layout().PixelSize()
		pname, pmode := parentOf(t)
		slog.Warn("  ui-diag stuck",
			"name", t.entity.Name(), "elmType", int(t.elmType), "dirty", int(t.dirty()),
			"mode", layoutModeOf(t), "w", ps.X(), "h", ps.Y(),
			"parent", pname, "parentMode", pmode)
	}
	// 2) One extra instrumented settle-pass that captures WHICH call site
	// re-dirties each element (the actual non-convergence source). Since sizes
	// are stable, the culprit is a layout setter firing without a real change
	// (e.g. an exact-Approx guard tripping on a float artifact).
	diagDirtyCounts = make(map[string]int, 32)
	diagCapturing.Store(true)
	for i := range tree {
		t := tree[i]
		if !t.IsActive() {
			continue
		}
		t.cleanDirty()
		t.Layout().update()
		t.postLayoutUpdate()
	}
	diagCapturing.Store(false)
	type srcCount struct {
		what  string
		count int
	}
	srcs := make([]srcCount, 0, len(diagDirtyCounts))
	for k, c := range diagDirtyCounts {
		srcs = append(srcs, srcCount{k, c})
	}
	sort.Slice(srcs, func(i, j int) bool { return srcs[i].count > srcs[j].count })
	for i := range srcs {
		if i >= 12 {
			break
		}
		slog.Warn("  ui-diag dirty-source", "count", srcs[i].count, "what", srcs[i].what)
	}
	diagDirtyCounts = nil
	slog.Warn("UI.Clean slow/non-converged",
		"root", root.entity.Name(), "converged", stabilized, "iterations", iterations,
		"elapsedMs", elapsed.Milliseconds(), "treeSize", len(tree), "dirtyEvents", len(srcs))
}

func (ui *UI) GenerateScissor() {
	target := &ui.entity.Transform
	pos := target.WorldPosition()
	size := target.WorldScale()
	bounds := matrix.Vec4{
		pos.X() - size.X()*0.5,
		pos.Y() - size.Y()*0.5,
		pos.X() + size.X()*0.5,
		pos.Y() + size.Y()*0.5,
	}
	if !ui.IsType(ElementTypeLabel) {
		outset := ui.ToPanel().OutlineOutset()
		bounds.SetX(bounds.X() - outset)
		bounds.SetY(bounds.Y() - outset)
		bounds.SetZ(bounds.Z() + outset)
		bounds.SetW(bounds.W() + outset)
	}
	if !ui.entity.IsRoot() {
		p := FirstPanelOnEntity(ui.entity.Parent)
		for p.PanelData().overflow == OverflowVisible && !p.entity.IsRoot() {
			p = FirstPanelOnEntity(p.entity.Parent)
		}
		//if !p.entity.IsRoot() {
		ps := p.Base().selfScissor()
		bounds.SetX(max(bounds.X(), ps.X()))
		bounds.SetY(max(bounds.Y(), ps.Y()))
		bounds.SetZ(min(bounds.Z(), ps.Z()))
		bounds.SetW(min(bounds.W(), ps.W()))
		//}
	}
	ui.setScissor(bounds)
}

func (ui *UI) setScissor(scissor matrix.Vec4) {
	ui.setScissorInternal(scissor)
}

func (ui *UI) setScissorInternal(scissor matrix.Vec4) {
	if ui.shaderData.Scissor.Equals(scissor) {
		return
	}
	for i := 0; i < len(ui.entity.Children); i++ {
		cUI := FirstOnEntity(ui.entity.Children[i])
		if cUI != nil {
			cUI.setScissorInternal(scissor)
		}
	}
	ui.shaderData.Scissor = scissor
	me := FirstOnEntity(&ui.entity)
	if me.elmType == ElementTypeLabel {
		ld := me.ToLabel().LabelData()
		for i := range ld.runeDrawings {
			ld.runeDrawings[i].ShaderData.(*rendering.TextShaderData).Scissor = scissor
		}
	}
}

func (ui *UI) requestEvent(evtType EventType) bool {
	defer tracing.NewFineRegion("UI.requestEvent").End()
	if ui.disabledBlocksEvent(evtType) {
		return ui.disabledEventBlocksSiblings(evtType)
	}
	if ui.events[evtType].IsEmpty() {
		return false
	}
	man := ui.man.Value()
	if man != nil {
		man.Group.requestEvent(ui, evtType)
	} else {
		ui.ExecuteEvent(evtType)
	}
	return true
}

func (ui *UI) eventUpdates() {
	defer tracing.NewFineRegion("UI.eventUpdates").End()
	host := ui.Host()
	cursor := &host.Window.Cursor
	mouse := &host.Window.Mouse
	// Layout can move elements under a still cursor, so hover is also
	// re-checked on frames where the manager saw a layout change.
	pos := ui.cursorPos(cursor)
	if cursor.Moved() || ui.rehoverRequested() {
		ui.containedCheck(pos)
		if ui.IsDisabled() {
			return
		}
		if ui.flags.isDown() && !ui.flags.drag() {
			w := host.Window.Width()
			h := host.Window.Height()
			wmm, hmm, _ := host.Window.SizeMM()
			threshold := max(windowing.DPI2PX(w, wmm, 1), windowing.DPI2PX(h, hmm, 1))
			if ui.downPos.Distance(pos) > float32(threshold) {
				ui.dragStartPos = ui.entity.Transform.WorldPosition()
				ui.flags.setDrag()
				ui.requestEvent(EventTypeDragStart)
			}
		}
	}
	if cursor.Pressed() {
		ui.containedCheck(pos)
		if ui.IsDisabled() {
			return
		}
		if ui.flags.hovering() && !ui.flags.isDown() {
			ui.flags.setIsDown()
			ui.downPos = pos
			ui.requestEvent(EventTypeDown)
			ui.flags.setCantMiss()
		} else if !ui.flags.hovering() && !ui.flags.cantMiss() {
			ui.requestEvent(EventTypeMiss)
		} else {
			ui.flags.resetCantMiss()
		}
	}
	if mouse.Pressed(hid.MouseButtonRight) {
		ui.containedCheck(pos)
		if ui.IsDisabled() {
			return
		}
		if ui.flags.hovering() && !ui.flags.isRightDown() {
			ui.flags.setIsRightDown()
			ui.downPos = pos
			ui.requestEvent(EventTypeRightDown)
			ui.flags.setCantMiss()
		}
	}
	if cursor.Released() {
		if ui.IsDisabled() {
			ui.flags.resetIsDown()
			ui.flags.resetDrag()
			ui.flags.resetCantMiss()
			return
		}
		if ui.flags.hovering() {
			ui.requestEvent(EventTypeUp)
			if windowing.HasDragData() {
				ui.requestEvent(EventTypeDrop)
			}
		}
		if ui.flags.lastActive() {
			if ui.flags.isDown() {
				ui.flags.resetIsDown()
				dragged := false
				if ui.flags.drag() {
					p := ui.entity.Transform.WorldPosition()
					dragged = ui.dragStartPos.Distance(p) > 5
				}
				ui.flags.resetDrag()
				ui.requestEvent(EventTypeDragEnd)
				if ui.flags.hovering() && !dragged {
					rt := host.Runtime()
					if ui.lastClick > 0 && rt-ui.lastClick < dblCLickTime && !ui.events[EventTypeDoubleClick].IsEmpty() {
						ui.requestEvent(EventTypeDoubleClick)
						ui.lastClick = 0
					} else {
						ui.requestEvent(EventTypeClick)
						ui.lastClick = rt
					}
				}
			}
			ui.flags.resetCantMiss()
		}
	}
	if mouse.Released(hid.MouseButtonRight) {
		if ui.IsDisabled() {
			ui.flags.resetIsRightDown()
			return
		}
		if ui.flags.hovering() {
			ui.requestEvent(EventTypeUp)
			if ui.flags.isRightDown() {
				ui.requestEvent(EventTypeRightClick)
			}
		}
		ui.flags.resetIsRightDown()
	}
	if mouse.Scrolled() && ui.flags.hovering() {
		if ui.IsDisabled() {
			return
		}
		ui.requestEvent(EventTypeScroll)
	}
}

func (ui *UI) Update(deltaTime float64) {
	defer tracing.NewFineRegion("UI.Update").End()
	// TODO:  Everything should be clean by this point, there is a bug where
	// by the time the wait group in ui_manager.go:~49 is done, something is
	// still in-flight to be cleaned?
	//if ui.dirtyType != DirtyTypeNone {
	//	ui.Clean()
	//}
	if ui.entity.IsActive() {
		ui.flags.setLastActive()
	} else {
		ui.flags.resetLastActive()
	}
}

// rehoverRequested reports whether the manager asked for hover to be checked
// again this frame because layout may have moved elements (see
// Manager.rehover).
func (ui *UI) rehoverRequested() bool {
	man := ui.man.Value()
	return man != nil && man.rehover
}

func (ui *UI) cursorPos(cursor *hid.Cursor) matrix.Vec2 {
	defer tracing.NewFineRegion("UI.cursorPos").End()
	pos := cursor.Position()
	host := ui.Host()
	pos[matrix.Vx] -= matrix.Float(host.Window.Width()) * 0.5
	pos[matrix.Vy] -= matrix.Float(host.Window.Height()) * 0.5
	return pos
}

// containedCheck updates the hover state for the cursor at cp, in UI space
// (see cursorPos), and requests the enter, exit and move events.
func (ui *UI) containedCheck(cp matrix.Vec2) {
	defer tracing.NewFineRegion("UI.containedCheck").End()
	contained := ui.entity.Transform.ContainsPoint2D(cp)
	if ui.cssPaintOwner() != nil {
		contained = ui.PaintContainsPoint(cp)
	} else if contained && ui.hasScissor() {
		contained = ui.shaderData.Scissor.ScreenAreaContains(cp.X(), cp.Y())
	}
	if !ui.flags.hovering() && contained {
		ui.flags.setHovering()
		if ui.IsDisabled() {
			return
		}
		// Native widgets transfer hover to their interactive children. A CSS
		// parent stays hovered as the pointer moves across its descendants.
		if ui.requestEvent(EventTypeEnter) && ui.entity.Parent != nil {
			parent := FirstOnEntity(ui.entity.Parent)
			if !parent.usesCSSHover() {
				parent.requestEvent(EventTypeExit)
			}
		}
		if windowing.HasDragData() {
			if ui.requestEvent(EventTypeDropEnter) && ui.entity.Parent != nil {
				FirstOnEntity(ui.entity.Parent).requestEvent(EventTypeDropExit)
			}
		}
	} else if ui.flags.hovering() && !contained {
		ui.flags.resetHovering()
		if ui.IsDisabled() {
			return
		}
		ui.requestEvent(EventTypeExit)
		// A native parent that yielded hover can now receive enter again.
		if !ui.events[EventTypeEnter].IsEmpty() && ui.entity.Parent != nil {
			parent := FirstOnEntity(ui.entity.Parent)
			if !parent.usesCSSHover() {
				parent.flags.resetHovering()
			}
		}
		if windowing.HasDragData() {
			ui.requestEvent(EventTypeDropExit)
		}
	} else if ui.flags.hovering() && contained {
		if ui.IsDisabled() {
			return
		}
		ui.requestEvent(EventTypeMove)
	}
}

func (ui *UI) changed() {
	defer tracing.NewFineRegion("UI.changed").End()
	ui.ExecuteEvent(EventTypeChange)
}

func (ui *UI) layoutChanged(dirtyType DirtyType) {
	defer tracing.NewFineRegion("UI.layoutChanged").End()
	ui.SetDirty(dirtyType)
}

func (ui *UI) cleanIfNeeded() {
	defer tracing.NewRegion("UI.cleanIfNeeded").End()
	if ui.anyChildDirty() {
		ui.Clean()
	}
}

// needsClean reports whether ui, not counting its children, needs its tree
// cleaned: it has a pending style, or it is active and dirty or scrolled.
func (ui *UI) needsClean() bool {
	if ui.entity.IsDestroyed() {
		return false
	}
	if _, ok := ui.pendingStylizer(); ok {
		return true
	}
	return ui.IsActive() && (ui.dirtyType != DirtyTypeNone || ui.flags&uiBitsScrollPending != 0)
}

func (ui *UI) anyChildDirty() bool {
	defer tracing.NewFineRegion("UI.anyChildDirty").End()
	if ui.needsClean() {
		return true
	}
	if !ui.IsActive() || ui.entity.IsDestroyed() {
		return false
	}
	for i := range ui.entity.Children {
		cui := FirstOnEntity(ui.entity.Children[i])
		if cui != nil && cui.anyChildDirty() {
			return true
		}
	}
	return false
}

func (ui *UI) updateFromManager(deltaTime float64) {
	defer tracing.NewFineRegion("UI.updateFromManager").End()
	if !ui.IsActive() {
		return
	}
	switch ui.elmType {
	case ElementTypeInput:
		ui.ToInput().update(deltaTime)
	case ElementTypeTextArea:
		ui.ToTextArea().update(deltaTime)
	case ElementTypeVirtualList:
		ui.ToVirtualList().update(deltaTime)
	case ElementTypeLabel:
		ui.ToLabel().update(deltaTime)
	case ElementTypePanel:
		ui.ToPanel().update(deltaTime)
	case ElementTypeButton:
		ui.ToPanel().update(deltaTime)
	case ElementTypeSelect:
		ui.ToSelect().update(deltaTime)
	case ElementTypeSlider:
		ui.ToSlider().update(deltaTime)
	case ElementTypeProgressBar:
		ui.ToProgressBar().update(deltaTime)
	case ElementTypeImage:
		ui.ToImage().update(deltaTime)
	case ElementTypeCheckbox:
		ui.ToPanel().update(deltaTime)
	}
}

func (ui *UI) hasInactiveParent() bool {
	for parent := ui.entity.Parent; parent != nil; parent = parent.Parent {
		if !parent.IsActive() {
			return true
		}
	}
	return false
}

func (ui *UI) captureExternalDeactivation() {
	if !ui.IsActive() && !ui.hasInactiveParent() && !ui.flags.locallyHidden() {
		ui.flags.setHidden()
	}
}

func (ui *UI) syncVisibility() {
	if ui.flags.locallyHidden() {
		// Removing an in-flow box changes row positions and the scroll range,
		// even when the next update would otherwise only request a scroll.
		if ui.IsActive() && ui.layout.Positioning() != PositioningAbsolute && ui.layout.Positioning() != PositioningFixed {
			if parent := FirstOnEntity(ui.entity.Parent); parent != nil && !parent.IsType(ElementTypeLabel) &&
				(parent.ToPanel().PanelData().cssViewport || parent.ToPanel().CSSDisplay() != CSSDisplayLegacy) {
				parent.SetDirty(DirtyTypeLayout)
			}
		}
		// SetActive(false), unlike Deactivate on an already-inactive entity,
		// clears the inherited activation marker. A locally hidden child must
		// stay hidden when its parent is shown again.
		ui.entity.SetActive(false)
		return
	}
	if !ui.hasInactiveParent() {
		ui.entity.Activate()
	}
}

func (ui *UI) syncVisibilitySubtree() {
	ui.syncVisibility()
	if !ui.IsActive() {
		return
	}
	for _, child := range ui.entity.Children {
		if childUI := FirstOnEntity(child); childUI != nil {
			childUI.syncVisibilitySubtree()
		}
	}
}

// SetCSSDisplayVisible updates only the CSS display layer. Application Hide
// state remains authoritative until Show is called by the application.
func (ui *UI) SetCSSDisplayVisible(visible bool) {
	ui.captureExternalDeactivation()
	if visible == !ui.flags.cssDisplayHidden() {
		return
	}
	if visible {
		ui.flags.resetCSSDisplayHidden()
	} else {
		ui.flags.setCSSDisplayHidden()
	}
	ui.syncVisibilitySubtree()
}

// SetCSSVisibilityVisible updates only the CSS visibility layer. It is kept
// separate from display so either property can independently hide an element.
func (ui *UI) SetCSSVisibilityVisible(visible bool) {
	ui.captureExternalDeactivation()
	if visible == !ui.flags.cssVisibilityHidden() {
		return
	}
	if visible {
		ui.flags.resetCSSVisibilityHidden()
	} else {
		ui.flags.setCSSVisibilityHidden()
	}
	ui.syncVisibilitySubtree()
}

func (ui *UI) Show() {
	defer tracing.NewRegion("UI.Show").End()
	if ui.IsActive() && !ui.flags.hidden() {
		return
	}
	ui.flags.resetHidden()
	ui.syncVisibilitySubtree()
}

func (ui *UI) Hide() {
	defer tracing.NewRegion("UI.Hide").End()
	if ui.flags.hidden() {
		return
	}
	ui.flags.setHidden()
	ui.syncVisibility()
}

func (ui *UI) SetVisibility(visible bool) {
	defer tracing.NewRegion("UI.ShowToggle").End()
	if visible {
		ui.Show()
	} else {
		ui.Hide()
	}
}

func (ui *UI) FindByName(name string) *UI {
	defer tracing.NewRegion("UI.FindByName").End()
	e := ui.entity.FindByName(name)
	if e != nil {
		return FirstOnEntity(e)
	}
	return nil
}

func (ui *UI) IsInFrontOf(other *UI) bool {
	defer tracing.NewFineRegion("UI.IsInFrontOf").End()
	if ui == other {
		return true
	}
	return ui.entity.Transform.WorldPosition().Z() >
		other.entity.Transform.WorldPosition().Z()
}

func (ui *UI) Clone(parent *engine.Entity) *UI {
	cpy := ui.man.Value().Add()
	switch ui.elmType {
	case ElementTypeLabel:
		ui.ToLabel().Clone(cpy.ToLabel())
	case ElementTypePanel:
		t := ui.ToPanel()
		cpy.ToPanel().Init(t.Background(), ElementTypePanel)
		// CSS borders allocate a solid texture even when the fill is
		// transparent. Cloning only the texture makes that fill opaque white.
		if t.HasBackground() {
			cpy.ToPanel().SetColor(t.Color())
		}
	case ElementTypeButton:
		t := ui.ToButton()
		cpy.ToButton().Init(ui.ToPanel().Background(), t.Label().Text())
	case ElementTypeCheckbox:
		cb := cpy.ToCheckbox()
		cb.Init()
		cb.SetRadio(ui.ToCheckbox().CheckboxData().radio)
		cb.SetCheckedWithoutEvent(ui.ToCheckbox().IsChecked())
	case ElementTypeImage:
		t := ui.ToImage()
		tData := t.ImageData()
		if len(tData.flipBook) > 0 {
			cpy.ToImage().InitFlipbook(tData.fps, tData.flipBook)
		} else if tData.spriteSheet.IsValid() {
			s, _ := tData.spriteSheet.ToJson()
			cpy.ToImage().InitSpriteSheet(tData.fps, ui.ToPanel().Background(), s)
		} else {
			bg := ui.ToPanel().Background()
			if bg != nil {
				cpy.ToImage().Init(bg)
			} else {
				slog.Error("failed to clone image UI: no texture source was available")
				cpy.ToImage().Init(nil)
			}
		}
	case ElementTypeInput:
		t := ui.ToInput()
		tData := t.InputData()
		cpyInput := cpy.ToInput()
		cpyInput.Init(tData.placeholder.Text())
		cpyInput.SetType(tData.inputType)
		cpyInput.SetRequired(tData.required)
		cpyInput.SetTextWithoutEvent(t.Text())
	case ElementTypeTextArea:
		t := ui.ToTextArea()
		tData := t.Data()
		cpyTextArea := cpy.ToTextArea()
		cpyTextArea.Init(tData.placeholder.Text())
		cpyTextArea.SetRequired(tData.required)
		cpyTextArea.SetTextWithoutEvent(t.Text())
	case ElementTypeProgressBar:
		t := ui.ToProgressBar()
		cpy.ToProgressBar().Init(t.data().fgPanel.Background(), ui.ToPanel().Background())
	case ElementTypeSelect:
		t := ui.ToSelect()
		cpy.ToSelect().Init(t.SelectData().text, t.SelectData().options)
	case ElementTypeSlider:
		cpy.ToSlider().Init()
	}
	cpy.SetDisabled(ui.IsDisabled())
	if parent != nil {
		panel := FirstPanelOnEntity(parent)
		if panel != nil {
			panel.AddChild(cpy)
		} else {
			cpy.entity.SetParent(parent)
		}
	}
	cpy.entity.Transform.Copy(ui.entity.Transform)
	cpy.SetDirty(DirtyTypeGenerated)
	return cpy
}

func (b uiBits) locallyHidden() bool {
	return b&(uiBitsHidden|uiBitsCSSDisplayHidden|uiBitsCSSVisibilityHidden|uiBitsDisclosureHidden|uiBitsDocumentHidden) != 0
}

// SetDocumentHidden suspends a document root independently of Show/Hide and
// CSS. Reconcile descendants on resume, including children added while hidden.
func (ui *UI) SetDocumentHidden(hidden bool) {
	if hidden == (ui.flags&uiBitsDocumentHidden != 0) {
		return
	}
	if hidden {
		ui.captureExternalDeactivation()
		ui.flags |= uiBitsDocumentHidden
	} else {
		ui.flags &^= uiBitsDocumentHidden
	}
	ui.syncVisibilitySubtree()
}

func (ui *UI) SetDisclosureHidden(hidden bool) {
	if hidden == (ui.flags&uiBitsDisclosureHidden != 0) {
		return
	}
	ui.captureExternalDeactivation()
	if hidden {
		ui.flags |= uiBitsDisclosureHidden
	} else {
		ui.flags &^= uiBitsDisclosureHidden
	}
	ui.syncVisibilitySubtree()
	if parent := ui.entity.Parent; parent != nil {
		if parentUI := FirstOnEntity(parent); parentUI != nil {
			parentUI.SetDirty(DirtyTypeLayout)
		}
	}
}
