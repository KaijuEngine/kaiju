//go:build windows && soloud_winmm

/******************************************************************************
/* winmm.go                                                                   */
/******************************************************************************/
/* 1:1 port of src/backend/winmm/soloud_winmm.cpp (SoLoud 20200207).          */
/*                                                                            */
/* Pure-Go winmm: the waveOut* functions are loaded from winmm.dll through    */
/* golang.org/x/sys/windows (no cgo, no winmm.lib import); events come from   */
/* kernel32 via com_windows.go. Compiled in only with `-tags soloud_winmm`    */
/* on Windows (plan §3.12: build tags replace the WITH_WINMM define).         */
/*                                                                            */
/* The sample buffers are Go []int16 slices whose backing arrays are handed   */
/* to the driver as raw pointers (WAVEHDR.lpData). Go heap objects do not     */
/* move and the slices are retained by winmmData, so the driver's async       */
/* access stays valid — the same lifetime the C++ new[] guarantees.           */
/******************************************************************************/

package backend

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"kaijuengine.com/soloud"
)

var winmmDLL = windows.NewLazySystemDLL("winmm.dll")

var (
	procWaveOutOpen            = winmmDLL.NewProc("waveOutOpen")
	procWaveOutPrepareHeader   = winmmDLL.NewProc("waveOutPrepareHeader")
	procWaveOutWrite           = winmmDLL.NewProc("waveOutWrite")
	procWaveOutReset           = winmmDLL.NewProc("waveOutReset")
	procWaveOutUnprepareHeader = winmmDLL.NewProc("waveOutUnprepareHeader")
	procWaveOutClose           = winmmDLL.NewProc("waveOutClose")
)

// winmmBufferCount mirrors static const int BUFFER_COUNT = 2.
const winmmBufferCount = 2

// winmm constants (mmsystem.h).
const (
	mmsyserrNoError = 0 // MMSYSERR_NOERROR
	waveMapper      = 0xFFFFFFFF
	whdrInQueue     = 0x00000010
	callbackEvent   = 0x50000 // CALLBACK_EVENT
)

// waveHdr mirrors struct WAVEHDR. The field order/types produce the exact
// Windows layout on both amd64 (48 bytes) and 386 (32 bytes).
type waveHdr struct {
	lpData          uintptr
	dwBufferLength  uint32
	dwBytesRecorded uint32
	dwUser          uintptr
	dwFlags         uint32
	dwLoops         uint32
	lpNext          uintptr
	reserved        uintptr
}

// winmmData mirrors struct SoLoudWinMMData.
type winmmData struct {
	buffer                   soloud.AlignedFloatBuffer
	sampleBuffer             [winmmBufferCount][]int16
	header                   [winmmBufferCount]waveHdr
	waveOut                  uintptr // HWAVEOUT
	bufferEndEvent           uintptr // HANDLE
	audioProcessingDoneEvent uintptr // HANDLE
	soloud                   *soloud.Soloud
	samples                  int
	threadHandle             soloud.ThreadHandle
}

// waveOutOpen wraps the waveOutOpen call (MMRESULT return).
func waveOutOpen(aPhwo *uintptr, aDeviceID uint32, aFormat *waveFormatEx, aCallback uintptr, aInstance uintptr, aFlags uintptr) uint32 {
	hr, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(aPhwo)),
		uintptr(aDeviceID),
		uintptr(unsafe.Pointer(aFormat)),
		aCallback,
		aInstance,
		aFlags)
	return uint32(hr)
}

// waveOutPrepareHeader wraps waveOutPrepareHeader; cbWaveformHdr is
// sizeof(WAVEHDR).
func waveOutPrepareHeader(aWaveOut uintptr, aHeader *waveHdr) uint32 {
	hr, _, _ := procWaveOutPrepareHeader.Call(aWaveOut, uintptr(unsafe.Pointer(aHeader)), unsafe.Sizeof(waveHdr{}))
	return uint32(hr)
}

// waveOutWrite wraps waveOutWrite.
func waveOutWrite(aWaveOut uintptr, aHeader *waveHdr) uint32 {
	hr, _, _ := procWaveOutWrite.Call(aWaveOut, uintptr(unsafe.Pointer(aHeader)), unsafe.Sizeof(waveHdr{}))
	return uint32(hr)
}

// waveOutReset wraps waveOutReset.
func waveOutReset(aWaveOut uintptr) uint32 {
	hr, _, _ := procWaveOutReset.Call(aWaveOut)
	return uint32(hr)
}

// waveOutUnprepareHeader wraps waveOutUnprepareHeader.
func waveOutUnprepareHeader(aWaveOut uintptr, aHeader *waveHdr) uint32 {
	hr, _, _ := procWaveOutUnprepareHeader.Call(aWaveOut, uintptr(unsafe.Pointer(aHeader)), unsafe.Sizeof(waveHdr{}))
	return uint32(hr)
}

// waveOutClose wraps waveOutClose.
func waveOutClose(aWaveOut uintptr) uint32 {
	hr, _, _ := procWaveOutClose.Call(aWaveOut)
	return uint32(hr)
}

