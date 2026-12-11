// Package soloud is the Kaiju Go port of SoLoud 20200207. Import the backend
// subpackage to register platform audio devices. The core always provides
// the timed NoSound mixer and the manually driven null driver.
package soloud

// SOLOUD_VERSION mirrors #define SOLOUD_VERSION 202002.
const SOLOUD_VERSION = 202002

// Configuration defines (see the "Configuration defines" block in soloud.h).
const (
	// FILTERS_PER_STREAM: maximum number of filters per stream.
	FILTERS_PER_STREAM = 8
	// SAMPLE_GRANULARITY: number of samples to process on one go.
	SAMPLE_GRANULARITY = 512
	// VOICE_COUNT: maximum number of concurrent voices (hard limit is 4095).
	VOICE_COUNT = 1024
	// MAX_CHANNELS: 1)mono, 2)stereo 4)quad 6)5.1 8)7.1
	MAX_CHANNELS = 8
)

// RESAMPLER_LINEAR mirrors #define RESAMPLER_LINEAR. The linear resampler is
// the only resampler implemented by SoLoud 20200207; its 20.20 fixed-point
// integer math is ported exactly (no float substitution).
const resamplerLinear = true

// M_PI mirrors the truncated literal #define M_PI 3.14159265359 from
// soloud.h. The C++ value is intentionally NOT full double-precision pi;
// keep the same literal for numerical parity.
const M_PI = 3.14159265359

// Typedefs from soloud.h:
//
//	typedef unsigned int result;  -> Result
//	typedef unsigned int handle;  -> Handle
//	typedef double       time;    -> Time is plain float64 (per plan Â§3.3)
type Result uint32
type Handle uint32

// BACKENDS mirrors enum Soloud::BACKENDS. The constants are untyped so they
// can be passed both as backend IDs and as "default" sentinels (AUTO) for
// samplerate/buffersize, matching the C++ init() defaults.
const (
	AUTO = iota
	SDL1
	SDL2
	PORTAUDIO
	WINMM
	XAUDIO2
	WASAPI
	ALSA
	JACK
	OSS
	OPENAL
	COREAUDIO
	OPENSLES
	VITA_HOMEBREW
	MINIAUDIO
	NOSOUND
	NULLDRIVER
	// WEBAUDIO is a Go-port extension (Phase 13): the C++ 20200207
	// snapshot has no WebAudio backend (its emscripten builds drove SDL2
	// audio), so the js/wasm backend registers under a new id appended
	// after the C++ enum, keeping every C++ value stable. Only compiled
	// into builds that import kaiju/soloud/backend with the js tag.
	WEBAUDIO
	BACKEND_MAX
)

// FLAGS mirrors enum Soloud::FLAGS.
const (
	// CLIP_ROUNDOFF: use round-off clipper.
	CLIP_ROUNDOFF = 1
	// ENABLE_VISUALIZATION: enable visualization data gathering.
	ENABLE_VISUALIZATION = 2
	// LEFT_HANDED_3D: left-handed 3d coordinate system.
	LEFT_HANDED_3D = 4
	// NO_FPU_REGISTER_CHANGE: (x86) do not change FPU register settings.
	NO_FPU_REGISTER_CHANGE = 8
)

// AlignedFloatBuffer mirrors class AlignedFloatBuffer (soloud.h, implemented
// in soloud.cpp): a buffer allocated with 16-byte alignment to support
// vectorized operations. Go slices are always suitably aligned for float32
// math, so no manual alignment is needed; the type and method names are kept
// for 1:1 call sites (plan Â§3.7: scalar paths only, SIMD skipped).
type AlignedFloatBuffer struct {
	// mData mirrors float *mData (the aligned pointer).
	mData []float32
	// mBasePtr mirrors unsigned char *mBasePtr, the raw allocation kept for
	// delete. Go's GC owns the memory; the field is kept for structural
	// parity and is always nil.
	mBasePtr []byte
	// mFloats mirrors int mFloats: the size of the buffer without padding.
	mFloats int
}

// Init mirrors AlignedFloatBuffer::init(unsigned int aFloats): allocate and
// align the buffer.
func (b *AlignedFloatBuffer) Init(aFloats uint) Result {
	// delete[] mBasePtr — GC no-op; the state reset is kept 1:1.
	b.mBasePtr = nil
	b.mData = make([]float32, aFloats)
	b.mFloats = int(aFloats)
	return SO_NO_ERROR
}

