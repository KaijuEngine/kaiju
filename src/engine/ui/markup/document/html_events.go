/******************************************************************************/
/* html_events.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"log/slog"

	"kaijuengine.com/engine/ui"
)

func tryMap(attr string, elm *Element, evtType ui.EventType, funcMap map[string]func(*Element)) {
	if funcName := elm.Attribute(attr); len(funcName) > 0 {
		if f, ok := funcMap[funcName]; ok {
			elm.UI.AddEvent(evtType, func() { f(elm) })
		} else {
			slog.Warn("Failed to find the event function",
				slog.String("func", funcName),
				slog.String("event", attr))
		}
	}
}

func tryExecute(attr string, elm *Element, funcMap map[string]func(*Element)) {
	if funcName := elm.Attribute(attr); len(funcName) > 0 {
		if f, ok := funcMap[funcName]; ok {
			f(elm)
		} else {
			slog.Warn("Failed to find the event function",
				slog.String("func", funcName),
				slog.String("event", attr))
		}
	}
}

func setupEvents(elm *Element, funcMap map[string]func(*Element)) {
	tryMap("onfocus", elm, ui.EventTypeFocus, funcMap)
	tryMap("onblur", elm, ui.EventTypeBlur, funcMap)
	tryMap("onclick", elm, ui.EventTypeClick, funcMap)
	tryMap("onrightclick", elm, ui.EventTypeRightClick, funcMap)
	tryMap("oncontextmenu", elm, ui.EventTypeRightClick, funcMap)
	tryMap("onmiss", elm, ui.EventTypeMiss, funcMap)
	tryMap("onsubmit", elm, ui.EventTypeSubmit, funcMap)
	tryMap("onkeydown", elm, ui.EventTypeKeyDown, funcMap)
	tryMap("onkeyup", elm, ui.EventTypeKeyUp, funcMap)
	tryMap("ondblclick", elm, ui.EventTypeDoubleClick, funcMap)
	tryMap("onmouseover", elm, ui.EventTypeEnter, funcMap)
	tryMap("onmouseenter", elm, ui.EventTypeEnter, funcMap)
	tryMap("onmouseleave", elm, ui.EventTypeExit, funcMap)
	tryMap("onmousemove", elm, ui.EventTypeMove, funcMap)
	tryMap("onmouseexit", elm, ui.EventTypeExit, funcMap)
	tryMap("onmousedown", elm, ui.EventTypeDown, funcMap)
	tryMap("onmouseup", elm, ui.EventTypeUp, funcMap)
	tryMap("onmousewheel", elm, ui.EventTypeScroll, funcMap)
	tryMap("onchange", elm, ui.EventTypeChange, funcMap)
	tryMap("ondragenter", elm, ui.EventTypeDropEnter, funcMap)
	tryMap("ondragleave", elm, ui.EventTypeDropExit, funcMap)
	tryMap("ondragstart", elm, ui.EventTypeDragStart, funcMap)
	tryMap("ondrop", elm, ui.EventTypeDrop, funcMap)
	tryMap("ondragend", elm, ui.EventTypeDragEnd, funcMap)
	// Special case for onload
	tryExecute("onload", elm, funcMap)
}
