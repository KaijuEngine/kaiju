/******************************************************************************/
/* ui_manager.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"weak"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type Manager struct {
	cleanup                    runtime.Cleanup
	native                     nativePaint
	timelineMu                 sync.Mutex
	timelines, timelineScratch []StyleTimeline
	paint                      paintStore
	modal, backdrop            *UI
	modalLayerChanged          bool
	Host                       *engine.Host
	Group                      Group
	pools                      pooling.AtomicPoolGroup[UI] // Parallel layout roots can allocate controls such as scrollbars.
	itrRoots                   []*UI
	itrAll                     []*UI
	updateId                   engine.UpdateId
	skipUpdate                 int
	pendingDisable             int
	listenerWindow             weak.Pointer[windowing.Window]
	resizeEvtId, scaleEvtId    events.Id
	rootBGColor                matrix.Color
	windowResized              bool
	windowMinimized            bool
	// membersChanged is set when an element is added or removed, or becomes
	// or stops being a root, so the next update collects itrRoots and itrAll
	// again.
	membersChanged atomic.Bool
	// layoutChanged is set by UI.Clean (possibly on a worker) whenever layout
	// or scrolling may have moved elements. update turns it into rehover.
	layoutChanged atomic.Bool
	// rehover makes this frame's element updates re-run hover checks even
	// though the cursor did not move.
	rehover bool
	// updatingTargets is set while this frame's update covers only some
	// elements (see updateTargets), whose hover checks are then limited to
	// the elements engaged or under the cursor (see UI.hoverMayChange).
	updatingTargets bool
	// seenChanges is the uiChanges count this manager last handled.
	seenChanges uint64
	// changes are the elements changed since the last update (see
	// UI.noteChange); changeWork holds the ones being handled.
	changeMu            sync.Mutex
	changes, changeWork []*UI
	// layoutStarts are the subtrees this update lays out, grouped by tree:
	// the starts of run i are layoutStarts[layoutRuns[i]:layoutRuns[i+1]].
	layoutStarts []layoutStart
	layoutRuns   []int
	// updates are the elements laid out or changed since the last update,
	// which the next update must update (see queueUpdates). hits finds the
	// elements under the cursor; updateMu also guards it.
	updateMu            sync.Mutex
	updates, updateWork []*UI
	hits                hitIndex
	// targets are the elements this frame updates when it does not update
	// every element (see updateTargets).
	targets []*UI
	// itrOrder holds, by pool slot (see UI.poolSlot), each element's index in
	// itrAll, the order targets are updated in.
	itrOrder []int32
	// engaged lists, per update chunk, the elements that were hovered, held
	// down or dragged after their last update (see uiBitsEngaged).
	engaged [][]*UI
	// Workers queue panels here because each scrollbar is itself an element
	// that another worker may be updating.
	scrollMu     sync.Mutex
	scrollPanels []*Panel
	// missWatchers are the elements that a press updates wherever it is,
	// because their miss handlers may act on it (see miss_watch.go). The
	// list may still hold elements that lost their reason since the last
	// press, which drops them (see appendMissWatchers).
	missMu       sync.Mutex
	missWatchers []*UI
	// holders follow the pointer while the left button is held, in a way
	// their engaged flags do not record (see holdPointer).
	holdMu  sync.Mutex
	holders []*UI
	// fullUpdates makes every frame update every element, as frames with
	// pointer input did before targeted updates. Tests set it to check that
	// targeted updates behave exactly like full ones.
	fullUpdates bool
	// yielded are native parents that gave their hover to a child and got
	// it back, to check again on the next hover update (see
	// UI.recheckHover).
	yieldMu sync.Mutex
	yielded []*UI
	// tickers are elements that need an update every frame even when nothing
	// changed and there is no input, such as animated images. The focused
	// element is updated on those frames too (see updateIdle).
	tickMu  sync.Mutex
	tickers []*UI
	// Per-frame scheduling state. The function values are bound once (see
	// bindFrameFuncs) so handing them to the thread pool does not allocate.
	cleanJob, updateJob concurrent.RangeJob
	frameDelta          float64
	runLayoutsFn        func(start, end, chunk int)
	updateAllFn         func(start, end, chunk int)
	updateTargetsFn     func(start, end, chunk int)
	indexHitsFn         func(start, end, chunk int)
	compareItrOrderFn   func(a, b *UI) int
	collectElementFn    func(elm *UI)
	updatePaintFn       func()
}

// elementsPerChunk is how many elements a worker updates per scheduled chunk.
// Per-element work is small, so larger chunks keep scheduling cost low.
const elementsPerChunk = 128

// RootBackgroundColor is the opaque backdrop that the top of the UI tree
// composites against when computing calculated ("used") colors for halo-free
// font rendering. It is the color a root-level transparent element resolves to.
// Defaults to opaque black; a zero (fully transparent) value is treated as
// opaque black so the calculated-color chain is always grounded on an opaque
// backdrop.
func (man *Manager) RootBackgroundColor() matrix.Color {
	if man.rootBGColor.A() <= 0 {
		return matrix.ColorBlack()
	}
	return man.rootBGColor
}

// SetRootBackgroundColor overrides the backdrop used for calculated colors and
// re-renders the root elements so the new value propagates down the tree.
func (man *Manager) SetRootBackgroundColor(c matrix.Color) {
	if man.rootBGColor.Equals(c) {
		return
	}
	man.rootBGColor = c
	man.pools.Each(func(elm *UI) {
		if elm.IsValid() && elm.entity.IsRoot() {
			elm.SetDirty(DirtyTypeColorChange)
		}
	})
}

func (man *Manager) update(deltaTime float64) {
	defer tracing.NewRegion("ui.Manager.update").End()
	if man.windowMinimized || (man.skipUpdate > 0 && !man.windowResized) {
		return
	}
	man.bindFrameFuncs()
	man.tickStyleTimelines(deltaTime)
	threads := man.Host.UIThreads()
	// Layout can only go stale after a change, so frames without one skip
	// it. Layout runs first, so the element updates see settled positions.
	changed := man.claimChanges()
	if changed {
		man.layoutChanges(threads)
	}
	if man.membersChanged.Load() && man.membersChanged.Swap(false) {
		man.collectElements()
		man.native.marks.structure.Store(true)
	}
	if man.windowResized || man.modalLayerChanged {
		man.native.marks.structure.Store(true)
	}
	man.rehover = man.layoutChanged.Swap(false) || man.windowResized || man.modalLayerChanged
	man.frameDelta = deltaTime
	input := man.readPointerInput()
	man.updatingTargets = false
	switch {
	case man.updatesEveryElement(input):
		man.updateAll(threads)
	case changed || man.rehover || input.moved || input.buttons():
		man.updatingTargets = true
		man.updateTargets(threads, input)
	default:
		man.updateIdle()
	}
	// All element workers have joined. Apply visibility and position changes
	// before this frame's input dispatch and paint.
	// A child cannot clear its parent's hover while the parent updates.
	man.yieldMu.Lock()
	for _, parent := range man.yielded {
		parent.flags.resetHovering()
	}
	man.yieldMu.Unlock()
	for _, panel := range man.scrollPanels {
		panel.updateScrollBars()
	}
	man.scrollPanels = klib.WipeSlice(man.scrollPanels)
	if input.pressed {
		man.Group.dragSource = man.pressedDragSource()
	}
	if input.released {
		man.Group.dragSource = nil
		man.releaseHolders()
	}
	// Rooted previews can attach elements from another manager. Finish layout
	// and input for every manager before capturing the shared paint tree.
	if man.Host.HasRenderer() {
		man.Host.RunAfterUI(man.updatePaintFn)
	} else if !man.native.headless {
		// Nothing paints, so drop the paint marks instead of keeping them.
		man.native.marks.discard()
	}
	man.modalLayerChanged = false
	man.windowResized = false
}

// claimChanges reports whether any UI changed since this manager last
// handled changes (see uiChanges). Changes made after the check are handled
// next frame.
func (man *Manager) claimChanges() bool {
	now := uiChanges.Load()
	if now == man.seenChanges {
		return false
	}
	man.seenChanges = now
	return true
}

// pointerInput is what the pointer did this frame, as the element updates
// read it (see UI.eventUpdates). The left button is the cursor's, which
// touch and stylus input press too.
type pointerInput struct {
	moved                       bool // the cursor moved
	pressed, held, released     bool // the left button went down, stayed down or came up
	rightPressed, rightReleased bool
	scrolled                    bool // the wheel turned
}

// readPointerInput returns this frame's pointer input.
func (man *Manager) readPointerInput() pointerInput {
	w := man.Host.Window
	if w == nil {
		return pointerInput{}
	}
	cursor, mouse := &w.Cursor, &w.Mouse
	// Cancellation must also wake holders and release capture. Only a
	// real release may dispatch a click in eventUpdates.
	return pointerInput{
		moved:         cursor.Moved(),
		pressed:       cursor.Pressed(),
		held:          cursor.Held(),
		released:      cursor.Released() || cursor.Cancelled(),
		rightPressed:  mouse.Pressed(hid.MouseButtonRight),
		rightReleased: mouse.Released(hid.MouseButtonRight),
		scrolled:      mouse.Scrolled() || w.Navigation.Pending(),
	}
}

// buttons reports whether a button went down, stayed down or came up, or the
// wheel turned.
func (in pointerInput) buttons() bool {
	return in.pressed || in.held || in.released || in.rightPressed || in.rightReleased || in.scrolled
}

// probes reports whether elements check this frame whether the cursor is over
// them: the cursor moved, or a button went down, which makes every element
// check even when the cursor is still (see UI.eventUpdates).
func (in pointerInput) probes() bool { return in.moved || in.pressed || in.rightPressed }

// cursorPos returns the cursor in UI space (see UI.cursorPos) and whether it
// is inside the window.
func (man *Manager) cursorPos() (matrix.Vec2, bool) {
	w := man.Host.Window
	pos := w.Cursor.Position()
	width, height := matrix.Float(w.Width()), matrix.Float(w.Height())
	inside := pos.X() >= 0 && pos.Y() >= 0 && pos.X() <= width && pos.Y() <= height
	r := w.GameBounds()
	if r.Dx() != w.Width() || r.Dy() != w.Height() {
		inside = pos.X() >= matrix.Float(r.Min.X) && pos.X() < matrix.Float(r.Max.X) && height-pos.Y() >= matrix.Float(r.Min.Y) && height-pos.Y() < matrix.Float(r.Max.Y)
	}
	return matrix.Vec2{pos.X() - width*0.5, pos.Y() - height*0.5}, inside
}

// updatesEveryElement reports whether this frame must update every element:
// when a new window size or modal layer can change what every element
// contains; when elements check whether the cursor is over them while it is
// outside the window, which the hit index does not cover; and always while
// tests ask for it (see fullUpdates).
func (man *Manager) updatesEveryElement(in pointerInput) bool {
	if man.windowResized || man.modalLayerChanged || man.fullUpdates {
		return true
	}
	if man.Host.Window == nil || !in.probes() {
		return false
	}
	_, inside := man.cursorPos()
	return !inside
}

// updateAll updates every element, which covers the queued updates and the
// hover rechecks too.
func (man *Manager) updateAll(threads *concurrent.Threads) {
	man.takeUpdates()
	man.yieldMu.Lock()
	man.yielded = klib.WipeSlice(man.yielded)
	man.yieldMu.Unlock()
	man.resetEngaged(threads.ThreadCount())
	// Only a full update needs to check the whole manager. Layout may
	// have reactivated an element since the last frame.
	if !slices.ContainsFunc(man.itrAll, (*UI).IsActive) {
		return
	}
	man.updateJob.Run(threads, len(man.itrAll), elementsPerChunk, man.updateAllFn)
}

// updateTargets updates only the elements that can have something to do this
// frame:
//
//   - the elements laid out or changed since the last update;
//   - the focused element and the tickers, which have timers;
//   - the engaged elements (see uiBitsEngaged), which may lose their hover
//     and are the only ones that releases, the wheel and drags reach;
//   - the parents whose hover a child gave back;
//   - the elements under the cursor (see hitIndex) when elements check
//     whether it is over them: it moved, a button went down, or layout
//     moved elements;
//   - on a left press, which is a miss to every element it is not on, the
//     elements whose miss handlers may act on it (see miss_watch.go);
//   - on frames with button input, the elements that follow the pointer
//     while the left button is held (see holdPointer).
//
// Any other element is where it was at its last update and so is the
// cursor over it, and no input this frame reaches it, so its update would
// change nothing. The targets are updated in the order of itrAll,
// like a full update, so the events they request reach the group in the
// same order: among elements at the same depth, the first to request a click
// is the one that gets it.
func (man *Manager) updateTargets(threads *concurrent.Threads, in pointerInput) {
	targets := man.targets
	if in.scrolled && man.Host.Window != nil {
		if owner, ok := man.Host.Window.Navigation.Owner().(*UI); ok && owner.man.Value() == man {
			targets = addTarget(targets, owner)
		}
	}
	if in.pressed {
		// First, while no element is targeted (see appendMissWatchers).
		targets = man.appendMissWatchers(targets)
	}
	for _, elm := range man.takeUpdates() {
		targets = addTarget(targets, elm)
	}
	if focus := man.Group.focus; focus != nil {
		targets = addTarget(targets, focus)
	}
	man.tickMu.Lock()
	for _, t := range man.liveTickers() {
		targets = addTarget(targets, t)
	}
	man.tickMu.Unlock()
	for _, engaged := range man.engaged {
		for _, elm := range engaged {
			targets = addTarget(targets, elm)
		}
	}
	man.yieldMu.Lock()
	for _, elm := range man.yielded {
		targets = addTarget(targets, elm)
	}
	man.yielded = klib.WipeSlice(man.yielded)
	man.yieldMu.Unlock()
	if in.buttons() {
		man.holdMu.Lock()
		for _, elm := range man.holders {
			targets = addTarget(targets, elm)
		}
		man.holdMu.Unlock()
	}
	if in.probes() || man.rehover {
		targets = man.appendUnderCursor(threads, targets)
	}
	slices.SortFunc(targets, man.compareItrOrderFn)
	man.targets = targets
	man.resetEngaged(threads.ThreadCount())
	man.updateJob.Run(threads, len(targets), elementsPerChunk, man.updateTargetsFn)
	for _, elm := range targets {
		elm.flags &^= uiBitsTargeted | uiBitsUnderCursor
	}
	man.targets = klib.WipeSlice(targets)
}

// Skip inactive elements before sorting and dispatch. updateFromManager
// would return immediately, and activation queues a fresh update.
func addTarget(targets []*UI, elm *UI) []*UI {
	if elm.flags&uiBitsTargeted != 0 || !elm.IsValid() || elm.entity.IsDestroyed() || !elm.IsActive() {
		return targets
	}
	elm.flags |= uiBitsTargeted
	return append(targets, elm)
}

// appendUnderCursor appends to targets the elements that may contain the
// cursor, marked with uiBitsUnderCursor, building the hit index first if it
// is missing or was built for another window size.
func (man *Manager) appendUnderCursor(threads *concurrent.Threads, targets []*UI) []*UI {
	pos, _ := man.cursorPos()
	w := man.Host.Window
	width, height := matrix.Float(w.GameWidth()), matrix.Float(w.GameHeight())
	man.updateMu.Lock()
	defer man.updateMu.Unlock()
	if !man.hits.current(float32(width), float32(height)) {
		man.hits.build(man, threads, float32(width), float32(height))
	}
	return man.hits.appendAt(pos, targets)
}

// holdPointer makes elm update on every frame with button input until the
// left button comes up, the frame it comes up included. Elements call it
// from a down handler for state that follows the pointer while the button is
// held and that their engaged flags (see uiBitsEngaged) do not keep, such as
// a scroll bar drag, which the scroll bar's panel ends on release.
func (man *Manager) holdPointer(elm *UI) {
	man.holdMu.Lock()
	defer man.holdMu.Unlock()
	if !slices.Contains(man.holders, elm) {
		man.holders = append(man.holders, elm)
	}
}

// releaseHolders forgets the elements given to holdPointer, once they were
// updated on the frame the left button came up.
func (man *Manager) releaseHolders() {
	man.holdMu.Lock()
	defer man.holdMu.Unlock()
	man.holders = klib.WipeSlice(man.holders)
}

// itrIndex returns elm's index in itrAll. An element collected after
// itrAll, which update never targets, sorts last.
func (man *Manager) itrIndex(elm *UI) int32 {
	if slot := elm.poolSlot(); slot < len(man.itrOrder) {
		return man.itrOrder[slot]
	}
	return math.MaxInt32
}

// poolSlot returns the index of elm's place across its manager's pools.
func (elm *UI) poolSlot() int {
	return elm.poolId*pooling.ElementsInPool + int(elm.id)
}

// queueUpdates queues elems, which man owns, for an update on the next frame
// and notes in the hit index that they may have moved.
func (man *Manager) queueUpdates(elems []*UI) {
	man.updateMu.Lock()
	defer man.updateMu.Unlock()
	for _, elm := range elems {
		if elm.flags&uiBitsUpdateQueued == 0 {
			elm.flags |= uiBitsUpdateQueued
			man.updates = append(man.updates, elm)
		}
		man.hits.noteMoved(elm)
	}
}

// takeUpdates returns the elements queued for an update and empties the
// queue. The slice is reused by the next call.
func (man *Manager) takeUpdates() []*UI {
	man.updateMu.Lock()
	defer man.updateMu.Unlock()
	taken := man.updates
	man.updates = klib.WipeSlice(man.updateWork)
	man.updateWork = taken
	for _, elm := range taken {
		elm.flags &^= uiBitsUpdateQueued
	}
	return taken
}

// updateIdle runs on frames with no change and no pointer input. Every other
// element's update would do nothing, so only the elements with timers run:
// the focused element (a text caret blinks) and the registered tickers. The
// engaged lists are kept from the last update, since hover cannot change
// without input or a layout change.
func (man *Manager) updateIdle() {
	if focus := man.Group.focus; focus != nil {
		focus.updateFromManager(man.frameDelta)
	}
	man.tickMu.Lock()
	defer man.tickMu.Unlock()
	for _, t := range man.liveTickers() {
		if t != man.Group.focus {
			t.updateFromManager(man.frameDelta)
		}
	}
}

// liveTickers drops the tickers that were destroyed, or whose pooled UI was
// reused, and returns the others. Call it with tickMu held.
func (man *Manager) liveTickers() []*UI {
	live := man.tickers[:0]
	for _, t := range man.tickers {
		if t.flags&uiBitsTicking != 0 && t.IsValid() && !t.entity.IsDestroyed() {
			live = append(live, t)
		}
	}
	clear(man.tickers[len(live):])
	man.tickers = live
	return live
}

// addTicker makes elm update every frame, even when the UI is idle. Elements
// stay registered until they are destroyed.
func (man *Manager) addTicker(elm *UI) {
	man.tickMu.Lock()
	defer man.tickMu.Unlock()
	elm.flags |= uiBitsTicking
	if !slices.Contains(man.tickers, elm) {
		man.tickers = append(man.tickers, elm)
	}
}

// bindFrameFuncs creates, once, the function values that update hands to the
// thread pool and the host every frame, so scheduling them does not allocate.
func (man *Manager) bindFrameFuncs() {
	if man.updatePaintFn != nil {
		return
	}
	man.runLayoutsFn = man.runLayouts
	man.updateAllFn = func(start, end, chunk int) {
		man.updateElements(man.itrAll[start:end], chunk)
	}
	man.updateTargetsFn = func(start, end, chunk int) {
		man.updateElements(man.targets[start:end], chunk)
	}
	man.indexHitsFn = func(start, end, chunk int) {
		man.hits.collect(man.itrAll[start:end], chunk)
	}
	man.compareItrOrderFn = func(a, b *UI) int {
		return cmp.Compare(man.itrIndex(a), man.itrIndex(b))
	}
	man.collectElementFn = man.collectElement
	man.updatePaintFn = man.updatePaint
}

// collectElements fills itrRoots with the live root elements and itrAll with
// every live element, children first and roots last, and records each
// element's index in itrAll (see itrIndex).
func (man *Manager) collectElements() {
	man.itrRoots = klib.WipeSlice(man.itrRoots)
	man.itrAll = klib.WipeSlice(man.itrAll)
	man.pools.Each(man.collectElementFn)
	man.itrAll = append(man.itrAll, man.itrRoots...)
	slots := man.pools.Count() * pooling.ElementsInPool
	man.itrOrder = slices.Grow(man.itrOrder[:0], slots)[:slots]
	for i, elm := range man.itrAll {
		man.itrOrder[elm.poolSlot()] = int32(i)
	}
}

func (man *Manager) collectElement(elm *UI) {
	if elm.entity.IsDestroyed() {
		return
	}
	if elm.entity.IsRoot() {
		elm.flags |= uiBitsCollectedRoot
		man.itrRoots = append(man.itrRoots, elm)
	} else {
		elm.flags &^= uiBitsCollectedRoot
		man.itrAll = append(man.itrAll, elm)
	}
}

// updateElements updates elems as update chunk chunk and lists the ones
// left engaged.
func (man *Manager) updateElements(elems []*UI, chunk int) {
	engaged := man.engaged[chunk]
	for _, elm := range elems {
		elm.updateFromManager(man.frameDelta)
		if elm.flags&uiBitsEngaged != 0 {
			engaged = append(engaged, elm)
		}
	}
	man.engaged[chunk] = engaged
}

// resetEngaged empties the per-chunk engaged lists, keeping their storage.
// RangeJob chunk indexes stay below max(1, threadCount).
func (man *Manager) resetEngaged(threadCount int) {
	count := max(1, threadCount)
	if len(man.engaged) != count {
		man.engaged = make([][]*UI, count)
		return
	}
	for i := range man.engaged {
		man.engaged[i] = klib.WipeSlice(man.engaged[i])
	}
}

// Hovered returns the elements with a background that the cursor is over.
// Every hovered element is engaged, so this filters the engaged lists. They
// change only when elements update, so elements deactivated or destroyed
// since then are left out here.
// The list is newly allocated; AnyHovered answers whether it is empty
// without building it.
func (man *Manager) Hovered() []*UI {
	defer tracing.NewRegion("ui.Manager.Hovered").End()
	count := 0
	for i := range man.engaged {
		count += len(man.engaged[i])
	}
	return man.appendHovered(make([]*UI, 0, count))
}

// AnyHovered reports whether the cursor is over an element with a
// background, that is whether Hovered would return any element.
func (man *Manager) AnyHovered() bool {
	for i := range man.engaged {
		for _, e := range man.engaged[i] {
			if e.hoveredWithBackground() {
				return true
			}
		}
	}
	return false
}

// Choose the drag source where the press landed. By the time the cursor
// crosses the drag threshold it may be over a different, higher panel.
// A draggable element can be transparent, but cannot drag through a panel
// that blocked the original press.
func (man *Manager) pressedDragSource() *UI {
	var top *UI
	for _, chunk := range man.engaged {
		for _, e := range chunk {
			if !e.flags.hovering() || (top != nil && !e.IsInFrontOf(top)) {
				continue
			}
			if (e.flags.isDown() && e.hasEvent(EventTypeDragStart)) ||
				(e.hoveredWithBackground() && !e.ToPanel().PanelData().flags.allowClickThrough()) {
				top = e
			}
		}
	}
	return top
}

// appendHovered appends the elements Hovered returns to dst, so callers that
// run every frame can reuse their slice.
func (man *Manager) appendHovered(dst []*UI) []*UI {
	for i := range man.engaged {
		for _, e := range man.engaged[i] {
			if e.hoveredWithBackground() {
				dst = append(dst, e)
			}
		}
	}
	return dst
}

// hoveredWithBackground reports whether e is a live, shown element with a
// background that the cursor is over.
func (e *UI) hoveredWithBackground() bool {
	return e.IsValid() && !e.entity.IsDestroyed() && e.IsActive() && e.flags.hovering() &&
		!e.IsType(ElementTypeLabel) && e.ToPanel().Background() != nil
}

func (man *Manager) Init(host *engine.Host) {
	defer tracing.NewRegion("ui.Manager.Init").End()
	man.Host = host
	man.native.manager = paintManagerIDs.Add(1)
	wMan := weak.Make(man)
	if build.Ai_driver {
		registerHUDManager(man)
	}
	man.updateId = host.UIUpdater.AddUpdate(func(deltaTime float64) {
		if m := wMan.Value(); m != nil {
			m.update(deltaTime)
		}
	})
	man.Group.Attach(man.Host)
	man.Group.SetThreaded()
	man.listenerWindow = weak.Make(host.Window)
	man.resizeEvtId = host.Window.OnResize.Add(func() {
		if m := wMan.Value(); m != nil && m.Host != nil && m.listenerWindow.Value() == m.Host.Window {
			m.onWindowResize()
		}
	})
	man.scaleEvtId = host.Window.OnDisplayScaleChanged.Add(func() {
		if m := wMan.Value(); m != nil && m.Host != nil && m.listenerWindow.Value() == m.Host.Window {
			m.refreshScale()
		}
	})
	type manCleanup struct {
		host              weak.Pointer[engine.Host]
		win               weak.Pointer[windowing.Window]
		updateId          engine.UpdateId
		resizeId, scaleId events.Id
		groupUpdateId     engine.UpdateId
	}
	clean := manCleanup{weak.Make(host), man.listenerWindow,
		man.updateId, man.resizeEvtId, man.scaleEvtId, man.Group.updateId}
	man.cleanup = runtime.AddCleanup(man, func(c manCleanup) {
		h := c.host.Value()
		if h == nil {
			return
		}
		// Window events belong to the host. Cleanups can run concurrently
		// with other listeners being added, removed or called.
		h.RunOnMainThread(func() {
			h.UIUpdater.RemoveUpdate(&c.updateId)
			h.UILateUpdater.RemoveUpdate(&c.groupUpdateId)
			if w := c.win.Value(); w != nil {
				w.OnResize.Remove(c.resizeId)
				w.OnDisplayScaleChanged.Remove(c.scaleId)
			}
		})
	}, clean)
}

// onWindowResize marks every element for re-layout and makes text inputs
// re-render. One manager-level handler replaces a window callback per element.
func (man *Manager) onWindowResize() {
	man.windowResized = true
	man.windowMinimized = man.Host.Window.IsMinimized()
	var areas []*TextArea
	man.pools.Each(func(elm *UI) {
		if !elm.IsValid() || elm.entity.IsDestroyed() {
			return
		}
		elm.SetDirty(DirtyTypeResize)
		switch elm.Type() {
		case ElementTypeInput:
			// The labels inside an input don't always re-render on minor
			// events; a full window resize needs them to.
			elm.ToInput().forceLabelAndPlaceholderRerender()
		case ElementTypeTextArea:
			areas = append(areas, elm.ToTextArea())
		}
	})
	// Refreshing virtual rows can allocate UI elements, so do it outside Each.
	for _, ta := range areas {
		ta.forceLabelAndPlaceholderRerender()
	}
}

func (man *Manager) refreshScale() {
	man.windowResized = true
	size := man.Host.Window.ScalePixels(rendering.BaseFontEMSize)
	var areas []*TextArea
	man.pools.Each(func(elm *UI) {
		if !elm.IsValid() || elm.entity.IsDestroyed() {
			return
		}
		if elm.entity.IsRoot() {
			elm.SetDirty(DirtyTypeResize)
		}
		switch elm.Type() {
		case ElementTypeLabel:
			label := elm.ToLabel()
			if label.LabelData().defaultFontSize {
				label.setFontSize(size, true)
			}
		case ElementTypeTextArea:
			ta := elm.ToTextArea()
			if ta.Data().placeholder.LabelData().defaultFontSize {
				areas = append(areas, ta)
			}
		}
	})
	// Refreshing virtual rows can allocate UI elements, so do it outside Each.
	for _, ta := range areas {
		ta.Data().fontSize = size
		ta.applyHeightMode()
		ta.refreshRowStyle()
	}
}

func (man *Manager) Clear() {
	if owner := man.Group.textCursor.Load(); owner != nil {
		owner.releaseTextCursor()
	}
	man.clearPaint()
	defer tracing.NewRegion("ui.Manager.Clear").End()
	man.pools.Each(func(ui *UI) { man.Host.DestroyEntity(ui.Entity()) })
	// Clearing the pools shouldn't be needed as destroying the entities
	// will remove the entry from the pool
}

// Shutdown synchronously detaches the Manager from its host: removes its
// update from UIUpdater, detaches its Group from UILateUpdater, and removes
// its window-resize handler. It also clears any UI elements still owned by
// the Manager so the next Init starts clean.
//
// This is safe to call when Manager hasn't been Init'd yet (no-op). It is
// also idempotent — calling it twice in a row tears down nothing the second
// time. After Shutdown the Manager can be Init'd again on the same or a
// different host.
//
// Without this, calling Init twice on the same Manager (which happens when
// a workspace is disabled then re-enabled in the editor) leaves the
// previous update callback registered, so two goroutines race on the same
// Manager's iteration slices and panic with index-out-of-range.
func (man *Manager) Shutdown() {
	defer tracing.NewRegion("ui.Manager.Shutdown").End()
	if man.Host == nil {
		return
	}
	man.cleanup.Stop()
	man.Clear()
	man.Group.Detach(man.Host)
	man.Host.UIUpdater.RemoveUpdate(&man.updateId)
	if w := man.listenerWindow.Value(); w != nil {
		w.OnResize.Remove(man.resizeEvtId)
		w.OnDisplayScaleChanged.Remove(man.scaleEvtId)
	}
	man.Host = nil
}

func (man *Manager) Add() *UI {
	defer tracing.NewRegion("ui.Manager.Add").End()
	ui, poolId, elmId := man.pools.Add()
	*ui = UI{
		poolId: poolId,
		id:     elmId,
		man:    weak.Make(man),
		host:   man.Host,
	}
	ui.entity.Init(man.Host.WorkGroup())
	// A new element must be collected into the element lists and updated.
	man.membersChanged.Store(true)
	ui.noteChange()
	return ui
}

func (man *Manager) Remove(ui *UI) {
	defer tracing.NewRegion("ui.Manager.Remove").End()
	if man.Group.focus == ui {
		man.Group.focus = nil
	}
	ui.releaseTextCursor()
	man.membersChanged.Store(true)
	man.updateMu.Lock()
	man.hits.forget(ui)
	man.updateMu.Unlock()
	id := ui.id
	pid := ui.poolId
	ui.layout.Stylizer = nil
	if ui.elmData != nil {
		*ui.pendingCache() = pendingStyleCache{}
	}
	man.pools.Remove(pid, id)
}

func (man *Manager) Reserve(additionalElements int) {
	defer tracing.NewRegion("ui.Manager.Reserve").End()
	man.pools.Reserve(additionalElements)
}

func (man *Manager) IsUpdateDisabled() bool { return man.skipUpdate > 0 }

func (man *Manager) DisableUpdate() {
	// Finish this frame's UI pass. A dialog can close or a workspace can
	// reopen before the next frame, so only apply outstanding disables.
	man.pendingDisable++
	if man.pendingDisable == 1 {
		man.Host.RunNextFrame(func() {
			man.skipUpdate += man.pendingDisable
			man.pendingDisable = 0
		})
	}
}

// Suspend pauses a hidden interface until EnableUpdate and retires its
// retained drawings. A blurred interface uses DisableUpdate alone so it
// remains visible behind a dialog.
func (man *Manager) Suspend() {
	man.DisableUpdate()
	man.clearPaint()
}

func (man *Manager) EnableUpdate() {
	if man.pendingDisable > 0 {
		man.pendingDisable--
	} else if man.skipUpdate > 0 {
		man.skipUpdate--
	}
}

func (man *Manager) SetModalLayer(modal, backdrop *UI) {
	if man.modal != modal || man.backdrop != backdrop {
		man.modal, man.backdrop = modal, backdrop
		man.modalLayerChanged = true
		man.native.marks.structure.Store(true)
	}
}
