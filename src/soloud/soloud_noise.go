package soloud

// This file corresponds to include/soloud_noise.h +
// src/audiosource/noise/soloud_noise.cpp (SoLoud 20200207).

// NOISETYPES mirrors enum Noise::NOISETYPES.
const (
	WHITE = iota
	PINK
	BROWNISH
	BLUEISH
)

// Noise mirrors class SoLoud::Noise.
type Noise struct {
	AudioSource
	// mOctaveScale: the per-octave amplitude scale.
	mOctaveScale [10]float32
}

// NoiseInstance mirrors class SoLoud::NoiseInstance.
type NoiseInstance struct {
	AudioSourceInstance
	// mOctaveScale: copy of the parent's scale.
	mOctaveScale [10]float32
	// mPrg: Misc::Prg random source.
	mPrg Prg
}

// NewNoiseInstance mirrors NoiseInstance::NoiseInstance(Noise *aParent).
func NewNoiseInstance(aParent *Noise) *NoiseInstance {
	i := NewAudioSourceInstance()
	n := &NoiseInstance{
		AudioSourceInstance: *i,
	}
	for j := 0; j < 10; j++ {
		n.mOctaveScale[j] = aParent.mOctaveScale[j]
	}
	n.mPrg.Srand(0xfade)
	n.vGetAudio = n.getAudio
	n.vHasEnded = n.hasEnded
	return n
}

// getAudio mirrors NoiseInstance::getAudio.
func (n *NoiseInstance) getAudio(aBuffer []float32, aSamplesToRead uint, _ uint) uint {
	var octavestep [10]int
	var octavevalue [10]float32
	totalscale := float32(0)
	for j := 0; j < 10; j++ {
		octavevalue[j] = 0
		octavestep[j] = 1 << j
		totalscale += n.mOctaveScale[j]
	}

	for i := uint(0); i < aSamplesToRead; i++ {
		aBuffer[i] = n.mPrg.Rand_float() - 0.5
		for j := 0; j < 10; j++ {
			octavestep[j]++
			if octavestep[j] > (1 << (j + 1)) {
				octavestep[j] = 0
				octavevalue[j] = n.mPrg.Rand_float() - 0.5
			}
			aBuffer[i] += octavevalue[j] * n.mOctaveScale[j]
		}
		aBuffer[i] *= 1.0 / totalscale
	}

	return aSamplesToRead
}

// hasEnded mirrors NoiseInstance::hasEnded.
func (n *NoiseInstance) hasEnded() bool {
	return false
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (n *NoiseInstance) asInstance() *AudioSourceInstance {
	return &n.AudioSourceInstance
}

// SetOctaveScale mirrors Noise::setOctaveScale.
func (n *Noise) SetOctaveScale(aOct0 float32, aOct1 float32, aOct2 float32, aOct3 float32, aOct4 float32,
	aOct5 float32, aOct6 float32, aOct7 float32, aOct8 float32, aOct9 float32) {
	n.mOctaveScale[0] = aOct0
	n.mOctaveScale[1] = aOct1
	n.mOctaveScale[2] = aOct2
	n.mOctaveScale[3] = aOct3
	n.mOctaveScale[4] = aOct4
	n.mOctaveScale[5] = aOct5
	n.mOctaveScale[6] = aOct6
	n.mOctaveScale[7] = aOct7
	n.mOctaveScale[8] = aOct8
	n.mOctaveScale[9] = aOct9
}

// SetType mirrors Noise::setType(int aType). The C++ default case falls
// through to WHITE.
func (n *Noise) SetType(aType int) {
	switch aType {
	case PINK:
		n.SetOctaveScale(1, 1, 1, 1, 1, 1, 1, 1, 1, 1)
	case BROWNISH:
		n.SetOctaveScale(1, 2, 3, 4, 5, 6, 7, 8, 9, 10)
	case BLUEISH:
		n.SetOctaveScale(10, 9, 8, 7, 6, 5, 4, 3, 2, 1)
	default: // WHITE
		n.SetOctaveScale(1, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	}
}

// NewNoise mirrors Noise::Noise().
func NewNoise() *Noise {
	n := &Noise{
		AudioSource: *NewAudioSource(),
	}
	n.mBaseSamplerate = 44100
	n.SetType(WHITE)
	n.vCreateInstance = n.createInstance
	return n
}

// createInstance mirrors AudioSourceInstance *Noise::createInstance().
func (n *Noise) createInstance() *AudioSourceInstance {
	return NewNoiseInstance(n).asInstance()
}
