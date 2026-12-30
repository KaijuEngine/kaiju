//go:build amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package offscreen

import "kaijuengine.com/rendering/internal/d3d12"

// RunDXR runs a windowless shader model 6.5 inline query kernel. Use the
// same ray and hit layout as the Vulkan compute and ray-query paths.
func RunDXR(code []byte, triangles []float32, maxRays int, run BatchReplay) error {
	return d3d12.RunRayQueries(code, triangles, maxRays, run)
}
