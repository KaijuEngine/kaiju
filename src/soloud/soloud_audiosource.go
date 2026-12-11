package soloud

// This file corresponds to include/soloud_audiosource.h +
// src/core/soloud_audiosource.cpp (SoLoud 20200207).
//
// Virtual dispatch notes (plan §3.4):
//   - AudioCollider and AudioAttenuator are pure virtual with no data, so
//     they map directly to Go interfaces.
//   - AudioSourceInstance is a struct (the C++ object layout — the mixer
//     accesses its fields pervasively) whose C++ virtuals are dispatched
//     through function fields, the Go rendering of the vtable. Concrete
//     audio source instances (WavInstance, SpeechInstance, ...) embed
//     AudioSourceInstance and set vGetAudio/vHasEnded (and optionally
//     vSeek/vRewind/vGetInfo) in their constructors. The exported methods
//     route through the fields so C++ call sites like
//     mVoice[i]->getAudio(...) translate to mVoice[i].GetAudio(...).
//   - AudioSource is a struct with the factory virtual in vCreateInstance,
//     set by concrete sources in their constructors.

import "math"

// Shared flag values between AudioSource::FLAGS and
// AudioSourceInstance::FLAGS (identical names and values in soloud_audiosource.h):
// PROCESS_3D, LISTENER_RELATIVE, INAUDIBLE_KILL, INAUDIBLE_TICK.
const (
	// PROCESS_3D: this audio instance is affected by 3d processing.
	PROCESS_3D = 8
	// LISTENER_RELATIVE: listener-relative 3d coordinates.
	LISTENER_RELATIVE = 16
	// INAUDIBLE_KILL: if inaudible, should be killed (default = don't kill).
	INAUDIBLE_KILL = 64
	// INAUDIBLE_TICK: if inaudible, should still be ticked (default = pause).
	INAUDIBLE_TICK = 128
)

// AudioSource::FLAGS values unique to AudioSource.
const (
	// SHOULD_LOOP: the instances from this audio source should loop.
	SHOULD_LOOP = 1
	// SINGLE_INSTANCE: only one instance of this audio source should play
	// at the same time.
	SINGLE_INSTANCE = 2
	// VISUALIZATION_DATA: visualization data gathering enabled. Only for busses.
	VISUALIZATION_DATA = 4
	// DISTANCE_DELAY: delay start of sound by the distance from listener.
	DISTANCE_DELAY = 32
)

// AudioSourceInstance::FLAGS values unique to AudioSourceInstance.
const (
	// LOOPING: this audio instance loops (if supported).
	LOOPING = 1
	// PROTECTED: this audio instance is protected - won't get stopped if we
	// run out of voices.
	PROTECTED = 2
	// PAUSED: this audio instance is paused.
	PAUSED = 4
	// INAUDIBLE: currently inaudible.
	INAUDIBLE = 32
)

// AudioSource::ATTENUATION_MODELS mirrors the enum of the same name.
const (
	// NO_ATTENUATION: no attenuation.
	NO_ATTENUATION = 0
	// INVERSE_DISTANCE: inverse distance attenuation model.
	INVERSE_DISTANCE = 1
	// LINEAR_DISTANCE: linear distance attenuation model.
	LINEAR_DISTANCE = 2
	// EXPONENTIAL_DISTANCE: exponential distance attenuation model.
	EXPONENTIAL_DISTANCE = 3
)

// AudioCollider mirrors class SoLoud::AudioCollider: calculate volume
// multiplier. Assumed to return a value between 0 and 1.
type AudioCollider interface {
	Collide(aSoloud *Soloud, aAudioInstance3dData *AudioSourceInstance3dData, aUserData int) float32
}

// AudioAttenuator mirrors class SoLoud::AudioAttenuator.
type AudioAttenuator interface {
	Attenuate(aDistance float32, aMinDistance float32, aMaxDistance float32, aRolloffFactor float32) float32
}

