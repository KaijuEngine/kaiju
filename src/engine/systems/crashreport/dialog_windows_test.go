package crashreport

import (
	"crypto/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Opt-in desktop smoke test. Only interact with this test's unique dialog.
func TestWindowsMonitorDecline(t *testing.T) {
	if os.Getenv("KAIJU_TEST_CRASH_DIALOG") != "1" {
		t.Skip("requires interactive desktop")
	}
	if name := os.Getenv("KAIJU_TEST_MONITOR_NAME"); name != "" {
		if err := Start(Config{Destination: GitHub, Target: "Example/test"}, name); err != nil {
			t.Fatal(err)
		}
		Breadcrumb("Stage loaded")
		panic("never transmit this")
	}
	user := windows.NewLazySystemDLL("user32.dll")
	find := user.NewProc("FindWindowW")
	send := user.NewProc("SendDlgItemMessageW")
	post := user.NewProc("PostMessageW")
	for _, c := range []Config{{Destination: GitHub, Target: "Example/test"}, {Destination: HTTPS, Target: "https://example.invalid/report"}, {}} {
		name := "Test " + rand.Text()
		title, _ := windows.UTF16PtrFromString(name + " — Crash report")
		reason := "Test crash report"
		if c.Destination == "" {
			reason = "Unhandled panic"
			cmd := exec.Command(os.Args[0], "-test.run=^TestWindowsMonitorDecline$")
			cmd.Env = append(os.Environ(), "KAIJU_TEST_MONITOR_NAME="+name)
			if err := cmd.Run(); err == nil {
				t.Fatal("expected crash")
			}
		} else if err := Preview(c, name); err != nil {
			t.Fatal(err)
		}
		locate := func() uintptr { v, _, _ := find.Call(0, uintptr(unsafe.Pointer(title))); return v }
		waitFor := func(visible bool) uintptr {
			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				if v := locate(); (v != 0) == visible {
					return v
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Fatalf("dialog visible=%v timed out", visible)
			return 0
		}
		hwnd := waitFor(true)
		visible := user.NewProc("IsWindowVisible")
		deadline := time.Now().Add(2 * time.Second)
		for {
			if v, _, _ := visible.Call(hwnd); v != 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Error("hidden dialog")
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		comment, _ := windows.UTF16PtrFromString("test feedback")
		send.Call(hwnd, commentID, 0xc2, 0, uintptr(unsafe.Pointer(comment))) // EM_REPLACESEL simulates typing
		var buf [4096]uint16
		send.Call(hwnd, previewID, 0x0d, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
		post.Call(hwnd, 0x10, 0, 0)
		waitFor(false)
		preview := windows.UTF16ToString(buf[:])
		if !strings.Contains(preview, reason) || strings.Contains(preview, "never transmit this") || !strings.Contains(preview, "test feedback") || !strings.Contains(preview, "Stage loaded") {
			t.Errorf("unexpected preview %q", preview)
		}
	}
}
