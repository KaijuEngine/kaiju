//go:build soloud_openal && (windows || (linux && !android && amd64))

// Go port of the OpenAL streaming backend from SoLoud 20200207.
package backend

import (
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/soloud"
)

// numBuffers mirrors #define NUM_BUFFERS 2.
const numBuffers = 2

// OpenAL constants (<AL/al.h> / <AL/alc.h>).
const (
	alFormatStereo16   = 0x1103 // AL_FORMAT_STEREO16
	alBuffersProcessed = 0x1016 // AL_BUFFERS_PROCESSED
	alSourceState      = 0x1010 // AL_SOURCE_STATE
	alPlaying          = 0x1012 // AL_PLAYING
	alcTrue            = 1      // ALC_TRUE
)

// File-level statics of soloud_openal.cpp, kept 1:1 (see the deviations
// note). device/context are opaque library handles (ALCdevice*/ALCcontext*).
var (
	openalDevice     uintptr
	openalContext    uintptr
	openalFormat     uint32
	openalBuffers    [numBuffers]uint32
	openalSource     uint32
	openalFrequency  int32
	openalThreadRun  atomic.Int32 // volatile int threadrun
	openalBufferSize int32
	openalBufferdata []int16
)

// OpenAL uses one current context for the process.
var openalDeviceLock sync.Mutex

var procs struct {
	alcOpenDevice          uintptr
	alcCloseDevice         uintptr
	alcCreateContext       uintptr
	alcDestroyContext      uintptr
	alcMakeContextCurrent  uintptr
	alGetSourcei           uintptr
	alSourceQueueBuffers   uintptr
	alSourceUnqueueBuffers uintptr
	alBufferData           uintptr
	alSourcePlay           uintptr
	alSourceStop           uintptr
	alGenBuffers           uintptr
	alDeleteBuffers        uintptr
	alGenSources           uintptr
	alDeleteSources        uintptr
}

func alcOpenDevice(name uintptr) uintptr { return dynlib.Call1(procs.alcOpenDevice, name) }
func alcCloseDevice(device uintptr) bool {
	return byte(dynlib.Call1(procs.alcCloseDevice, device)) != 0
}
func alcCreateContext(device uintptr, attrs uintptr) uintptr {
	return dynlib.Call2(procs.alcCreateContext, device, attrs)
}
func alcDestroyContext(context uintptr) { dynlib.Call1(procs.alcDestroyContext, context) }
func alcMakeContextCurrent(context uintptr) bool {
	return byte(dynlib.Call1(procs.alcMakeContextCurrent, context)) != 0
}
func alGetSourcei(source uint32, key int32, value *int32) {
	dynlib.Call3(procs.alGetSourcei, uintptr(source), uintptr(key), uintptr(unsafe.Pointer(value)))
}
func alSourceQueueBuffers(source uint32, count int32, buffers *uint32) {
	dynlib.Call3(procs.alSourceQueueBuffers, uintptr(source), uintptr(count), uintptr(unsafe.Pointer(buffers)))
}
func alSourceUnqueueBuffers(source uint32, count int32, buffers *uint32) {
	dynlib.Call3(procs.alSourceUnqueueBuffers, uintptr(source), uintptr(count), uintptr(unsafe.Pointer(buffers)))
}
func alBufferData(buffer uint32, format uint32, samples *int16, size int32, frequency int32) {
	dynlib.Call5(procs.alBufferData, uintptr(buffer), uintptr(format), uintptr(unsafe.Pointer(samples)), uintptr(size), uintptr(frequency))
}
func alSourcePlay(source uint32) { dynlib.Call1(procs.alSourcePlay, uintptr(source)) }
func alSourceStop(source uint32) { dynlib.Call1(procs.alSourceStop, uintptr(source)) }
func alGenBuffers(count int32, buffers *uint32) {
	dynlib.Call2(procs.alGenBuffers, uintptr(count), uintptr(unsafe.Pointer(buffers)))
}
func alDeleteBuffers(count int32, buffers *uint32) {
	dynlib.Call2(procs.alDeleteBuffers, uintptr(count), uintptr(unsafe.Pointer(buffers)))
}
func alGenSources(count int32, sources *uint32) {
	dynlib.Call2(procs.alGenSources, uintptr(count), uintptr(unsafe.Pointer(sources)))
}
func alDeleteSources(count int32, sources *uint32) {
	dynlib.Call2(procs.alDeleteSources, uintptr(count), uintptr(unsafe.Pointer(sources)))
}

var loadOpenAL = sync.OnceValue(func() bool {
	library, err := openALLibrary()
	if err != nil {
		return false
	}
	for name, target := range map[string]*uintptr{
		"alcOpenDevice":          &procs.alcOpenDevice,
		"alcCloseDevice":         &procs.alcCloseDevice,
		"alcCreateContext":       &procs.alcCreateContext,
		"alcDestroyContext":      &procs.alcDestroyContext,
		"alcMakeContextCurrent":  &procs.alcMakeContextCurrent,
		"alGetSourcei":           &procs.alGetSourcei,
		"alSourceQueueBuffers":   &procs.alSourceQueueBuffers,
		"alSourceUnqueueBuffers": &procs.alSourceUnqueueBuffers,
		"alBufferData":           &procs.alBufferData,
		"alSourcePlay":           &procs.alSourcePlay,
		"alSourceStop":           &procs.alSourceStop,
		"alGenBuffers":           &procs.alGenBuffers,
		"alDeleteBuffers":        &procs.alDeleteBuffers,
		"alGenSources":           &procs.alGenSources,
		"alDeleteSources":        &procs.alDeleteSources,
	} {
		address, err := library.Lookup(name)
		if err != nil {
			library.Close()
			return false
		}
		*target = address
	}
	return true
})