// AudioSourceInstance3dData mirrors class SoLoud::AudioSourceInstance3dData.
type AudioSourceInstance3dData struct {
	// m3dPosition: 3d position.
	m3dPosition [3]float32
	// m3dVelocity: 3d velocity.
	m3dVelocity [3]float32
	// m3dMinDistance: 3d min distance.
	m3dMinDistance float32
	// m3dMaxDistance: 3d max distance.
	m3dMaxDistance float32
	// m3dAttenuationRolloff: 3d attenuation rolloff factor.
	m3dAttenuationRolloff float32
	// m3dAttenuationModel: 3d attenuation model.
	m3dAttenuationModel uint
	// m3dDopplerFactor: 3d doppler factor.
	m3dDopplerFactor float32
	// mCollider: pointer to a custom audio collider object.
	mCollider AudioCollider
	// mAttenuator: pointer to a custom audio attenuator object.
	mAttenuator AudioAttenuator
	// mColliderData: user data related to audio collider.
	mColliderData int

	// mDopplerValue: doppler sample rate multiplier.
	mDopplerValue float32
	// m3dVolume: overall 3d volume.
	m3dVolume float32
	// mChannelVolume: channel volume.
	mChannelVolume [MAX_CHANNELS]float32
	// mFlags: copy of flags.
	mFlags uint
	// mHandle: latest handle for this voice.
	mHandle Handle
}

// NewAudioSourceInstance3dData mirrors AudioSourceInstance3dData's ctor.
func NewAudioSourceInstance3dData() *AudioSourceInstance3dData {
	d := &AudioSourceInstance3dData{}
	d.m3dAttenuationModel = 0
	d.m3dAttenuationRolloff = 1
	d.m3dDopplerFactor = 1.0
	d.m3dMaxDistance = 1000000.0
	d.m3dMinDistance = 0.0
	d.m3dPosition[0] = 0
	d.m3dPosition[1] = 0
	d.m3dPosition[2] = 0
	d.m3dVelocity[0] = 0
	d.m3dVelocity[1] = 0
	d.m3dVelocity[2] = 0
	d.m3dVolume = 0
	d.mCollider = nil
	d.mColliderData = 0
	d.mAttenuator = nil
	d.mDopplerValue = 0
	d.mFlags = 0
	d.mHandle = 0
	for i := 0; i < MAX_CHANNELS; i++ {
		d.mChannelVolume[i] = 0
	}
	return d
}

// Init mirrors AudioSourceInstance3dData::init(AudioSource &): set settings
// from audiosource.
func (d *AudioSourceInstance3dData) Init(aSource *AudioSource) {
	d.m3dAttenuationModel = aSource.m3dAttenuationModel
	d.m3dAttenuationRolloff = aSource.m3dAttenuationRolloff
	d.m3dDopplerFactor = aSource.m3dDopplerFactor
	d.m3dMaxDistance = aSource.m3dMaxDistance
	d.m3dMinDistance = aSource.m3dMinDistance
	d.mCollider = aSource.mCollider
	d.mColliderData = aSource.mColliderData
	d.mAttenuator = aSource.mAttenuator
	d.m3dVolume = 1.0
	d.mDopplerValue = 1.0
}

