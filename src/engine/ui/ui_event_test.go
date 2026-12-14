/******************************************************************************/
/* ui_event_test.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"slices"
	"testing"
)

// Elements without handlers are the common case, so checking, executing and
// removing their events must neither allocate the handler table nor any
// other memory.
func TestUIEventsWithoutHandlersDoNotAllocate(t *testing.T) {
	target := &UI{}
	allocs := testing.AllocsPerRun(10, func() {
		for evtType := range EventTypeEnd {
			if target.hasEvent(evtType) || target.ExecuteEvent(evtType) || target.requestEvent(evtType) {
				t.Fatalf("event type %d reported handlers", evtType)
			}
			target.RemoveEvent(evtType, 1)
			target.clearEvent(evtType)
		}
	})
	if allocs != 0 {
		t.Errorf("%v allocations, want 0", allocs)
	}
	if target.events != nil {
		t.Error("the handler table was allocated without a handler")
	}
}

func TestUIEventHandlersKeepIdsAndOrder(t *testing.T) {
	t.Parallel()

	target := &UI{}
	var calls []int
	first := target.AddEvent(EventTypeClick, func() { calls = append(calls, 1) })
	second := target.AddEvent(EventTypeClick, func() { calls = append(calls, 2) })
	if other := target.AddEvent(EventTypeChange, func() {}); other != 1 {
		t.Errorf("first change handler got id %d, want 1", other)
	}
	if first != 1 || second != 2 {
		t.Errorf("click handler ids are %d and %d, want 1 and 2", first, second)
	}
	if !target.ExecuteEvent(EventTypeClick) || !slices.Equal(calls, []int{1, 2}) {
		t.Fatalf("click handlers ran as %v, want [1 2]", calls)
	}
	target.RemoveEvent(EventTypeClick, first)
	target.RemoveEvent(EventTypeClick, second)
	if target.hasEvent(EventTypeClick) || target.ExecuteEvent(EventTypeClick) {
		t.Error("click still has handlers after removing them all")
	}
	if !target.hasEvent(EventTypeChange) {
		t.Error("removing click handlers removed the change handler")
	}
}

// Event hands out the handler storage itself, so handlers added through it
// must be seen like those added with AddEvent.
func TestUIEventPointerHandlersRun(t *testing.T) {
	t.Parallel()

	target := &UI{}
	ran := false
	target.Event(EventTypeSubmit).Add(func() { ran = true })
	if !target.hasEvent(EventTypeSubmit) || !target.ExecuteEvent(EventTypeSubmit) || !ran {
		t.Fatal("a handler added through Event did not run")
	}
}

func TestUIDestroyRunsAndClearsHandlers(t *testing.T) {
	s := newUIPerfScene(t, 1, false)
	target := s.leaf.Base()
	destroyed := 0
	target.AddEvent(EventTypeDestroy, func() { destroyed++ })
	target.AddEvent(EventTypeClick, func() {})
	target.entity.ForceCleanup()
	if destroyed != 1 {
		t.Errorf("destroy handlers ran %d times, want 1", destroyed)
	}
	for evtType := range EventTypeEnd {
		if target.hasEvent(evtType) || !target.events[evtType].IsEmpty() {
			t.Errorf("event type %d kept its handlers after destroy", evtType)
		}
	}
}
