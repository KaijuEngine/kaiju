package soloud

// This file corresponds to src/audiosource/tedsid/sid.h +
// sid.cpp (SoLoud 20200207).
//
// Port notes:
//   - The #if 1 branches of the original are the ported ones; the #if 0 /
//     #if 00 alternatives are dropped.
//   - write() computes `SIDVoice &v = voice[adr/7]` before the switch; for
//     adr >= 21 that is an out-of-bounds reference in C++ (never used by
//     the later cases). The Go port only binds v for adr < 21.
//   - All accumulator/shift-register arithmetic stays on uint32 to preserve
//     the C++ unsigned wraparound exactly.

import "math"

// SOUND_FREQ_PAL_C64 / TED_SOUND_CLOCK mirror the sid.h #defines.
const (
	SOUND_FREQ_PAL_C64 = 985248
	TED_SOUND_CLOCK    = 221680
)

// SID model enum.
const (
	SID6581 = iota
	SID8580
	SID8580DB
	SID6581R1
)

const digiblasterMult = 14

// SIDsound waveforms (private enum).
const (
	sidWAVE_NONE = iota
	sidWAVE_TRI
	sidWAVE_SAW
	sidWAVE_TRISAW
	sidWAVE_PULSE
	sidWAVE_TRIPULSE
	sidWAVE_SAWPULSE
	sidWAVE_TRISAWPULSE
	sidWAVE_NOISE
)

// Envelope Generator states (private enum).
const (
	sidEG_FROZEN = iota
	sidEG_ATTACK
	sidEG_DECAY
	sidEG_RELEASE
)

// Filter types (private enum).
const (
	sidFILTER_NONE = iota
	sidFILTER_LP
	sidFILTER_BP
	sidFILTER_LPBP
	sidFILTER_HP
	sidFILTER_NOTCH
	sidFILTER_HPBP
	sidFILTER_ALL
)

// sidVoice mirrors the SIDsound::SIDVoice class.
type sidVoice struct {
	wave          int       // the selected waveform
	egState       int       // state of the EG
	modulatedBy   *sidVoice // the voice that modulates this one
	modulatesThis *sidVoice // the voice that is modulated by this one

	accu     uint32 // accumulator of the waveform generator, 8.16 fixed
	accPrev  uint32 // previous accu value (for ring modulation)
	add      uint32 // added to the accumulator for each sample
	shiftReg uint32 // shift register for noise waveform

	freq uint16 // voice frequency
	pw   uint16 // pulse-width value

	envAttackAdd      uint32
	envDecaySub       uint32
	envSustainLevel   uint32
	envReleaseSub     uint32
	envCurrLevel      uint32
	envCounter        uint32
	envExpCounter     uint32
	envCounterCompare uint32

	gate     uint32 // EG gate flag
	ring     uint32 // ring modulation flag
	test     uint32 // test flag
	filter   uint32 // voice filtered flag
	muted    uint32 // voice muted flag (only for 3rd voice)
	disabled bool   // voice disabled

	// This bit is set for the modulating voice,
	// not for the modulated one (compared to the real one)
	sync uint32 // sync modulation flag
}

// sidRateCountPeriod mirrors SIDsound::RateCountPeriod[16] (factors for
// A/D/S/R timing).
var sidRateCountPeriod = [16]uint32{
	0x7F00, 0x0006, 0x003C, 0x0330, 0x20C0, 0x6755, 0x3800, 0x500E,
	0x1212, 0x0222, 0x1848, 0x59B8, 0x3840, 0x77E2, 0x7625, 0x0A93,
}

// sidEnvGenDRdivisors mirrors SIDsound::envGenDRdivisors[256] (for
// exponential approximation of D/R).
var sidEnvGenDRdivisors = [256]uint8{
	30, 30, 30, 30, 30, 30, 16, 16, 16, 16, 16, 16, 16, 16, 8, 8,
	8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 4, 4, 4, 4, 4, 4,
	4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4,
	4, 4, 4, 4, 4, 4, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
}

