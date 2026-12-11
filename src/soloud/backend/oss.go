//go:build linux && !android && soloud_oss

/******************************************************************************/
/* oss.go                                                                     */
/******************************************************************************/
/* 1:1 port of src/backend/oss/soloud_oss.cpp (SoLoud 20200207).              */
/*                                                                            */
/* Pure-Go OSS: the device is a plain file descriptor driven with open/       */
/* fcntl/ioctl/write through golang.org/x/sys/unix — no cgo, no dlopen        */
/* (plan §2.4: "plain syscall — easiest Linux backend"). Compiled in only     */
/* with `-tags soloud_oss` on Linux (plan Â§3.12: build tags replace the       */
/* WITH_OSS define); it registers itself into the soloud backend dispatch     */
/* table from init().                                                         */
/*                                                                            */
/* The OSS ioctl request codes below are the canonical Linux values from      */
/* <sys/soundcard.h> (type 'P'):                                              */
/*   SNDCTL_DSP_RESET    = _IO('P',   0)                = 0x00005000          */
/*   SNDCTL_DSP_SPEED    = _IOWR('P',  2, int)          = 0xC0045002          */
/*   SNDCTL_DSP_SETFMT   = _IOWR('P',  5, int)          = 0xC0045005          */
/*   SNDCTL_DSP_CHANNELS = _IOWR('P',  6, int)          = 0xC0045006          */
/*                                                                            */
/* 1:1 quirks kept:                                                           */
/*   - oss_init ignores aChannels (hardcodes 2) and requires the device to    */
/*     accept the exact samplerate (SNDCTL_DSP_SPEED must echo it back).      */
/*   - Failure paths after the device is opened return UNKNOWN_ERROR          */
/*     without running cleanup, exactly like the C++ (the next Deinit()       */
/*     runs ossCleanup, which resets/closes the still-open descriptor).       */
/*   - The write() return value is ignored, exactly like the C++.             */
/*   - The floatâ†’short conversion is floor(buffer[i] * 0x7fff) done in the    */
/*     backend (the C++ OSS backend does NOT use mixSigned16).                */
/******************************************************************************/

package backend

import (
	"encoding/binary"
	"math"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/unix"

	"kaijuengine.com/soloud"
)

// OSS ioctl request codes (sys/soundcard.h, type 'P').
const (
	sndctlDspReset    = 0x00005000 // _IO('P', 0)
	sndctlDspSpeed    = 0xC0045002 // _IOWR('P', 2, int)
	sndctlDspSetfmt   = 0xC0045005 // _IOWR('P', 5, int)
	sndctlDspChannels = 0xC0045006 // _IOWR('P', 6, int)
)

// ossDeviceCount mirrors static const int OSS_DEVICE_COUNT = 4.
const ossDeviceCount = 4

// ossDevices mirrors static const char *OSS_DEVICES[].
var ossDevices = [ossDeviceCount]string{
	"/dev/dsp",
	"/dev/dsp0.0",
	"/dev/dsp1.0",
	"/dev/dsp2.0",
}

// afmtS16NE mirrors AFMT_S16_NE (native-endian signed 16-bit): the C macro
// expands to AFMT_S16_LE (0x10) on little-endian and AFMT_S16_BE (0x20) on
// big-endian hosts; resolve it the same way at package init.
var afmtS16NE uint32 = func() uint32 {
	var b [2]byte
	binary.NativeEndian.PutUint16(b[:], 1)
	if b[0] == 1 {
		return 0x20 // AFMT_S16_BE
	}
	return 0x10 // AFMT_S16_LE
}()

// ossData mirrors struct OSSData. The C++ `bool audioProcessingDone` is
// cross-thread shared; atomic.Bool provides the same visibility guarantees
// (and keeps the Go race detector quiet) without changing the observable
// semantics — the same treatment the nosound backend got.
type ossData struct {
	// buffer mirrors float *buffer (plain new float[], not an
	// AlignedFloatBuffer — keep the plain slice 1:1).
	buffer []float32
	// sampleBuffer mirrors short *sampleBuffer.
	sampleBuffer []int16
	// ossDeviceHandle mirrors int ossDeviceHandle (a plain fd).
	ossDeviceHandle int
	// soloud mirrors Soloud *soloud.
	soloud *soloud.Soloud
	// samples mirrors int samples.
	samples int
	// channels mirrors int channels.
	channels int
	// audioProcessingDone mirrors bool audioProcessingDone.
	audioProcessingDone atomic.Bool
	// threadHandle mirrors Thread::ThreadHandle threadHandle.
	threadHandle soloud.ThreadHandle
}

