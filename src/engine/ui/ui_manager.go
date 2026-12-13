/******************************************************************************/
/* ui_manager.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"runtime"
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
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
	updateJobs                 []func(int)
	cleanJobs                  []func(int)
	cleanCount                 int
	jobWait                    sync.WaitGroup
	jobDelta                   float64
	paintJob                   func()
	updateId                   engine.UpdateId
	skipUpdate                 int
	resizeEvtId, scaleEvtId    events.Id
	rootBGColor                matrix.Color
	windowResized              bool
	windowMinimized            bool
}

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

// Amortize the worker queue and wakeup over several elements. Small
// overlays need only one batch and can stay on the calling thread.
const uiBatchSize = 16

func (man *Manager) update(deltaTime float64) {
	defer tracing.NewRegion("ui.Manager.update").End()
	if man.windowMinimized || (man.skipUpdate > 0 && !man.windowResized) {
		return
	}
	man.tickStyleTimelines(deltaTime)
	man.itrRoots = klib.WipeSlice(man.itrRoots)
	man.itrAll = klib.WipeSlice(man.itrAll)
	man.pools.Each(func(elm *UI) {
		if elm.entity.IsDestroyed() {
			return
		}
		if elm.entity.IsRoot() {
			man.itrRoots = append(man.itrRoots, elm)
		} else {
			man.itrAll = append(man.itrAll, elm)
		}
	})
	man.itrAll = append(man.itrAll, man.itrRoots...)
	batches := (len(man.itrAll) + uiBatchSize - 1) / uiBatchSize
	// Stabilize the tree first. Cleaning a root visits its descendants,
	// so use total element count to size this phase but never split a tree.
	man.cleanCount = min(batches, len(man.itrRoots))
	for len(man.cleanJobs) < man.cleanCount {
		i := len(man.cleanJobs)
		man.cleanJobs = append(man.cleanJobs, func(int) {
			n := len(man.itrRoots)
			for _, root := range man.itrRoots[i*n/man.cleanCount : (i+1)*n/man.cleanCount] {
				root.cleanIfNeeded()
			}
			man.jobWait.Done()
		})
	}
	man.runJobs(man.cleanJobs[:man.cleanCount])
	tCount := max(1, man.Host.UIThreads().ThreadCount())
	if len(man.hovered) != tCount {
		man.hovered = make([][]*UI, tCount)
	} else {
		for i := range len(man.hovered) {
			man.hovered[i] = klib.WipeSlice(man.hovered[i])
		}
	}
	man.jobDelta = deltaTime
	// Layout can reactivate elements. Once it settles, a hidden overlay
	// has no input or hover work, so avoid dispatching empty worker batches.
	if !slices.ContainsFunc(man.itrAll, (*UI).IsActive) {
		batches = 0
	}
	// Cached workers capture offsets only. The batch finishes before the
	// next update changes the iteration slices or delta.
	for len(man.updateJobs) < batches {
		start := len(man.updateJobs) * uiBatchSize
		man.updateJobs = append(man.updateJobs, func(threadId int) {
			end := min(start+uiBatchSize, len(man.itrAll))
			for _, e := range man.itrAll[start:end] {
				e.updateFromManager(man.jobDelta)
				if e.IsActive() && e.flags.hovering() && !e.IsType(ElementTypeLabel) && e.ToPanel().Background() != nil {
					man.hovered[threadId] = append(man.hovered[threadId], e)
				}
			}
			man.jobWait.Done()
		})
	}
	man.runJobs(man.updateJobs[:batches])
	// Rooted previews can attach elements from another manager. Finish layout
	// and input for every manager before capturing the shared paint tree.
	if man.Host.HasRenderer() {
		if man.paintJob == nil {
			man.paintJob = man.updatePaint
		}
		man.Host.RunAfterUI(man.paintJob)
	}
	man.modalLayerChanged = false
	man.windowResized = false
}

func (man *Manager) runJobs(jobs []func(int)) {
	if len(jobs) == 0 {
		return
	}
	man.jobWait.Add(len(jobs))
	if len(jobs) == 1 {
		// No other worker is accessing this manager's hover lists.
		jobs[0](0)
		return
	}
	man.Host.UIThreads().AddWork(jobs)
	man.jobWait.Wait()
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
			m.windowResized = true
			m.windowMinimized = m.Host.Window.IsMinimized()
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
	man.Host.RunNextFrame(func() { man.skipUpdate++ })
}

// Suspend pauses a hidden interface until EnableUpdate and retires its
// retained drawings. A blurred interface uses DisableUpdate alone so it
// remains visible behind a dialog.
func (man *Manager) Suspend() {
	man.DisableUpdate()
	man.clearPaint()
}

func (man *Manager) EnableUpdate() { man.skipUpdate = max(0, man.skipUpdate-1) }

func (man *Manager) SetModalLayer(modal, backdrop *UI) {
	if man.modal != modal || man.backdrop != backdrop {
		man.modal, man.backdrop = modal, backdrop
		man.modalLayerChanged = true
	}
}
