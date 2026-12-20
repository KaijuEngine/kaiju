//go:build android

/******************************************************************************/
/* directory_android.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package filesystem

// #include <android_native_app_glue.h>
import "C"

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"unsafe"

	"kaijuengine.com/klib"
)

func knownPaths() map[string]string {
	return map[string]string{
		"Root": "/",
		"Home": "/home",
	}
}

func imageDirectory() (string, error) {
	userFolder, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(userFolder, "Pictures"), nil
}

var internalDataPath string

// InitializePlatform copies NativeActivity's app-private directory before
// logging starts. No native handle is retained after initialization.
func InitializePlatform(state any) {
	internalDataPath = ""
	ptr, _ := state.(unsafe.Pointer)
	app := (*C.struct_android_app)(ptr)
	if app != nil && app.activity != nil && app.activity.internalDataPath != nil {
		internalDataPath = C.GoString(app.activity.internalDataPath)
	}
}

func gameDirectory() (string, error) {
	if internalDataPath == "" {
		return "", errors.New("Android app data directory unavailable")
	}
	return internalDataPath, nil
}

func openFileInTextEditor(path string) *exec.Cmd {
	return openFileBrowserCommand(path)
}

func openFileBrowserCommand(path string) *exec.Cmd {
	klib.NotYetImplemented(-1)
	return nil
}

func openFileBrowserSelectCommand(path string) *exec.Cmd {
	return openFileBrowserCommand(path)
}

func dialogAvailable(DialogOptions) bool                  { return false }
func openDialog(DialogOptions, uintptr) ([]string, error) { return nil, errors.ErrUnsupported }
