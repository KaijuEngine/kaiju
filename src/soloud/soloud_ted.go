package soloud

// This file corresponds to src/audiosource/tedsid/ted.h +
// ted.cpp (SoLoud 20200207).
//
// TED_SOUND_CLOCK is defined in soloud_sid.go (both C++ files define it
// identically). PRECISION is 0 and OSCRELOADVAL is (0x3FF << PRECISION).

const (
	tedPrecision    = 0
	tedOscReloadVal = 0x3FF << tedPrecision
)

// TED mirrors class TED.
type TED struct {
	masterVolume   uint32
	Volume         int
	Snd1Status     int
	Snd2Status     int
	SndNoiseStatus int
	DAStatus       int
	Freq1          uint16
	Freq2          uint16
	NoiseCounter   int
	FlipFlop       [2]int
	dcOutput       [2]int
	oscCount       [2]int
	OscReload      [2]int
	waveForm       [2]int
	oscStep        int
	sampleRate     int
	noise          [256]uint8 // 0-8
	channelMask    [3]uint32
	vol            int
}

// tedSetFreq mirrors the inline TED::setFreq.
func (t *TED) tedSetFreq(channel uint32, freq int) {
	if freq == 0x3FE {
		t.dcOutput[channel] = 1
	} else {
		t.dcOutput[channel] = 0
	}
	t.OscReload[channel] = ((freq + 1) & 0x3FF) << tedPrecision
}

// NewTED mirrors TED::TED().
func NewTED() *TED {
	t := &TED{}
	t.sampleRate = TED_SOUND_CLOCK
	t.masterVolume = 8
	t.Volume = 8
	t.Snd1Status = 0
	t.Snd2Status = 0
	t.SndNoiseStatus = 0
	t.DAStatus = 0
	t.Freq1 = 0
	t.Freq2 = 0
	t.NoiseCounter = 0
	t.FlipFlop[0] = 0
	t.FlipFlop[1] = 0
	t.dcOutput[0] = 0
	t.dcOutput[1] = 0
	t.oscCount[0] = 0
	t.oscCount[1] = 0
	t.OscReload[0] = 0
	t.OscReload[1] = 0
	t.waveForm[0] = 0
	t.waveForm[1] = 0
	t.oscStep = 0
	// memset(noise, 0, sizeof(noise)) — zero by construction.
	t.channelMask[0] = 0
	t.channelMask[1] = 0
	t.vol = 0
	return t
}

// EnableChannel mirrors void TED::enableChannel(unsigned int channel, bool
// enable).
func (t *TED) EnableChannel(channel uint32, enable bool) {
	if enable {
		t.channelMask[channel%3] = 0xFFFFFFFF // -1
	} else {
		t.channelMask[channel%3] = 0
	}
}

// OscillatorReset mirrors void TED::oscillatorReset().
func (t *TED) OscillatorReset() {
	t.FlipFlop[0] = 0
	t.dcOutput[0] = 0
	t.FlipFlop[1] = 0
	t.dcOutput[1] = 0
	t.oscCount[0] = 0
	t.oscCount[1] = 0
	t.NoiseCounter = 0
	t.Freq1 = 0
	t.Freq2 = 0
	t.DAStatus = 0
	t.Snd1Status = 0
	t.Snd2Status = 0
}

// OscillatorInit mirrors void TED::oscillatorInit() — call only once!
func (t *TED) OscillatorInit() {
	t.OscillatorReset()
	/* initialise im with 0xa8 */
	im := int32(0xa8)
	for i := 0; i < 256; i++ {
		t.noise[i] = uint8(im & 1)
		im = (im << 1) + (1 ^ ((im >> 7) & 1) ^ ((im >> 5) & 1) ^ ((im >> 4) & 1) ^ ((im >> 1) & 1))
	}
	t.oscStep = 1 << tedPrecision

	// set player specific parameters
	t.waveForm[0] = 1
	t.waveForm[1] = 1
	t.masterVolume = 8
	t.EnableChannel(0, true)
	t.EnableChannel(1, true)
	t.EnableChannel(2, true)
}

// WriteSoundReg mirrors void TED::writeSoundReg(unsigned int reg, unsigned
// char value).
func (t *TED) WriteSoundReg(reg uint32, value uint8) {
	switch reg {
	case 0:
		t.Freq1 = uint16(uint32(t.Freq1)&0x300 | uint32(value))
		t.tedSetFreq(0, int(t.Freq1))

	case 1:
		t.Freq2 = uint16(uint32(t.Freq2)&0x300 | uint32(value))
		t.tedSetFreq(1, int(t.Freq2))

	case 2:
		t.Freq2 = uint16(uint32(t.Freq2)&0xFF | uint32(value)<<8)
		t.tedSetFreq(1, int(t.Freq2))

	case 3:
		t.DAStatus = int(value & 0x80)
		if t.DAStatus != 0 {
			t.FlipFlop[0] = 1
			t.FlipFlop[1] = 1
			t.oscCount[0] = t.OscReload[0]
			t.oscCount[1] = t.OscReload[1]
			t.NoiseCounter = 0xFF
		}
		t.Volume = int(value & 0x0F)
		if t.Volume > 8 {
			t.Volume = 8
		}
		t.Volume = (t.Volume << 8) * int(t.masterVolume) / 10
		t.Snd1Status = int(value & 0x10)
		t.Snd2Status = int(value & 0x20)
		t.SndNoiseStatus = int(value & 0x40)

	case 4:
		t.Freq1 = uint16(uint32(t.Freq1)&0xFF | uint32(value)<<8)
		t.tedSetFreq(0, int(t.Freq1))
	}
}