// Clear mirrors AlignedFloatBuffer::clear(): clear data to zero.
func (b *AlignedFloatBuffer) Clear() {
	for i := range b.mData {
		b.mData[i] = 0
	}
}

// TinyAlignedFloatBuffer mirrors class TinyAlignedFloatBuffer (soloud.h):
// a lightweight small aligned buffer. The C++ object embeds
// sizeof(float) * 16 + 16 bytes of storage and points mData at the aligned
// region (>= 16 usable floats). Only the skipped SSE paths of the reference
// build use it; the type is kept for call-site parity.
type TinyAlignedFloatBuffer struct {
	// mData mirrors float *mData.
	mData []float32
	// mActualData mirrors unsigned char mActualData[sizeof(float) * 16 + 16]
	// (rounded up to whole floats: 20).
	mActualData [20]float32
}

// NewTinyAlignedFloatBuffer mirrors TinyAlignedFloatBuffer::TinyAlignedFloatBuffer().
func NewTinyAlignedFloatBuffer() *TinyAlignedFloatBuffer {
	t := &TinyAlignedFloatBuffer{}
	// C++ aligns the pointer into mActualData; in Go the slice is aligned
	// by construction and exposes the same >= 16 usable floats.
	t.mData = t.mActualData[:16]
	return t
}

// SoloudCallFunction mirrors typedef void (*soloudCallFunction)(Soloud *aSoloud).
type SoloudCallFunction func(aSoloud *Soloud)

// Soloud mirrors class SoLoud::Soloud (soloud.h). Field order follows the
// C++ class declaration.
type Soloud struct {
	// mBackendData: back-end data; content is up to the back-end
	// implementation. (C++ void* -> any.)
	mBackendData any
	// mAudioThreadMutex: pointer for the audio thread mutex.
	mAudioThreadMutex MutexHandle
	// mInsideAudioThreadMutex: flag for when we're inside the mutex, used
	// for debugging.
	mInsideAudioThreadMutex bool
	// mBackendCleanupFunc: called by SoLoud to shut down the back-end. If
	// nil, not called. Should be set by back-end.
	mBackendCleanupFunc SoloudCallFunction

	// mMaxActiveVoices: max. number of active voices. Busses and tickable
	// inaudibles also count against this.
	mMaxActiveVoices uint
	// mHighestVoice: highest voice in use so far.
	mHighestVoice uint
	// mScratch: scratch buffer, used for resampling.
	mScratch AlignedFloatBuffer
	// mScratchSize: current size of the scratch, in samples.
	mScratchSize uint
	// mScratchNeeded: amount of scratch needed.
	mScratchNeeded uint
	// mOutputScratch: output scratch buffer, used in mix_().
	mOutputScratch AlignedFloatBuffer
	// mResampleData: resampler buffers, two per active voice.
	// (C++ AlignedFloatBuffer* array; Go slice of values, addressed by
	// &mResampleData[i] — the slice is allocated once in postinit_internal
	// and never reallocated, so element pointers stay valid.)
	mResampleData []AlignedFloatBuffer
	// mResampleDataOwner: owners of the resample data.
	mResampleDataOwner []*AudioSourceInstance
	// mVoice: audio voices.
	mVoice [VOICE_COUNT]*AudioSourceInstance
	// mSamplerate: output sample rate (not float).
	mSamplerate uint
	// mChannels: output channel count.
	mChannels uint
	// mBackendID: current backend ID.
	mBackendID uint
	// mBackendString: current backend string. (C++ const char*, NULL
	// becomes "".)
	mBackendString string
	// mBufferSize: maximum size of output buffer; used to calculate needed
	// scratch.
	mBufferSize uint
	// mFlags: flags; see the FLAGS constants.
	mFlags uint
	// mGlobalVolume: global volume. Applied before clipping.
	mGlobalVolume float32
	// mPostClipScaler: post-clip scaler. Applied after clipping.
	mPostClipScaler float32
	// mPlayIndex: current play index. Used to create audio handles.
	mPlayIndex uint
	// mAudioSourceID: current sound source index. Used to create sound
	// source IDs.
	mAudioSourceID uint
	// mGlobalVolumeFader: fader for the global volume.
	mGlobalVolumeFader Fader
	// mStreamTime: global stream time, for the global volume fader.
	mStreamTime float64
	// mLastClockedTime: last time seen by the playClocked call.
	mLastClockedTime float64
	// mFilter: global filter.
	mFilter [FILTERS_PER_STREAM]Filter
	// mFilterInstance: global filter instance.
	mFilterInstance [FILTERS_PER_STREAM]*FilterInstance

	// mVisualizationChannelVolume: approximate volume for channels.
	mVisualizationChannelVolume [MAX_CHANNELS]float32
	// mVisualizationWaveData: mono-mixed wave data for visualization and
	// for visualization FFT input.
	mVisualizationWaveData [256]float32
	// mFFTData: FFT output data.
	mFFTData [256]float32
	// mWaveData: snapshot of wave data for visualization.
	mWaveData [256]float32

	// m3dPosition: 3d listener position.
	m3dPosition [3]float32
	// m3dAt: 3d listener look-at.
	m3dAt [3]float32
	// m3dUp: 3d listener up.
	m3dUp [3]float32
	// m3dVelocity: 3d listener velocity.
	m3dVelocity [3]float32
	// m3dSoundSpeed: 3d speed of sound (for doppler).
	m3dSoundSpeed float32

	// m3dSpeakerPosition: 3d position of speakers.
	m3dSpeakerPosition [3 * MAX_CHANNELS]float32

	// m3dData: data related to 3d processing, separate from AudioSource so
	// we can do 3d calculations without audio mutex.
	m3dData [VOICE_COUNT]AudioSourceInstance3dData

	// mVoiceGroup: for each voice group, first int is number of ints
	// allocated. (C++ unsigned int** -> [][]uint.)
	mVoiceGroup      [][]uint
	mVoiceGroupCount uint

	// mActiveVoice: list of currently active voices.
	mActiveVoice [VOICE_COUNT]uint
	// mActiveVoiceCount: number of currently active voices.
	mActiveVoiceCount uint
	// mActiveVoiceDirty: active voices list needs to be recalculated.
	mActiveVoiceDirty bool
}

