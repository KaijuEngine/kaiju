//go:build windows

/******************************************************************************/
/* filedialog_windows.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package filesystem

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comdlg32             = windows.NewLazySystemDLL("comdlg32.dll")
	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	extendedError        = comdlg32.NewProc("CommDlgExtendedError")
	procGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
)

const (
	ofnPathMustExist    = 0x00000800
	ofnOverwritePrompt  = 0x00000002
	ofnNoReadOnlyReturn = 0x00008000

	ofnNoChangeDir   = 8
	ofnFileMustExist = 0x1000
)

// openFileNameW mirrors the Win32 OPENFILENAMEW structure. Field order and
// types must match the Windows x64 layout exactly; lStructSize is set from
// unsafe.Sizeof so the struct can never drift silently.
type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         windows.HWND
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    uintptr
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// dialogFilter builds the NUL-separated filter string expected by
// GetOpenFileNameW/GetSaveFileNameW: "Name\x00*.ext\x00...\x00".
func dialogFilter(extensions []DialogExtension) string {
	if len(extensions) == 0 {
		return "All Files\x00*.*\x00"
	}
	var ext strings.Builder
	for i := range extensions {
		e := &extensions[i]
		ext.WriteString(e.Name)
		ext.WriteByte(0)
		ext.WriteByte('*')
		ext.WriteString(e.Extension)
		ext.WriteByte(0)
	}
	return ext.String()
}

// utf16WithTerminator converts a string that may contain interior NUL bytes
// (the filter strings do) into a NUL-terminated UTF-16 slice.
func utf16WithTerminator(s string) []uint16 {
	return append(utf16.Encode([]rune(s)), 0)
}

func openFileDialogWindow(startPath string, extensions []DialogExtension, ok func(string), cancel func(), owner unsafe.Pointer) error {
	return showFileDialog(false, startPath, "", extensions, ok, cancel, owner)
}

func openSaveFileDialogWindow(startPath, fileName string, extensions []DialogExtension, ok func(string), cancel func(), owner unsafe.Pointer) error {
	return showFileDialog(true, startPath, fileName, extensions, ok, cancel, owner)
}

func showFileDialog(save bool, startPath, fileName string, extensions []DialogExtension, ok func(string), cancel func(), owner unsafe.Pointer) error {
	dir, err := windows.UTF16PtrFromString(startPath)
	if err != nil {
		return err
	}
	name, err := windows.UTF16FromString(fileName)
	if err != nil {
		return err
	}
	buf := make([]uint16, max(32768, len(name)))
	copy(buf, name)
	filter := utf16WithTerminator(dialogFilter(extensions))
	ofn := openFileNameW{lStructSize: uint32(unsafe.Sizeof(openFileNameW{})), hwndOwner: windows.HWND(uintptr(owner)), lpstrFilter: &filter[0], lpstrFile: &buf[0], nMaxFile: uint32(len(buf)), lpstrInitialDir: dir, flags: ofnPathMustExist | ofnNoChangeDir}
	proc := procGetOpenFileNameW
	if save {
		proc = procGetSaveFileNameW
		ofn.flags |= ofnOverwritePrompt | ofnNoReadOnlyReturn
	} else {
		ofn.flags |= ofnFileMustExist
	}
	// CommDlgExtendedError reports the last dialog on this OS thread.
	runtime.LockOSThread()
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&ofn)))
	var code uintptr
	if r == 0 {
		code, _, _ = extendedError.Call()
	}
	runtime.UnlockOSThread()
	runtime.KeepAlive(&ofn)
	if code != 0 {
		return fmt.Errorf("common file dialog failed (0x%x)", code)
	}
	if r != 0 {
		if ok != nil {
			ok(windows.UTF16ToString(buf))
		}
	} else if cancel != nil {
		cancel()
	}
	return nil
}
