package soloud

// This file corresponds to include/soloud_bus.h +
// src/core/soloud_bus.cpp (SoLoud 20200207).
//
// Porting notes:
//   - BusInstance embeds AudioSourceInstance and installs its getAudio /
//     hasEnded overrides through the vtable fields (the Phase 2 virtual
//     dispatch convention, see soloud_audiosource.go).
//   - The C++ BusInstance destructor stops every voice whose mBusHandle
//     equals the bus' channel handle. Go has no destructors, so that side
//     effect is not ported (same decision as the AudioSource dtor,
//     soloud_audiosource.go); Soloud.Stop on the bus' handle stops only the
//     bus voice itself. Callers needing the C++ dtor semantics should stop
//     the child voices explicitly (per-voice handles or StopAll) before
//     dropping the bus.
//   - Bus overrides AudioSource::setFilter; defining SetFilter on *Bus
//     shadows the embedded AudioSource method, mirroring the C++ override.
//   - getApproximateVolume keeps the C++ `aChannel > mChannels` guard 1:1
//     (note: not >=). The extra MAX_CHANNELS bounds check replaces the
//     C++ out-of-bounds read's silent UB when mChannels == MAX_CHANNELS
//     and aChannel == mChannels (mirrors the getVoiceFromHandle_internal
//     decision from Phase 4).

import "math"

// BusInstance mirrors class SoLoud::BusInstance.
type BusInstance struct {
	AudioSourceInstance
	// mParent: parent bus.
	mParent *Bus
	// mScratchSize: current size of the scratch, in samples.
	mScratchSize uint
	// mScratch: scratch buffer for the recursive bus mix.
	mScratch AlignedFloatBuffer
	// mVisualizationChannelVolume: approximate volume for channels.
	mVisualizationChannelVolume [MAX_CHANNELS]float32
	// mVisualizationWaveData: mono-mixed wave data for visualization and
	// for visualization FFT input.
	mVisualizationWaveData [256]float32
}