// backendInitFunc mirrors the signature of the per-backend
// xxx_init(Soloud*, aFlags, aSamplerate, aBuffer, aChannels) entry points
// declared in soloud_internal.h. The C++ aSamplerate/aBuffer defaults are
// resolved by Soloud::init before the call; the Go signature takes them
// explicitly.
type backendInitFunc func(aSoloud *Soloud, aFlags uint, aSamplerate uint, aBuffer uint, aChannels uint) Result

// backendEntry is one dispatch-table row (the Go rendering of one #ifdef
// WITH_xxx block in Soloud::init).
type backendEntry struct {
	// init is the backend's xxx_init entry point.
	init backendInitFunc
	// autoCapable is true when the C++ block also tests
	// `aBackend == Soloud::AUTO` (the null driver block does not).
	autoCapable bool
	// defaultBufferSize mirrors the block's
	// `if (aBufferSize == Soloud::AUTO) buffersize = N;`.
	defaultBufferSize uint
	// defaultSamplerate mirrors a block's
	// `if (aSamplerate == Soloud::AUTO) samplerate = N;` (WASAPI only;
	// 0 means no override).
	defaultSamplerate uint
}

// backendRegistry maps a BACKENDS id to its entry. Backends register from
// their package init (device backends in later phases) or below for the
// two always-compiled-in test backends.
var backendRegistry = map[uint]*backendEntry{}

// backendDispatchOrder lists backend ids in the order the #ifdef blocks
// appear in Soloud::init (src/core/soloud.cpp). Only registered backends
// are consulted, so the list is future-proof for Phases 11-13.
//
// WEBAUDIO (Go-port extension, Phase 13) sits before NOSOUND so that on
// js/wasm builds — where it is the only registered device backend —
// Soloud::AUTO resolves to WebAudio instead of falling through to the
// always-compiled-in NOSOUND fallback. On other platforms it is never
// registered and the entry is skipped.
var backendDispatchOrder = []uint{
	SDL2, SDL1, PORTAUDIO, WINMM, WASAPI, ALSA, JACK, OSS, OPENAL,
	COREAUDIO, OPENSLES, VITA_HOMEBREW, MINIAUDIO, WEBAUDIO, NOSOUND,
	NULLDRIVER,
}

