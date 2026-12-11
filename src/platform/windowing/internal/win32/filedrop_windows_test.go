//go:build editor || filedrop

package win32

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"
)

func TestUnicodeFileDrop(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := New("Drop", 320, 240, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	want := []string{"C:\\games\\窓.txt", "C:\\games\\🐉.png"}
	var got []string
	w.SetFileDropEnabled(true, func(x, y int, paths []string) {
		if x != 15 || y != 31 {
			t.Errorf("drop location = (%d,%d)", x, y)
		}
		got = paths
	})
	w.Poll()

	// WM_DROPFILES owns an HGLOBAL containing DROPFILES and a double-NUL
	// terminated list. DragFinish releases the allocation in the receiver.
	type dropFiles struct {
		offset          uint32
		position        point
		nonClient, wide uint32
	}
	size := unsafe.Sizeof(dropFiles{})
	names := utf16.Encode([]rune(strings.Join(want, "\x00") + "\x00\x00"))
	h, _, err := procGlobalAlloc.Call(gmemMoveable, size+uintptr(len(names)*2))
	if h == 0 {
		t.Fatal(err)
	}
	addr, _, err := procGlobalLock.Call(h)
	if addr == 0 {
		procGlobalFree.Call(h)
		t.Fatal(err)
	}
	data := nativePointer(addr)
	*(*dropFiles)(data) = dropFiles{offset: uint32(size), position: point{15, 31}, wide: 1}
	copy(unsafe.Slice((*uint16)(unsafe.Add(data, size)), len(names)), names)
	procGlobalUnlock.Call(h)
	procSendMessageW.Call(w.hwnd, wmDropFiles, h, 0)
	if !slices.Equal(got, want) {
		t.Fatalf("drop = %q", got)
	}
}
