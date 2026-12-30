/******************************************************************************/
/* ui.go                                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"log/slog"
	"os"
	"reflect"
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
	DirtyTypeParentColorChange
	DirtyTypeParentScissor
)

// parentDirtyType returns the dirty type a child takes when its parent
// becomes dirty with dirtyType.
func parentDirtyType(dirtyType DirtyType) DirtyType {
	switch dirtyType {
	case DirtyTypeLayout:
		return DirtyTypeParentLayout
	case DirtyTypeResize:
		return DirtyTypeParentResize
	case DirtyTypeGenerated:
		return DirtyTypeParentGenerated
	case DirtyTypeColorChange:
		return DirtyTypeParentColorChange
	case DirtyTypeScissor:
		return DirtyTypeParentScissor
	default:
		return dirtyType // already from a parent
	}
}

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
	// uiBitsHasPaint lets nativeLayout skip elements with CSS paint.
	// Elements keep their paint state until they are destroyed.
	uiBitsHasPaint
	// uiBitsTicking marks an element registered with Manager.addTicker. A
	// pooled UI that is reused starts without it, so a stale registration is
	// dropped instead of ticking the new element.
	uiBitsTicking
	// uiBitsQueued marks an element in its manager's change queue, so an
	// element that changes many times in a frame is queued once.
	uiBitsQueued
	// uiBitsParentLayout marks an element changed in a way its parent's
	// layout reads (its size, box edges, positioning, flex or grid placement,
	// text), so it must be laid out again from its parent (see
	// layoutStartFor). Layout clears it once the parent has placed the
	// element (see endClean).
	uiBitsParentLayout
	// uiBitsSizeChanged marks an element whose size, as a native
	// fit-content ancestor measures it (Panel.boundsChildren), may have
	// changed since it was last laid out.
	uiBitsSizeChanged
	// uiBitsLaidOutAbsolute records that the element was absolutely
	// positioned when it was last laid out. boundsChildren skips absolute
	// subtrees, so switching to or from absolute changes what fit-content
	// ancestors measure.
	uiBitsLaidOutAbsolute
	// uiBitsFullClean asks the manager to check the element's whole tree
	// for dirty elements when it takes the element from its change queue.
	// SetDontClean(false) sets it, since changes made to a tree that was not
	// being cleaned were dropped from the queue.
	uiBitsFullClean
	// uiBitsCollectedRoot marks an element the manager collected as a root
	// (Manager.itrRoots). Layout compares it with the element's parent to
	// notice an element that became, or stopped being, a root.
	uiBitsCollectedRoot
	// uiBitsUpdateQueued marks an element in its manager's update list (see
	// Manager.queueUpdates), so it is listed once however often it changes.
	uiBitsUpdateQueued
	// uiBitsTargeted marks an element in this frame's list of elements to
	// update (see Manager.updateTargets), so it is updated once however many
	// reasons it has. Set and cleared within one manager update.
	uiBitsTargeted
	// uiBitsLayoutTop marks the top of a subtree that was laid out or moved
	// earlier in the same frame, so a change inside it is not handled again.
	// Set and cleared within one manager update.
	uiBitsLayoutTop
	// uiBitsHitPending marks an element in its manager's hit index list of
	// elements that may have moved since the last frame that used the index
	// (see hitIndex).
	uiBitsHitPending
	// uiBitsHitMoved marks an element whose entry in its manager's hit index
	// grid is out of date, because it moved since the grid was packed (see
	// hitIndex).
	uiBitsHitMoved
	// uiBitsMoved marks an element whose offset changed outside layout since
	// it was last placed (see UI.offsetChanged). Layout places it again
	// without laying out anything else.
	uiBitsMoved
	// uiBitsUnderCursor marks an element that the hit index found may contain
	// the cursor, for the length of one manager update (see
	// UI.hoverMayChange).
	uiBitsUnderCursor
	// uiBitsPaintDirty marks an element in its manager's list of elements to
	// paint again (see UI.paintChanged), so it is listed once however often
	// it changes.
	uiBitsPaintDirty
)

// uiBitsEngaged are the pointer states that only an element's own update
// clears: it is hovered, held down or dragged, or the next press is not a
// miss to it (cantMiss). Elements with any of them are updated on every frame
// with pointer input, so they get their exit, release, click, drag and wheel
// events, which reach no other element (see Manager.engaged).
const uiBitsEngaged = uiBitsHovering | uiBitsIsDown | uiBitsIsRightDown | uiBitsDrag | uiBitsCantMiss

// uiChanges counts changes that can leave a UI tree needing Clean or its
// elements needing an update: an element was dirtied, scrolled, restyled,
// activated, deactivated or destroyed. Each manager compares it with the
// count it last handled, so frames where nothing changed skip per-element
// work. It is shared by all managers because rooted previews can place one
// manager's elements in another manager's tree.
var uiChanges atomic.Uint64

// noteChange records that ui changed and queues it for its manager's next
// update, unless ui is in a tree that Clean is laying out right now: that
// Clean handles the change itself (see endClean).
func (ui *UI) noteChange() {
	// A queued element has already signaled its manager. takeChanges
	// clears this bit before layout so later changes wake the next frame.
	if ui.flags&(uiBitsCleaning|uiBitsQueued) != 0 {
		return
	}
	if man := ui.man.Value(); man != nil {
		man.queueChange(ui)
	}
	uiChanges.Add(1)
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
	events           *[EventTypeEnd]events.Event // Allocated on first use, see Event.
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
	missWatch   missWatch // Why presses that are not on it update it, see setMissWatch.
	eventTypes  eventMask // Event types that may have handlers, see hasEvent.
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

// Entity activation remains public and some callers use it directly. Keep
// that path represented in the UI visibility layer so a later CSS refresh
// cannot accidentally undo an application-requested deactivation.
func (ui *UI) activated(link *paintLink) {
	ui.invalidateAbsoluteScroll()
	ui.flags.resetHidden()
	if rec := link.record; rec != nil {
		rec.show()
	} else if link.needsRestore {
		if ui.cssPaintOwner() == nil {
			ui.restoreNativePaint()
			link.needsRestore = false
		} else if man := ui.rootUI().man.Value(); man != nil {
			// Only the tree's painter can restore CSS order, clips and opacity.
			man.requestPaintRestore()
		}
	}
	ui.SetDirty(DirtyTypeLayout)
}

func (ui *UI) deactivated(link *paintLink) {
	ui.invalidateAbsoluteScroll()
	if !ui.flags.locallyHidden() && !ui.hasInactiveParent() {
		ui.flags.setHidden()
	}
	if rec := link.record; rec != nil {
		rec.hide()
		if rec.layer != nil {
			ui.paintChanged()
		}
	}
	ui.noteChange()
	ui.releaseTextCursor()
}

func (ui *UI) init(textureSize matrix.Vec2) {
	defer tracing.NewRegion("UI.init").End()
	if ui.postLayoutUpdate == nil {
		ui.postLayoutUpdate = func() {}
	}
	if ui.render == nil {
		ui.render = func() { ui.ExecuteEvent(EventTypeRender) }
	}
	ui.shaderData = &ShaderData{
		ShaderDataBase: rendering.NewShaderDataBase(),
	}
	ui.shaderData.Scissor = matrix.Vec4{-matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax, matrix.FloatMax}
	ui.entity.SetOwner(ui)
	ui.entity.AddNamedData(EntityDataName, ui)
	ui.textureSize = textureSize
	ui.layout.initialize(ui)
	// Window resizes are handled once per manager (Manager.onWindowResize).
	ui.entity.OnDestroy.Add(func() {
		ui.invalidateAbsoluteScroll()
		ui.noteChange()
		ui.paintStructureChanged()
		ui.flags &^= uiBitsHasPaint
		ui.shaderData.Destroy()
		ui.ExecuteEvent(EventTypeDestroy)
		ui.elmData = nil
		ui.postLayoutUpdate = nil
		ui.render = nil
		ui.layout.ui = nil
		ui.layout.Stylizer = nil
		for evtType := range EventTypeEnd {
			ui.clearEvent(evtType)
		}
		ui.eventTypes = 0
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
func (ui *UI) IsType(elmType ElementType) bool { return ui.elmType == elmType }
func (ui *UI) Type() ElementType               { return ui.elmType }

// ShaderData returns the element's shader data. Callers may write to it, so
// the element is painted again.
func (ui *UI) ShaderData() *ShaderData {
	ui.paintChanged()
	return ui.shaderData
}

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
		ui.flags |= uiBitsFullClean
		ui.noteChange()
	}
}

// Text cursors follow hover independently of keyboard focus and selection.
func (ui *UI) enterTextCursor() {
	if ui.IsDisabled() || !ui.IsActive() {
		return
	}
	if man := ui.man.Value(); man != nil {
		if man.Group.textCursor.Swap(ui) == nil {
			man.Host.Window.CursorIbeam()
		}
	}
}

// An obscured element can get an exit without ever receiving an enter.
func (ui *UI) releaseTextCursor() {
	if man := ui.man.Value(); man != nil && man.Group.textCursor.Load() == ui &&
		man.Group.textCursor.CompareAndSwap(ui, nil) {
		ui.Host().Window.CursorStandard()
		if !ui.IsActive() {
			ui.flags.resetHovering()
		}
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
		ui.releaseTextCursor()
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
	if ui.eventTypes&eventBit(evtType) == 0 {
		return false
	}
	evt := &ui.events[evtType]
	evt.Execute()
	return !evt.IsEmpty()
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
	return ui.Event(evtType).Add(evt)
}

func (ui *UI) RemoveEvent(evtType EventType, evtId events.Id) {
	if evtId != 0 && ui.eventTypes&eventBit(evtType) != 0 {
		ui.events[evtType].Remove(evtId)
	}
}

// Event returns the handlers of evtType for callers that change them
// directly.
func (ui *UI) Event(evtType EventType) *events.Event {
	if evtType == EventTypeMiss {
		// A press away from the element reaches its miss handlers, which may
		// act on any press, so the manager updates it on every press (see
		// AddStateMissEvent for handlers that do not need that).
		ui.setMissWatch(missWatchHandler, true)
	}
	return ui.handlers(evtType)
}

// handlers returns the handlers of evtType. Most elements have no handlers,
// so the handler table is kept out of the pooled UI, which every per-element
// pass reads, and is allocated here on first use.
func (ui *UI) handlers(evtType EventType) *events.Event {
	if ui.events == nil {
		ui.events = new([EventTypeEnd]events.Event)
	}
	// Handlers can be added through the returned pointer, so evtType is
	// marked now and stays marked when they are removed.
	ui.eventTypes |= eventBit(evtType)
	return &ui.events[evtType]
}

// hasEvent reports whether evtType has handlers. For event types that never
// had any it reads only ui.eventTypes.
func (ui *UI) hasEvent(evtType EventType) bool {
	return ui.eventTypes&eventBit(evtType) != 0 && !ui.events[evtType].IsEmpty()
}

// clearEvent removes every handler of evtType.
func (ui *UI) clearEvent(evtType EventType) {
	if ui.eventTypes&eventBit(evtType) != 0 {
		ui.events[evtType].Clear()
	}
}

// cleanDirty clears ui's dirty type and its move, once layout has placed it.
func (ui *UI) cleanDirty() {
	ui.dirtyType = DirtyTypeNone
	ui.flags &^= uiBitsMoved
}

func labelDirtyRequiresRender(dirtyType DirtyType) bool {
	switch dirtyType {
	case DirtyTypeResize, DirtyTypeGenerated,
		DirtyTypeParentResize, DirtyTypeParentGenerated:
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

type pendingStyleCache struct {
	source  LayoutStylizer
	pending PendingLayoutStylizer
}

func (ui *UI) pendingCache() *pendingStyleCache {
	if label, ok := ui.elmData.(*labelData); ok {
		return &label.pendingStyle
	}
	return &ui.elmData.innerPanelData().pendingStyle
}

func (ui *UI) pendingStylizer() (PendingLayoutStylizer, bool) {
	// Repeated interface assertions can allocate a runtime type cache in an
	// otherwise idle frame. Resolve the capability only on assignment changes.
	// The field is public and custom stylizers need not be comparable.
	src := ui.layout.Stylizer
	if ui.elmData == nil {
		pending, _ := src.(PendingLayoutStylizer)
		return pending, pending != nil && pending.HasPendingStyle()
	}
	cache := ui.pendingCache()
	if src != cache.source {
		pending, _ := src.(PendingLayoutStylizer)
		if src != nil && !reflect.ValueOf(src).Comparable() {
			*cache = pendingStyleCache{}
			return pending, pending != nil && pending.HasPendingStyle()
		}
		*cache = pendingStyleCache{source: src, pending: pending}
	}
	return cache.pending, cache.pending != nil && cache.pending.HasPendingStyle()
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
	// A change that needs no layout, such as a new color, must not replace
	// one from a parent that does.
	fromParent := ui.dirty() >= DirtyTypeParent && (dirtyRequiresLayout(dirtyType) || !dirtyRequiresLayout(ui.dirty()))
	if ui.dirtyType == DirtyTypeNone || fromParent || dirtyType == DirtyTypeGenerated ||
		(ui.dirtyType == DirtyTypeColorChange && dirtyRequiresLayout(dirtyType)) {
		ui.dirtyType = uint8(dirtyType)
		for i := 0; i < len(ui.entity.Children); i++ {
			if cui := FirstOnEntity(ui.entity.Children[i]); cui != nil {
				if cui.dirty() == DirtyTypeNone || cui.dirty() > DirtyTypeParent {
					cui.setDirtyInternal(parentDirtyType(ui.dirty()))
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
	ui.flags |= ui.layoutChangeBits(dirtyType)
	ui.noteChange()
	// Setters write paint values such as colors before they call SetDirty,
	// so paint picks them up this frame, even before layout runs again.
	ui.paintChanged()
}

// layoutChangeBits returns the flags that tell subtree layout how far a
// change of dirtyType to ui can reach (see layoutStartFor and layoutFrom).
func (ui *UI) layoutChangeBits(dirtyType DirtyType) uiBits {
	switch {
	case dirtyType == DirtyTypeColorChange:
		return 0
	case dirtyType == DirtyTypeGenerated && !ui.IsType(ElementTypeLabel):
		// A panel regenerates when its children or its fit mode change, or
		// when its parent re-places it. None of that is read by its parent,
		// and a size change that follows dirties it again as a resize. A
		// child added or removed outside layout changes what fit-content
		// ancestors measure, though.
		if ui.flags&uiBitsCleaning == 0 {
			return uiBitsSizeChanged
		}
		return 0
	case dirtyType == DirtyTypeResize || dirtyType == DirtyTypeGenerated:
		// A new size or box edges, or new text on a label.
		return uiBitsParentLayout | uiBitsSizeChanged
	default:
		return uiBitsParentLayout
	}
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

// Clean lays out the whole tree that ui belongs to, unless ui is set not to
// be cleaned (see SetDontClean).
func (ui *UI) Clean() {
	defer tracing.NewRegion("UI.Clean").End()
	if ui.flags.dontClean() {
		return
	}
	ui.rootUI().layoutTree(nil, false)
}

// layoutTree lays out top and every element below it, then queues them for
// an update by their managers; by is the manager laying out, or nil when
// Clean was called directly. Elements are laid out when one of them is dirty,
// or always with force, which layout sets when a change below top changed
// something top reads. When top is not a root, its ancestors are left
// alone: layoutTree reports what changed that they may read, for layoutFrom
// to decide whether to lay them out too. parentLayout means top changed in a
// way its parent's layout reads, such as its size or the last baseline a
// block parent takes from it. sizeChanged means a size that native
// fit-content ancestors measure may have changed (see Panel.boundsChildren).
func (top *UI) layoutTree(by *Manager, force bool) (parentLayout, sizeChanged bool) {
	scratch := cleanScratches.get()
	defer scratch.release()
	scratch.tree = appendUITree(append(scratch.tree, top), top.Entity())
	baseline, readsBaseline := top.flowBaseline()
	beginClean(scratch.tree)
	top.layoutElements(scratch, force)
	noteScrollWalks(scratch.tree)
	parentLayout, sizeChanged = endClean(scratch.tree)
	if by == nil {
		// A direct Clean can be followed by a draw before the next
		// pointer update. Place bars of hovered lists without dragging.
		for _, t := range scratch.tree {
			if t.flags.hovering() && t.IsActive() && t.IsValid() && !t.IsType(ElementTypeLabel) {
				t.ToPanel().placeScrollBars(false)
			}
		}
	}
	if after, _ := top.flowBaseline(); readsBaseline && after != baseline {
		parentLayout = true
	}
	queueElementUpdates(scratch.updatedElements(), by)
	return parentLayout, sizeChanged
}

// moveTree applies the moves and scrolls in top's subtree without laying
// anything out (see repositionElements), then queues the subtree for an
// update like layoutTree. It reports false, having changed nothing, when
// something in the subtree needs layout instead (see collectMoves).
func (top *UI) moveTree(by *Manager) bool {
	scratch := cleanScratches.get()
	defer scratch.release()
	scratch.tree = appendUITree(append(scratch.tree, top), top.Entity())
	if collectMoves(scratch) {
		return false
	}
	beginClean(scratch.tree)
	repositionElements(scratch)
	endClean(scratch.tree)
	queueElementUpdates(scratch.updatedElements(), by)
	return true
}

// layoutElements lays out scratch.tree, whose first element is top: it
// applies pending styles, then either moves, scrolls and repaints when
// nothing needs layout, or runs layout until the tree settles.
func (top *UI) layoutElements(scratch *cleanScratch, force bool) {
	var diagStart time.Time
	if uiDiagEnabled {
		diagStart = time.Now()
	}
	tree := scratch.tree
	for i := range tree {
		if stylizer, ok := tree[i].pendingStylizer(); ok {
			stylizer.ProcessPendingStyle(tree[i].Layout())
			tree[i].flags |= uiBitsPaintTarget
		}
	}
	if !force && !collectMoves(scratch) {
		repositionElements(scratch)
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
			preferred := tree[i].cssPreferredSize()
			tree[i].cleanDirty()
			tree[i].Layout().update()
			tree[i].postLayoutUpdate()
			after := tree[i].Layout().PixelSize()
			if tree[i].cssPreferredSize() != preferred {
				// A parent reads its children's preferred sizes without a
				// change flag (see isLayoutBoundary), and it was laid out
				// earlier in this pass, so it needs another pass to use the
				// new one.
				stabilized = false
			}
			if d := after.X() - before.X(); d > matrix.Float(maxDelta) {
				maxDelta = float32(d)
			} else if -d > matrix.Float(maxDelta) {
				maxDelta = float32(-d)
			}
			if d := after.Y() - before.Y(); d > matrix.Float(maxDelta) {
				maxDelta = float32(d)
			} else if -d > matrix.Float(maxDelta) {
				maxDelta = float32(-d)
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
			uiCleanDiag(top, tree, iterations, elapsed, stabilized)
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
		t.paintChanged()
	}
}

// cssPreferredSize returns ui's CSS size before its parent distributes space
// (see Panel.collectFlexItems), or zero for a label, which has none.
func (ui *UI) cssPreferredSize() matrix.Vec2 {
	if ui.IsType(ElementTypeLabel) {
		return matrix.Vec2{}
	}
	return ui.ToPanel().PanelData().cssPreferredSize
}

// collectMoves lists the moved elements and the scrollers of scratch.tree,
// and marks the elements dirty in a way that needs no layout, such as a new
// color, for a render. It reports true instead, stopping early, when the
// tree needs layout: an element has a pending style or is dirty in a way
// layout handles, or an element below a moved element or a scrolled child
// cannot simply move with it (see movesNeedLayout).
func collectMoves(scratch *cleanScratch) bool {
	for _, t := range scratch.tree {
		if _, ok := t.pendingStylizer(); ok {
			return true
		}
		if !t.IsActive() {
			continue
		}
		if dirtyRequiresLayout(t.dirty()) {
			return true
		}
		if t.dirty() != DirtyTypeNone {
			t.flags |= uiBitsPaintTarget
		}
		if t.flags&uiBitsScrollPending != 0 {
			scratch.scrollers = append(scratch.scrollers, t.ToPanel())
		}
		if t.flags&uiBitsMoved != 0 {
			scratch.moved = append(scratch.moved, t)
		}
	}
	return movesNeedLayout(scratch.tree, scratch.moved, scratch.scrollers)
}

// repositionElements finishes a tree that needs no layout: it places the
// moved elements again from their offsets, scrolls the scrollers' children,
// refreshes what depends on world positions below both, and renders the
// elements that changed.
func repositionElements(scratch *cleanScratch) {
	tree := scratch.tree
	if len(scratch.moved) > 0 || len(scratch.scrollers) > 0 {
		markLayoutChanged(tree)
	}
	// Place every moved element before refreshing below any of them, so one
	// moved inside another is refreshed at its new place.
	for _, u := range scratch.moved {
		layoutFloating(&u.layout)
	}
	for _, u := range scratch.moved {
		u.refreshMovedSubtree()
	}
	for _, panel := range scratch.scrollers {
		if panel.scrollChildren() {
			scratch.inPlace = append(scratch.inPlace, panel)
		}
	}
	scratch.collectUpdates()
	for _, t := range tree {
		t.cleanDirty()
	}
	renderPaintTargets(tree)
}

// renderPaintTargets renders the elements of tree marked as paint targets
// in the pass in progress, and clears the mark.
func renderPaintTargets(tree []*UI) {
	for _, t := range tree {
		if t.flags&uiBitsPaintTarget != 0 {
			t.flags &^= uiBitsPaintTarget
			if t.IsActive() {
				t.render()
				t.paintChanged()
			}
		}
	}
}

// cleanScratch is the reusable working memory of one Clean pass. Roots are
// cleaned on several UI workers at once, so each pass borrows its own.
type cleanScratch struct {
	tree      []*UI
	scrollers []*Panel
	moved     []*UI
	// inPlace are the scrollers whose content the renderer moves, and
	// updates the elements to update afterwards (see updatedElements).
	inPlace []*Panel
	updates []*UI
}

var cleanScratches scratchList[cleanScratch]

// release drops the element references, keeps the storage, and returns the
// scratch for the next pass.
func (s *cleanScratch) release() {
	clear(s.tree)
	clear(s.scrollers)
	clear(s.moved)
	clear(s.inPlace)
	clear(s.updates)
	s.tree, s.scrollers, s.moved = s.tree[:0], s.scrollers[:0], s.moved[:0]
	s.inPlace, s.updates = s.inPlace[:0], s.updates[:0]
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
// layout makes to them are not counted as new changes (see noteChange). An
// element that became or stopped being a root since its manager collected
// its elements makes the manager collect them again.
func beginClean(tree []*UI) {
	for _, t := range tree {
		t.flags |= uiBitsCleaning
		if t.entity.IsRoot() != (t.flags&uiBitsCollectedRoot != 0) {
			if man := t.man.Value(); man != nil {
				man.membersChanged.Store(true)
			}
		}
	}
}

// endClean clears the marks from beginClean. An element that still needs
// cleaning, such as a layout that did not settle, keeps its change flags and
// is queued again so the next manager update lays it out. The others drop
// the change flags that layout has now handled. endClean reports what changed
// that the ancestors of tree[0], the top, may read (see layoutTree).
func endClean(tree []*UI) (parentLayout, sizeChanged bool) {
	parentLayout = tree[0].flags&uiBitsParentLayout != 0
	for _, t := range tree {
		t.flags &^= uiBitsCleaning
		if t.needsClean() {
			sizeChanged = sizeChanged || t.flags&uiBitsSizeChanged != 0
			t.noteChange()
			continue
		}
		if !t.IsActive() {
			continue // not laid out, so its changes are still pending
		}
		absolute := t.layout.Positioning() == PositioningAbsolute
		if t.flags&uiBitsSizeChanged != 0 || absolute != (t.flags&uiBitsLaidOutAbsolute != 0) {
			sizeChanged = true
		}
		t.flags &^= uiBitsParentLayout | uiBitsSizeChanged | uiBitsLaidOutAbsolute
		if absolute {
			t.flags |= uiBitsLaidOutAbsolute
		}
	}
	return parentLayout, sizeChanged
}

// queueElementUpdates queues elems, such as a tree that was just laid out,
// for an update by their managers (see Manager.queueUpdates). by is the
// manager laying out; any other manager is told that it has work, since it
// may have already checked for changes this frame.
func queueElementUpdates(elems []*UI, by *Manager) {
	for start := 0; start < len(elems); {
		end := start + 1
		for end < len(elems) && elems[end].man == elems[start].man {
			end++
		}
		if man := elems[start].man.Value(); man != nil {
			man.queueUpdates(elems[start:end])
			if man != by {
				uiChanges.Add(1)
			}
		}
		start = end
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

func (ui *UI) childScissor() matrix.Vec4 {
	clip := ui.selfScissor()
	if ui.IsType(ElementTypeInput) && ui.ToPanel().Overflow() != OverflowVisible {
		clip = intersectClips(clip, ui.ToInput().contentBounds())
	}
	return clip
}

func (ui *UI) GenerateScissor() {
	pos := ui.entity.Transform.WorldPosition()
	size := ui.layout.PixelSize()
	bounds := matrix.Vec4{
		pos.X() - size.X()*0.5,
		pos.Y() - size.Y()*0.5,
		pos.X() + size.X()*0.5,
		pos.Y() + size.Y()*0.5,
	}
	if !ui.IsType(ElementTypeLabel) {
		outset := ui.ToPanel().OutlineOutset()
		bounds.SetX(bounds.X() - matrix.Float(outset))
		bounds.SetY(bounds.Y() - matrix.Float(outset))
		bounds.SetZ(bounds.Z() + matrix.Float(outset))
		bounds.SetW(bounds.W() + matrix.Float(outset))
	}
	// Clip to the nearest ancestor that clips, or else to the top of the UI
	// tree. A UI tree attached to a non-UI entity has nothing above it.
	if p := ui.parentUI(); p != nil {
		for p.ToPanel().PanelData().overflow == OverflowVisible {
			next := p.parentUI()
			if next == nil {
				break
			}
			p = next
		}
		if ui.IsType(ElementTypeLabel) && p.IsType(ElementTypeInput) {
			// The shifted label can draw past its own layout width.
			bounds = p.childScissor()
		} else {
			bounds = intersectClips(bounds, p.childScissor())
		}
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
	if ui.elmType == ElementTypeLabel {
		ld := ui.ToLabel().LabelData()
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
	if !ui.hasEvent(evtType) {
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
	// Resizing for a software keyboard can cancel the initiating contact.
	// Clear capture before the cursor moves back to its idle position.
	if cursor.Cancelled() {
		if ui.flags.isDown() && ui.IsType(ElementTypeButton) && !ui.IsDisabled() {
			ui.ToButton().applyTempColor(0.8)
		}
		ui.flags.resetIsDown()
		ui.flags.resetDrag()
		ui.flags.resetCantMiss()
	}
	// Layout can move elements under a still cursor, so hover is also
	// re-checked on frames where the manager saw a layout change.
	pos := ui.cursorPos(cursor)
	if ui.hoverMayChange(cursor) {
		ui.containedCheck(pos)
		if ui.IsDisabled() {
			return
		}
		if ui.flags.isDown() && !ui.flags.drag() {
			if ui.downPos.Distance(pos) > matrix.Float(dragThreshold(host.Window)) {
				ui.dragStartPos = ui.entity.Transform.WorldPosition()
				ui.flags.setDrag()
				// A passive ancestor also crosses the threshold. Only a
				// control that actually edits or drags can reserve the finger.
				if ui.hasEvent(EventTypeDragStart) || ui.IsType(ElementTypeInput) ||
					ui.IsType(ElementTypeTextArea) || ui.IsType(ElementTypeLabel) {
					host.Window.CaptureTouchDrag()
				}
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
					if ui.lastClick > 0 && rt-ui.lastClick < dblCLickTime && ui.hasEvent(EventTypeDoubleClick) {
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
	nav := &host.Window.Navigation
	if mouse.Scrolled() && ui.flags.hovering() || nav.Pending() && (nav.Owns(ui) || nav.Owner() == nil && ui.flags.hovering()) {
		if ui.IsDisabled() {
			return
		}
		ui.requestEvent(EventTypeScroll)
	}
}

// dragThreshold returns how far, in pixels, the cursor must move from where
// the button went down on an element before the press becomes a drag: a
// millimeter. A window that does not know its size in millimeters, such as
// a headless one, uses the 3 pixels a millimeter has at 96 DPI.
func dragThreshold(w *windowing.Window) float32 {
	wmm, hmm, _ := w.SizeMM()
	if wmm <= 0 || hmm <= 0 {
		return 3
	}
	return float32(max(windowing.DPI2PX(w.Width(), wmm, 1), windowing.DPI2PX(w.Height(), hmm, 1)))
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

// hoverMayChange reports whether ui's hover or drag state may have changed
// this frame: the cursor moved, or layout may have moved elements under it
// (see Manager.rehover). When its manager updates only some elements, an
// element that is not engaged and not under the cursor keeps its state, so it
// skips the hit test. A scroll then tests the few elements at the cursor, not
// every element it moved. (A press tests every element it updates, whether or
// not this reports true; see eventUpdates.)
func (ui *UI) hoverMayChange(cursor *hid.Cursor) bool {
	man := ui.man.Value()
	if !cursor.Moved() && (man == nil || !man.rehover) {
		return false
	}
	return man == nil || !man.updatingTargets || ui.flags&(uiBitsEngaged|uiBitsUnderCursor) != 0
}

func (ui *UI) cursorPos(cursor *hid.Cursor) matrix.Vec2 {
	defer tracing.NewFineRegion("UI.cursorPos").End()
	pos := cursor.Position()
	host := ui.Host()
	pos[matrix.Vx] -= matrix.Float(host.Window.Width()) * 0.5
	pos[matrix.Vy] -= matrix.Float(host.Window.Height()) * 0.5
	return pos
}

// containsCursor tests a pointer in UI space without changing hover state.
func (ui *UI) containsCursor(cp matrix.Vec2) bool {
	var contained bool
	if ui.cssPaintOwner() != nil {
		contained = ui.PaintContainsPoint(cp)
	} else {
		contained = ui.containsPoint(cp)
		if contained && ui.hasScissor() {
			contained = ui.shaderData.Scissor.ScreenAreaContains(cp.X(), cp.Y())
		}
	}
	if contained {
		w := ui.Host().Window
		if w.GameWidth() != w.Width() || w.GameHeight() != w.Height() {
			r := w.GameBounds()
			x, y := cp.X()+matrix.Float(w.Width())*0.5, matrix.Float(w.Height())*0.5-cp.Y()
			contained = x >= matrix.Float(r.Min.X) && x < matrix.Float(r.Max.X) && y >= matrix.Float(r.Min.Y) && y < matrix.Float(r.Max.Y)
		}
	}
	return contained
}

// containedCheck updates the hover state for the cursor at cp, in UI space
// (see cursorPos), and requests the enter, exit and move events.
func (ui *UI) containedCheck(cp matrix.Vec2) {
	defer tracing.NewFineRegion("UI.containedCheck").End()
	contained := ui.containsCursor(cp)
	if !ui.flags.hovering() && contained {
		ui.flags.setHovering()
		if ui.IsDisabled() {
			return
		}
		// Native widgets transfer hover to their interactive children. A CSS
		// parent stays hovered as the pointer moves across its descendants.
		if ui.requestEvent(EventTypeEnter) {
			ui.requestParentHover(EventTypeExit)
		}
		if windowing.HasDragData() && ui.requestEvent(EventTypeDropEnter) {
			ui.requestParentHover(EventTypeDropExit)
		}
	} else if ui.flags.hovering() && !contained {
		ui.flags.resetHovering()
		if ui.IsDisabled() {
			return
		}
		ui.requestEvent(EventTypeExit)
		// A native parent that yielded hover can now receive enter again.
		if ui.hasEvent(EventTypeEnter) {
			ui.requestParentHover(EventTypeEnter)
		}
		if windowing.HasDragData() {
			ui.requestEvent(EventTypeDropExit)
			if ui.hasEvent(EventTypeDropEnter) {
				ui.requestParentHover(EventTypeDropEnter)
			}
		}
	} else if ui.flags.hovering() && contained {
		if ui.IsDisabled() {
			return
		}
		ui.requestEvent(EventTypeMove)
	}
}

// containsPoint reports whether point, in UI space, lies inside the element's
// rectangle. Like Transform.ContainsPoint2D it ignores rotation, but it takes
// the size from layout instead of decomposing the world matrix.
func (ui *UI) containsPoint(point matrix.Vec2) bool {
	p, s := ui.entity.Transform.WorldPosition(), ui.layout.pixelSize
	return point.X() >= p.X()-s.X()*0.5 && point.X() <= p.X()+s.X()*0.5 &&
		point.Y() >= p.Y()-s.Y()*0.5 && point.Y() <= p.Y()+s.Y()*0.5
}

// The parent's worker owns its hover and button flags. Even checking whether
// the parent is disabled reads that same word. Let the group handle the
// transfer after both elements have tested the cursor.
func (ui *UI) requestParentHover(evtType EventType) {
	parent := ui.parentUI()
	if parent == nil || !parent.hasEvent(evtType) {
		return
	}
	// CSS ancestors keep ordinary hover, but yield drop hover to a child.
	if (evtType == EventTypeEnter || evtType == EventTypeExit) && parent.usesCSSHover() {
		return
	}
	if man := parent.man.Value(); man != nil {
		group := &man.Group
		group.lock.Lock()
		group.parentHover = append(group.parentHover, groupRequest{target: parent, eventType: evtType})
		group.lock.Unlock()
	} else if parent.canReceiveHoverTransfer(evtType) {
		parent.requestEvent(evtType)
	}
}

func (ui *UI) canReceiveHoverTransfer(evtType EventType) bool {
	if evtType == EventTypeEnter || evtType == EventTypeDropEnter {
		return ui.IsActive() && ui.flags.hovering()
	}
	return true
}

func (ui *UI) changed() {
	defer tracing.NewFineRegion("UI.changed").End()
	ui.ExecuteEvent(EventTypeChange)
}

func (ui *UI) layoutChanged(dirtyType DirtyType) {
	defer tracing.NewFineRegion("UI.layoutChanged").End()
	ui.SetDirty(dirtyType)
}

// absoluteScrollParent returns the panel whose scroll range depends on
// this element's offset and visibility.
func (ui *UI) absoluteScrollParent() *UI {
	if ui.layout.Positioning() == PositioningAbsolute {
		if parent := ui.parentUI(); parent != nil && parent.IsValid() && parent.IsType(ElementTypePanel) {
			p := parent.ToPanel()
			if p.PanelData().laidOutAbsoluteChildren && !p.isScrollBar(ui) {
				return parent
			}
		}
	}
	return nil
}

func (ui *UI) invalidateAbsoluteScroll() {
	if parent := ui.absoluteScrollParent(); parent != nil {
		parent.SetDirty(DirtyTypeLayout)
	}
}

// offsetChanged records a move (see UI.moveTree). Only a panel that scrolls
// absolute children reads their offsets during layout. During a layout pass,
// dirty the element so the pass that changed the offset places it again.
func (ui *UI) offsetChanged() {
	if ui.flags&uiBitsCleaning != 0 || ui.absoluteScrollParent() != nil {
		ui.layoutChanged(DirtyTypeLayout)
		return
	}
	ui.flags |= uiBitsMoved
	ui.noteChange()
}

// needsClean reports whether ui, not counting its children, needs its tree
// cleaned: it has a pending style, or it is active and dirty, moved or
// scrolled.
func (ui *UI) needsClean() bool {
	if ui.entity.IsDestroyed() {
		return false
	}
	if _, ok := ui.pendingStylizer(); ok {
		return true
	}
	return ui.IsActive() && (ui.dirtyType != DirtyTypeNone || ui.flags&(uiBitsScrollPending|uiBitsMoved) != 0)
}

// onlyMoved reports whether ui, which needs cleaning, only moved or scrolled
// its children since it was last laid out (see offsetChanged and
// Panel.invalidateScroll). Neither changes anything another element's layout
// reads, so ui's subtree can be moved without layout (see UI.moveTree).
func (ui *UI) onlyMoved() bool {
	if _, ok := ui.pendingStylizer(); ok {
		return false
	}
	return ui.dirtyType == DirtyTypeNone && ui.flags&(uiBitsParentLayout|uiBitsSizeChanged) == 0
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
	// Activating a parent already activates its inherited children.
	if !ui.IsActive() && !ui.hasInactiveParent() {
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
	// Copy scales the transform outside of layout, resizing the copy and the
	// children its Init created.
	cpy.entity.Transform.Copy(ui.entity.Transform)
	cpy.SyncPixelSizes()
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