// RegisterBackend installs a backend init function under a BACKENDS id.
// Exported so that the backend package(s) of Phases 11-13 can register
// device backends; null and nosound are pre-registered in this package's
// init and are always compiled in (plan Â§3.12).
func RegisterBackend(aBackend uint, aInit backendInitFunc, aAutoCapable bool, aDefaultBufferSize uint, aDefaultSamplerate ...uint) {
	e := &backendEntry{init: aInit, autoCapable: aAutoCapable, defaultBufferSize: aDefaultBufferSize}
	if len(aDefaultSamplerate) > 0 {
		e.defaultSamplerate = aDefaultSamplerate[0]
	}
	backendRegistry[aBackend] = e
}

func init() {
	// The WITH_NOSOUND block appears before WITH_NULL in soloud.cpp.
	RegisterBackend(NOSOUND, nosoundInit, true, 2048)
	// The WITH_NULL block does not test AUTO: the null driver is only
	// selected by an explicit NULLDRIVER request.
	RegisterBackend(NULLDRIVER, nullInit, false, 2048)
}

// NewSoloud mirrors Soloud::Soloud().
func NewSoloud() *Soloud {
	s := &Soloud{}
	s.mInsideAudioThreadMutex = false
	s.mScratchSize = 0
	s.mScratchNeeded = 0
	s.mSamplerate = 0
	s.mBufferSize = 0
	s.mFlags = 0
	s.mGlobalVolume = 0
	s.mPlayIndex = 0
	s.mBackendData = nil
	s.mAudioThreadMutex = nil
	s.mPostClipScaler = 0
	s.mBackendCleanupFunc = nil
	s.mChannels = 2
	s.mStreamTime = 0
	s.mLastClockedTime = 0
	s.mAudioSourceID = 1
	s.mBackendString = ""
	s.mBackendID = 0
	s.mActiveVoiceDirty = true
	s.mActiveVoiceCount = 0
	for i := 0; i < VOICE_COUNT; i++ {
		s.mActiveVoice[i] = 0
	}
	for i := 0; i < FILTERS_PER_STREAM; i++ {
		s.mFilter[i] = nil
		s.mFilterInstance[i] = nil
	}
	for i := 0; i < 256; i++ {
		s.mFFTData[i] = 0
		s.mVisualizationWaveData[i] = 0
		s.mWaveData[i] = 0
	}
	for i := 0; i < MAX_CHANNELS; i++ {
		s.mVisualizationChannelVolume[i] = 0
	}
	for i := 0; i < VOICE_COUNT; i++ {
		s.mVoice[i] = nil
	}
	s.mVoiceGroup = nil
	s.mVoiceGroupCount = 0

	s.m3dPosition[0] = 0
	s.m3dPosition[1] = 0
	s.m3dPosition[2] = 0
	s.m3dAt[0] = 0
	s.m3dAt[1] = 0
	s.m3dAt[2] = -1
	s.m3dUp[0] = 0
	s.m3dUp[1] = 1
	s.m3dUp[2] = 0
	s.m3dVelocity[0] = 0
	s.m3dVelocity[1] = 0
	s.m3dVelocity[2] = 0
	s.m3dSoundSpeed = 343.3
	s.mMaxActiveVoices = 16
	s.mHighestVoice = 0
	s.mResampleData = nil
	s.mResampleDataOwner = nil
	for i := 0; i < 3*MAX_CHANNELS; i++ {
		s.m3dSpeakerPosition[i] = 0
	}
	return s
}

// Deinit mirrors Soloud::deinit(): must be called before shutting down.
func (s *Soloud) Deinit() {
	// SOLOUD_ASSERT(!mInsideAudioThreadMutex)
	s.StopAll()
	if s.mBackendCleanupFunc != nil {
		s.mBackendCleanupFunc(s)
	}
	s.mBackendCleanupFunc = nil
	if s.mAudioThreadMutex != nil {
		DestroyMutex(s.mAudioThreadMutex)
	}
	s.mAudioThreadMutex = nil
}