// sidRateCountPeriodAt mirrors the RateCountPeriod[v.envCounterCompare]
// lookup. The C++ reset() assigns envCounterCompare = RateCountPeriod[0]
// (the VALUE 0x7F00, not an index), so the first lookups before any gate
// write index far past the 16-entry table — undefined behavior in C++
// that reads adjacent memory and (in practice) never equals the 0x7fff
// LFSR. The Go port replaces that read with a deterministic "never
// matches" value (0) for out-of-range indices; in-range indices are
// exactly the C++ table.
func sidRateCountPeriodAt(idx uint32) uint32 {
	if idx < 16 {
		return sidRateCountPeriod[idx]
	}
	return 0
}

// sidBit mirrors the file-static bit(val, bitnr) helper.
func sidBit(val uint32, bitnr uint) uint32 {
	return (val >> bitnr) & 1
}

// SIDsound mirrors class SIDsound.
type SIDsound struct {
	volume                int // SID Master volume
	sidBaseFreq           uint32
	sidCyclesPerSampleInt uint32
	clockDeltaRemainder   uint32
	dcMixer               int // different for 6581 and 8580 (constant level output for digi)
	dcVoice               int
	dcWave                int
	dcDigiBlaster         int

	voice [3]sidVoice

	filterType            uint8         // filter type
	filterCutoff          uint32        // SID filter frequency
	filterResonance       uint8         // filter resonance (0..15)
	cutOffFreq            [2048]float64 // filter cutoff frequency register
	resonanceCoeffDiv1024 int           // filter resonance * 1024
	w0                    int           // filter cutoff freq

	Vhp int // highpass
	Vbp int // bandpass
	Vlp int // lowpass

	lastByteWritten   uint8 // Last value written to the SID
	model_            int
	enableDigiBlaster bool
	sampleRate        uint32
	masterVolume      uint32
}

// sidWaveTriangle mirrors SIDsound::waveTriangle.
func sidWaveTriangle(v *sidVoice) int {
	var accu uint32 = v.accu
	if v.ring != 0 {
		accu = v.accu ^ v.modulatedBy.accu
	}
	msb := accu & 0x8000000
	// triangle wave 15 bit only
	if msb != 0 {
		return int((^v.accu >> 15) & 0xFFE)
	}
	return int((v.accu >> 15) & 0xFFE)
}

// sidWaveSaw mirrors SIDsound::waveSaw.
func sidWaveSaw(v *sidVoice) int {
	return int((v.accu >> 16) & 0xFFF)
}

// sidWavePulse mirrors SIDsound::wavePulse: square wave starts high.
func sidWavePulse(v *sidVoice) int {
	if v.test != 0 || (v.accu>>16) >= uint32(v.pw) {
		return 0xFFF
	}
	return 0x000
}

// sidWaveTriSaw mirrors SIDsound::waveTriSaw.
func sidWaveTriSaw(v *sidVoice) int {
	sm := uint32(sidWaveTriangle(v)) & uint32(sidWaveSaw(v))
	return int((sm >> 1) & (sm << 1))
}

// sidWaveTriPulse mirrors SIDsound::waveTriPulse.
func sidWaveTriPulse(v *sidVoice) int {
	sm := uint32(sidWaveTriangle(v)) & uint32(sidWavePulse(v))
	return int((sm >> 1) & (sm << 1))
}

// sidWaveSawPulse mirrors SIDsound::waveSawPulse.
func sidWaveSawPulse(v *sidVoice) int {
	return sidWaveSaw(v) & sidWavePulse(v)
}

// sidWaveTriSawPulse mirrors SIDsound::waveTriSawPulse.
func sidWaveTriSawPulse(v *sidVoice) int {
	sm := uint32(sidWaveTriangle(v)) & uint32(sidWaveSaw(v)) & uint32(sidWavePulse(v))
	return int((sm >> 1) & (sm << 1))
}

// sidUpdateShiftReg mirrors SIDsound::updateShiftReg.
func sidUpdateShiftReg(v *sidVoice) {
	shiftReg := v.shiftReg
	bit22 := sidBit(shiftReg, 22)
	bit17 := sidBit(shiftReg, 17)

	// Shift 1 bit left
	shiftReg = shiftReg << 1 // & 0x7fffff;

	// Feed bit 0
	v.shiftReg = shiftReg | (bit22 ^ bit17)
}

