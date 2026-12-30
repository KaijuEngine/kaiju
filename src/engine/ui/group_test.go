/******************************************************************************/
/* group_test.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"sync"
	"testing"
	"weak"
)

func TestGroupRejectsInvalidEventType(t *testing.T) {
	t.Parallel()

	group := Group{}
	target := &UI{}
	target.AddEvent(EventTypeInvalid, func() {})

	group.requestEvent(target, EventTypeInvalid)

	if len(group.requests) != 0 {
		t.Fatalf("invalid event was queued")
	}
	if state := group.hadRequests.Load(); state != requestStateNone {
		t.Fatalf("invalid event changed request state to %d", state)
	}
}

func TestGroupConcurrentRequestState(t *testing.T) {
	var group Group
	group.SetThreaded()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			group.requestEvent(&UI{}, EventTypeEnter)
		})
	}
	wg.Wait()
	group.lateUpdate()
	if !group.HasRequests() {
		t.Fatal("lost requests from element workers")
	}
	group.lateUpdate()
	if group.HasRequests() {
		t.Fatal("request state persisted into an idle frame")
	}
}

func TestGroupLateUpdateClearsUnexpectedInvalidRequest(t *testing.T) {
	t.Parallel()

	man := &Manager{}
	group := Group{
		requests: []groupRequest{{
			target:    &UI{man: weak.Make(man)},
			eventType: EventTypeInvalid,
		}},
	}

	group.lateUpdate()

	if len(group.requests) != 0 {
		t.Fatalf("lateUpdate did not clear invalid request")
	}
	if group.isProcessing {
		t.Fatalf("lateUpdate left group in processing state")
	}
}

func TestGroupLateUpdateDispatchesFocusAndBlur(t *testing.T) {
	t.Parallel()

	man := &Manager{}
	target := &UI{man: weak.Make(man)}
	focused := false
	blurred := false
	target.AddEvent(EventTypeFocus, func() { focused = true })
	target.AddEvent(EventTypeBlur, func() { blurred = true })
	group := Group{
		requests: []groupRequest{
			{target: target, eventType: EventTypeFocus},
			{target: target, eventType: EventTypeBlur},
		},
	}

	group.lateUpdate()

	if !focused {
		t.Fatalf("focus event was not dispatched")
	}
	if !blurred {
		t.Fatalf("blur event was not dispatched")
	}
	if len(group.requests) != 0 {
		t.Fatalf("lateUpdate did not clear dispatched focus requests")
	}
}

func TestGroupClearFocusDispatchesMiss(t *testing.T) {
	t.Parallel()

	target := &UI{}
	missed := false
	target.AddEvent(EventTypeMiss, func() { missed = true })
	group := Group{focus: target}

	group.ClearFocus()

	if !missed {
		t.Fatal("clearing focus did not dispatch a miss event")
	}
	if group.focus != nil {
		t.Fatal("clearing focus retained the focused element")
	}
}

func TestGroupConcurrentRequests(t *testing.T) {
	man := &Manager{}
	group := &man.Group
	group.SetThreaded()
	calls := 0
	var workers sync.WaitGroup
	for range 2 {
		target := &UI{man: weak.Make(man)}
		target.AddEvent(EventTypeExit, func() { calls++ })
		workers.Go(func() { target.requestEvent(EventTypeExit) })
	}
	workers.Wait()
	group.lateUpdate()
	if calls != 2 || !group.HasRequests() {
		t.Fatalf("dispatched %d exits, group active = %v", calls, group.HasRequests())
	}
	group.lateUpdate()
	if group.HasRequests() {
		t.Fatal("an idle frame did not clear the group's request state")
	}
}
