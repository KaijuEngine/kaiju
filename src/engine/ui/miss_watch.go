/******************************************************************************/
/* miss_watch.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import "kaijuengine.com/engine/systems/events"

// A left press is a miss to every element it is not on (see
// UI.eventUpdates), but most miss handlers only undo a state that few
// elements are in at a time: a focused input or text area blurs, a select
// closes its open list, a label drops its text selection, a markup element
// leaves its :focus style. So, besides the elements the press is on (see
// Manager.updateTargets), a press updates only:
//
//   - the elements with a miss handler added with AddEvent or Event, which
//     may act on any press;
//   - the focused element (see Group.Focused), which the manager updates on
//     every press anyway;
//   - the elements in a state that one of their state miss handlers undoes
//     (see AddStateMissEvent), which watch misses while in it.
//
// An element with only state miss handlers and in none of their states
// would get a miss that changes nothing, so the press skips it.

// missWatch records why a press that is not on an element must update it,
// and the element's place in its manager's miss bookkeeping.
type missWatch uint8

const (
	// missWatchHandler is set once the element has a miss handler added
	// with AddEvent or Event. Like eventTypes, it stays set when the
	// handlers are removed.
	missWatchHandler missWatch = 1 << iota
	// missWatchOpen marks the list of an open select, which a miss closes.
	missWatchOpen
	// missWatchSelection marks a selectable label with a selection, which a
	// miss clears.
	missWatchSelection
	// missWatchExternal is set by WatchMisses, for the state miss handlers
	// added outside this package.
	missWatchExternal
	// missWatchListed marks an element in its manager's missWatchers.
	missWatchListed
)

// missWatchReasons are the reasons a press must update an element it is
// not on.
const missWatchReasons = missWatchHandler | missWatchOpen | missWatchSelection | missWatchExternal

// AddStateMissEvent adds a miss handler that only undoes a state the
// element enters and leaves, such as a focus or an open list, and does
// nothing while the element is out of it. Unlike a miss handler added with
// AddEvent, it does not make every press update the element: a press
// updates the element, and so runs the handler, only while the element has
// its manager's focus (see Group.Focused) or watches misses (see
// WatchMisses). A handler for a state other than the focus needs the
// element to watch misses while it is in that state.
func (ui *UI) AddStateMissEvent(evt func()) events.Id {
	return ui.handlers(EventTypeMiss).Add(evt)
}

// WatchMisses makes every left press that is not on ui update it, so that
// ui gets the miss events its state miss handlers need (see
// AddStateMissEvent), or stops that. Call it with true when ui enters such
// a state, and with false once the handlers would do nothing.
func (ui *UI) WatchMisses(watch bool) { ui.setMissWatch(missWatchExternal, watch) }

// setMissWatch sets or clears reason, one of missWatchReasons. Setting a
// reason lists ui with its manager unless it is listed already. Clearing one
// leaves ui listed, and the next press drops it if no reason is left (see
// Manager.appendMissWatchers), so an element that enters and leaves a
// state between presses is listed once.
func (ui *UI) setMissWatch(reason missWatch, on bool) {
	if !on {
		ui.missWatch &^= reason
		return
	}
	ui.missWatch |= reason
	if ui.missWatch&missWatchListed != 0 {
		return
	}
	if man := ui.man.Value(); man != nil {
		ui.missWatch |= missWatchListed
		man.addMissWatcher(ui)
	}
}

// addMissWatcher adds elm to the elements that a press updates wherever it
// is (see appendMissWatchers). elm must not be listed already.
func (man *Manager) addMissWatcher(elm *UI) {
	man.missMu.Lock()
	defer man.missMu.Unlock()
	man.missWatchers = append(man.missWatchers, elm)
}

// appendMissWatchers appends to targets the listed elements that a press
// must update wherever it is, those with one of missWatchReasons, and drops
// the others: the ones left with no reason and the ones destroyed since
// they were listed. A pooled UI reused after it was destroyed can be listed
// twice. This must run before anything else is targeted, so that an element
// already targeted is one listed twice, whose second entry is dropped.
func (man *Manager) appendMissWatchers(targets []*UI) []*UI {
	man.missMu.Lock()
	defer man.missMu.Unlock()
	live := man.missWatchers[:0]
	for _, elm := range man.missWatchers {
		if elm.flags&uiBitsTargeted != 0 {
			continue
		}
		if elm.missWatch&missWatchReasons == 0 || !elm.IsValid() || elm.entity.IsDestroyed() {
			elm.missWatch &^= missWatchListed
			continue
		}
		elm.missWatch |= missWatchListed
		live = append(live, elm)
		targets = addTarget(targets, elm)
	}
	clear(man.missWatchers[len(live):])
	man.missWatchers = live
	return targets
}