// sidWaveNoise mirrors SIDsound::waveNoise.
func sidWaveNoise(v *sidVoice) int {
	shiftReg := v.shiftReg
	// Pick out bits to make output value, left shift by 4
	return int(
		(sidBit(shiftReg, 22) << 11) |
			(sidBit(shiftReg, 20) << 10) |
			(sidBit(shiftReg, 16) << 9) |
			(sidBit(shiftReg, 13) << 8) |
			(sidBit(shiftReg, 11) << 7) |
			(sidBit(shiftReg, 7) << 6) |
			(sidBit(shiftReg, 4) << 5) |
			(sidBit(shiftReg, 2) << 4))
}

// SetModel mirrors void SIDsound::setModel(unsigned int model).
func (s *SIDsound) SetModel(model uint32) {
	switch model {
	case SID8580DB, SID8580:
		for i := 0; i < 2048; i++ {
			x := float64(i) / 8.0
			// approximate with a 2-degree polynomial — 8580R5
			cf := -0.0156*x*x + 48.473*x - 45.074
			if cf <= 0 {
				s.cutOffFreq[i] = 0
			} else {
				s.cutOffFreq[i] = cf
			}
		}
		s.dcWave = 0x800
		s.dcMixer = 0
		s.dcVoice = 0

	case SID6581: // R4 actually
		i := 0
		for ; i < 1024; i++ {
			s.cutOffFreq[i] = (math.Tanh((float64(i)/1.5-1024.0)/1024.0*math.Pi)+math.Tanh(math.Pi))*
				(6000.0-220.0) + 220.0
		}
		for ; i < 1056; i++ {
			x := (float64(i) - 1024.0) / (1056.0 - 1003.)
			s.cutOffFreq[i] = x*(1315.0-1003.0) + 1003.0
		}
		for ; i < 2048; i++ {
			x := (float64(i) - 1056.0) / (2048.0 - 1056.0)
			s.cutOffFreq[i] = (20163.0-1315.0)*x + 1315.0
		}
		s.dcWave = 0x380
		s.dcMixer = -0xFFF * 0xFF / 18 >> 7
		s.dcVoice = 0x800 * 0xFF

	case SID6581R1: // 6581 R1
		i := 0
		for ; i < 1024; i++ {
			s.cutOffFreq[i] = (math.Tanh((float64(i)-1024.0)/1024.0*math.Pi)+math.Tanh(math.Pi))*
				(6000.0-220.0) + 220.0
		}
		for ; i < 2048; i++ {
			s.cutOffFreq[i] = (math.Tanh((float64(i)-2048.0)/1024.0*math.Pi)+math.Tanh(math.Pi))*
				(18000.0-4600.0) + 4600.0
		}
		s.dcWave = 0x380
		s.dcMixer = -0xFFF * 0xFF / 18 >> 7
		s.dcVoice = 0x800 * 0xFF
	}
	s.setFilterCutoff()
	s.model_ = int(model)
}

// calcEnvelopeTable mirrors void SIDsound::calcEnvelopeTable().
func (s *SIDsound) calcEnvelopeTable() {
	// number of SIDsound envelope clocks per sample (0x1FFFFF)
	deltaSampleCyclesFloat := (float64(s.sidBaseFreq) * 256.0) / float64(s.sampleRate)
	s.sidCyclesPerSampleInt = uint32(deltaSampleCyclesFloat + 0.5)
}

// SetReplayFreq mirrors void SIDsound::setReplayFreq().
func (s *SIDsound) SetReplayFreq() {
	s.calcEnvelopeTable()
}

// SetFrequency mirrors void SIDsound::setFrequency(unsigned int
// sid_frequency).
func (s *SIDsound) SetFrequency(sid_frequency uint32) {
	switch sid_frequency {
	case 0:
		s.sidBaseFreq = TED_SOUND_CLOCK * 4 // 312 * 114 * 50 / 2;
	default:
		s.sidBaseFreq = SOUND_FREQ_PAL_C64
	}
	s.calcEnvelopeTable()
}

