//go:build windows && soloud_openal

package backend

import "kaijuengine.com/platform/dynlib"

func openALLibrary() (dynlib.Library, error) { return dynlib.Open("soft_oal.dll", "OpenAL32.dll") }
