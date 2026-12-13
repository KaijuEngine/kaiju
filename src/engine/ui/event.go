/******************************************************************************/
/* event.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

type EventType = int

const (
	EventTypeInvalid = EventType(iota)
	EventTypeEnter
	EventTypeMove
	EventTypeExit
	EventTypeClick
	EventTypeRightClick
	EventTypeDoubleClick
	EventTypeDown
	EventTypeUp
	EventTypeRightDown
	EventTypeRightUp
	EventTypeMiss
	EventTypeDragStart
	EventTypeDrop
	EventTypeDropEnter
	EventTypeDropExit
	EventTypeDragEnd
	EventTypeScroll
	EventTypeRebuild
	EventTypeDestroy
	EventTypeFocus
	EventTypeBlur
	EventTypeSubmit
	EventTypeChange
	EventTypeRender
	EventTypeKeyDown
	EventTypeKeyUp
	EventTypeEnd
)

// eventMask has one bit per EventType. A UI uses it to record which event
// types it has handlers for, so most checks never read the handlers.
type eventMask uint32

// This fails to compile once there are more event types than mask bits.
const _ eventMask = 1 << (EventTypeEnd - 1)

func eventBit(evtType EventType) eventMask { return 1 << evtType }
