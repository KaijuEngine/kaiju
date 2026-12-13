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

// wasapiData mirrors struct WASAPIData. COM interface pointers are raw
// uintptrs (Windows-owned objects; not Go pointers).
type wasapiData struct {
	deviceEnumerator uintptr // IMMDeviceEnumerator*
	device           uintptr // IMMDevice*
	audioClient      uintptr // IAudioClient*
	renderClient     uintptr // IAudioRenderClient*
	bufferEndEvent   uintptr // HANDLE
	stopping         atomic.Bool
	done             chan struct{}
	soloud           *soloud.Soloud
	bufferFrames     uint32 // UINT32
	padding          uint32
	buffer           *int16
	duration         int64 // REFERENCE_TIME
	sampleRate       uint32
	// resetRequired mirrors volatile bool resetRequired; atomic.Bool gives
	// the same cross-thread visibility (and keeps the race detector quiet).
	resetRequired      atomic.Bool
	notificationClient *mmNotificationClient
}

// immNotificationClientMethods is the IMMNotificationClient vtable size:
// 3 IUnknown slots + 5 notification methods.
const immNotificationClientMethods = 8

// mmNotificationClient mirrors class MMNotificationClient : public
// IMMNotificationClient. The struct's first field is the vtable pointer —
// the COM object layout Windows expects. mRef is atomic (InterlockedIncrement).
type mmNotificationClient struct {
	lpVtbl *[immNotificationClientMethods]uintptr
	data   *wasapiData
	ref    atomic.Int32
}

// mmncVtbl holds the syscall.NewCallback trampolines, built once. The array
// is package-level so the function pointers outlive any callback invocation.
var (
	mmncOnce sync.Once
	mmncVtbl [immNotificationClientMethods]uintptr
)

func mmncVTable() *[immNotificationClientMethods]uintptr {
	mmncOnce.Do(func() {
		mmncVtbl = [immNotificationClientMethods]uintptr{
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
	return &mmncVtbl
}

// newMMNotificationClient mirrors MMNotificationClient::MMNotificationClient
// (mRef starts at 1).
func newMMNotificationClient(aData *wasapiData) *mmNotificationClient {
	c := &mmNotificationClient{lpVtbl: mmncVTable(), data: aData}
	c.ref.Store(1)
	return c
}

// mmncQueryInterface mirrors MMNotificationClient::QueryInterface.
func mmncQueryInterface(this uintptr, riid uintptr, ppvInterface uintptr) uintptr {
	c := (*mmNotificationClient)(unsafe.Pointer(this))
	riidGUID := (*windows.GUID)(unsafe.Pointer(riid))
	if *riidGUID == iidIUnknown || *riidGUID == iidIMMNotificationClient {
		c.ref.Add(1)
		*(*uintptr)(unsafe.Pointer(ppvInterface)) = this
		return sOK
	}
	*(*uintptr)(unsafe.Pointer(ppvInterface)) = 0
	return eNoInterface
}

// mmncAddRef mirrors MMNotificationClient::AddRef (InterlockedIncrement).
func mmncAddRef(this uintptr) uintptr {
	c := (*mmNotificationClient)(unsafe.Pointer(this))
	return uintptr(c.ref.Add(1))
}

// mmncRelease mirrors MMNotificationClient::Release (InterlockedDecrement;
// the C++ `delete this` becomes dropping the last Go reference).
func mmncRelease(this uintptr) uintptr {
	c := (*mmNotificationClient)(unsafe.Pointer(this))
	return uintptr(c.ref.Add(-1))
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
func mmncOnDefaultDeviceChanged(this uintptr, flow uintptr, role uintptr, pwstrDefaultDeviceId uintptr) uintptr {
	c := (*mmNotificationClient)(unsafe.Pointer(this))
	if flow == eRender {
		c.data.resetRequired.Store(true)
		setEvent(c.data.bufferEndEvent)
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
	if d.audioClient != 0 {
		comCall(d.audioClient, vtblAudioClientStop)
	}
	safeRelease(&d.renderClient)
	safeRelease(&d.audioClient)
	safeRelease(&d.device)
}

func (d *wasapiData) fillBuffer() bool {
	// The audio thread exclusively owns these out parameters. COM writes
	// them synchronously, and the returned samples belong to WASAPI.
	if failed(dynlib.Call2(comMethod(d.audioClient, vtblAudioClientGetCurrentPadding), d.audioClient, uintptr(unsafe.Pointer(&d.padding)))) || d.padding > d.bufferFrames {
		return false
	}
	frames := d.bufferFrames - d.padding
	if frames == 0 {
		return true
	}
	if failed(dynlib.Call3(comMethod(d.renderClient, vtblRenderGetBuffer), d.renderClient, uintptr(frames), uintptr(unsafe.Pointer(&d.buffer)))) {
		return false
	}
	d.soloud.MixSigned16(unsafe.Slice(d.buffer, int(frames)*2), uint(frames))
	d.buffer = nil
	return !failed(dynlib.Call3(comMethod(d.renderClient, vtblRenderReleaseBuffer), d.renderClient, uintptr(frames), 0))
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
	defer safeRelease(&d.deviceEnumerator)
	d.notificationClient = newMMNotificationClient(d)
	client := uintptr(unsafe.Pointer(d.notificationClient))
	if !failed(comCall(d.deviceEnumerator, vtblEnumRegisterEndpointNotificationCallback, client)) {
		defer comCall(d.deviceEnumerator, vtblEnumUnregisterEndpointNotificationCallback, client)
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
		if !d.resetRequired.Swap(false) && d.audioClient != 0 && d.fillBuffer() {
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
