//go:build soloud_openal && (windows || (linux && !android && amd64))

// Go port of the OpenAL streaming backend from SoLoud 20200207.
package backend

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"kaijuengine.com/soloud"
)

// numBuffers mirrors #define NUM_BUFFERS 2.
const numBuffers = 2

// OpenAL constants (<AL/al.h> / <AL/alc.h>).
const (
	alFormatStereo16   = 0x1107 // AL_FORMAT_STEREO16
	alBuffersProcessed = 0x1016 // AL_BUFFERS_PROCESSED
	alSourceState      = 0x1010 // AL_SOURCE_STATE
	alPlaying          = 0x1013 // AL_PLAYING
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

var (
	alcOpenDevice          func(uintptr) uintptr
	alcCloseDevice         func(uintptr) bool
	alcCreateContext       func(uintptr, uintptr) uintptr
	alcDestroyContext      func(uintptr)
	alcMakeContextCurrent  func(uintptr) bool
	alGetSourcei           func(uint32, int32, *int32)
	alSourceQueueBuffers   func(uint32, int32, *uint32)
	alSourceUnqueueBuffers func(uint32, int32, *uint32)
	alBufferData           func(uint32, uint32, *int16, int32, int32)
	alSourcePlay           func(uint32)
	alSourceStop           func(uint32)
	alGenBuffers           func(int32, *uint32)
	alDeleteBuffers        func(int32, *uint32)
	alGenSources           func(int32, *uint32)
	alDeleteSources        func(int32, *uint32)
)

var loadOpenAL = sync.OnceValue(func() bool {
	library, err := openALLibrary()
	if err != nil {
		return false
	}
	for name, target := range map[string]any{
		"alcOpenDevice":          &alcOpenDevice,
		"alcCloseDevice":         &alcCloseDevice,
		"alcCreateContext":       &alcCreateContext,
		"alcDestroyContext":      &alcDestroyContext,
		"alcMakeContextCurrent":  &alcMakeContextCurrent,
		"alGetSourcei":           &alGetSourcei,
		"alSourceQueueBuffers":   &alSourceQueueBuffers,
		"alSourceUnqueueBuffers": &alSourceUnqueueBuffers,
		"alBufferData":           &alBufferData,
		"alSourcePlay":           &alSourcePlay,
		"alSourceStop":           &alSourceStop,
		"alGenBuffers":           &alGenBuffers,
		"alDeleteBuffers":        &alDeleteBuffers,
		"alGenSources":           &alGenSources,
		"alDeleteSources":        &alDeleteSources,
	} {
		address, err := openALSymbol(library, name)
		if err != nil {
			closeOpenALLibrary(library)
			return false
		}
		purego.RegisterFunc(target, address)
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
