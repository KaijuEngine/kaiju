//go:build editor

package integration_testing

import (
	"encoding/json"
	"os"
	"time"

	"kaijuengine.com/engine"
)

func init() { tests["touchpad-trace"] = traceTouchpad }

// Run on a physical device. Keep events in order and include the independent
// wheel value so duplicate OS delivery is visible in the trace.
func traceTouchpad(host *engine.Host) {
	out := json.NewEncoder(os.Stdout)
	win := host.Window
	start := time.Now()
	caps := win.Touchpad.Capabilities()
	emit := func(v any) {
		if err := out.Encode(v); err != nil {
			panic(err)
		}
	}
	emit(caps)
	host.Updater.AddUpdate(func(float64) {
		if next := win.Touchpad.Capabilities(); next != caps {
			caps = next
			emit(caps)
		}
		frame := host.Frame()
		for e := range win.Touchpad.Events() {
			emit(map[string]any{"frame": frame, "gesture": e})
		}
		if win.Mouse.Scrolled() {
			emit(map[string]any{"frame": frame, "legacy": win.Mouse.Scroll(), "wheel": win.Touchpad.Wheel(&win.Mouse)})
		}
		if time.Since(start) > 20*time.Second {
			os.Exit(0)
		}
	})
}
