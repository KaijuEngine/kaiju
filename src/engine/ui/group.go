/******************************************************************************/
/* group.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"log/slog"
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
)

type requestState = int

const (
	requestStateNone = requestState(iota)
	requestStateStarted
	requestStateProcessed
)

type groupRequest struct {
	target    *UI
	eventType EventType
}

type Group struct {
	requests     []groupRequest
	focus        *UI
	updateId     engine.UpdateId
	lock         sync.Mutex
	hadRequests  requestState
	isThreaded   bool
	isProcessing bool
	// requestScratch is the persistent per-event-type grouping used by
	// lateUpdate (wiped with [:0] each run — no per-run allocation). Only
	// touched inside lateUpdate, which never runs re-entrantly for one
	// group (re-entrant requests are deferred while isProcessing).
	requestScratch [EventTypeEnd][]groupRequest
	// hoveredScratch holds the hovered elements lateUpdate sorts to find the
	// topmost one, reused between runs like requestScratch.
	hoveredScratch []*UI
	// cursorResets is how many times lateUpdate resets cursorWindow's cursor
	// along with the miss events: once for each input or selectable label
	// that a press was a miss to without updating it, whose miss handler
	// would have reset it (see Manager.queueCursorResets).
	cursorResets int
	cursorWindow *windowing.Window
}

func (group *Group) HasRequests() bool {
	return group.hadRequests != requestStateNone ||
		group.IsFocusedOnInput()
}

func (group *Group) triggerRequestStartState() {
	if group.hadRequests != requestStateStarted {
		group.lock.Lock()
		group.hadRequests = requestStateStarted
		group.lock.Unlock()
	}
}

func (group *Group) requestEvent(ui *UI, eType EventType) {
	if eType <= EventTypeInvalid || eType >= EventTypeEnd {
		slog.Error("Invalid UI event type", "eventType", eType)
		return
	}
	if group.hadRequests != requestStateStarted {
		if eType != EventTypeMiss {
			group.triggerRequestStartState()
		}
	}
	if !ui.hasEvent(eType) {
		return
	}
	if group.isProcessing {
		ui.Host().RunAfterFrames(0, func() {
			group.requestEvent(ui, eType)
		})
	} else {
		if group.isThreaded {
			group.lock.Lock()
		}
		group.requests = append(group.requests, groupRequest{
			target:    ui,
			eventType: eType,
		})
		if group.isThreaded {
			group.lock.Unlock()
		}
	}
}

// addCursorResets has the next lateUpdate reset window's cursor n more
// times, with the miss events (see cursorResets).
func (group *Group) addCursorResets(window *windowing.Window, n int) {
	if n > 0 {
		group.cursorResets += n
		group.cursorWindow = window
	}
}

// resetCursor makes the cursor resets added with addCursorResets, which
// have the effect of as many Window.CursorStandard calls.
func (group *Group) resetCursor() {
	if group.cursorResets > 0 {
		group.cursorWindow.CursorStandardN(group.cursorResets)
		group.cursorResets = 0
	}
}

func (group *Group) setFocus(ui *UI) {
	if group.focus != nil && group.focus != ui {
		group.focus.ExecuteEvent(EventTypeMiss)
	}
	group.focus = ui
	if group.focus != nil {
		group.focus.ExecuteEvent(EventTypeClick)
	}
}

func (group *Group) IsFocusedOnInput() bool {
	if group.focus == nil || !group.focus.IsActive() {
		return false
	}
	return group.focus.IsType(ElementTypeInput) || group.focus.IsType(ElementTypeTextArea)
}

// ClearFocus releases the currently focused element through its normal miss
// handler so inputs can submit and blur just as they do when clicking elsewhere.
func (group *Group) ClearFocus() {
	group.setFocus(nil)
}

func (group *Group) Focused() *UI { return group.focus }

// Focus changes keyboard focus without activating a button or toggling a checkbox.
func (group *Group) Focus(target *UI) {
	if group.focus == target || target != nil && (!target.IsActive() || target.IsDisabled()) {
		return
	}
	if old := group.focus; old != nil {
		group.focus = nil
		switch old.Type() {
		case ElementTypeInput:
			old.ToInput().RemoveFocus()
		case ElementTypeTextArea:
			old.ToTextArea().RemoveFocus()
		default:
			old.ExecuteEvent(EventTypeBlur)
		}
	}
	if target == nil {
		return
	}
	switch target.Type() {
	case ElementTypeInput:
		target.ToInput().Focus()
	case ElementTypeTextArea:
		target.ToTextArea().Focus()
	default:
		group.focus = target
		target.ExecuteEvent(EventTypeFocus)
	}
}

func (group *Group) Attach(host *engine.Host) {
	wGroup := weak.Make(group)
	group.updateId = host.UILateUpdater.AddUpdate(func(dt float64) {
		if wGroup.Value() != nil {
			wGroup.Value().lateUpdate()
		}
	})
}

func (group *Group) Detach(host *engine.Host) {
	host.UILateUpdater.RemoveUpdate(&group.updateId)
}

func sortElements(a *UI, b *UI) bool { return a.IsInFrontOf(b) }

func sortRequests(a *groupRequest, b *groupRequest) bool {
	return sortElements(a.target, b.target)
}

func (u *UI) usesCSSHover() bool {
	return u != nil && !u.IsType(ElementTypeLabel) && u.ToPanel().UsesCSSPaint()
}

// In HTML, entering a child also enters its containing ancestors. Deliver
// these requests outside-in so the deepest element sets the final cursor.
func dispatchHover(requests []groupRequest, top *UI) {
	front := top
	for i := range requests {
		target := requests[i].target
		if front == nil || target.IsInFrontOf(front) {
			front = target
			break
		}
	}
	if front == nil {
		return
	}
	for i := len(requests) - 1; i >= 0; i-- {
		r := requests[i]
		if r.target.disabledBlocksEvent(r.eventType) {
			continue
		}
		if r.target == front || r.target.usesCSSHover() && front.Entity().HasParent(r.target.Entity()) {
			r.target.ExecuteEvent(r.eventType)
		}
	}
}

func (group *Group) lateUpdate() {
	defer tracing.NewRegion("ui.Group.lateUpdate").End()
	if len(group.requests) > 0 {
		// slices.SortStableFunc is allocation-free; sort.Slice builds a
		// reflect swapper every call.
		slices.SortStableFunc(group.requests, func(a, b groupRequest) int {
			if sortRequests(&a, &b) {
				return -1
			}
			return 1
		})
		// Work on the group's own scratch so the slices keep what they grew.
		requestSets := &group.requestScratch
		for i := range requestSets {
			requestSets[i] = requestSets[i][:0]
		}
		for i := range group.requests {
			r := &group.requests[i]
			requestSets[r.eventType] = append(requestSets[r.eventType], *r)
		}
		var top *UI
		{
			hovered := group.requests[0].target.man.Value().appendHovered(group.hoveredScratch[:0])
			group.hoveredScratch = hovered
			slices.SortStableFunc(hovered, func(a, b *UI) int {
				if sortElements(a, b) {
					return -1
				}
				return 1
			})
			for i := 0; i < len(hovered) && top == nil; i++ {
				if !hovered[i].IsType(ElementTypeLabel) && !hovered[i].ToPanel().PanelData().flags.allowClickThrough() {
					top = hovered[i]
				}
			}
		}
		group.isProcessing = true
		defer func() {
			group.requests = klib.WipeSlice(group.requests)
			group.isProcessing = false
		}()
		for _, req := range requestSets[EventTypeExit] {
			if !req.target.disabledBlocksEvent(EventTypeExit) {
				req.target.ExecuteEvent(EventTypeExit)
			}
		}
		dispatchHover(requestSets[EventTypeEnter], top)
		dispatchHover(requestSets[EventTypeMove], top)
		for i := range requestSets {
			if i == EventTypeEnter || i == EventTypeMove || i == EventTypeExit {
				continue
			}
			g := requestSets[i]
			shouldContinue := true
			for j := range g {
				req := &g[j]
				if shouldContinue {
					if req.target.disabledBlocksEvent(req.eventType) {
						if req.target.disabledEventBlocksSiblings(req.eventType) {
							shouldContinue = false
						}
						continue
					}
					switch req.eventType {
					case EventTypeMiss, EventTypeFocus, EventTypeBlur,
						EventTypeKeyDown, EventTypeKeyUp, EventTypeChange,
						EventTypeSubmit:
						req.target.ExecuteEvent(req.eventType)
					case EventTypeDown, EventTypeUp,
						EventTypeRightDown, EventTypeRightUp, EventTypeDropEnter,
						EventTypeDragStart:
						if top == nil || req.target.IsInFrontOf(top) {
							if req.target.ExecuteEvent(req.eventType) {
								shouldContinue = false
							}
						}
					case EventTypeDropExit:
						req.target.ExecuteEvent(req.eventType)
					case EventTypeClick, EventTypeRightClick, EventTypeDoubleClick,
						EventTypeDragEnd, EventTypeDrop, EventTypeScroll:
						if req.target.ExecuteEvent(req.eventType) {
							shouldContinue = false
						}
					default:
						slog.Error("Invalid UI event type", "eventType", req.eventType)
						return
					}
				}
			}
			if i == EventTypeMiss {
				// The misses of the elements the press did not update come
				// after the ones it did. Like those, they only lower the
				// window's cursor change count, and no miss handler of the
				// engine raises it, so their place among the misses does
				// not change the cursor.
				group.resetCursor()
			}
		}
	}
	// Without requests, the loop above did not reach the misses.
	group.resetCursor()
	switch group.hadRequests {
	case requestStateStarted:
		group.hadRequests = requestStateProcessed
	case requestStateProcessed:
		group.hadRequests = requestStateNone
	}
}

func (g *Group) SetThreaded() {
	if !g.isThreaded {
		g.isThreaded = true
	}
}
