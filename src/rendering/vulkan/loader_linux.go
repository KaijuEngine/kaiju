//go:build !android

package vulkan

import "kaijuengine.com/platform/dynlib"

func openLoader() (dynlib.Library, error) { return dynlib.Open("libvulkan.so.1", "libvulkan.so") }