// soloudOpenalDeinit mirrors void soloud_openal_deinit(Soloud *).
func soloudOpenalDeinit(aSoloud *soloud.Soloud) {
	defer openalDeviceLock.Unlock()
	openalThreadRun.Add(1)
	for openalThreadRun.Load() == 1 {
		time.Sleep(10 * time.Millisecond)
	}

	alSourceStop(openalSource)
	alDeleteSources(1, &openalSource)
	alDeleteBuffers(numBuffers, &openalBuffers[0])

	alcMakeContextCurrent(0)
	alcDestroyContext(openalContext)
	alcCloseDevice(openalDevice)

	// free(bufferdata) — GC no-op; the slice is dropped with the globals.
	openalDevice = 0
	openalContext = 0
	openalFormat = 0
	openalSource = 0
	openalFrequency = 0
	openalThreadRun.Store(0)
	openalBufferSize = 0
	openalBufferdata = nil
}

// openalIterate mirrors static void openal_iterate(Soloud *aSoloud).
func openalIterate(aSoloud *soloud.Soloud) {
	var buffer uint32
	buffersProcessed := int32(0)
	var state int32
	alGetSourcei(openalSource, alBuffersProcessed,
		&buffersProcessed)

	for ; buffersProcessed != 0; buffersProcessed-- {
		aSoloud.MixSigned16(openalBufferdata, uint(openalBufferSize))

		alSourceUnqueueBuffers(openalSource, 1,
			&buffer)

		alBufferData(buffer, openalFormat,
			&openalBufferdata[0],
			openalBufferSize*4, openalFrequency)

		alSourceQueueBuffers(openalSource, 1,
			&buffer)
	}

	alGetSourcei(openalSource, alSourceState,
		&state)
	if state != alPlaying {
		alSourcePlay(openalSource)
	}
}

// openalThread mirrors static void openal_thread(void *aParam).
func openalThread(aParam any) {
	s := aParam.(*soloud.Soloud)
	for openalThreadRun.Load() == 0 {
		openalIterate(s)
		time.Sleep(time.Millisecond)
	}
	openalThreadRun.Add(1)
}

// openalInit mirrors result openal_init(Soloud*, aFlags, aSamplerate,
// aBuffer, aChannels).
func openalInit(aSoloud *soloud.Soloud, aFlags uint, aSamplerate uint, aBuffer uint, aChannels uint) soloud.Result {
	_ = aChannels
	if !loadOpenAL() {
		return soloud.DLL_NOT_FOUND
	}
	if !openalDeviceLock.TryLock() {
		return soloud.UNKNOWN_ERROR
	}
	openalDevice = alcOpenDevice(0)
	if openalDevice == 0 {
		openalDeviceLock.Unlock()
		return soloud.UNKNOWN_ERROR
	}
	openalContext = alcCreateContext(openalDevice, 0)
	if openalContext == 0 || !alcMakeContextCurrent(openalContext) {
		if openalContext != 0 {
			alcDestroyContext(openalContext)
		}
		alcCloseDevice(openalDevice)
		openalDeviceLock.Unlock()
		return soloud.UNKNOWN_ERROR
	}
	aSoloud.BackendPostInit(aSamplerate, aBuffer, aFlags, 2)
	aSoloud.SetBackendCleanupFunc(soloudOpenalDeinit)
	openalFormat = alFormatStereo16
	alGenBuffers(numBuffers, &openalBuffers[0])
	alGenSources(1, &openalSource)
	openalBufferSize = int32(aBuffer)
	// bufferdata = (short*)malloc(buffersize*2*2); if (!bufferdata) return
	// OUT_OF_MEMORY; — make cannot return NULL in Go, so the OOM branch is
	// unreachable by construction (see the deviations note).
	openalBufferdata = make([]int16, int(openalBufferSize)*2)

	openalFrequency = int32(aSamplerate)

	for i := int32(0); i < openalBufferSize*2; i++ {
		openalBufferdata[i] = 0
	}
	for i := 0; i < numBuffers; i++ {
		// Upstream quirk kept 1:1: the initial BufferData passes
		// `buffersize` (bytes) for the buffersize*2*2-byte buffer.
		alBufferData(openalBuffers[i], openalFormat,
			&openalBufferdata[0],
			openalBufferSize, openalFrequency)
		alSourceQueueBuffers(openalSource, 1,
			&openalBuffers[i])
	}

	alSourcePlay(openalSource)

	// Thread::createThread(openal_thread, (void*)aSoloud); — the handle is
	// discarded exactly like the C++ (deinit uses the threadrun handshake).
	soloud.CreateThread(openalThread, aSoloud)

	aSoloud.SetBackendString("OpenAL")
	return 0
}

// init registers the backend under its BACKENDS id, mirroring the
// WITH_OPENAL block in Soloud::init (AUTO-capable; AUTO default:
// buffersize 4096, no samplerate override).
func init() {
	soloud.RegisterBackend(soloud.OPENAL, openalInit, true, 4096)
}
