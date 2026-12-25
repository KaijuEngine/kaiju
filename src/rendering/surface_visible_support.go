// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "kaijuengine.com/rendering/spirv"

// Call once with the actual modules passed to Vulkan, after any replacement.
// The proof is valid only for that pipeline and must not survive reloads.
func supportsVisibleSurface(vertex, fragment []byte) bool {
	return spirv.VisibleSurface(vertex, fragment)
}
