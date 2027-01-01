package material_workspace

import (
	"fmt"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type paneLayout struct {
	drag                      string
	left, right, split, width int
	expanded, appearance      bool
	inspectorLeft             bool
}

func (p *paneLayout) fit(width int) {
	if p.left == 0 {
		p.left, p.right, p.split = 226, 288, 40
	}
	p.width = width
	p.left = max(198, min(p.left, width-288-480))
	p.right = max(288, min(p.right, width-p.left-480))
	p.split = max(25, min(p.split, 68))
}

// Keep the controls in logical pixels and the preview split proportional
// when dragging to another display. Reflow does not rebuild graph or rows.
func (w *Workspace) layout() {
	win := w.Host.Window
	p := &w.panes
	before := *p
	scale := win.UIScale()
	width := int(matrix.Round(float32(win.Width()) / scale))
	mouse := &win.Mouse
	if !w.IsBlurred && mouse.Down(hid.MouseButtonLeft) {
		x := int(mouse.ScreenPosition().X() / matrix.Float(scale))
		switch p.drag {
		case "leftGrip":
			if p.inspectorLeft {
				p.right = x
			} else {
				p.left = x
			}
		case "rightGrip":
			if p.inspectorLeft {
				p.left = width - x
			} else {
				p.right = width - x
			}
		case "splitGrip":
			if point, ok := w.el("center").UI.CursorPositionInBox(); ok {
				p.split = int(matrix.Round(100 * point[1]))
			}
		}
	} else {
		p.drag = ""
	}
	p.fit(width)
	p.expanded, p.appearance = w.expanded, w.tab == "appearance"
	if *p == before {
		return
	}
	set := func(id, key, value string) { w.Doc.SetElementStylePropertyWithoutApply(w.el(id), key, value) }
	px := func(x int) string { return fmt.Sprintf("%dpx", x) }
	// Reserve room for the material state before letting the name field grow.
	// Widths are logical pixels, including on a high-DPI display.
	set("name", "width", px(max(90, min(185, width-790))))
	// Give the preview actions the space they need before expanding the
	// two pickers. A narrow center can occur even on a wide screen when
	// the artist enlarges the library or inspector.
	center := width - p.left - p.right
	// Reserve 211px for the four actions, 10px for gaps and 4px of padding.
	picker := px(max(84, min(112, (center-225)/2)))
	set("mesh", "width", picker)
	set("rig", "width", picker)
	set("library", "width", px(p.left))
	set("inspector", "width", px(p.right))
	left, right := p.left, p.right
	if p.inspectorLeft {
		left, right = right, left
		set("inspector", "left", "0px")
		set("library", "left", "calc(100% - "+px(right)+")")
	} else {
		set("inspector", "left", "calc(100% - "+px(right)+")")
		set("library", "left", "0px")
	}
	set("center", "left", px(left))
	set("center", "width", fmt.Sprintf("calc(100%% - %dpx)", p.left+p.right))
	set("leftGrip", "left", px(left-4))
	set("rightGrip", "right", px(right-4))
	w.class("splitGrip", !p.expanded && !p.appearance)
	top := fmt.Sprintf("%d%%", p.split)
	set("splitGrip", "top", "calc("+top+" - 5px)")
	if p.appearance {
		top = "calc(100% - var(--bar))"
	} else if p.expanded {
		top = "var(--bar)"
	}
	set("tabs", "top", top)
	if p.appearance {
		set("preview", "height", "calc(100% - var(--bar) - var(--bar))")
	} else if p.expanded {
		set("preview", "height", "1px")
		set("lower", "top", "calc(var(--bar) + var(--bar))")
		set("lower", "height", "calc(100% - var(--bar) - var(--bar))")
	} else {
		set("preview", "height", "calc("+top+" - var(--bar))")
		set("lower", "top", "calc("+top+" + var(--bar))")
		set("lower", "height", fmt.Sprintf("calc(%d%% - var(--bar))", 100-p.split))
	}
	if !w.rebuild && !w.repalette {
		w.Doc.ApplyStyles()
	}
}
