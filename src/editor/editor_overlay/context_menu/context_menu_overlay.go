/******************************************************************************/
/* context_menu_overlay.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package context_menu

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	"kaijuengine.com/editor/editor_overlay"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
)

var existing *ContextMenu

func IsOpen() bool {
	return existing != nil
}

// IsPointInside returns true when a centered-screen UI point is inside the
// currently open context menu bounds.
func IsPointInside(centeredScreenPos matrix.Vec2) bool {
	if existing == nil || existing.doc == nil {
		return false
	}
	win, ok := existing.doc.GetElementById("window")
	if !ok {
		return false
	}
	return win.UI.Entity().Transform.ContainsPoint2D(centeredScreenPos)
}

type ContextMenu struct {
	doc      *document.Document
	uiMan    ui.Manager
	options  []ContextMenuOption
	onClose  func()
	unbind   func()
	selected int
	rows     []*document.Element
}

type ContextMenuOption struct {
	Label       string
	Shortcut    string
	Destructive bool
	Call        func()
}

func Show(host *engine.Host, options []ContextMenuOption, screenPos matrix.Vec2, onClose func()) (*ContextMenu, error) {
	defer tracing.NewRegion("context_menu.Show").End()

	if len(options) == 0 {
		options = append(options, ContextMenuOption{
			Label: host.Messages.Label("editor.shared.noActions", "No actions available"),
			Call: func() {
				// do nothing , just consume the event
			},
		})
	}

	// Only allow one context menu open at a time
	if existing != nil {
		existing.Close()
	}
	o := &ContextMenu{
		options: options,
		onClose: onClose,
	}
	o.uiMan.Init(host)
	var err error
	o.doc, err = markup.DocumentFromHTMLAsset(&o.uiMan, "editor/ui/overlay/context_menu.go.html",
		options, map[string]func(*document.Element){
			"clickMiss":   o.clickMiss,
			"clickOption": o.clickOption,
		})
	if err != nil {
		// DisableUpdate is deferred until the next frame.
		if onClose != nil {
			host.RunNextFrame(onClose)
		}
		return o, err
	}
	win, _ := o.doc.GetElementById("window")
	o.doc.Clean()
	ps := win.UI.Layout().PixelSize()
	// Cursor and layout use framebuffer pixels. CSS offsets are scaled again
	// by the layout engine, so convert only after placing the measured menu.
	scale := host.UIScale()
	offset := func(cursor, size float32, extent int) string {
		limit := float32(extent) - size
		if cursor > limit {
			cursor -= size
		}
		return fmt.Sprintf("%gpx", max(0, min(cursor, limit))/scale)
	}
	o.doc.SetElementStylePropertyWithoutApply(win, "left", offset(float32(screenPos.X()), float32(ps.Width()), host.Window.Width()))
	o.doc.SetElementStyleProperty(win, "top", offset(float32(screenPos.Y()), float32(ps.Height()), host.Window.Height()))
	o.doc.Clean()
	o.rows = slices.Clone(o.doc.GetElementsByClass("contextOption"))
	o.selected = -1
	o.unbind = editor_overlay.OnKey(host, o.key)
	existing = o
	return o, nil
}

func (o *ContextMenu) key(key int) {
	if existing != o {
		return
	}
	switch key {
	case hid.KeyboardKeyEscape:
		o.Close()
	case hid.KeyboardKeyEnter, hid.KeyboardKeyReturn:
		if o.selected >= 0 {
			o.clickOption(o.rows[o.selected])
		}
	case hid.KeyboardKeyDown, hid.KeyboardKeyUp:
		if len(o.rows) == 0 {
			return
		}
		previous := o.selected
		if key == hid.KeyboardKeyDown {
			o.selected = (o.selected + 1) % len(o.rows)
		} else {
			o.selected = (max(0, o.selected) + len(o.rows) - 1) % len(o.rows)
		}
		for _, i := range []int{previous, o.selected} {
			if i < 0 {
				continue
			}
			classes := []string{"contextOption"}
			if o.options[i].Destructive {
				classes = append(classes, "destructive")
			}
			if o.options[i].Shortcut != "" {
				classes = append(classes, "withKey")
			}
			if i == o.selected {
				classes = append(classes, "selected")
			}
			o.doc.SetElementClassesWithoutApply(o.rows[i], classes...)
		}
		o.doc.ApplyStyles()
		row := o.rows[o.selected]
		win, _ := o.doc.GetElementById("window")
		win.UI.ToPanel().ScrollToChild(row.UI)
	}
}

func (o *ContextMenu) Close() {
	defer tracing.NewRegion("ContextMenu.Close").End()
	if existing != o {
		return
	}
	o.unbind()
	o.doc.Destroy()
	o.uiMan.Host.RunNextFrame(o.uiMan.Shutdown)
	existing = nil
	if o.onClose != nil {
		o.onClose()
	}
}

func (o *ContextMenu) clickMiss(*document.Element) {
	defer tracing.NewRegion("ContextMenu.clickMiss").End()
	o.Close()
}

func (o *ContextMenu) clickOption(e *document.Element) {
	defer tracing.NewRegion("ContextMenu.clickOption").End()
	if existing != o {
		return
	}
	idx, err := strconv.Atoi(e.Attribute("data-idx"))
	// Restore focus before the chosen action can open another overlay.
	o.Close()
	if err != nil {
		slog.Error("failed to parse the index of the context option", "error", err)
		return
	}
	if idx < 0 || idx >= len(o.options) {
		slog.Error("the index from the context menu was not valid", "index", idx, "len", len(o.options))
		return
	}
	o.options[idx].Call()
}
