//go:build windows && soloud_openal

package backend

import "golang.org/x/sys/windows"

func openALLibrary() (windows.Handle, error) {
	if h, err := windows.LoadLibrary("soft_oal.dll"); err == nil {
		return h, nil
	}
	return windows.LoadLibrary("OpenAL32.dll")
}

var openALSymbol = windows.GetProcAddress
var closeOpenALLibrary = windows.FreeLibrary