// tedWaveSquare mirrors the inline TED::waveSquare.
func (t *TED) tedWaveSquare(_ uint32) uint32 {
	return uint32(t.Volume)
}

// tedWaveSawTooth mirrors the inline TED::waveSawTooth.
func (t *TED) tedWaveSawTooth(channel uint32) uint32 {
	var mod uint32

	diff := int(t.oscCount[channel]) - int(t.OscReload[channel])
	if diff < 0 {
		diff = 0
	}
	mod = uint32((t.Volume * diff) / (tedOscReloadVal + 1 - int(t.OscReload[channel])))

	return mod
}

// tedWaveTriangle mirrors the inline TED::waveTriangle.
func (t *TED) tedWaveTriangle(channel uint32) uint32 {
	var mod uint32
	var msb int

	msb = (int(t.OscReload[channel]) + tedOscReloadVal) / 2
	if t.oscCount[channel] < msb {
		mod = uint32(t.oscCount[channel])
	} else {
		mod = uint32(t.oscCount[channel] - msb)
	}
	mod = uint32(int(mod) * t.Volume / msb)

	return mod
}

// tedGetWaveSample mirrors the inline TED::getWaveSample.
func (t *TED) tedGetWaveSample(channel uint32, wave uint32) uint32 {
	var sm uint32

	switch wave {
	default: // case 1: square
		return t.tedWaveSquare(channel)
	case 1: // square
		return t.tedWaveSquare(channel)
	case 2: // sawtooth
		return t.tedWaveSawTooth(channel)
	case 4: // triangle
		return t.tedWaveTriangle(channel)

	// combined waveforms á la SID
	case 3: // square + sawtooth
		sm = t.tedWaveSawTooth(channel) + t.tedWaveSquare(channel)
		return sm / 2
	case 5: // square + triangle
		sm = t.tedWaveTriangle(channel) + t.tedWaveSquare(channel)
		return sm / 2
	case 6: // sawtooth + triangle
		sm = t.tedWaveTriangle(channel) + t.tedWaveSawTooth(channel)
		return sm / 2
	case 7: // square + sawtooth + triangle
		sm = t.tedWaveTriangle(channel) + t.tedWaveSawTooth(channel) + t.tedWaveSquare(channel)
		return sm / 3
	}
}

// RenderSound mirrors void TED::renderSound(unsigned int nrsamples, short
// *buffer).
func (t *TED) RenderSound(nrsamples uint32, buffer []int16) {
	// Calculate the buffer...
	if t.DAStatus != 0 { // digi?
		sample := int16(0) // audiohwspec->silence;
		if t.Snd1Status != 0 {
			sample = int16(t.Volume)
		}
		if t.Snd2Status != 0 {
			sample += int16(t.Volume)
		}
		for ; nrsamples > 0; nrsamples-- {
			buffer[0] = int16(uint32(sample) & t.channelMask[2])
			buffer = buffer[1:]
		}
	} else {
		var result uint32
		for ; nrsamples > 0; nrsamples-- {
			// Channel 1
			if t.dcOutput[0] != 0 {
				t.FlipFlop[0] = 1
			} else {
				t.oscCount[0] += t.oscStep
				if t.oscCount[0] >= tedOscReloadVal {
					t.FlipFlop[0] ^= 1
					t.oscCount[0] = t.OscReload[0] + (t.oscCount[0] - tedOscReloadVal)
				}
			}
			// Channel 2
			if t.dcOutput[1] != 0 {
				t.FlipFlop[1] = 1
			} else {
				t.oscCount[1] += t.oscStep
				if t.oscCount[1] >= tedOscReloadVal {
					t.NoiseCounter = (t.NoiseCounter + 1) & 0xFF
					t.FlipFlop[1] ^= 1
					t.oscCount[1] = t.OscReload[1] + (t.oscCount[1] - tedOscReloadVal)
				}
			}
			if t.Snd1Status != 0 && t.FlipFlop[0] != 0 {
				result = uint32(t.tedGetWaveSample(0, uint32(t.waveForm[0]))) & t.channelMask[0]
			} else {
				result = 0
			}
			if t.Snd2Status != 0 && t.FlipFlop[1] != 0 {
				result += uint32(t.tedGetWaveSample(1, uint32(t.waveForm[1]))) & t.channelMask[1]
			} else if t.SndNoiseStatus != 0 && t.noise[t.NoiseCounter] != 0 && t.channelMask[2] != 0 {
				result += uint32(t.Volume)
			}
			buffer[0] = int16(result)
			buffer = buffer[1:]
		} // for
	}
}
