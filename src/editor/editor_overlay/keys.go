// Package editor_overlay provides shared modal keyboard handling.
package editor_overlay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
)

// OnKey defers handling until keyboard dispatch has finished. Closing a
// popup may unregister callbacks or open a new modal on the same key.
func OnKey(host *engine.Host, handle func(int)) func() {
	active := true
	var pending []int
	kb := &host.Window.Keyboard
	id := kb.AddKeyCallback(func(key int, state hid.KeyState) {
		if state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased {
			// Frame callbacks are unordered. Drain one queue in key press order.
			pending = append(pending, key)
			if len(pending) != 1 {
				return
			}
			host.RunNextFrame(func() {
				keys := pending
				pending = nil
				for _, pressed := range keys {
					if !active {
						return
					}
					handle(pressed)
				}
			})
		}
	})
	return func() {
		if active {
			active = false
			kb.RemoveKeyCallback(id)
		}
	}
}

func OnEscape(host *engine.Host, cancel func()) func() {
	return OnKey(host, func(key int) {
		if key == hid.KeyboardKeyEscape {
			cancel()
		}
	})
}
