//go:build windows

/******************************************************************************
/* com_windows.go                                                             */
/******************************************************************************/
/* Pure-Go COM plumbing shared by the Windows SoLoud backends (Phase 11).      */
/* No cgo: DLLs are loaded through golang.org/x/sys/windows LazyDLLs and      */
/* interface methods are invoked by reading the vtable pointer out of the     */
/* COM object and calling the slot through syscall.SyscallN (the Windows      */
/* x64 native ABI, the same path LazyProc.Call uses). This is the technique   */
/* proven by kaiju/src/platform/windowing/window_windows.go.                  */
/*                                                                            */
/* unsafe is required here to read COM vtables and to view device-owned       */
/* byte buffers as typed slices; it is confined to this file and the backend  */
/* ports that use it (the core soloud package stays unsafe-free).             */
/******************************************************************************/

package backend

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"kaijuengine.com/platform/dynlib"
)

var (
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
)

var (
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")

	procCreateEventW        = kernel32.NewProc("CreateEventW")
	procSetEvent            = kernel32.NewProc("SetEvent")
	procWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle         = kernel32.NewProc("CloseHandle")
)

// COM status codes and constants used by the backends.
const (
	// S_OK and E_NOINTERFACE/E_POINTER are HRESULTs.
	sOK                 = 0x00000000
	eNoInterface        = 0x80004002
	failedHR            = 0x80000000 // severity bit: FAILED(hr) in C++
	clsctxAll           = 0x17       // CLSCTX_INPROC_SERVER|_HANDLER|_LOCAL_SERVER|_REMOTE_SERVER
	coinitMultithreaded = 0x0        // COINIT_MULTITHREADED

	// WaitForSingleObject results / timeout.
	waitObject0  = 0x00000000
	waitInfinite = 0xFFFFFFFF
)

// Waveform format tags shared by the Windows backends (mmreg.h).
const (
	waveFormatTagPCM = 1 // WAVE_FORMAT_PCM
)

// waveFormatEx contains the WAVEFORMATEX fields used for PCM output.
type waveFormatEx struct {
	wFormatTag      uint16
	nChannels       uint16
	nSamplesPerSec  uint32
	nAvgBytesPerSec uint32
	nBlockAlign     uint16
	wBitsPerSample  uint16
	cbSize          uint16
}

// failed mirrors the C++ FAILED(hr) macro (severity bit set).
func failed(hr uintptr) bool {
	return hr&failedHR != 0
}

// Every COM interface starts with a pointer to the first vtable slot.
// Keep the native pointer returned through COM out-parameters intact.
type comInterface struct {
	vtbl *uintptr
}

// comCall invokes vtable slot aIndex (0-based, IUnknown first) on the COM
// interface at aItf, prepending the interface pointer as the C++ `this`
// argument. Slot addresses are resolved per call from the object's vtable —
// the same thing the C++ compiler-generated call does.
// Callers pass Go out-parameters as uintptrs. Keep them pinned across the
// variadic forwarding and any stack growth before the Windows call.
//
//go:uintptrescapes
func comCall(aItf *comInterface, aIndex int, aArgs ...uintptr) uintptr {
	fn := comMethod(aItf, aIndex)
	r1, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(unsafe.Pointer(aItf))}, aArgs...)...)
	return r1
}

func comMethod(itf *comInterface, index int) uintptr {
	return *(*uintptr)(unsafe.Add(unsafe.Pointer(itf.vtbl), uintptr(index)*unsafe.Sizeof(uintptr(0))))
}

// coCreateInstance mirrors CoCreateInstance(rclsid, NULL, CLSCTX_ALL, riid,
// &ppv). Returns the interface pointer and the HRESULT.
func coCreateInstance(aClsid *windows.GUID, aIid *windows.GUID) (*comInterface, uintptr) {
	var out *comInterface
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(aClsid)),
		0, // pUnkOuter
		clsctxAll,
		uintptr(unsafe.Pointer(aIid)),
		uintptr(unsafe.Pointer(&out)))
	return out, hr
}

// createEvent mirrors CreateEvent(0, FALSE, FALSE, 0): an auto-reset event,
// initially non-signaled, unnamed. Returns the HANDLE (0 on failure).
func createEvent() uintptr {
	h, _, _ := procCreateEventW.Call(0, 0, 0, 0)
	return h
}

// setEvent mirrors SetEvent.
func setEvent(aHandle uintptr) {
	procSetEvent.Call(aHandle)
}

// waitForSingleObject mirrors WaitForSingleObject; returns WAIT_OBJECT_0,
// WAIT_TIMEOUT, ... .
func waitForSingleObject(aHandle uintptr, aMilliseconds uint32) uint32 {
	return uint32(dynlib.Call2(procWaitForSingleObject.Addr(), aHandle, uintptr(aMilliseconds)))
}

// closeHandle mirrors CloseHandle.
func closeHandle(aHandle uintptr) {
	procCloseHandle.Call(aHandle)
}

// safeRelease mirrors the C++ SAFE_RELEASE macro: Release() and nil out.
func safeRelease(aItf **comInterface) {
	if *aItf != nil {
		comCall(*aItf, 2) // IUnknown::Release is vtable slot 2 (QI=0, AddRef=1)
		*aItf = nil
	}
}