// SetSampleRate mirrors void SIDsound::setSampleRate(unsigned int
// sampleRate_).
func (s *SIDsound) SetSampleRate(sampleRate_ uint32) {
	s.sampleRate = sampleRate_
	s.calcEnvelopeTable()
}

// NewSIDsound mirrors SIDsound::SIDsound(unsigned int model, unsigned int
// chnlDisableMask).
func NewSIDsound(model uint32, chnlDisableMask uint32) *SIDsound {
	s := &SIDsound{}
	s.enableDigiBlaster = false
	s.sampleRate = 0
	s.masterVolume = 0

	// Link voices together
	for i := 0; i < 3; i++ {
		s.voice[i].modulatedBy = &s.voice[(i+2)%3]   // previous voice
		s.voice[i].modulatesThis = &s.voice[(i+1)%3] // next voice
		s.voice[i].disabled = ((chnlDisableMask >> i) & 1) != 0
	}

	s.filterCutoff = 0
	s.SetModel(model)
	s.SetFrequency(0)
	s.Reset()
	return s
}

// Reset mirrors void SIDsound::reset(void).
func (s *SIDsound) Reset() {
	s.volume = int(s.masterVolume)

	s.lastByteWritten = 0

	for v := 0; v < 3; v++ {
		s.voice[v].wave = sidWAVE_NONE
		s.voice[v].egState = sidEG_FROZEN
		s.voice[v].accu = 0
		s.voice[v].add = 0
		s.voice[v].freq = 0
		s.voice[v].pw = 0
		s.voice[v].envCurrLevel = 0
		s.voice[v].envSustainLevel = 0
		s.voice[v].gate = 0
		s.voice[v].ring = 0
		s.voice[v].test = 0
		s.voice[v].filter = 0
		s.voice[v].sync = 0
		s.voice[v].muted = 0
		// Initial value of internal shift register
		s.voice[v].shiftReg = 0x7FFFFC
		s.voice[v].envExpCounter = 0
		s.voice[v].envAttackAdd = 0
		s.voice[v].envDecaySub = 0
		s.voice[v].envReleaseSub = 0
		s.voice[v].envCounterCompare = sidRateCountPeriod[0]
		s.voice[v].envCounter = 0x7fff
	}

	s.filterType = sidFILTER_NONE
	s.filterCutoff = 0
	s.filterResonance = 0

	s.Vhp = 0
	s.Vbp = 0
	s.Vlp = 0
	s.setFilterCutoff()
	s.setResonance()

	s.dcDigiBlaster = 0
	s.clockDeltaRemainder = 0
}

// sidGetWaveSample mirrors SIDsound::getWaveSample.
func sidGetWaveSample(v *sidVoice) int {
	switch v.wave {
	case sidWAVE_TRI:
		return sidWaveTriangle(v)
	case sidWAVE_SAW:
		return sidWaveSaw(v)
	case sidWAVE_PULSE:
		return sidWavePulse(v)
	case sidWAVE_TRISAW:
		return sidWaveTriSaw(v)
	case sidWAVE_TRIPULSE:
		return sidWaveTriPulse(v)
	case sidWAVE_SAWPULSE:
		return sidWaveSawPulse(v)
	case sidWAVE_TRISAWPULSE:
		return sidWaveTriSawPulse(v)
	case sidWAVE_NOISE:
		return sidWaveNoise(v)
	default:
		return 0x800
	}
}

// Read mirrors unsigned char SIDsound::read(unsigned int adr).
func (s *SIDsound) Read(adr uint32) uint8 {
	switch adr {
	case 0x19, 0x1A:
		// POTX/POTY paddle AD converters (unemulated)
		s.lastByteWritten = 0
		return 0xFF

	// Voice 3 (only) oscillator readout
	case 0x1B:
		s.lastByteWritten = 0
		return uint8(sidGetWaveSample(&s.voice[2]) >> 0) // 4?

	// Voice 3 EG readout
	case 0x1C:
		return uint8(s.voice[2].envCurrLevel)

	case 0x1E: // Digiblaster DAC readout
		if s.enableDigiBlaster && s.model_ == SID8580 {
			return uint8(s.dcDigiBlaster >> digiblasterMult)
		}
		return s.lastByteWritten

	default:
		// Write-only registers return the last value written
		return s.lastByteWritten
	}
}