// AudioSourceInstance mirrors class SoLoud::AudioSourceInstance: base class
// for audio instances.
type AudioSourceInstance struct {
	// mPlayIndex: play index; used to identify instances from handles.
	mPlayIndex uint
	// mLoopCount: loop count.
	mLoopCount uint
	// mFlags: flags; see the AudioSourceInstance FLAGS constants.
	mFlags uint
	// mPan: pan value, for getPan().
	mPan float32
	// mChannelVolume: volume for each channel (panning).
	mChannelVolume [MAX_CHANNELS]float32
	// mSetVolume: set volume.
	mSetVolume float32
	// mOverallVolume: overall volume, overall = set * 3d.
	mOverallVolume float32
	// mBaseSamplerate: base samplerate; samplerate = base samplerate * relative play speed.
	mBaseSamplerate float32
	// mSamplerate: samplerate; samplerate = base samplerate * relative play speed.
	mSamplerate float32
	// mChannels: number of channels this audio source produces.
	mChannels uint
	// mSetRelativePlaySpeed: relative play speed.
	mSetRelativePlaySpeed float32
	// mOverallRelativePlaySpeed: overall relative play speed; overall = set * 3d.
	mOverallRelativePlaySpeed float32
	// mStreamTime: how long this stream has played, in seconds.
	mStreamTime float64
	// mStreamPosition: position of this stream, in seconds.
	mStreamPosition float64
	// mPanFader: fader for the audio panning.
	mPanFader Fader
	// mVolumeFader: fader for the audio volume.
	mVolumeFader Fader
	// mRelativePlaySpeedFader: fader for the relative play speed.
	mRelativePlaySpeedFader Fader
	// mPauseScheduler: fader used to schedule pausing of the stream.
	mPauseScheduler Fader
	// mStopScheduler: fader used to schedule stopping of the stream.
	mStopScheduler Fader
	// mActiveFader: affected by some fader.
	mActiveFader int
	// mCurrentChannelVolume: current channel volumes, used to ramp the
	// volume changes to avoid clicks.
	mCurrentChannelVolume [MAX_CHANNELS]float32
	// mAudioSourceID: ID of the sound source that generated this instance.
	mAudioSourceID uint
	// mBusHandle: handle of the bus this audio instance is playing on. 0 for root.
	mBusHandle Handle
	// mFilter: filter pointers.
	mFilter [FILTERS_PER_STREAM]*FilterInstance
	// mResampleData: buffers for the resampler.
	mResampleData [2]*AlignedFloatBuffer
	// mSrcOffset: sub-sample playhead; 20.20 fixed point. uint32 (not
	// uint) so the C++ unsigned int wraparound of
	// `mSrcOffset += writesamples * step_fixed` is preserved exactly
	// (Phase 3 mixer relies on the crop-to-zero check after wraps).
	mSrcOffset uint32
	// mLeftoverSamples: samples left over from earlier pass.
	mLeftoverSamples uint32
	// mDelaySamples: number of samples to delay streaming.
	mDelaySamples uint32
	// mLoopPoint: when looping, start playing from this time.
	mLoopPoint float64

	// Virtual dispatch (the C++ vtable). A nil field means "use the base
	// implementation" (getAudio/hasEnded: panic, they are pure virtual);
	// concrete instances assign these in their constructors. nil-checked
	// dispatch (rather than binding method values in the ctor) keeps the
	// struct copy-safe until an override is installed — instances must not
	// be copied after that, exactly like C++ objects with vtables.
	vGetAudio func(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint
	vHasEnded func() bool
	vSeek     func(aSeconds float64, aScratch []float32, aScratchSize uint) Result
	vRewind   func() Result
	vGetInfo  func(aInfoKey uint) float32
}

// NewAudioSourceInstance mirrors AudioSourceInstance's ctor. Note that the
// C++ dtor's delete of the mFilter instances is a GC no-op here.
func NewAudioSourceInstance() *AudioSourceInstance {
	i := &AudioSourceInstance{}
	i.mPlayIndex = 0
	i.mFlags = 0
	i.mPan = 0
	// Default all volumes to 1.0 so sound behind N mix busses isn't super quiet.
	for c := 0; c < MAX_CHANNELS; c++ {
		i.mChannelVolume[c] = 1.0
	}
	i.mSetVolume = 1.0
	i.mBaseSamplerate = 44100.0
	i.mSamplerate = 44100.0
	i.mSetRelativePlaySpeed = 1.0
	i.mStreamTime = 0.0
	i.mStreamPosition = 0.0
	i.mAudioSourceID = 0
	i.mActiveFader = 0
	i.mChannels = 1
	// C++: mBusHandle = ~0u (32-bit unsigned all-ones).
	i.mBusHandle = ^Handle(0)
	i.mLoopCount = 0
	i.mLoopPoint = 0
	// mFilter and mCurrentChannelVolume are zero (nil/0) by construction,
	// matching the C++ NULL/0 loops.
	// behind pointers because we swap between the two buffers
	i.mResampleData[0] = nil
	i.mResampleData[1] = nil
	i.mSrcOffset = 0
	i.mLeftoverSamples = 0
	i.mDelaySamples = 0
	i.mOverallVolume = 0
	i.mOverallRelativePlaySpeed = 1

	// Pure virtuals panic with a clear message if a concrete source forgets
	// to override (C++ would fail to instantiate the abstract class); the
	// dispatch methods below handle that. The other virtuals default to
	// their base implementations when the field is nil.
	return i
}

// Init mirrors AudioSourceInstance::init(AudioSource &aSource, int aPlayIndex):
// initialize instance. Mostly internal use.
func (i *AudioSourceInstance) Init(aSource *AudioSource, aPlayIndex int) {
	i.mPlayIndex = uint(aPlayIndex)
	i.mBaseSamplerate = aSource.mBaseSamplerate
	i.mSamplerate = i.mBaseSamplerate
	i.mChannels = aSource.mChannels
	i.mStreamTime = 0.0
	i.mStreamPosition = 0.0
	i.mLoopPoint = aSource.mLoopPoint

	if aSource.mFlags&SHOULD_LOOP != 0 {
		i.mFlags |= LOOPING
	}
	if aSource.mFlags&PROCESS_3D != 0 {
		i.mFlags |= PROCESS_3D
	}
	if aSource.mFlags&LISTENER_RELATIVE != 0 {
		i.mFlags |= LISTENER_RELATIVE
	}
	if aSource.mFlags&INAUDIBLE_KILL != 0 {
		i.mFlags |= INAUDIBLE_KILL
	}
	if aSource.mFlags&INAUDIBLE_TICK != 0 {
		i.mFlags |= INAUDIBLE_TICK
	}
}

// GetAudio mirrors virtual AudioSourceInstance::getAudio: get N samples
// from the stream to the buffer. Report samples written. Dispatches to the
// concrete instance's implementation; panics if none was installed (pure
// virtual in C++).
func (i *AudioSourceInstance) GetAudio(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint {
	if i.vGetAudio == nil {
		panic("pure virtual AudioSourceInstance::getAudio called")
	}
	return i.vGetAudio(aBuffer, aSamplesToRead, aBufferSize)
}

// HasEnded mirrors virtual AudioSourceInstance::hasEnded: has the stream
// ended? Dispatches to the concrete instance's implementation; panics if
// none was installed (pure virtual in C++).
func (i *AudioSourceInstance) HasEnded() bool {
	if i.vHasEnded == nil {
		panic("pure virtual AudioSourceInstance::hasEnded called")
	}
	return i.vHasEnded()
}

// Seek mirrors virtual AudioSourceInstance::seek: seek to certain place in
// the stream. The base implementation is a generic "tape" seek (and slow).
// Dispatches through vSeek when overridden.
func (i *AudioSourceInstance) Seek(aSeconds float64, aScratch []float32, aScratchSize uint) Result {
	if i.vSeek != nil {
		return i.vSeek(aSeconds, aScratch, aScratchSize)
	}
	return i.baseSeek(aSeconds, aScratch, aScratchSize)
}

// baseSeek is the default AudioSourceInstance::seek body. Note the C++
// quirk kept 1:1: on success mStreamPosition is set to the local `offset`
// (which equals aSeconds on the forward path).
func (i *AudioSourceInstance) baseSeek(aSeconds float64, aScratch []float32, aScratchSize uint) Result {
	offset := aSeconds - i.mStreamPosition
	if offset <= 0 {
		if i.Rewind() != SO_NO_ERROR {
			// can't do generic seek backwards unless we can rewind.
			return NOT_IMPLEMENTED
		}
		offset = aSeconds
	}
	samplesToDiscard := int(math.Floor(float64(i.mSamplerate) * offset))

	for samplesToDiscard != 0 {
		// C++: int samples = mScratchSize / mChannels (unsigned division).
		samples := int(aScratchSize / i.mChannels)
		if samples > samplesToDiscard {
			samples = samplesToDiscard
		}
		i.GetAudio(aScratch, uint(samples), uint(samples))
		samplesToDiscard -= samples
	}
	i.mStreamPosition = offset
	return SO_NO_ERROR
}

// Rewind mirrors virtual AudioSourceInstance::rewind: rewind stream. The
// base implementation returns NOT_IMPLEMENTED, meaning it can't rewind.
func (i *AudioSourceInstance) Rewind() Result {
	if i.vRewind != nil {
		return i.vRewind()
	}
	return NOT_IMPLEMENTED
}

// baseRewind is the default AudioSourceInstance::rewind body.
func (i *AudioSourceInstance) baseRewind() Result {
	return NOT_IMPLEMENTED
}

// GetInfo mirrors virtual AudioSourceInstance::getInfo: get information.
// Returns 0 by default.
func (i *AudioSourceInstance) GetInfo(aInfoKey uint) float32 {
	if i.vGetInfo != nil {
		return i.vGetInfo(aInfoKey)
	}
	return 0
}

// baseGetInfo is the default AudioSourceInstance::getInfo body.
func (i *AudioSourceInstance) baseGetInfo(aInfoKey uint) float32 {
	return 0
}

// AudioSource mirrors class SoLoud::AudioSource: base class for audio
// sources.
type AudioSource struct {
	// mFlags: flags. See the AudioSource FLAGS constants.
	mFlags uint
	// mBaseSamplerate: base sample rate, used to initialize instances.
	mBaseSamplerate float32
	// mVolume: default volume for created instances.
	mVolume float32
	// mChannels: number of channels this audio source produces.
	mChannels uint
	// mAudioSourceID: sound source ID. Assigned by SoLoud the first time
	// it's played.
	mAudioSourceID uint
	// m3dMinDistance: 3d min distance.
	m3dMinDistance float32
	// m3dMaxDistance: 3d max distance.
	m3dMaxDistance float32
	// m3dAttenuationRolloff: 3d attenuation rolloff factor.
	m3dAttenuationRolloff float32
	// m3dAttenuationModel: 3d attenuation model.
	m3dAttenuationModel uint
	// m3dDopplerFactor: 3d doppler factor.
	m3dDopplerFactor float32
	// mFilter: filter pointers.
	mFilter [FILTERS_PER_STREAM]Filter
	// mSoloud: pointer to the Soloud object. Needed to stop all instances
	// in dtor.
	mSoloud *Soloud
	// mCollider: pointer to a custom audio collider object.
	mCollider AudioCollider
	// mAttenuator: pointer to custom attenuator object.
	mAttenuator AudioAttenuator
	// mColliderData: user data related to audio collider.
	mColliderData int
	// mLoopPoint: when looping, start playing from this time.
	mLoopPoint float64

	// vCreateInstance is the pure virtual createInstance(); concrete audio
	// sources set it in their constructors.
	vCreateInstance func() *AudioSourceInstance
}

// NewAudioSource mirrors AudioSource's ctor. The C++ dtor calls stop();
// Go has no destructors, so that side effect is not ported (call
// AudioSource.Stop explicitly if needed — lands with Phase 4 voice
// management, which provides Soloud::stopAudioSource).
func NewAudioSource() *AudioSource {
	a := &AudioSource{}
	for i := 0; i < FILTERS_PER_STREAM; i++ {
		a.mFilter[i] = nil
	}
	a.mFlags = 0
	a.mBaseSamplerate = 44100
	a.mAudioSourceID = 0
	a.mSoloud = nil
	a.mChannels = 1
	a.m3dMinDistance = 1
	a.m3dMaxDistance = 1000000.0
	a.m3dAttenuationRolloff = 1.0
	a.m3dAttenuationModel = NO_ATTENUATION
	a.m3dDopplerFactor = 1.0
	a.mCollider = nil
	a.mAttenuator = nil
	a.mColliderData = 0
	a.mVolume = 1
	a.mLoopPoint = 0
	return a
}

// CreateInstance mirrors virtual AudioSource::createInstance() = 0:
// create an instance from the audio source. Called from within the Soloud
// class. Dispatches to the concrete source's implementation.
func (a *AudioSource) CreateInstance() *AudioSourceInstance {
	return a.vCreateInstance()
}

// SetVolume mirrors AudioSource::setVolume: set default volume for instances.
func (a *AudioSource) SetVolume(aVolume float32) {
	a.mVolume = aVolume
}

// SetLoopPoint mirrors AudioSource::setLoopPoint: set time to jump to when
// looping.
func (a *AudioSource) SetLoopPoint(aLoopPoint float64) {
	a.mLoopPoint = aLoopPoint
}

// GetLoopPoint mirrors AudioSource::getLoopPoint: get current loop point value.
func (a *AudioSource) GetLoopPoint() float64 {
	return a.mLoopPoint
}

// SetLooping mirrors AudioSource::setLooping: set the looping of the
// instances created from this audio source.
func (a *AudioSource) SetLooping(aLoop bool) {
	if aLoop {
		a.mFlags |= SHOULD_LOOP
	} else {
		a.mFlags &^= SHOULD_LOOP
	}
}

// SetSingleInstance mirrors AudioSource::setSingleInstance: set whether
// only one instance of this sound should ever be playing at the same time.
func (a *AudioSource) SetSingleInstance(aSingleInstance bool) {
	if aSingleInstance {
		a.mFlags |= SINGLE_INSTANCE
	} else {
		a.mFlags &^= SINGLE_INSTANCE
	}
}

// SetFilter mirrors virtual AudioSource::setFilter: set filter. Set to nil
// to clear the filter. (No AudioSource subclass overrides setFilter in the
// 20200207 snapshot, so it is a plain method; revisit if one appears.)
func (a *AudioSource) SetFilter(aFilterId uint, aFilter Filter) {
	if aFilterId >= FILTERS_PER_STREAM {
		return
	}
	a.mFilter[aFilterId] = aFilter
}

// Stop mirrors AudioSource::stop: stop all instances of this audio source.
// No-op when the source has never been played through a Soloud (the C++
// checks mSoloud != NULL inside Soloud::stopAudioSource).
func (a *AudioSource) Stop() {
	if a.mSoloud != nil {
		a.mSoloud.StopAudioSource(a)
	}
}

// Set3dMinMaxDistance mirrors AudioSource::set3dMinMaxDistance: set the
// minimum and maximum distances for 3d audio source (closer to min
// distance = max vol).
func (a *AudioSource) Set3dMinMaxDistance(aMinDistance float32, aMaxDistance float32) {
	a.m3dMinDistance = aMinDistance
	a.m3dMaxDistance = aMaxDistance
}

// Set3dAttenuation mirrors AudioSource::set3dAttenuation: set attenuation
// model and rolloff factor for 3d audio source.
func (a *AudioSource) Set3dAttenuation(aAttenuationModel uint, aAttenuationRolloffFactor float32) {
	a.m3dAttenuationModel = aAttenuationModel
	a.m3dAttenuationRolloff = aAttenuationRolloffFactor
}

// Set3dDopplerFactor mirrors AudioSource::set3dDopplerFactor: set doppler
// factor to reduce or enhance doppler effect, default = 1.0.
func (a *AudioSource) Set3dDopplerFactor(aDopplerFactor float32) {
	a.m3dDopplerFactor = aDopplerFactor
}

// Set3dListenerRelative mirrors AudioSource::set3dListenerRelative: set the
// coordinates for this audio source to be relative to listener's coordinates.
func (a *AudioSource) Set3dListenerRelative(aListenerRelative bool) {
	if aListenerRelative {
		a.mFlags |= LISTENER_RELATIVE
	} else {
		a.mFlags &^= LISTENER_RELATIVE
	}
}

// Set3dDistanceDelay mirrors AudioSource::set3dDistanceDelay: enable
// delaying the start of the sound based on the distance.
func (a *AudioSource) Set3dDistanceDelay(aDistanceDelay bool) {
	if aDistanceDelay {
		a.mFlags |= DISTANCE_DELAY
	} else {
		a.mFlags &^= DISTANCE_DELAY
	}
}

// Set3dCollider mirrors AudioSource::set3dCollider: set a custom 3d audio
// collider. Set to nil to disable. The C++ aUserData parameter defaults to
// 0, so it is variadic here; call sites with the default simply omit it.
func (a *AudioSource) Set3dCollider(aCollider AudioCollider, aUserData ...int) {
	a.mCollider = aCollider
	if len(aUserData) > 0 {
		a.mColliderData = aUserData[0]
	} else {
		a.mColliderData = 0
	}
}

// Set3dAttenuator mirrors AudioSource::set3dAttenuator: set a custom
// attenuator. Set to nil to disable.
func (a *AudioSource) Set3dAttenuator(aAttenuator AudioAttenuator) {
	a.mAttenuator = aAttenuator
}

// SetInaudibleBehavior mirrors AudioSource::setInaudibleBehavior: set
// behavior for inaudible sounds.
func (a *AudioSource) SetInaudibleBehavior(aMustTick bool, aKill bool) {
	a.mFlags &^= uint(INAUDIBLE_KILL | INAUDIBLE_TICK)
	if aMustTick {
		a.mFlags |= INAUDIBLE_TICK
	}
	if aKill {
		a.mFlags |= INAUDIBLE_KILL
	}
}
