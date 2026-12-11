//go:build linux && !android && amd64 && soloud_openal

package backend

import "kaijuengine.com/platform/dynlib"

func openALLibrary() (dynlib.Library, error) { return dynlib.Open("libopenal.so.1") }
