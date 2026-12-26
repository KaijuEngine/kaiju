package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func dialog(text string, question bool) bool {
	flags := uintptr(0x10010)
	if question {
		text += "\n\nYes — Restore previous version\nNo — Keep waiting"
		flags = 0x10134
	}
	msg, _ := windows.UTF16PtrFromString(text)
	title, _ := windows.UTF16PtrFromString("Kaiju editor recovery")
	result, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), flags)
	return question && result == 6
}
