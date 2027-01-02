//go:build windows && (amd64 || arm64)

// WASAPI backend adapted from the SoLoud 20200207 port. One COM apartment
// owns the device from initialization through hotplug and shutdown.
package backend

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/soloud"
)

// GUIDs (from mmdeviceapi.h / audioclient.h /unknwn.h).
var (
	clsidMMDeviceEnumerator  = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}} // CLSID_MMDeviceEnumerator
	iidIMMDeviceEnumerator   = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}} // IID_IMMDeviceEnumerator
	iidIAudioClient          = windows.GUID{Data1: 0x1CB9AD4C, Data2: 0xDBFA, Data3: 0x4C32, Data4: [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}} // IID_IAudioClient
	iidIAudioRenderClient    = windows.GUID{Data1: 0xF294ACFC, Data2: 0x3146, Data3: 0x4483, Data4: [8]byte{0xA7, 0xBF, 0xAD, 0xDC, 0xA7, 0xC2, 0x60, 0xE2}} // IID_IAudioRenderClient
	iidIUnknown              = windows.GUID{Data1: 0x00000000, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}} // IID_IUnknown
	iidIMMNotificationClient = windows.GUID{Data1: 0x7991EEC9, Data2: 0x7E89, Data3: 0x4D85, Data4: [8]byte{0x83, 0x90, 0x6C, 0x70, 0x3E, 0xC7, 0x10, 0x62}} // IID_IMMNotificationClient
)

// Vtable slot indices (IUnknown occupies slots 0-2 on every interface).
const (
	// IMMDeviceEnumerator
	vtblEnumGetDefaultAudioEndpoint                = 4
	vtblEnumRegisterEndpointNotificationCallback   = 6
	vtblEnumUnregisterEndpointNotificationCallback = 7
	// IMMDevice
	vtblDeviceActivate = 3
	// IAudioClient
	vtblAudioClientInitialize        = 3
	vtblAudioClientGetBufferSize     = 4
	vtblAudioClientGetCurrentPadding = 6
	vtblAudioClientStart             = 10
	vtblAudioClientStop              = 11
	vtblAudioClientSetEventHandle    = 13
	vtblAudioClientGetService        = 14
	// IAudioRenderClient
	vtblRenderGetBuffer     = 3
	vtblRenderReleaseBuffer = 4
)

// WASAPI constants (mmdeviceapi.h / audioclient.h).
const (
	eRender              = 0          // EDataFlow
	eConsole             = 0          // ERole
	audclntShared        = 0          // AUDCLNT_SHAREMODE_SHARED
	audclntEventCallback = 0x00040000 // AUDCLNT_STREAMFLAGS_EVENTCALLBACK
)

// wasapiData mirrors struct WASAPIData. Windows owns the COM interfaces.
type wasapiData struct {
	deviceEnumerator *comInterface // IMMDeviceEnumerator*
	device           *comInterface // IMMDevice*
	audioClient      *comInterface // IAudioClient*
	renderClient     *comInterface // IAudioRenderClient*
	bufferEndEvent   uintptr       // HANDLE
	stopping         atomic.Bool
	done             chan struct{}
	soloud           *soloud.Soloud
	bufferFrames     uint32 // UINT32
	padding          uint32
	buffer           *int16
	duration         int64 // REFERENCE_TIME
	sampleRate       uint32
}

// immNotificationClientMethods is the IMMNotificationClient vtable size:
// 3 IUnknown slots + 5 notification methods.
const immNotificationClientMethods = 8

// Windows retains the IMMNotificationClient pointer between registration and
// unregistration. The object and its vtable share one native allocation and
// refer only to native memory, callback entry points and the event handle.
type mmNotificationClient struct {
	comInterface
	methods        [immNotificationClientMethods]uintptr
	bufferEndEvent uintptr
	ref            atomic.Int32
	resetRequired  atomic.Bool
}

// Create the callback trampolines once and copy their addresses into each client.
var mmncVTable = sync.OnceValue(func() [immNotificationClientMethods]uintptr {
	return [immNotificationClientMethods]uintptr{
		syscall.NewCallback(mmncQueryInterface),
		syscall.NewCallback(mmncAddRef),
		syscall.NewCallback(mmncRelease),
		syscall.NewCallback(mmncOnDeviceStateChanged),
		syscall.NewCallback(mmncOnDeviceAdded),
		syscall.NewCallback(mmncOnDeviceRemoved),
		syscall.NewCallback(mmncOnDefaultDeviceChanged),
		syscall.NewCallback(mmncOnPropertyValueChanged),
	}
})

var procNtAllocateVirtualMemory = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtAllocateVirtualMemory")

