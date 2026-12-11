package soloud

// This file corresponds to include/soloud_vic.h +
// src/audiosource/vic/soloud_vic.cpp (SoLoud 20200207).
//
// VIC 6560/6561 sound chip emulator
// Copyright (c) 2015 Petri Hakkinen
//
// A very bare bones emulator for Commodore VIC-20 sound chip. Supports both
// PAL and NTSC models. Bass, alto and soprano should be quite close to
// original vic, noise probably not so.
//
// The first three channels (bass, alto and soprano) are square waveform
// generators with 7-bit frequency. The highest bit of each oscillator
// register switches the oscillator on/off. The fourth oscillator generates
// a noise waveform.
//
// VIC-20 does not have per channel volume control, only global volume,
// which you can change by setting audio source's volume.
//
// To get that authentic moldy VIC-20 sound, the audio source should be
// coupled with a biquad resonant filter with the following params: type =
// LOWPASS, sample rate = 44100, frequency = 1500, resonance = 2.0.

// Vic model values (enum inside class Vic).
const (
	VIC_PAL  = 0
	VIC_NTSC = 1
)

// Vic sound register indices (enum inside class Vic).
const (
	VIC_BASS = iota
	VIC_ALTO
	VIC_SOPRANO
	VIC_NOISE
	VIC_MAX_REGS
)

// Vic mirrors class SoLoud::Vic.
type Vic struct {
	AudioSource
	// m_model: the VIC model (VIC_PAL / VIC_NTSC).
	m_model int
	// m_clocks: base clock frequencies for oscillators, dependent on VIC model.
	m_clocks [4]float32
	// m_regs: the sound registers.
	m_regs [VIC_MAX_REGS]uint8
	// m_noise: the noise LFSR waveform table.
	m_noise [8192]uint8
}

// VicInstance mirrors class SoLoud::VicInstance.
type VicInstance struct {
	AudioSourceInstance
	m_parent   *Vic
	m_phase    [4]uint
	m_noisePos uint
}

// NewVicInstance mirrors VicInstance::VicInstance(Vic *aParent).
func NewVicInstance(aParent *Vic) *VicInstance {
	i := NewAudioSourceInstance()
	v := &VicInstance{
		AudioSourceInstance: *i,
		m_parent:            aParent,
	}
	for j := 0; j < 4; j++ {
		v.m_phase[j] = 0
	}
	v.m_noisePos = 0
	v.vGetAudio = v.getAudio
	v.vHasEnded = v.hasEnded
	return v
}

// getAudio mirrors VicInstance::getAudio.
func (v *VicInstance) getAudio(aBuffer []float32, aSamplesToRead uint, _ uint) uint {
	var phaseAdder [4]uint
	for i := 0; i < 4; i++ {
		reg := v.m_parent.getRegister(i)
		if reg >= 128 {
			denom := uint32(1)
			if reg < 255 {
				denom = 255 - uint32(reg)
			}
			freq := v.m_parent.m_clocks[i] / float32(denom)
			phaseAdder[i] = uint(freq*65536.0/44100.0 + 0.5)
		}
	}

	for i := 0; i < int(aSamplesToRead); i++ {
		s := float32(0.0)

		// square waves
		for v_ := 0; v_ < 3; v_++ {
			if phaseAdder[v_] != 0 {
				if v.m_phase[v_] < 32768 {
					s += 0.5
				} else {
					s += -0.5
				}
				v.m_phase[v_] = (v.m_phase[v_] + phaseAdder[v_]) & 65535
			}
		}

		// noise
		if phaseAdder[3] != 0 {
			s += float32(v.m_parent.m_noise[v.m_noisePos])/255.0 - 0.5

			v.m_phase[3] += phaseAdder[3]

			if v.m_phase[3] >= 32768 {
				v.m_noisePos = (v.m_noisePos + 1) & 8191
				v.m_phase[3] &= 32767
			}
		}

		aBuffer[i] = s / 4.0
	}
	return aSamplesToRead
}

// hasEnded mirrors VicInstance::hasEnded.
func (v *VicInstance) hasEnded() bool {
	return false
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (v *VicInstance) asInstance() *AudioSourceInstance {
	return &v.AudioSourceInstance
}

// NewVic mirrors Vic::Vic().
func NewVic() *Vic {
	v := &Vic{AudioSource: *NewAudioSource()}
	v.mBaseSamplerate = 44100
	v.setModel(VIC_PAL)

	for i := 0; i < VIC_MAX_REGS; i++ {
		v.m_regs[i] = 0
	}

	// Galois LFSR (source: https://en.wikipedia.org/wiki/Linear_feedback_shift_register)
	lfsr := uint16(0xACE1)
	for i := 0; i < 8192; i++ {
		lsb := uint(lfsr & 1)
		lfsr >>= 1
		// C++: lfsr ^= (unsigned)(-(signed)lsb) & 0xB400u — for lsb in {0,1}
		// the mask is 0xB400 when lsb == 1 and 0 otherwise.
		if lsb != 0 {
			lfsr ^= 0xB400
		}
		v.m_noise[i] = uint8((lfsr & 0xff) ^ (lfsr >> 8))
	}
	v.vCreateInstance = v.createInstance
	return v
}

// setModel mirrors void Vic::setModel(int model).
func (v *Vic) setModel(model int) {
	v.m_model = model

	switch model {
	case VIC_PAL:
		v.m_clocks[0] = 4329.0
		v.m_clocks[1] = 8659.0
		v.m_clocks[2] = 17320.0
		v.m_clocks[3] = 34640.0

	case VIC_NTSC:
		v.m_clocks[0] = 3995.0
		v.m_clocks[1] = 7990.0
		v.m_clocks[2] = 15980.0
		v.m_clocks[3] = 31960.0
	}
}

// SetModel is the exported form of Vic::setModel.
func (v *Vic) SetModel(model int) {
	v.setModel(model)
}

// GetModel mirrors int Vic::getModel() const.
func (v *Vic) GetModel() int {
	return v.m_model
}

// SetRegister mirrors void Vic::setRegister(int reg, unsigned char value).
func (v *Vic) SetRegister(reg int, value uint8) {
	v.m_regs[reg] = value
}

// GetRegister mirrors unsigned char Vic::getRegister(int reg).
func (v *Vic) GetRegister(reg int) uint8 {
	return v.m_regs[reg]
}

// getRegister is the internal (unexported) form used by the instance.
func (v *Vic) getRegister(reg int) uint8 {
	return v.m_regs[reg]
}

// createInstance mirrors AudioSourceInstance *Vic::createInstance().
func (v *Vic) createInstance() *AudioSourceInstance {
	return NewVicInstance(v).asInstance()
}
