package soloud

// This file corresponds to include/soloud_speech.h +
// src/audiosource/speech/soloud_speech.cpp (SoLoud 20200207).
//
// The klatt/tts/resonator/darray internals live in the speech sub-package
// (kaiju/soloud/speech) per plan §3.1; this file is the AudioSource glue.
//
// Port notes:
//   - SpeechInstance::getAudio calls mSynth.init(...) on every buffer
//     (resetting the glottal state but not the element cursor) — a C++
//     quirk kept 1:1.
//   - The C++ passes mElement.getData() to initsynth/phone_to_elm and reads
//     a couple of bytes past getSize() (landing in the darray's zeroed
//     slack); the speech package's synth routes those through a guarded
//     read, so the raw data slice is handed over unchanged.

import "kaijuengine.com/soloud/speech"

// Speech mirrors class SoLoud::Speech.
type Speech struct {
	AudioSource
	// mBaseFrequency: base frequency.
	mBaseFrequency int
	// mBaseSpeed: base speed.
	mBaseSpeed float32
	// mBaseDeclination: base declination.
	mBaseDeclination float32
	// mBaseWaveform: base waveform (KLATT_WAVEFORM).
	mBaseWaveform int
	// mFrames: number of frames.
	mFrames int
	// mElement: the element stream (C++ darray mElement).
	mElement speech.Darray
}

// NewSpeech mirrors Speech::Speech().
func NewSpeech() *Speech {
	s := &Speech{AudioSource: *NewAudioSource()}
	// C++ value members run their constructors; the Go zero value needs the
	// explicit constructors (darray's mAllocChunk=128 matters for growth).
	s.mElement = *speech.NewDarray()
	s.mBaseSamplerate = 11025
	s.mFrames = 0
	s.mBaseFrequency = 1330
	s.mBaseSpeed = 10
	s.mBaseDeclination = 0.5
	// C++ ctor: mBaseWaveform = KW_SQUARE (the class-local enum copy has the
	// same values as speech.KW_*).
	s.mBaseWaveform = speech.KW_SQUARE
	s.vCreateInstance = s.createInstance
	return s
}

// SetParams mirrors result Speech::setParams(unsigned int aBaseFrequency =
// 1330, float aBaseSpeed = 10.0f, float aBaseDeclination = 0.5f, int
// aBaseWaveform = KW_TRIANGLE). Go has no default arguments; pass all four.
func (s *Speech) SetParams(aBaseFrequency uint, aBaseSpeed float32, aBaseDeclination float32, aBaseWaveform int) Result {
	s.mBaseFrequency = int(aBaseFrequency)
	s.mBaseSpeed = aBaseSpeed
	s.mBaseDeclination = aBaseDeclination
	s.mBaseWaveform = aBaseWaveform
	return 0
}

// SetText mirrors result Speech::setText(const char *aText). The C++ NULL
// check has no Go equivalent (an empty string is valid and synthesizes to
// silence via the END element).
func (s *Speech) SetText(aText string) Result {
	s.Stop()
	s.mElement.Clear()
	phone := speech.NewDarray()
	speech.XlateString(aText, phone)
	s.mFrames = speech.PhoneToElm(phone.GetData(), phone.GetSize(), &s.mElement)
	return 0
}

// createInstance mirrors AudioSourceInstance *Speech::createInstance().
func (s *Speech) createInstance() *AudioSourceInstance {
	return NewSpeechInstance(s).asInstance()
}

// SpeechInstance mirrors class SoLoud::SpeechInstance.
type SpeechInstance struct {
	AudioSourceInstance
	// mSynth: the klatt synthesizer.
	mSynth speech.Klatt
	// mParent: the Speech this instance plays.
	mParent *Speech
	// mSample: the synthesis scratch buffer (new short[mSynth.mNspFr * 100]).
	mSample []int16
	// mSampleCount: samples in mSample / -1 when ended.
	mSampleCount int
	// mOffset: read offset into mSample.
	mOffset int
}

// speechWritesamples mirrors the file-static writesamples(short *aSrc,
// float *aDst, int aCount).
func speechWritesamples(aSrc []int16, aDst []float32, aCount int) {
	for i := 0; i < aCount; i++ {
		aDst[i] = float32(aSrc[i]) * (1 / float32(0x8000))
	}
}

// NewSpeechInstance mirrors SpeechInstance::SpeechInstance(Speech *aParent).
func NewSpeechInstance(aParent *Speech) *SpeechInstance {
	i := NewAudioSourceInstance()
	s := &SpeechInstance{
		AudioSourceInstance: *i,
		mParent:             aParent,
	}
	// C++ `klatt mSynth` runs the klatt constructor (frame defaults, seed);
	// the Go zero value needs the explicit constructor.
	s.mSynth = *speech.NewKlatt()
	s.mSynth.Init(aParent.mBaseFrequency, aParent.mBaseSpeed, aParent.mBaseDeclination, aParent.mBaseWaveform)
	s.mSample = make([]int16, s.mSynth.NspFr*100)
	s.mSynth.Initsynth(aParent.mElement.GetSize(), aParent.mElement.GetData())
	s.mOffset = 10
	s.mSampleCount = 10
	s.vGetAudio = s.getAudio
	s.vRewind = s.rewind
	s.vHasEnded = s.hasEnded
	return s
}

// getAudio mirrors SpeechInstance::getAudio.
func (s *SpeechInstance) getAudio(aBuffer []float32, aSamplesToRead uint, _ uint) uint {
	s.mSynth.Init(s.mParent.mBaseFrequency, s.mParent.mBaseSpeed, s.mParent.mBaseDeclination, s.mParent.mBaseWaveform)
	samplesOut := uint(0)
	if s.mSampleCount > s.mOffset {
		copycount := uint(s.mSampleCount - s.mOffset)
		if copycount > aSamplesToRead {
			copycount = aSamplesToRead
		}
		speechWritesamples(s.mSample[s.mOffset:], aBuffer, int(copycount))
		s.mOffset += int(copycount)
		samplesOut += copycount
	}

	for s.mSampleCount >= 0 && samplesOut < aSamplesToRead {
		s.mOffset = 0
		s.mSampleCount = s.mSynth.Synth(s.mSynth.NspFr, s.mSample)
		if s.mSampleCount > 0 {
			copycount := uint(s.mSampleCount)
			if copycount > aSamplesToRead-samplesOut {
				copycount = aSamplesToRead - samplesOut
			}
			speechWritesamples(s.mSample, aBuffer[samplesOut:], int(copycount))
			s.mOffset += int(copycount)
			samplesOut += copycount
		}
	}
	return samplesOut
}

// rewind mirrors result SpeechInstance::rewind().
func (s *SpeechInstance) rewind() Result {
	s.mSynth.Init(s.mParent.mBaseFrequency, s.mParent.mBaseSpeed, s.mParent.mBaseDeclination, s.mParent.mBaseWaveform)
	s.mSynth.Initsynth(s.mParent.mElement.GetSize(), s.mParent.mElement.GetData())
	s.mOffset = 10
	s.mSampleCount = 10
	s.mStreamPosition = 0.0
	return 0
}

// hasEnded mirrors bool SpeechInstance::hasEnded().
func (s *SpeechInstance) hasEnded() bool {
	if s.mSampleCount < 0 {
		return true
	}
	return false
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (s *SpeechInstance) asInstance() *AudioSourceInstance {
	return &s.AudioSourceInstance
}