// ossThread mirrors static void ossThread(void *aParam).
func ossThread(aParam any) {
	data := aParam.(*ossData)
	for !data.audioProcessingDone.Load() {
		data.soloud.Mix(data.buffer, uint(data.samples))
		for i := 0; i < data.samples*data.channels; i++ {
			data.sampleBuffer[i] = int16(math.Floor(float64(data.buffer[i] * 0x7fff)))
		}
		// write(fd, sampleBuffer, sizeof(short)*samples*channels); the
		// return value is ignored, exactly like the C++.
		unix.Write(data.ossDeviceHandle,
			unsafe.Slice((*byte)(unsafe.Pointer(&data.sampleBuffer[0])), len(data.sampleBuffer)*2))
	}
}

// ossCleanup mirrors static void ossCleanup(Soloud *aSoloud).
func ossCleanup(aSoloud *soloud.Soloud) {
	if aSoloud.BackendData() == nil {
		return
	}
	data := aSoloud.BackendData().(*ossData)
	data.audioProcessingDone.Store(true)
	if data.threadHandle != nil {
		soloud.Wait(data.threadHandle)
		soloud.Release(data.threadHandle)
	}
	if data.ossDeviceHandle >= 0 {
		unix.Syscall(unix.SYS_IOCTL, uintptr(data.ossDeviceHandle), sndctlDspReset, 0)
		unix.Close(data.ossDeviceHandle)
	}
	// delete[] data->sampleBuffer / data->buffer — GC no-op; the slices are
	// dropped with the backend data (nil them 1:1 with the C++ delete order).
	data.sampleBuffer = nil
	data.buffer = nil
	aSoloud.SetBackendData(nil)
}

// ossInit mirrors result oss_init(Soloud*, aFlags, aSamplerate, aBuffer,
// aChannels). The C++ ignores aChannels (2 is hardcoded) and requires the
// device to accept the exact requested samplerate.
func ossInit(aSoloud *soloud.Soloud, aFlags uint, aSamplerate uint, aBuffer uint, aChannels uint) soloud.Result {
	data := &ossData{ossDeviceHandle: -1}
	aSoloud.SetBackendData(data)
	aSoloud.SetBackendCleanupFunc(ossCleanup)
	data.samples = int(aBuffer)
	data.soloud = aSoloud
	deviceIsOpen := false
	for i := 0; i < ossDeviceCount; i++ {
		fd, err := unix.Open(ossDevices[i], unix.O_WRONLY, 0)
		if err == nil {
			data.ossDeviceHandle = fd
			deviceIsOpen = true
			break
		}
	}
	if !deviceIsOpen {
		return soloud.UNKNOWN_ERROR
	}
	flags, err := unix.FcntlInt(uintptr(data.ossDeviceHandle), unix.F_GETFL, 0)
	if err == nil {
		flags &^= unix.O_NONBLOCK
		_, err = unix.FcntlInt(uintptr(data.ossDeviceHandle), unix.F_SETFL, flags)
	}
	if err != nil {
		return soloud.UNKNOWN_ERROR
	}
	format := afmtS16NE
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(data.ossDeviceHandle), sndctlDspSetfmt, uintptr(unsafe.Pointer(&format))); errno != 0 {
		return soloud.UNKNOWN_ERROR
	}
	if format != afmtS16NE {
		return soloud.UNKNOWN_ERROR
	}
	channels := 2
	data.channels = channels
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(data.ossDeviceHandle), sndctlDspChannels, uintptr(unsafe.Pointer(&data.channels))); errno != 0 {
		return soloud.UNKNOWN_ERROR
	}
	if channels != data.channels {
		return soloud.UNKNOWN_ERROR
	}
	speed := int(aSamplerate)
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(data.ossDeviceHandle), sndctlDspSpeed, uintptr(unsafe.Pointer(&speed))); errno != 0 {
		return soloud.UNKNOWN_ERROR
	}
	if speed != int(aSamplerate) {
		return soloud.UNKNOWN_ERROR
	}
	data.buffer = make([]float32, data.samples*data.channels)
	data.sampleBuffer = make([]int16, data.samples*data.channels)
	aSoloud.BackendPostInit(aSamplerate, uint(data.samples*data.channels), aFlags, 2)
	data.threadHandle = soloud.CreateThread(ossThread, data)
	if data.threadHandle == nil {
		return soloud.UNKNOWN_ERROR
	}
	aSoloud.SetBackendString("OSS")
	return 0
}

// init registers the backend under its BACKENDS id, mirroring the
// WITH_OSS block in Soloud::init (AUTO-capable; AUTO default:
// buffersize 2048, no samplerate override).
func init() {
	soloud.RegisterBackend(soloud.OSS, ossInit, true, 2048)
}