// winMMThread mirrors static void winMMThread(LPVOID aParam). The driver
// writes header[i].dwFlags from its own thread (WHDR_INQUEUE bookkeeping);
// reading it here is the same unsynchronized access the C++ performs.
func winMMThread(aParam any) {
	data := aParam.(*winmmData)
	for waitForSingleObject(data.audioProcessingDoneEvent, 0) != waitObject0 {
		for i := 0; i < winmmBufferCount; i++ {
			if 0 != data.header[i].dwFlags&whdrInQueue {
				continue
			}
			tgtBuf := data.sampleBuffer[i]

			data.soloud.MixSigned16(tgtBuf, uint(data.samples))

			if mmsyserrNoError != waveOutWrite(data.waveOut, &data.header[i]) {
				return
			}
		}
		waitForSingleObject(data.bufferEndEvent, waitInfinite)
	}
}

// winmmCleanup mirrors static void winMMCleanup(Soloud *aSoloud).
func winmmCleanup(aSoloud *soloud.Soloud) {
	if aSoloud.BackendData() == nil {
		return
	}
	data := aSoloud.BackendData().(*winmmData)
	if data.audioProcessingDoneEvent != 0 {
		setEvent(data.audioProcessingDoneEvent)
	}
	if data.bufferEndEvent != 0 {
		setEvent(data.bufferEndEvent)
	}
	if data.threadHandle != nil {
		soloud.Wait(data.threadHandle)
		soloud.Release(data.threadHandle)
	}
	if data.waveOut != 0 {
		waveOutReset(data.waveOut)

		for i := 0; i < winmmBufferCount; i++ {
			waveOutUnprepareHeader(data.waveOut, &data.header[i])
			if data.sampleBuffer[i] != nil {
				// delete[] data->sampleBuffer[i] — GC no-op; the slice is
				// dropped with the backend data.
				data.sampleBuffer[i] = nil
			}
		}
		waveOutClose(data.waveOut)
	}
	if data.audioProcessingDoneEvent != 0 {
		closeHandle(data.audioProcessingDoneEvent)
	}
	if data.bufferEndEvent != 0 {
		closeHandle(data.bufferEndEvent)
	}
	aSoloud.SetBackendData(nil)
}

// winmmInit mirrors result winmm_init(Soloud*, aFlags, aSamplerate, aBuffer,
// aChannels).
func winmmInit(aSoloud *soloud.Soloud, aFlags uint, aSamplerate uint, aBuffer uint, aChannels uint) soloud.Result {
	data := &winmmData{}
	aSoloud.SetBackendData(data)
	aSoloud.SetBackendCleanupFunc(winmmCleanup)
	data.samples = int(aBuffer)
	data.soloud = aSoloud
	data.bufferEndEvent = createEvent()
	if data.bufferEndEvent == 0 {
		winmmCleanup(aSoloud)
		return soloud.UNKNOWN_ERROR
	}
	data.audioProcessingDoneEvent = createEvent()
	if data.audioProcessingDoneEvent == 0 {
		winmmCleanup(aSoloud)
		return soloud.UNKNOWN_ERROR
	}
	var format waveFormatEx
	format.nChannels = uint16(aChannels)
	format.nSamplesPerSec = uint32(aSamplerate)
	format.wFormatTag = waveFormatTagPCM
	format.wBitsPerSample = 2 * 8 // sizeof(short)*8
	format.nBlockAlign = (format.nChannels * format.wBitsPerSample) / 8
	format.nAvgBytesPerSec = format.nSamplesPerSec * uint32(format.nBlockAlign)
	if mmsyserrNoError != waveOutOpen(&data.waveOut, waveMapper, &format,
		data.bufferEndEvent, 0, callbackEvent) {
		winmmCleanup(aSoloud)
		return soloud.UNKNOWN_ERROR
	}
	data.buffer.Init(aBuffer * aChannels)
	for i := 0; i < winmmBufferCount; i++ {
		data.sampleBuffer[i] = make([]int16, int(data.samples)*int(format.nChannels))
		data.header[i] = waveHdr{}
		data.header[i].dwBufferLength = uint32(data.samples) * 2 * uint32(format.nChannels) // samples*sizeof(short)*nChannels
		data.header[i].lpData = uintptr(unsafe.Pointer(&data.sampleBuffer[i][0]))
		if mmsyserrNoError != waveOutPrepareHeader(data.waveOut, &data.header[i]) {
			winmmCleanup(aSoloud)
			return soloud.UNKNOWN_ERROR
		}
	}
	aSoloud.BackendPostInit(aSamplerate, uint(data.samples)*uint(format.nChannels), aFlags, aChannels)
	data.threadHandle = soloud.CreateThread(winMMThread, data)
	if data.threadHandle == nil {
		winmmCleanup(aSoloud)
		return soloud.UNKNOWN_ERROR
	}
	aSoloud.SetBackendString("WinMM")
	return 0
}

// init registers the backend under its BACKENDS id, mirroring the
// WITH_WINMM block in Soloud::init (AUTO-capable; AUTO default:
// buffersize 4096, no samplerate override).
func init() {
	soloud.RegisterBackend(soloud.WINMM, winmmInit, true, 4096)
}
