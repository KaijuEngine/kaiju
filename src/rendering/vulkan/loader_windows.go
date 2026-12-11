package vulkan

import "kaijuengine.com/platform/dynlib"

func openLoader() (dynlib.Library, error) { return dynlib.OpenSystem("vulkan-1.dll") }