// Write mirrors void SIDsound::write(unsigned int adr, unsigned char value).
func (s *SIDsound) Write(adr uint32, value uint8) {
	s.lastByteWritten = value

	// C++ binds `SIDVoice &v = voice[adr/7]` unconditionally; for adr >= 21
	// that reference is out of bounds (and unused), so bind only when used.
	var v *sidVoice
	if adr < 21 {
		v = &s.voice[adr/7]
	}
	switch adr {
	case 0, 7, 14:
		v.freq = uint16((uint32(v.freq) & 0xff00) | uint32(value))
		v.add = uint32(float64(v.freq)*float64(s.sidBaseFreq)*16.0/float64(s.sampleRate) + 0.5)

	case 1, 8, 15:
		v.freq = uint16((uint32(v.freq) & 0xff) | uint32(value)<<8)
		v.add = uint32(float64(v.freq)*float64(s.sidBaseFreq)*16.0/float64(s.sampleRate) + 0.5)

	case 2, 9, 16:
		v.pw = uint16((uint32(v.pw) & 0x0f00) | uint32(value))

	case 3, 10, 17:
		v.pw = uint16((uint32(v.pw) & 0xff) | (uint32(value)&0xf)<<8)

	case 4, 11, 18:
		if uint32(value&1) != v.gate {
			if value&1 != 0 {
				// gate on
				v.egState = sidEG_ATTACK
				v.envCounterCompare = v.envAttackAdd
			} else {
				// gate off
				v.egState = sidEG_RELEASE
				v.envCounterCompare = v.envReleaseSub
			}
			v.gate = uint32(value & 1)
		}
		v.modulatedBy.sync = uint32(value) & 2
		v.ring = uint32(value) & 4
		if value&8 != 0 && v.test == 0 {
			v.accu = 0 //(model_ >= SID8580) ? 0 : 0;
			bit19 := (v.shiftReg >> 19) & 1
			v.shiftReg = (v.shiftReg & 0x7ffffd) | ((bit19 ^ 1) << 1)
			v.test = 0xFFF
		} else if v.test != 0 && value&8 == 0 {
			bit0 := ((v.shiftReg >> 22) ^ (v.shiftReg >> 17)) & 0x1
			v.shiftReg <<= 1
			v.shiftReg &= 0x7fffff
			v.shiftReg |= bit0
			v.test = 0x000
		}
		v.wave = int((value >> 4) & 0x0F)
		if v.wave > 8 {
			v.shiftReg &= 0x7fffff ^ (1 << 22) ^ (1 << 20) ^ (1 << 16) ^ (1 << 13) ^ (1 << 11) ^ (1 << 7) ^ (1 << 4) ^ (1 << 2)
		}

	case 5, 12, 19:
		v.envAttackAdd = uint32(value >> 4)
		v.envDecaySub = uint32(value & 0x0F)
		if v.egState == sidEG_ATTACK {
			v.envCounterCompare = v.envAttackAdd
		} else if v.egState == sidEG_DECAY {
			v.envCounterCompare = v.envDecaySub
		}

	case 6, 13, 20:
		v.envSustainLevel = uint32(value>>4) * 0x11
		v.envReleaseSub = uint32(value & 0x0F)
		if v.egState == sidEG_RELEASE {
			v.envCounterCompare = v.envReleaseSub
		}

	case 21:
		if uint32(value&7) != (s.filterCutoff & 7) {
			s.filterCutoff = uint32(value&7) | (s.filterCutoff & 0x7F8)
			s.setFilterCutoff()
		}

	case 22:
		s.filterCutoff = uint32(value)<<3 | (s.filterCutoff & 7)
		s.setFilterCutoff()

	case 23:
		if value&1 != 0 {
			s.voice[0].filter = 1
		} else {
			s.voice[0].filter = 0
		}
		if value&2 != 0 {
			s.voice[1].filter = 2
		} else {
			s.voice[1].filter = 0
		}
		if value&4 != 0 {
			s.voice[2].filter = 4
		} else {
			s.voice[2].filter = 0
		}
		s.filterResonance = value >> 4
		s.setResonance()

	case 24:
		s.volume = int(value & 0x0F)
		if value&0x80 != 0 {
			s.voice[2].muted = uint32(value & 0x80)
		} else {
			s.voice[2].muted = 0
		}
		s.filterType = (value >> 4) & 7

	case 30: // Digiblaster DAC
		if s.enableDigiBlaster && s.model_ == SID8580 {
			s.dcDigiBlaster = int(int32(value^0x00) << digiblasterMult)
		}

	case 31: // Digiblaster ADC
	}
}

