//go:build editor && debug

package integration_testing

import (
	"golang.org/x/sys/windows"
	"kaijuengine.com/engine"
)

func init() {
	// Drive the actual system close command used by the title bar and Alt+F4.
	requestEditorClose = func(host *engine.Host) {
		post := windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")
		const wmSysCommand, scClose = 0x0112, 0xf060
		if ok, _, err := post.Call(uintptr(host.Window.PlatformWindow()), wmSysCommand, scClose, 0); ok == 0 {
			panic(err)
		}
	}
}
