package stage_workspace

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func (w *StageWorkspace) chooseEntity(hits []*editor_stage_manager.StageEntity, screen matrix.Vec2, choose func(*editor_stage_manager.StageEntity)) {
	options := make([]context_menu.ContextMenuOption, len(hits))
	labels := make(map[string]int)
	for i, e := range hits {
		label := w.audioMarkerLabel(e, false)
		if label == "" {
			label = "Entity"
		}
		labels[label]++
		options[i] = context_menu.ContextMenuOption{Label: label, Call: func() {
			if w.isOpen {
				choose(e)
			}
		}}
	}
	for i, opt := range options {
		label := opt.Label
		if labels[label] > 1 {
			label += fmt.Sprintf(" (#%d)", hits[i].PickID)
		}
		options[i].Label = fmt.Sprintf("%d. %s", i+1, label)
	}
	w.ed.BlurInterface()
	kb := &w.Host.Window.Keyboard
	var escape *hid.KeyCallbackId
	menu, err := context_menu.Show(w.Host, options, screen, func() {
		if escape != nil {
			kb.RemoveKeyCallback(*escape)
		}
		// A miss closes on press. Keep that press out of the Stage selection tool.
		if w.Host.Window.Cursor.Pressed() {
			w.Host.RunNextFrame(w.ed.FocusInterface)
		} else {
			w.ed.FocusInterface()
		}
	})
	if err != nil {
		slog.Warn("failed to open entity picker", "error", err)
		return
	}
	keyID := kb.AddKeyCallback(func(key int, state hid.KeyState) {
		if key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) {
			w.Host.RunNextFrame(menu.Close)
		}
	})
	escape = &keyID
}