// Init mirrors Soloud::init(unsigned int aFlags, unsigned int aBackend,
// unsigned int aSamplerate, unsigned int aBufferSize, unsigned int
// aChannels). The C++ default arguments must be passed explicitly:
// use AUTO (0) for aSamplerate/aBufferSize and 2 for aChannels.
func (s *Soloud) Init(aFlags uint, aBackend uint, aSamplerate uint, aBufferSize uint, aChannels uint) Result {
	if aBackend >= BACKEND_MAX || aChannels == 3 || aChannels == 5 || aChannels == 7 || aChannels > MAX_CHANNELS {
		return INVALID_PARAMETER
	}

	s.Deinit()

	s.mAudioThreadMutex = CreateMutex()

	s.mBackendID = 0
	s.mBackendString = ""

	samplerate := 44100
	buffersize := 2048
	inited := false

	if aSamplerate != AUTO {
		samplerate = int(aSamplerate)
	}
	if aBufferSize != AUTO {
		buffersize = int(aBufferSize)
	}

	// The C++ body is a cascade of #ifdef WITH_xxx blocks in a fixed order;
	// the Go port walks the same order over the registered backends.
	for _, id := range backendDispatchOrder {
		if inited {
			break
		}
		entry, ok := backendRegistry[id]
		if !ok {
			continue
		}
		if aBackend != id && !(aBackend == AUTO && entry.autoCapable) {
			continue
		}
		if aSamplerate == AUTO && entry.defaultSamplerate != 0 {
			samplerate = int(entry.defaultSamplerate)
		}
		if aBufferSize == AUTO {
			buffersize = int(entry.defaultBufferSize)
		}
		ret := entry.init(s, aFlags, uint(samplerate), uint(buffersize), aChannels)
		if ret == 0 {
			inited = true
			s.mBackendID = id
		}
		if ret != 0 {
			if s.mBackendCleanupFunc != nil {
				s.mBackendCleanupFunc(s)
				s.mBackendCleanupFunc = nil
			}
			if aBackend != AUTO {
				return ret
			}
		}
	}

	if !inited && aBackend != AUTO {
		return NOT_IMPLEMENTED
	}
	if !inited {
		return UNKNOWN_ERROR
	}
	return 0
}

