package filesystem

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Exercise the real modal dialogs only on an interactive test desktop. Scope
// cancellation to the dedicated test thread, never another application's UI.
func TestNativeDialogCancelAndSelect(t *testing.T) {
	if os.Getenv("KAIJU_TEST_DIALOG") != "1" {
		t.Skip("requires a Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid := windows.GetCurrentThreadId()
	user := windows.NewLazySystemDLL("user32.dll")
	enumerate := user.NewProc("EnumThreadWindows")
	className := user.NewProc("GetClassNameW")
	post := user.NewProc("PostMessageW")
	var accept atomic.Bool
	dismiss := windows.NewCallback(func(hwnd, unused uintptr) uintptr {
		var buf [64]uint16
		className.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if windows.UTF16ToString(buf[:]) == "#32770" {
			if accept.Load() {
				post.Call(hwnd, 0x0111, 1, 0) // WM_COMMAND, IDOK
			} else {
				post.Call(hwnd, 0x0010, 0, 0)
			}
		}
		return 1
	})
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				enumerate.Call(uintptr(tid), dismiss, 0)
			}
		}
	}()
	for _, options := range []DialogOptions{
		{Mode: DialogOpenFile, MultiSelect: true, Extensions: []DialogExtension{{"Images", ".png"}, {"Text", ".txt"}}},
		{Mode: DialogOpenFolder},
		{Mode: DialogOpenFolder, MultiSelect: true},
		{Mode: DialogSaveFile, FileName: "test 🐉.txt", Extensions: []DialogExtension{{"Text", ".txt"}}},
	} {
		options.StartingPath = os.TempDir()
		options.Title = "Kaiju picker test"
		paths, err := OpenDialogWindow(options, nil)
		if err != nil || paths != nil {
			t.Fatalf("options=%+v paths=%v error=%v", options, paths, err)
		}
	}
	cancelled := 0
	for _, save := range []bool{false, true} {
		ok := func(string) { t.Error("unexpected selection") }
		cancel := func() { cancelled++ }
		var err error
		if save {
			err = OpenSaveFileDialogWindow(os.TempDir(), "", nil, ok, cancel, nil)
		} else {
			err = OpenFileDialogWindow(os.TempDir(), nil, ok, cancel, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if cancelled != 2 {
		t.Fatalf("got %d cancellation callbacks", cancelled)
	}

	// The shell returns long paths even when TEMP contains an 8.3 alias.
	// Resolve the existing directory before joining the new save filename.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, second := "test 🐉.TXT", "two words.txt"
	for _, name := range []string{first, second} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	accept.Store(true)
	for _, tc := range []struct {
		mode DialogMode
		name string
		want []string
	}{
		{DialogOpenFile, first, []string{filepath.Join(dir, first)}},
		{DialogOpenFile, `"` + first + `" "` + second + `"`, []string{filepath.Join(dir, first), filepath.Join(dir, second)}},
		{DialogOpenFolder, "", []string{dir}},
		{DialogSaveFile, "new file.txt", []string{filepath.Join(dir, "new file.txt")}},
	} {
		options := DialogOptions{Mode: tc.mode, StartingPath: dir, FileName: tc.name, MultiSelect: len(tc.want) > 1, Extensions: []DialogExtension{{"Text", ".txt"}}}
		paths, err := OpenDialogWindow(options, nil)
		if err != nil || !slices.Equal(paths, tc.want) {
			t.Fatalf("options=%+v paths=%v err=%v", options, paths, err)
		}
	}
}
