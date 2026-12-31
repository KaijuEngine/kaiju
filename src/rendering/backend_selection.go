// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"runtime"
)

// Backend names are also accepted by KAIJU_RENDERER. D3D12 is opt-in and
// deliberately fails startup on unsupported platforms or driver errors.
const (
	BackendVulkan = "vulkan"
	BackendD3D12  = "d3d12"
	BackendWebGPU = "webgpu"
)

// Desktop builds set this with -X before the game creates its first window.
var defaultBackend = BackendVulkan

// SetDefaultBackend selects the process default before creating any windows.
// KAIJU_RENDERER still takes precedence. Child processes keep their own defaults.
func SetDefaultBackend(name string) {
	defaultBackend = name
}

// ConfiguredBackend reports the startup choice for new graphics devices.
func ConfiguredBackend() string {
	if runtime.GOOS == "js" {
		return BackendWebGPU
	}
	if override := os.Getenv("KAIJU_RENDERER"); override != "" {
		return override
	}
	return defaultBackend
}