// setFilterCutoff mirrors SIDsound::setFilterCutoff.
func (s *SIDsound) setFilterCutoff() {
	const freqDomainDivCoeff = 2 * math.Pi * 1.048576
	s.w0 = int(s.cutOffFreq[s.filterCutoff] * freqDomainDivCoeff)
	// Limit cutoff to Nyquist frq to keep the sample based filter stable
	nyquistFrq := float64(s.sampleRate) / 2
	maxCutOff := 16000.0
	if nyquistFrq < 16000.0 {
		maxCutOff = nyquistFrq
	}
	w0MaxDt := int(maxCutOff * freqDomainDivCoeff) // 16000
	if s.w0 > w0MaxDt {
		s.w0 = w0MaxDt
	}
}

// setResonance mirrors SIDsound::setResonance.
func (s *SIDsound) setResonance() {
	s.resonanceCoeffDiv1024 = int(1024.0/(0.707+1.9*float64(s.filterResonance)/15.0) + 0.5) // 2.3
}

// clock mirrors SIDsound::clock().
func (s *SIDsound) clock() uint32 {
	count := s.sidCyclesPerSampleInt >> 8
	tmp := s.sidCyclesPerSampleInt & 0xFF
	newCount := s.clockDeltaRemainder + tmp

	if newCount >= 0x100 {
		s.clockDeltaRemainder = newCount & 0xFF
		count++
	} else {
		s.clockDeltaRemainder = newCount
	}
	return count
}

// sidFilterOutput mirrors SIDsound::filterOutput — a simplified version of
// http://bel.fi/~alankila/c64-sw/index-cpp.html
func (s *SIDsound) sidFilterOutput(cycles uint32, Vi int) int {
	w0deltaTime := s.w0 >> 6
	Vi >>= 7
	count := cycles

	for {
		dVlp := (w0deltaTime * s.Vbp) >> 14
		s.Vlp -= dVlp
		dVbp := (w0deltaTime * s.Vhp) >> 14
		s.Vbp -= dVbp
		s.Vhp = (s.Vbp*s.resonanceCoeffDiv1024)>>10 - s.Vlp - Vi
		count--
		if count == 0 {
			break
		}
	}

	var Vf int

	switch s.filterType {
	case sidFILTER_LP:
		Vf = s.Vlp
	case sidFILTER_BP:
		Vf = s.Vbp
	case sidFILTER_LPBP:
		Vf = s.Vlp + s.Vbp
	case sidFILTER_HP:
		Vf = s.Vhp
	case sidFILTER_NOTCH:
		Vf = s.Vlp + s.Vhp
	case sidFILTER_HPBP:
		Vf = s.Vbp + s.Vhp
	case sidFILTER_ALL:
		Vf = s.Vlp + s.Vbp + s.Vhp
	default: // sidFILTER_NONE
		Vf = 0
	}
	return Vf << 7
}