func newMMNotificationClient(event uintptr) *mmNotificationClient {
	// NtAllocateVirtualMemory returns the native address via a pointer
	// out-parameter, just like the COM methods used by the backend.
	var c *mmNotificationClient
	size := unsafe.Sizeof(*c)
	status, _, _ := procNtAllocateVirtualMemory.Call(uintptr(windows.CurrentProcess()),
		uintptr(unsafe.Pointer(&c)), 0, uintptr(unsafe.Pointer(&size)),
		windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if int32(status) < 0 || c == nil {
		return nil
	}
	c.methods = mmncVTable()
	c.vtbl = &c.methods[0]
	c.bufferEndEvent = event
	c.ref.Store(1)
	return c
}

// mmncQueryInterface mirrors MMNotificationClient::QueryInterface.
func mmncQueryInterface(c *mmNotificationClient, riid *windows.GUID, ppvInterface **mmNotificationClient) uintptr {
	if *riid == iidIUnknown || *riid == iidIMMNotificationClient {
		c.ref.Add(1)
		*ppvInterface = c
		return sOK
	}
	*ppvInterface = nil
	return eNoInterface
}

// mmncAddRef mirrors MMNotificationClient::AddRef (InterlockedIncrement).
func mmncAddRef(c *mmNotificationClient) uintptr {
	return uintptr(c.ref.Add(1))
}

// mmncRelease mirrors MMNotificationClient::Release.
func mmncRelease(c *mmNotificationClient) uintptr {
	n := c.ref.Add(-1)
	if n == 0 {
		windows.VirtualFree(uintptr(unsafe.Pointer(c)), 0, windows.MEM_RELEASE)
	}
	return uintptr(n)
}

// mmncOnDeviceStateChanged mirrors ...::OnDeviceStateChanged (S_OK, unused).
func mmncOnDeviceStateChanged(this uintptr, pwstrDeviceId uintptr, dwNewState uintptr) uintptr {
	return sOK
}

// mmncOnDeviceAdded mirrors ...::OnDeviceAdded (S_OK, unused).
func mmncOnDeviceAdded(this uintptr, pwstrDeviceId uintptr) uintptr {
	return sOK
}

// mmncOnDeviceRemoved mirrors ...::OnDeviceRemoved (S_OK, unused).
func mmncOnDeviceRemoved(this uintptr, pwstrDeviceId uintptr) uintptr {
	return sOK
}

// mmncOnPropertyValueChanged mirrors ...::OnPropertyValueChanged (S_OK, unused).
func mmncOnPropertyValueChanged(this uintptr, pwstrDeviceId uintptr, key uintptr) uintptr {
	return sOK
}

// mmncOnDefaultDeviceChanged mirrors ...::OnDefaultDeviceChanged: the default
// rendering device just changed -> notify the thread to recreate the graph.
func mmncOnDefaultDeviceChanged(c *mmNotificationClient, flow uintptr, role uintptr, pwstrDefaultDeviceId uintptr) uintptr {
	if flow == eRender {
		c.resetRequired.Store(true)
		setEvent(c.bufferEndEvent)
	}
	return sOK
}

// openEndpoint requests the mixer's stereo PCM format. WASAPI converts to
// the endpoint's channel layout and sample rate, including after a hotplug.
func (d *wasapiData) openEndpoint() bool {
	if failed(comCall(d.deviceEnumerator, vtblEnumGetDefaultAudioEndpoint, eRender, eConsole, uintptr(unsafe.Pointer(&d.device)))) ||
		failed(comCall(d.device, vtblDeviceActivate, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&d.audioClient)))) {
		return false
	}
	f := waveFormatEx{wFormatTag: waveFormatTagPCM, nChannels: 2, nSamplesPerSec: d.sampleRate, nAvgBytesPerSec: d.sampleRate * 4, nBlockAlign: 4, wBitsPerSample: 16}
	const autoConvertPCM = 0x80000000 // AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM
	return !failed(comCall(d.audioClient, vtblAudioClientInitialize, audclntShared, audclntEventCallback|autoConvertPCM, uintptr(d.duration), 0, uintptr(unsafe.Pointer(&f)), 0)) &&
		!failed(comCall(d.audioClient, vtblAudioClientGetBufferSize, uintptr(unsafe.Pointer(&d.bufferFrames)))) && d.bufferFrames > 0 &&
		!failed(comCall(d.audioClient, vtblAudioClientGetService, uintptr(unsafe.Pointer(&iidIAudioRenderClient)), uintptr(unsafe.Pointer(&d.renderClient)))) &&
		!failed(comCall(d.audioClient, vtblAudioClientSetEventHandle, d.bufferEndEvent))
}

