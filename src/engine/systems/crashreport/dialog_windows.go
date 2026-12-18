package crashreport

import (
	"encoding/json"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// HideWindow would suppress the first dialog as well as the console.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

const (
	closeID   = 2 // IDCANCEL also handles Escape
	commentID = 101
	previewID = 102
	copyID    = 103
	saveID    = 104
	restartID = 105
	sendID    = 106
	statusID  = 107
)

func openDraft(url string) error {
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, target, nil, nil, windows.SW_SHOWNORMAL)
}

// Build a standard, font-scaled DLGTEMPLATE. The system owns tab traversal,
// keyboard shortcuts and the message loop. No renderer or project assets.
func dialogTemplate(c Config, r Report, d draft) []uint16 {
	const (
		button    = 0x80
		edit      = 0x81
		label     = 0x82
		tab       = 0x00010000
		border    = 0x00800000
		scroll    = 0x00200000
		multiline = 0x0004
		readOnly  = 0x0800
	)
	// WS_POPUP | WS_CAPTION | WS_SYSMENU | DS_CENTER | DS_SETFONT | DS_MODALFRAME
	words := []uint16{0x08c0, 0x80c8, 0, 0, 0, 0, 0, 334, 294, 0, 0}
	addText := func(s string) { words = append(words, syscall.StringToUTF16(s)...) }
	addText(r.Application + " — Crash report")
	words = append(words, 9)
	addText("Segoe UI")
	item := func(class, id, x, y, w, h uint16, style uint32, text string) {
		if len(words)%2 != 0 {
			words = append(words, 0)
		}
		words[4]++
		style |= 0x50000000 // WS_CHILD | WS_VISIBLE
		words = append(words, uint16(style), uint16(style>>16), 0, 0, x, y, w, h, id, 0xffff, class)
		addText(text)
		words = append(words, 0)
	}
	heading := r.Application + " closed unexpectedly."
	if r.Error == "Test crash report" {
		heading = "Test report for " + r.Application + " (sample data)"
	}
	item(label, 0, 12, 10, 310, 15, 0x80, heading)
	item(label, 0, 12, 27, 310, 12, 0x80, "What were you doing? (optional)")
	item(edit, commentID, 12, 40, 310, 29, tab|border|multiline|scroll|0x1040, "")
	item(label, 0, 12, 77, 310, 29, 0x80, d.notice)
	item(edit, previewID, 12, 108, 310, 111, tab|border|multiline|scroll|readOnly, "")
	item(button, copyID, 12, 225, 68, 16, tab, "Copy full report")
	item(button, saveID, 84, 225, 68, 16, tab, "Save full report")
	if c.Restart {
		item(button, restartID, 194, 225, 128, 16, tab|3, "Restart after closing")
	}
	item(label, statusID, 12, 244, 310, 17, 0x80, "")
	item(button, closeID, 143, 265, 74, 19, tab|1, "Don't send")
	item(button, sendID, 222, 265, 100, 19, tab, d.label)
	return words
}

func show(c Config, r Report) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	dialog := user.NewProc("DialogBoxIndirectParamW")
	end := user.NewProc("EndDialog")
	setText := user.NewProc("SetDlgItemTextW")
	getText := user.NewProc("GetDlgItemTextW")
	send := user.NewProc("SendDlgItemMessageW")
	checked := user.NewProc("IsDlgButtonChecked")
	d, err := prepare(c, r)
	if err != nil {
		return
	}
	tmpl := dialogTemplate(c, r, d)
	var again bool
	callback := windows.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		set := func(id uintptr, s string) {
			p, _ := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\n", "\r\n"))
			setText.Call(hwnd, id, uintptr(unsafe.Pointer(p)))
		}
		refresh := func() {
			var buf [513]uint16
			getText.Call(hwnd, commentID, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			r.Comment = clean(windows.UTF16ToString(buf[:]), 512)
			d, err = prepare(c, r)
			if err != nil {
				set(previewID, err.Error())
			} else {
				set(previewID, d.preview)
			}
		}
		switch msg {
		case 0x110: // WM_INITDIALOG
			send.Call(hwnd, commentID, 0xc5, 512, 0) // EM_SETLIMITTEXT
			refresh()
			return 1
		case 0x111: // WM_COMMAND
			switch wp & 0xffff {
			case commentID:
				if wp>>16 == 0x300 {
					refresh()
				} // EN_CHANGE
				return 0
			case copyID:
				b, _ := json.MarshalIndent(r, "", "  ")
				set(previewID, string(b))
				send.Call(hwnd, previewID, 0xb1, 0, ^uintptr(0)) // EM_SETSEL
				send.Call(hwnd, previewID, 0x301, 0, 0)          // WM_COPY
				refresh()
				set(statusID, "Full report copied.")
			case saveID:
				if file, e := saveReport(r); e != nil {
					set(statusID, "Could not save report.")
				} else {
					set(statusID, "Saved to "+file)
				}
			case sendID, closeID:
				if wp&0xffff == sendID {
					if err != nil {
						return 1
					}
					if deliver(c, d) != nil {
						set(statusID, "Could not deliver. Try again or save a local copy.")
						return 1
					}
				}
				v, _, _ := checked.Call(hwnd, restartID)
				again = c.Restart && v == 1
				end.Call(hwnd, 1)
			default:
				return 0
			}
			return 1
		}
		return 0
	})
	dialog.Call(0, uintptr(unsafe.Pointer(&tmpl[0])), 0, callback, 0)
	if again {
		restart()
	}
}