// sidDoEnvelopeGenerator mirrors SIDsound::doEnvelopeGenerator — envelope
// based on: http://blog.kevtris.org/?p=13
func (s *SIDsound) sidDoEnvelopeGenerator(cycles uint32, v *sidVoice) int {
	count := cycles

	for {
		LFSR := v.envCounter
		if LFSR != sidRateCountPeriodAt(v.envCounterCompare) {
			feedback := ((LFSR >> 14) ^ (LFSR >> 13)) & 1
			LFSR = ((LFSR << 1) | feedback) & 0x7FFF
			v.envCounter = LFSR
		} else {
			// LFSR = 0x7fff reset LFSR
			v.envCounter = 0x7fff

			// C++: if (v.egState == EG_ATTACK || ++v.envExpCounter ==
			// envGenDRdivisors[v.envCurrLevel]) — the increment is
			// short-circuited away when in attack.
			matched := false
			if v.egState == sidEG_ATTACK {
				matched = true
			} else {
				v.envExpCounter++
				if v.envExpCounter == uint32(sidEnvGenDRdivisors[v.envCurrLevel&0xFF]) {
					matched = true
				}
			}

			if matched {
				v.envExpCounter = 0

				switch v.egState {
				case sidEG_ATTACK:
					// According to Bob Yannes, Attack is linear...
					v.envCurrLevel++
					if (v.envCurrLevel & 0xFF) == 0xFF {
						v.egState = sidEG_DECAY
						v.envCounterCompare = v.envDecaySub
					}

				case sidEG_DECAY:
					if v.envCurrLevel != v.envSustainLevel {
						v.envCurrLevel--
						v.envCurrLevel &= 0xFF
						if v.envCurrLevel == 0 {
							v.egState = sidEG_FROZEN
						}
					}

				case sidEG_RELEASE:
					v.envCurrLevel = (v.envCurrLevel - 1) & 0xFF
					if v.envCurrLevel == 0 {
						v.egState = sidEG_FROZEN
					}

				case sidEG_FROZEN:
					v.envCurrLevel = 0
				}
			}
		}
		count--
		if count == 0 {
			break
		}
	}

	return int(v.envCurrLevel & 0xFF) // envelope is 8 bits
}

// CalcSamples mirrors void SIDsound::calcSamples(short *buf, long accu).
func (s *SIDsound) CalcSamples(buf []int16, accu int) {
	for ; accu > 0; accu-- {
		// Outputs for normal and filtered sounds
		sumFilteredOutput := 0
		sumOutput := 0
		var sample int

		cyclesToDo := s.clock()
		// Loop for the three voices
		j := 2
		for {
			v := &s.voice[j]
			envelope := s.sidDoEnvelopeGenerator(cyclesToDo, v)
			// Waveform generator
			if v.test == 0 {
				accPrev := v.accu
				// Update accumulator
				v.accu += v.add
				// FIXME Apply ring modulation.
				if v.sync != 0 && (accPrev&0x8000000) == 0 && (v.accu&0x8000000) != 0 {
					v.modulatesThis.accu = 0
				}
				if v.freq != 0 {
					accNext := accPrev
					freq := uint32(v.freq) << 4
					for {
						accNext += freq
						// noise shift register is updating even when waveform is not selected
						if (accPrev&0x0800000) == 0 && (accNext&0x0800000) != 0 {
							sidUpdateShiftReg(v)
						}
						accPrev = accNext
						if accNext >= v.accu {
							break
						}
					}
				}
				// real accu is 24 bit but we use FP integer arithmetic
				v.accu &= 0xFFFFFFF
			}
			output := 0x0800
			if !v.disabled {
				output = sidGetWaveSample(v)
			}

			if v.filter != 0 {
				sumFilteredOutput += (output-s.dcWave)*envelope + s.dcVoice
			} else {
				if v.muted != 0 {
					sumOutput += (0x0800-s.dcWave)*envelope + s.dcVoice
				} else {
					sumOutput += (output-s.dcWave)*envelope + s.dcVoice
				}
			}

			j--
			if j < 0 {
				break
			}
		}

		accu2 := (sumOutput + s.sidFilterOutput(cyclesToDo, sumFilteredOutput) + s.dcMixer + s.dcDigiBlaster) * s.volume

		sample = accu2 >> 12

		buf[0] = int16(sample)
		buf = buf[1:]
	}
}

// EnableDisableChannel mirrors void SIDsound::enableDisableChannel(unsigned
// int ch, bool enabled).
func (s *SIDsound) EnableDisableChannel(ch uint32, enabled bool) {
	s.voice[ch].disabled = !enabled
}
