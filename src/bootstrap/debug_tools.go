//go:build debug && !js

package bootstrap

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/profiler"
	"kaijuengine.com/tools/html_preview"
)

func setupDebugTools(host *engine.Host) {
	if host.Window.GpuInstance.PrimaryDevice().SupportsUI() {
		profiler.SetupConsole(host)
		html_preview.SetupConsole(host)
	}
}
