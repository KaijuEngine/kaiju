//go:build windows && (amd64 || arm64)

package backend

import (
	"testing"
	"unsafe"
)

// Exercise the COM ABI through the actual callback trampolines without an
// audio device or a change to the system's default endpoint.
func TestWASAPINotificationClient(t *testing.T) {
	event := createEvent()
	if event == 0 {
		t.Fatal("CreateEvent failed")
	}
	defer closeHandle(event)
	client := newMMNotificationClient(event)
	if client == nil {
		t.Fatal("notification client allocation failed")
	}
	defer mmncRelease(client)
	itf := &client.comInterface
	var out *comInterface
	if hr := comCall(itf, 0, uintptr(unsafe.Pointer(&iidIMMNotificationClient)), uintptr(unsafe.Pointer(&out))); hr != sOK || out != itf {
		t.Fatalf("QueryInterface returned %#x, %p, want the same client", hr, out)
	}
	if n := comCall(out, 1); n != 3 {
		t.Fatalf("AddRef returned %d, want 3", n)
	}
	if n := comCall(out, 2); n != 2 {
		t.Fatalf("Release returned %d, want 2", n)
	}
	safeRelease(&out)
	if out != nil || client.ref.Load() != 1 {
		t.Fatal("safeRelease did not clear the interface and release its reference")
	}
	out = itf
	if hr := comCall(itf, 0, uintptr(unsafe.Pointer(&iidIAudioClient)), uintptr(unsafe.Pointer(&out))); uint32(hr) != eNoInterface || out != nil {
		t.Fatalf("unsupported QueryInterface returned %#x, %p", hr, out)
	}

	const onDefaultDeviceChanged = 6
	const eCapture = 1
	comCall(itf, onDefaultDeviceChanged, eCapture, eConsole, 0)
	if client.resetRequired.Load() || waitForSingleObject(event, 0) == waitObject0 {
		t.Fatal("capture endpoint change woke the render thread")
	}
	comCall(itf, onDefaultDeviceChanged, eRender, eConsole, 0)
	if !client.resetRequired.Swap(false) || waitForSingleObject(event, 0) != waitObject0 {
		t.Fatal("render endpoint change did not request a reset and signal the event")
	}
}
