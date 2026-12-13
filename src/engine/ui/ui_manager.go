/******************************************************************************/
/* ui_manager.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"runtime"
	"sync"
	"sync/atomic"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type Manager struct {
	native                     nativePaint
	timelineMu                 sync.Mutex
	timelines, timelineScratch []StyleTimeline
	paint                      paintStore
	modal, backdrop            *UI
	modalLayerChanged          bool
	Host                       *engine.Host
	Group                      Group
	pools                      pooling.PoolGroup[UI]
	hovered                    [][]*UI
	itrRoots                   []*UI
	itrAll                     []*UI
	updateId                   engine.UpdateId
	skipUpdate                 int
	resizeEvtId, scaleEvtId    events.Id
	rootBGColor                matrix.Color
	windowResized              bool
	windowMinimized            bool
	// layoutChanged is set by UI.Clean (possibly on a worker) whenever layout
	// or scrolling may have moved elements. update turns it into rehover.
	layoutChanged atomic.Bool
	// rehover makes this frame's element updates re-run hover checks even
	// though the cursor did not move.
	rehover bool
	// Per-frame scheduling state. The function values are bound once (see
	// bindFrameFuncs) so handing them to the thread pool does not allocate.
	cleanJob, updateJob concurrent.RangeJob
	frameDelta          float64
	cleanRootsFn        func(start, end, chunk int)
	updateElementsFn    func(start, end, chunk int)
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
	man.collectElements()
	threads := man.Host.UIThreads()
	// Clean the roots first: cleaning a root lays out its whole tree, so the
	// element updates below see settled positions.
	man.cleanJob.Run(threads, len(man.itrRoots), 1, man.cleanRootsFn)
	man.rehover = man.layoutChanged.Swap(false) || man.windowResized || man.modalLayerChanged
	man.frameDelta = deltaTime
	man.resetHovered(threads.ThreadCount())
	man.updateJob.Run(threads, len(man.itrAll), elementsPerChunk, man.updateElementsFn)
	// Rooted previews can attach elements from another manager. Finish layout
	// and input for every manager before capturing the shared paint tree.
	if man.Host.HasRenderer() {
		man.Host.RunAfterUI(man.updatePaintFn)
	}
	man.modalLayerChanged = false
	man.windowResized = false
}

// bindFrameFuncs creates, once, the function values that update hands to the
// thread pool and the host every frame, so scheduling them does not allocate.
func (man *Manager) bindFrameFuncs() {
	if man.updatePaintFn != nil {
		return
	}
	man.cleanRootsFn = man.cleanRoots
	man.updateElementsFn = man.updateElements
	man.collectElementFn = man.collectElement
	man.updatePaintFn = man.updatePaint
}

// collectElements fills itrRoots with the live root elements and itrAll with
// every live element, children first and roots last.
func (man *Manager) collectElements() {
	man.itrRoots = klib.WipeSlice(man.itrRoots)
	man.itrAll = klib.WipeSlice(man.itrAll)
	man.pools.Each(man.collectElementFn)
	man.itrAll = append(man.itrAll, man.itrRoots...)
}

func (man *Manager) collectElement(elm *UI) {
	if elm.entity.IsDestroyed() {
		return
	}
	if elm.entity.IsRoot() {
		man.itrRoots = append(man.itrRoots, elm)
	} else {
		man.itrAll = append(man.itrAll, elm)
	}
}

func (man *Manager) cleanRoots(start, end, _ int) {
	for _, root := range man.itrRoots[start:end] {
		root.cleanIfNeeded()
	}
}

func (man *Manager) updateElements(start, end, chunk int) {
	hovered := man.hovered[chunk]
	for _, e := range man.itrAll[start:end] {
		e.updateFromManager(man.frameDelta)
		if e.IsActive() && e.flags.hovering() && !e.IsType(ElementTypeLabel) && e.ToPanel().Background() != nil {
			hovered = append(hovered, e)
		}
	}
	man.hovered[chunk] = hovered
}

// resetHovered empties the per-chunk hover lists, keeping their storage.
// RangeJob chunk indexes stay below max(1, threadCount).
func (man *Manager) resetHovered(threadCount int) {
	count := max(1, threadCount)
	if len(man.hovered) != count {
		man.hovered = make([][]*UI, count)
		return
	}
	for i := range man.hovered {
		man.hovered[i] = klib.WipeSlice(man.hovered[i])
	}
}

func (man *Manager) Hovered() []*UI {
	defer tracing.NewRegion("ui.Manager.Hovered").End()
	count := 0
	for i := range man.hovered {
		count += len(man.hovered[i])
	}
	out := make([]*UI, 0, count)
	for i := range man.hovered {
		for j := range man.hovered[i] {
			out = append(out, man.hovered[i][j])
		}
	}
	return out
}

func (man *Manager) Init(host *engine.Host) {
	defer tracing.NewRegion("ui.Manager.Init").End()
	man.Host = host
	man.native.manager = paintManagerIDs.Add(1)
	wMan := weak.Make(man)
	man.updateId = host.UIUpdater.AddUpdate(func(deltaTime float64) {
		if wMan.Value() != nil {
			wMan.Value().update(deltaTime)
		}
	})
	man.Group.Attach(man.Host)
	man.Group.SetThreaded()
	man.resizeEvtId = host.Window.OnResize.Add(func() {
		if m := wMan.Value(); m != nil {
			m.onWindowResize()
		}
	})
	man.scaleEvtId = host.Window.OnDisplayScaleChanged.Add(func() {
		if m := wMan.Value(); m != nil && m.Host != nil {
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
	clean := manCleanup{weak.Make(host), weak.Make(host.Window),
		man.updateId, man.resizeEvtId, man.scaleEvtId, man.Group.updateId}
	runtime.AddCleanup(man, func(c manCleanup) {
		h := c.host.Value()
		if h == nil {
			return
		}
		h.UIUpdater.RemoveUpdate(&c.updateId)
		h.UILateUpdater.RemoveUpdate(&c.groupUpdateId)
		w := c.win.Value()
		if w == nil {
			return
		}
		w.OnResize.Remove(c.resizeId)
		w.OnDisplayScaleChanged.Remove(c.scaleId)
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
	man.Clear()
	man.Group.Detach(man.Host)
	man.Host.UIUpdater.RemoveUpdate(&man.updateId)
	if man.Host.Window != nil {
		man.Host.Window.OnResize.Remove(man.resizeEvtId)
		man.Host.Window.OnDisplayScaleChanged.Remove(man.scaleEvtId)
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
	return ui
}

func (man *Manager) Remove(ui *UI) {
	defer tracing.NewRegion("ui.Manager.Remove").End()
	if man.Group.focus == ui {
		man.Group.focus = nil
	}
	id := ui.id
	pid := ui.poolId
	man.pools.Remove(pid, id)
	ui.layout.Stylizer = nil
}

func (man *Manager) Reserve(additionalElements int) {
	defer tracing.NewRegion("ui.Manager.Reserve").End()
	man.pools.Reserve(additionalElements)
}

func (man *Manager) IsUpdateDisabled() bool { return man.skipUpdate > 0 }

func (man *Manager) DisableUpdate() {
	man.Host.RunNextFrame(func() { man.skipUpdate++ })
}

func (man *Manager) EnableUpdate() { man.skipUpdate = max(0, man.skipUpdate-1) }

func (man *Manager) SetModalLayer(modal, backdrop *UI) {
	if man.modal != modal || man.backdrop != backdrop {
		man.modal, man.backdrop = modal, backdrop
		man.modalLayerChanged = true
	}
}
