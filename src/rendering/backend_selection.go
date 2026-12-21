// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "os"

// Backend names are also accepted by KAIJU_RENDERER. D3D12 is opt-in and
// deliberately fails startup on unsupported platforms or driver errors.
const (
	BackendVulkan = "vulkan"
	BackendD3D12  = "d3d12"
)

// Desktop builds set this with -X before the game creates its first window.
var defaultBackend = BackendVulkan

func configuredBackend() string {
	if override := os.Getenv("KAIJU_RENDERER"); override != "" {
		return override
	}
	return defaultBackend
}