// postinit_internal mirrors Soloud::postinit_internal: handle rest of
// initialization (called from backend).
func (s *Soloud) postinit_internal(aSamplerate uint, aBufferSize uint, aFlags uint, aChannels uint) {
	s.mGlobalVolume = 1
	s.mChannels = aChannels
	s.mSamplerate = aSamplerate
	s.mBufferSize = aBufferSize
	s.mScratchSize = aBufferSize
	if s.mScratchSize < SAMPLE_GRANULARITY*2 {
		s.mScratchSize = SAMPLE_GRANULARITY * 2
	}
	if s.mScratchSize < 4096 {
		s.mScratchSize = 4096
	}
	s.mScratchNeeded = s.mScratchSize
	s.mScratch.Init(s.mScratchSize * MAX_CHANNELS)
	s.mOutputScratch.Init(s.mScratchSize * MAX_CHANNELS)
	s.mResampleData = make([]AlignedFloatBuffer, s.mMaxActiveVoices*2)
	s.mResampleDataOwner = make([]*AudioSourceInstance, s.mMaxActiveVoices)
	for i := uint(0); i < s.mMaxActiveVoices*2; i++ {
		s.mResampleData[i].Init(SAMPLE_GRANULARITY * MAX_CHANNELS)
	}
	for i := uint(0); i < s.mMaxActiveVoices; i++ {
		s.mResampleDataOwner[i] = nil
	}
	s.mFlags = aFlags
	s.mPostClipScaler = 0.95
	switch s.mChannels {
	case 1:
		s.m3dSpeakerPosition[0*3+0] = 0
		s.m3dSpeakerPosition[0*3+1] = 0
		s.m3dSpeakerPosition[0*3+2] = 1
	case 2:
		s.m3dSpeakerPosition[0*3+0] = 2
		s.m3dSpeakerPosition[0*3+1] = 0
		s.m3dSpeakerPosition[0*3+2] = 1
		s.m3dSpeakerPosition[1*3+0] = -2
		s.m3dSpeakerPosition[1*3+1] = 0
		s.m3dSpeakerPosition[1*3+2] = 1
	case 4:
		s.m3dSpeakerPosition[0*3+0] = 2
		s.m3dSpeakerPosition[0*3+1] = 0
		s.m3dSpeakerPosition[0*3+2] = 1
		s.m3dSpeakerPosition[1*3+0] = -2
		s.m3dSpeakerPosition[1*3+1] = 0
		s.m3dSpeakerPosition[1*3+2] = 1
		// I suppose technically the second pair should be straight left & right,
		// but I prefer moving them a bit back to mirror the front speakers.
		s.m3dSpeakerPosition[2*3+0] = 2
		s.m3dSpeakerPosition[2*3+1] = 0
		s.m3dSpeakerPosition[2*3+2] = -1
		s.m3dSpeakerPosition[3*3+0] = -2
		s.m3dSpeakerPosition[3*3+1] = 0
		s.m3dSpeakerPosition[3*3+2] = -1
	case 6:
		s.m3dSpeakerPosition[0*3+0] = 2
		s.m3dSpeakerPosition[0*3+1] = 0
		s.m3dSpeakerPosition[0*3+2] = 1
		s.m3dSpeakerPosition[1*3+0] = -2
		s.m3dSpeakerPosition[1*3+1] = 0
		s.m3dSpeakerPosition[1*3+2] = 1

		// center and subwoofer.
		s.m3dSpeakerPosition[2*3+0] = 0
		s.m3dSpeakerPosition[2*3+1] = 0
		s.m3dSpeakerPosition[2*3+2] = 1
		// Sub should be "mix of everything". We'll handle it as a special case and make it a null vector.
		s.m3dSpeakerPosition[3*3+0] = 0
		s.m3dSpeakerPosition[3*3+1] = 0
		s.m3dSpeakerPosition[3*3+2] = 0

		// I suppose technically the second pair should be straight left & right,
		// but I prefer moving them a bit back to mirror the front speakers.
		s.m3dSpeakerPosition[4*3+0] = 2
		s.m3dSpeakerPosition[4*3+1] = 0
		s.m3dSpeakerPosition[4*3+2] = -1
		s.m3dSpeakerPosition[5*3+0] = -2
		s.m3dSpeakerPosition[5*3+1] = 0
		s.m3dSpeakerPosition[5*3+2] = -1
	case 8:
		s.m3dSpeakerPosition[0*3+0] = 2
		s.m3dSpeakerPosition[0*3+1] = 0
		s.m3dSpeakerPosition[0*3+2] = 1
		s.m3dSpeakerPosition[1*3+0] = -2
		s.m3dSpeakerPosition[1*3+1] = 0
		s.m3dSpeakerPosition[1*3+2] = 1

		// center and subwoofer.
		s.m3dSpeakerPosition[2*3+0] = 0
		s.m3dSpeakerPosition[2*3+1] = 0
		s.m3dSpeakerPosition[2*3+2] = 1
		// Sub should be "mix of everything". We'll handle it as a special case and make it a null vector.
		s.m3dSpeakerPosition[3*3+0] = 0
		s.m3dSpeakerPosition[3*3+1] = 0
		s.m3dSpeakerPosition[3*3+2] = 0

		// side
		s.m3dSpeakerPosition[4*3+0] = 2
		s.m3dSpeakerPosition[4*3+1] = 0
		s.m3dSpeakerPosition[4*3+2] = 0
		s.m3dSpeakerPosition[5*3+0] = -2
		s.m3dSpeakerPosition[5*3+1] = 0
		s.m3dSpeakerPosition[5*3+2] = 0

		// back
		s.m3dSpeakerPosition[6*3+0] = 2
		s.m3dSpeakerPosition[6*3+1] = 0
		s.m3dSpeakerPosition[6*3+2] = -1
		s.m3dSpeakerPosition[7*3+0] = -2
		s.m3dSpeakerPosition[7*3+1] = 0
		s.m3dSpeakerPosition[7*3+2] = -1
	}
}

// GetErrorString mirrors Soloud::getErrorString(result): translate error
// number to an ascii-z string. Delegates to the package-level
// GetErrorString, which carries the switch from src/core/soloud.cpp.
func (s *Soloud) GetErrorString(aErrorCode Result) string {
	return GetErrorString(aErrorCode)
}
