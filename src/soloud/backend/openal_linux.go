//go:build linux && !android && amd64 && soloud_openal

package backend

import "github.com/ebitengine/purego"

func openALLibrary() (uintptr, error) {
	return purego.Dlopen("libopenal.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
}

var openALSymbol = purego.Dlsym
var closeOpenALLibrary = purego.Dlclose