// NewBusInstance mirrors BusInstance::BusInstance(Bus *aParent).
func NewBusInstance(aParent *Bus) *BusInstance {
	i := NewAudioSourceInstance()
	b := &BusInstance{
		AudioSourceInstance: *i,
	}
	b.mParent = aParent
	b.mScratchSize = 0
	b.mFlags |= PROTECTED | INAUDIBLE_TICK
	for i := 0; i < MAX_CHANNELS; i++ {
		b.mVisualizationChannelVolume[i] = 0
	}
	for i := 0; i < 256; i++ {
		b.mVisualizationWaveData[i] = 0
	}
	b.vGetAudio = b.getAudio
	b.vHasEnded = b.hasEnded
	return b
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (b *BusInstance) asInstance() *AudioSourceInstance {
	return &b.AudioSourceInstance
}

// getAudio mirrors BusInstance::getAudio.
func (b *BusInstance) getAudio(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint {
	handle := b.mParent.mChannelHandle
	if handle == 0 {
		// Avoid reuse of scratch data if this bus hasn't played anything yet
		for i := uint(0); i < aBufferSize*b.mChannels; i++ {
			aBuffer[i] = 0
		}
		return aSamplesToRead
	}

	s := b.mParent.mSoloud
	if s.mScratchNeeded != b.mScratchSize {
		b.mScratchSize = s.mScratchNeeded
		b.mScratch.Init(b.mScratchSize * MAX_CHANNELS)
	}

	s.mixBus_internal(aBuffer, aSamplesToRead, aBufferSize, b.mScratch.mData, uint(handle), b.mSamplerate, b.mChannels)

	if b.mParent.mFlags&VISUALIZATION_DATA != 0 {
		for i := 0; i < MAX_CHANNELS; i++ {
			b.mVisualizationChannelVolume[i] = 0
		}

		if aSamplesToRead > 255 {
			for i := uint(0); i < 256; i++ {
				b.mVisualizationWaveData[i] = 0
				for j := 0; j < int(b.mChannels); j++ {
					sample := aBuffer[i+aBufferSize*uint(j)]
					// C++: (float)fabs(sample) — fabs is the double
					// function; keep the double round-trip.
					absvol := float32(math.Abs(float64(sample)))
					if absvol > b.mVisualizationChannelVolume[j] {
						b.mVisualizationChannelVolume[j] = absvol
					}
					b.mVisualizationWaveData[i] += sample
				}
			}
		} else {
			// Very unlikely failsafe branch
			for i := uint(0); i < 256; i++ {
				b.mVisualizationWaveData[i] = 0
				for j := 0; j < int(b.mChannels); j++ {
					sample := aBuffer[(i%aSamplesToRead)+aBufferSize*uint(j)]
					absvol := float32(math.Abs(float64(sample)))
					if absvol > b.mVisualizationChannelVolume[j] {
						b.mVisualizationChannelVolume[j] = absvol
					}
					b.mVisualizationWaveData[i] += sample
				}
			}
		}
	}
	return aSamplesToRead
}

// hasEnded mirrors BusInstance::hasEnded.
func (b *BusInstance) hasEnded() bool {
	// Busses never stop for fear of going under 50mph.
	return false
}

// Bus mirrors class SoLoud::Bus.
type Bus struct {
	AudioSource
	// mInstance: instance of the bus.
	mInstance *BusInstance
	// mChannelHandle: handle of the bus' channel.
	mChannelHandle Handle
	// mFFTData: FFT output data.
	mFFTData [256]float32
	// mWaveData: snapshot of wave data for visualization.
	mWaveData [256]float32
}

// NewBus mirrors Bus::Bus().
func NewBus() *Bus {
	b := &Bus{
		AudioSource: *NewAudioSource(),
	}
	b.mChannelHandle = 0
	b.mInstance = nil
	b.mChannels = 2
	for i := 0; i < 256; i++ {
		b.mFFTData[i] = 0
		b.mWaveData[i] = 0
	}
	b.vCreateInstance = b.createInstance
	return b
}

// createInstance mirrors BusInstance *Bus::createInstance().
func (b *Bus) createInstance() *AudioSourceInstance {
	if b.mChannelHandle != 0 {
		b.Stop()
		b.mChannelHandle = 0
		b.mInstance = nil
	}
	b.mInstance = NewBusInstance(b)
	return b.mInstance.asInstance()
}

// findBusHandle mirrors Bus::findBusHandle: find the bus' channel.
func (b *Bus) findBusHandle() {
	if b.mChannelHandle == 0 {
		// Find the channel the bus is playing on to calculate handle..
		for i := 0; b.mChannelHandle == 0 && i < int(b.mSoloud.mHighestVoice); i++ {
			if b.mSoloud.mVoice[i] == b.mInstance.asInstance() {
				b.mChannelHandle = b.mSoloud.getHandleFromVoice_internal(uint(i))
			}
		}
	}
}

// Play mirrors Bus::play(AudioSource &aSound, float aVolume = 1.0f,
// float aPan = 0.0f, bool aPaused = 0): play sound through the bus. The C++
// default arguments must be passed explicitly.
func (b *Bus) Play(aSound *AudioSource, aVolume float32, aPan float32, aPaused bool) Handle {
	if b.mInstance == nil || b.mSoloud == nil {
		return 0
	}

	b.findBusHandle()

	if b.mChannelHandle == 0 {
		return 0
	}
	return b.mSoloud.Play(aSound, aVolume, aPan, aPaused, uint(b.mChannelHandle))
}

// PlayClocked mirrors Bus::playClocked(time aSoundTime, AudioSource
// &aSound, float aVolume = 1.0f, float aPan = 0.0f): play sound through the
// bus, delayed in relation to other sounds called via this function.
func (b *Bus) PlayClocked(aSoundTime float64, aSound *AudioSource, aVolume float32, aPan float32) Handle {
	if b.mInstance == nil || b.mSoloud == nil {
		return 0
	}

	b.findBusHandle()

	if b.mChannelHandle == 0 {
		return 0
	}

	return b.mSoloud.PlayClocked(aSoundTime, aSound, aVolume, aPan, uint(b.mChannelHandle))
}

// Play3d mirrors Bus::play3d(AudioSource &aSound, float aPosX, float aPosY,
// float aPosZ, float aVelX = 0.0f, float aVelY = 0.0f, float aVelZ = 0.0f,
// float aVolume = 1.0f, bool aPaused = 0): start playing a 3d audio source
// through the bus.
func (b *Bus) Play3d(aSound *AudioSource, aPosX float32, aPosY float32, aPosZ float32,
	aVelX float32, aVelY float32, aVelZ float32, aVolume float32, aPaused bool) Handle {
	if b.mInstance == nil || b.mSoloud == nil {
		return 0
	}

	b.findBusHandle()

	if b.mChannelHandle == 0 {
		return 0
	}
	return b.mSoloud.Play3d(aSound, aPosX, aPosY, aPosZ, aVelX, aVelY, aVelZ, aVolume, aPaused, uint(b.mChannelHandle))
}

// Play3dClocked mirrors Bus::play3dClocked(time aSoundTime, AudioSource
// &aSound, float aPosX, float aPosY, float aPosZ, float aVelX = 0.0f,
// float aVelY = 0.0f, float aVelZ = 0.0f, float aVolume = 1.0f): start
// playing a 3d audio source through the bus, delayed in relation to other
// sounds called via this function.
func (b *Bus) Play3dClocked(aSoundTime float64, aSound *AudioSource, aPosX float32, aPosY float32, aPosZ float32,
	aVelX float32, aVelY float32, aVelZ float32, aVolume float32) Handle {
	if b.mInstance == nil || b.mSoloud == nil {
		return 0
	}

	b.findBusHandle()

	if b.mChannelHandle == 0 {
		return 0
	}
	return b.mSoloud.Play3dClocked(aSoundTime, aSound, aPosX, aPosY, aPosZ, aVelX, aVelY, aVelZ, aVolume, uint(b.mChannelHandle))
}

// AnnexSound mirrors Bus::annexSound(handle aVoiceHandle): move a live
// sound to this bus. (FOR_ALL_VOICES_PRE_EXT/POST_EXT use the AudioSource's
// mSoloud member; identical behavior to forAllVoices_internal.)
func (b *Bus) AnnexSound(aVoiceHandle Handle) {
	b.findBusHandle()
	b.mSoloud.forAllVoices_internal(aVoiceHandle, func(ch int) {
		b.mSoloud.mVoice[ch].mBusHandle = b.mChannelHandle
	})
}

// SetFilter mirrors virtual Bus::setFilter(unsigned int aFilterId, Filter
// *aFilter): set filter. Set to nil to clear the filter.
func (b *Bus) SetFilter(aFilterId uint, aFilter Filter) {
	if aFilterId >= FILTERS_PER_STREAM {
		return
	}

	b.mFilter[aFilterId] = aFilter

	if b.mInstance != nil {
		b.mSoloud.lockAudioMutex_internal()
		// delete mInstance->mFilter[aFilterId] — GC no-op.
		b.mInstance.mFilter[aFilterId] = nil

		if aFilter != nil {
			b.mInstance.mFilter[aFilterId] = b.mFilter[aFilterId].CreateInstance()
		}
		b.mSoloud.unlockAudioMutex_internal()
	}
}

// SetChannels mirrors Bus::setChannels(unsigned int aChannels): set number
// of channels for the bus (default 2).
func (b *Bus) SetChannels(aChannels uint) Result {
	if aChannels == 0 || aChannels == 3 || aChannels == 5 || aChannels == 7 || aChannels > MAX_CHANNELS {
		return INVALID_PARAMETER
	}
	b.mChannels = aChannels
	return SO_NO_ERROR
}

// SetVisualizationEnable mirrors Bus::setVisualizationEnable(bool aEnable):
// enable or disable visualization data gathering.
func (b *Bus) SetVisualizationEnable(aEnable bool) {
	if aEnable {
		b.mFlags |= VISUALIZATION_DATA
	} else {
		b.mFlags &^= VISUALIZATION_DATA
	}
}

// CalcFFT mirrors Bus::calcFFT(): calculate and get 256 floats of FFT data
// for visualization. Visualization has to be enabled before use.
func (b *Bus) CalcFFT() []float32 {
	if b.mInstance != nil && b.mSoloud != nil {
		b.mSoloud.lockAudioMutex_internal()
		var temp [1024]float32
		for i := 0; i < 256; i++ {
			temp[i*2] = b.mInstance.mVisualizationWaveData[i]
			temp[i*2+1] = 0
			temp[i+512] = 0
			temp[i+768] = 0
		}
		b.mSoloud.unlockAudioMutex_internal()

		FFT.Fft1024(temp[:])

		for i := 0; i < 256; i++ {
			real := temp[i*2]
			imag := temp[i*2+1]
			b.mFFTData[i] = float32(math.Sqrt(float64(real*real + imag*imag)))
		}
	}

	return b.mFFTData[:]
}

// GetWave mirrors Bus::getWave(): get 256 floats of wave data for
// visualization. Visualization has to be enabled before use.
func (b *Bus) GetWave() []float32 {
	if b.mInstance != nil && b.mSoloud != nil {
		b.mSoloud.lockAudioMutex_internal()
		for i := 0; i < 256; i++ {
			b.mWaveData[i] = b.mInstance.mVisualizationWaveData[i]
		}
		b.mSoloud.unlockAudioMutex_internal()
	}
	return b.mWaveData[:]
}

// GetApproximateVolume mirrors Bus::getApproximateVolume(unsigned int
// aChannel): get approximate volume for output channel for visualization.
// Visualization has to be enabled before use.
func (b *Bus) GetApproximateVolume(aChannel uint) float32 {
	if aChannel > b.mChannels {
		return 0
	}
	// Bounds guard replacing the C++ silent OOB read when
	// aChannel == mChannels == MAX_CHANNELS (see the file header).
	if int(aChannel) >= MAX_CHANNELS {
		return 0
	}
	vol := float32(0)
	if b.mInstance != nil && b.mSoloud != nil {
		b.mSoloud.lockAudioMutex_internal()
		vol = b.mInstance.mVisualizationChannelVolume[aChannel]
		b.mSoloud.unlockAudioMutex_internal()
	}
	return vol
}

// GetActiveVoiceCount mirrors Bus::getActiveVoiceCount(): get number of
// immediate child voices to this bus.
func (b *Bus) GetActiveVoiceCount() uint {
	var count uint
	b.findBusHandle()
	b.mSoloud.lockAudioMutex_internal()
	for i := 0; i < VOICE_COUNT; i++ {
		if b.mSoloud.mVoice[i] != nil && b.mSoloud.mVoice[i].mBusHandle == b.mChannelHandle {
			count++
		}
	}
	b.mSoloud.unlockAudioMutex_internal()
	return count
}