func (d *wasapiData) releaseEndpoint() {
	if d.audioClient != nil {
		comCall(d.audioClient, vtblAudioClientStop)
	}
	safeRelease(&d.renderClient)
	safeRelease(&d.audioClient)
	safeRelease(&d.device)
}

func (d *wasapiData) fillBuffer() bool {
	// The audio thread exclusively owns these out parameters. COM writes
	// them synchronously, and the returned samples belong to WASAPI.
	if failed(dynlib.Call2(comMethod(d.audioClient, vtblAudioClientGetCurrentPadding), uintptr(unsafe.Pointer(d.audioClient)), uintptr(unsafe.Pointer(&d.padding)))) || d.padding > d.bufferFrames {
		return false
	}
	frames := d.bufferFrames - d.padding
	if frames == 0 {
		return true
	}
	if failed(dynlib.Call3(comMethod(d.renderClient, vtblRenderGetBuffer), uintptr(unsafe.Pointer(d.renderClient)), uintptr(frames), uintptr(unsafe.Pointer(&d.buffer)))) {
		return false
	}
	d.soloud.MixSigned16(unsafe.Slice(d.buffer, int(frames)*2), uint(frames))
	d.buffer = nil
	return !failed(dynlib.Call3(comMethod(d.renderClient, vtblRenderReleaseBuffer), uintptr(unsafe.Pointer(d.renderClient)), uintptr(frames), 0))
}

func (d *wasapiData) run(flags uint, ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(d.done)
	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	if failed(hr) {
		ready <- false
		return
	}
	defer procCoUninitialize.Call()
	d.deviceEnumerator, hr = coCreateInstance(&clsidMMDeviceEnumerator, &iidIMMDeviceEnumerator)
	if failed(hr) {
		ready <- false
		return
	}
	client := newMMNotificationClient(d.bufferEndEvent)
	if client != nil {
		// IMMDeviceEnumerator does not AddRef or Release notification clients.
		// Keep our reference until after unregistration and enumerator teardown.
		defer mmncRelease(client)
	}
	defer safeRelease(&d.deviceEnumerator)
	if client != nil && !failed(comCall(d.deviceEnumerator, vtblEnumRegisterEndpointNotificationCallback, uintptr(unsafe.Pointer(client)))) {
		defer comCall(d.deviceEnumerator, vtblEnumUnregisterEndpointNotificationCallback, uintptr(unsafe.Pointer(client)))
	}
	defer d.releaseEndpoint()
	if !d.openEndpoint() {
		ready <- false
		return
	}
	d.soloud.BackendPostInit(uint(d.sampleRate), uint(d.bufferFrames), flags, 2)
	if !d.fillBuffer() || failed(comCall(d.audioClient, vtblAudioClientStart)) {
		ready <- false
		return
	}
	ready <- true
	for !d.stopping.Load() {
		waitForSingleObject(d.bufferEndEvent, 250)
		if d.stopping.Load() {
			return
		}
		reset := client != nil && client.resetRequired.Swap(false)
		if !reset && d.audioClient != nil && d.fillBuffer() {
			continue
		}
		d.releaseEndpoint()
		if !d.openEndpoint() || !d.fillBuffer() || failed(comCall(d.audioClient, vtblAudioClientStart)) {
			d.releaseEndpoint()
		}
	}
}

func wasapiInit(s *soloud.Soloud, flags, rate, buffer, channels uint) soloud.Result {
	d := &wasapiData{soloud: s, bufferEndEvent: createEvent(), done: make(chan struct{}),
		sampleRate: uint32(rate), duration: int64(buffer) * 10000000 / int64(rate)}
	if d.bufferEndEvent == 0 {
		return soloud.UNKNOWN_ERROR
	}
	ready := make(chan bool)
	go d.run(flags, ready)
	if !<-ready {
		<-d.done
		closeHandle(d.bufferEndEvent)
		return soloud.UNKNOWN_ERROR
	}
	s.SetBackendCleanupFunc(func(*soloud.Soloud) {
		d.stopping.Store(true)
		setEvent(d.bufferEndEvent)
		<-d.done
		closeHandle(d.bufferEndEvent)
	})
	s.SetBackendString("WASAPI")
	return soloud.SO_NO_ERROR
}

// init registers the backend under its BACKENDS id, mirroring the
// WITH_WASAPI block in Soloud::init (AUTO-capable; AUTO defaults:
// buffersize 4096, samplerate 48000).
func init() {
	soloud.RegisterBackend(soloud.WASAPI, wasapiInit, true, 4096, 48000)
}
