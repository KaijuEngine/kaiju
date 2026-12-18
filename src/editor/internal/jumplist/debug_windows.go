package jumplist

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Delve appends random digits *after* .exe if __debug_bin.exe is in use.
// Windows cannot infer an AppUserModelID for that extension (0x80040f07).
// Scope the ID to the checkout so temporary builds never take over the
// installed editor's pinned shortcuts. The taskbar child inherits the cwd.
func debugID(exe, cwd string) string {
	// Recognize both Delve's file and the corresponding shell launch target.
	name := strings.ToLower(filepath.Base(exe))
	if !numberedDebugName(strings.TrimSuffix(name, ".exe")) {
		return ""
	}
	return "KaijuEngine.Editor.Debug." + projectKey(cwd)[:24]
}

func numberedDebugName(name string) bool {
	digits, ok := strings.CutPrefix(name, "__debug_bin.exe")
	return ok && digits != "" && strings.Trim(digits, "0123456789") == ""
}

// ConfigureProcess runs once before the first editor window is created.
func ConfigureProcess() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if id := debugID(exe, cwd); id != "" {
		set := windows.NewLazySystemDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")
		hr, _, _ := set.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(id))))
		if int32(hr) < 0 {
			return fmt.Errorf("SetCurrentProcessExplicitAppUserModelID: HRESULT %#08x", uint32(hr))
		}
	}
	return nil
}

// The shell would open a file association for .exe123 instead of starting
// the editor. Give the same binary an executable name in our private cache.
// Called under the interprocess Jump List lock.
func debugTarget(dir, exe, id string) (string, error) {
	if id == "" || strings.EqualFold(filepath.Ext(exe), ".exe") {
		return exe, nil
	}
	cache := filepath.Join(dir, "jumplist", id)
	if err := os.MkdirAll(cache, 0700); err != nil {
		return "", err
	}
	target := filepath.Join(cache, filepath.Base(exe)+".exe")
	src, err := os.Stat(exe)
	if err != nil {
		return "", err
	}
	// CopyFile preserves the source modification time on other volumes.
	if dst, err := os.Stat(target); err == nil && (os.SameFile(src, dst) ||
		(src.Size() == dst.Size() && src.ModTime().Equal(dst.ModTime()))) {
		return target, nil
	}
	if err := os.Link(exe, target); err != nil {
		// A checkout on another volume cannot share a hard link with AppData.
		copyFile := windows.NewLazySystemDLL("kernel32.dll").NewProc("CopyFileW")
		ok, _, err := copyFile.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(exe))),
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(target))), 1)
		if ok == 0 {
			return "", err
		}
	}
	// Delve may stop the editor without a shutdown callback. Retire old
	// targets on the next build. Windows keeps in-use binaries locked.
	files, _ := os.ReadDir(cache)
	for _, file := range files {
		name, ok := strings.CutSuffix(file.Name(), ".exe")
		if ok && !file.IsDir() && name != filepath.Base(exe) && numberedDebugName(name) {
			os.Remove(filepath.Join(cache, file.Name()))
		}
	}
	return target, nil
}
