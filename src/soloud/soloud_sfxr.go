package soloud

// This file corresponds to include/soloud_sfxr.h +
// src/audiosource/sfxr/soloud_sfxr.cpp (SoLoud 20200207).
//
// The frnd/rnd macros become the sfxrFrnd/sfxrRnd helpers (both expand to
// mRand calls; the C++ #defines them twice with identical bodies).

import (
	"encoding/binary"
	"math"
)

// SfxrParams mirrors struct SfxrParams (field names kept verbatim).
type SfxrParams struct {
	wave_type int

	p_base_freq  float32
	p_freq_limit float32
	p_freq_ramp  float32
	p_freq_dramp float32
	p_duty       float32
	p_duty_ramp  float32

	p_vib_strength float32
	p_vib_speed    float32
	p_vib_delay    float32

	p_env_attack  float32
	p_env_sustain float32
	p_env_decay   float32
	p_env_punch   float32

	filter_on       bool
	p_lpf_resonance float32
	p_lpf_freq      float32
	p_lpf_ramp      float32
	p_hpf_freq      float32
	p_hpf_ramp      float32

	p_pha_offset float32
	p_pha_ramp   float32

	p_repeat_speed float32

	p_arp_speed float32
	p_arp_mod   float32

	master_vol float32

	sound_vol float32
}

// SFXR_PRESETS mirrors enum Sfxr::SFXR_PRESETS.
const (
	SFXR_COIN = iota
	SFXR_LASER
	SFXR_EXPLOSION
	SFXR_POWERUP
	SFXR_HURT
	SFXR_JUMP
	SFXR_BLIP
)

// sfxrFrnd mirrors #define frnd(x) ((float)(mRand.rand()%10001)/10000*(x)).
// sfxrAbs mirrors the abs() calls of the C++ file.
func sfxrAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sfxrFrnd(p *Prg, x float32) float32 {
	return float32(p.Rand()%10001) / 10000 * x
}

// sfxrRnd mirrors #define rnd(n) (mRand.rand()%((n)+1)).
func sfxrRnd(p *Prg, n int) uint32 {
	return p.Rand() % (uint32(n) + 1)
}

// SfxrInstance mirrors class SoLoud::SfxrInstance.
type SfxrInstance struct {
	AudioSourceInstance
	mParent *Sfxr

	mRand   Prg
	mParams SfxrParams

	playing_sample bool
	phase          int
	fperiod        float64
	fmaxperiod     float64
	fslide         float64
	fdslide        float64
	period         int
	square_duty    float32
	square_slide   float32
	env_stage      int
	env_time       int
	env_length     [3]int
	env_vol        float32
	fphase         float32
	fdphase        float32
	iphase         int
	phaser_buffer  [1024]float32
	ipp            int
	noise_buffer   [32]float32
	fltp           float32
	fltdp          float32
	fltw           float32
	fltw_d         float32
	fltdmp         float32
	fltphp         float32
	flthp          float32
	flthp_d        float32
	vib_phase      float32
	vib_speed      float32
	vib_amp        float32
	rep_time       int
	rep_limit      int
	arp_time       int
	arp_limit      int
	arp_mod        float64
}

// NewSfxrInstance mirrors SfxrInstance::SfxrInstance(Sfxr *aParent).
func NewSfxrInstance(aParent *Sfxr) *SfxrInstance {
	i := NewAudioSourceInstance()
	s := &SfxrInstance{
		AudioSourceInstance: *i,
		mParent:             aParent,
	}
	s.mParams = aParent.mParams
	s.mRand.Srand(0x792352)
	s.resetSample(false)
	s.playing_sample = true
	s.vGetAudio = s.getAudio
	s.vHasEnded = s.hasEnded
	return s
}

// getAudio mirrors SfxrInstance::getAudio.
func (s *SfxrInstance) getAudio(aBuffer []float32, aSamplesToRead uint, _ uint) uint {
	i := uint(0)
	for i = 0; i < aSamplesToRead; i++ {
		s.rep_time++
		if s.rep_limit != 0 && s.rep_time >= s.rep_limit {
			s.rep_time = 0
			s.resetSample(true)
		}

		// frequency envelopes/arpeggios
		s.arp_time++
		if s.arp_limit != 0 && s.arp_time >= s.arp_limit {
			s.arp_limit = 0
			s.fperiod *= s.arp_mod
		}
		s.fslide += s.fdslide
		s.fperiod *= s.fslide
		if s.fperiod > s.fmaxperiod {
			s.fperiod = s.fmaxperiod
			if s.mParams.p_freq_limit > 0.0 {
				if s.mFlags&LOOPING != 0 {
					s.resetSample(false)
				} else {
					s.playing_sample = false
					return i
				}
			}
		}
		rfperiod := float32(s.fperiod)
		if s.vib_amp > 0.0 {
			s.vib_phase += s.vib_speed
			rfperiod = float32(s.fperiod * (1.0 + float64(math.Sin(float64(s.vib_phase)))*float64(s.vib_amp)))
		}
		s.period = int(rfperiod)
		if s.period < 8 {
			s.period = 8
		}
		s.square_duty += s.square_slide
		if s.square_duty < 0.0 {
			s.square_duty = 0.0
		}
		if s.square_duty > 0.5 {
			s.square_duty = 0.5
		}
		// volume envelope
		s.env_time++
		if s.env_time > s.env_length[s.env_stage] {
			s.env_time = 0
			s.env_stage++
			if s.env_stage == 3 {
				if s.mFlags&LOOPING != 0 {
					s.resetSample(false)
				} else {
					s.playing_sample = false
					return i
				}
			}
		}
		if s.env_stage == 0 {
			if s.env_length[0] != 0 {
				s.env_vol = float32(s.env_time) / float32(s.env_length[0])
			} else {
				s.env_vol = 0
			}
		}
		if s.env_stage == 1 {
			if s.env_length[1] != 0 {
				s.env_vol = 1.0 + float32(math.Pow(float64(1.0-float32(s.env_time)/float32(s.env_length[1])), 1.0))*2.0*s.mParams.p_env_punch
			} else {
				s.env_vol = 0
			}
		}
		if s.env_stage == 2 {
			if s.env_length[2] != 0 {
				s.env_vol = 1.0 - float32(s.env_time)/float32(s.env_length[2])
			} else {
				s.env_vol = 0
			}
		}

		// phaser step
		s.fphase += s.fdphase
		s.iphase = sfxrAbs(int(s.fphase))
		if s.iphase > 1023 {
			s.iphase = 1023
		}

		if s.flthp_d != 0.0 {
			s.flthp *= s.flthp_d
			if s.flthp < 0.00001 {
				s.flthp = 0.00001
			}
			if s.flthp > 0.1 {
				s.flthp = 0.1
			}
		}

		ssample := float32(0.0)
		for si := 0; si < 8; si++ { // 8x supersampling
			sample := float32(0.0)
			s.phase++
			if s.phase >= s.period {
				s.phase %= s.period
				if s.mParams.wave_type == 3 {
					for k := 0; k < 32; k++ {
						s.noise_buffer[k] = sfxrFrnd(&s.mRand, 2.0) - 1.0
					}
				}
			}
			// base waveform
			fp := float32(s.phase) / float32(s.period)
			switch s.mParams.wave_type {
			case 0: // square
				if fp < s.square_duty {
					sample = 0.5
				} else {
					sample = -0.5
				}
			case 1: // sawtooth
				sample = 1.0 - fp*2
			case 2: // sine
				sample = float32(math.Sin(float64(fp) * 2 * math.Pi))
			case 3: // noise
				sample = s.noise_buffer[s.phase*32/s.period]
			}
			// lp filter
			pp := s.fltp
			s.fltw *= s.fltw_d
			if s.fltw < 0.0 {
				s.fltw = 0.0
			}
			if s.fltw > 0.1 {
				s.fltw = 0.1
			}
			if s.mParams.p_lpf_freq != 1.0 {
				s.fltdp += (sample - s.fltp) * s.fltw
				s.fltdp -= s.fltdp * s.fltdmp
			} else {
				s.fltp = sample
				s.fltdp = 0.0
			}
			s.fltp += s.fltdp
			// hp filter
			s.fltphp += s.fltp - pp
			s.fltphp -= s.fltphp * s.flthp
			sample = s.fltphp
			// phaser
			s.phaser_buffer[s.ipp&1023] = sample
			sample += s.phaser_buffer[(s.ipp-s.iphase+1024)&1023]
			s.ipp = (s.ipp + 1) & 1023
			// final accumulation and envelope application
			ssample += sample * s.env_vol
		}
		ssample = ssample / 8 * s.mParams.master_vol

		ssample *= 2.0 * s.mParams.sound_vol

		if aBuffer != nil {
			if ssample > 1.0 {
				ssample = 1.0
			}
			if ssample < -1.0 {
				ssample = -1.0
			}
			aBuffer[i] = ssample
		}
	}
	return aSamplesToRead
}

// hasEnded mirrors SfxrInstance::hasEnded.
func (s *SfxrInstance) hasEnded() bool {
	return !s.playing_sample
}

// resetSample mirrors SfxrInstance::resetSample(bool aRestart).
func (s *SfxrInstance) resetSample(aRestart bool) {
	if !aRestart {
		s.phase = 0
	}
	s.fperiod = 100.0 / (float64(s.mParams.p_base_freq)*float64(s.mParams.p_base_freq) + 0.001)
	s.period = int(s.fperiod)
	s.fmaxperiod = 100.0 / (float64(s.mParams.p_freq_limit)*float64(s.mParams.p_freq_limit) + 0.001)
	s.fslide = 1.0 - math.Pow(float64(s.mParams.p_freq_ramp), 3.0)*0.01
	s.fdslide = -math.Pow(float64(s.mParams.p_freq_dramp), 3.0) * 0.000001
	s.square_duty = 0.5 - s.mParams.p_duty*0.5
	s.square_slide = -s.mParams.p_duty_ramp * 0.00005
	if s.mParams.p_arp_mod >= 0.0 {
		s.arp_mod = 1.0 - math.Pow(float64(s.mParams.p_arp_mod), 2.0)*0.9
	} else {
		s.arp_mod = 1.0 + math.Pow(float64(s.mParams.p_arp_mod), 2.0)*10.0
	}
	s.arp_time = 0
	s.arp_limit = int(math.Pow(float64(1.0-s.mParams.p_arp_speed), 2.0)*20000 + 32)
	if s.mParams.p_arp_speed == 1.0 {
		s.arp_limit = 0
	}
	if !aRestart {
		// reset filter
		s.fltp = 0.0
		s.fltdp = 0.0
		s.fltw = float32(math.Pow(float64(s.mParams.p_lpf_freq), 3.0)) * 0.1
		s.fltw_d = 1.0 + s.mParams.p_lpf_ramp*0.0001
		s.fltdmp = 5.0 / (1.0 + float32(math.Pow(float64(s.mParams.p_lpf_resonance), 2.0))*20.0) * (0.01 + s.fltw)
		if s.fltdmp > 0.8 {
			s.fltdmp = 0.8
		}
		s.fltphp = 0.0
		s.flthp = float32(math.Pow(float64(s.mParams.p_hpf_freq), 2.0)) * 0.1
		s.flthp_d = float32(1.0 + float64(s.mParams.p_hpf_ramp*0.0003))
		// reset vibrato
		s.vib_phase = 0.0
		s.vib_speed = float32(math.Pow(float64(s.mParams.p_vib_speed), 2.0)) * 0.01
		s.vib_amp = s.mParams.p_vib_strength * 0.5
		// reset envelope
		s.env_vol = 0.0
		s.env_stage = 0
		s.env_time = 0
		s.env_length[0] = int(s.mParams.p_env_attack * s.mParams.p_env_attack * 100000.0)
		s.env_length[1] = int(s.mParams.p_env_sustain * s.mParams.p_env_sustain * 100000.0)
		s.env_length[2] = int(s.mParams.p_env_decay * s.mParams.p_env_decay * 100000.0)

		s.fphase = float32(math.Pow(float64(s.mParams.p_pha_offset), 2.0)) * 1020.0
		if s.mParams.p_pha_offset < 0.0 {
			s.fphase = -s.fphase
		}
		s.fdphase = float32(math.Pow(float64(s.mParams.p_pha_ramp), 2.0)) * 1.0
		if s.mParams.p_pha_ramp < 0.0 {
			s.fdphase = -s.fdphase
		}
		s.iphase = sfxrAbs(int(s.fphase))
		s.ipp = 0
		for i := 0; i < 1024; i++ {
			s.phaser_buffer[i] = 0.0
		}

		for i := 0; i < 32; i++ {
			s.noise_buffer[i] = sfxrFrnd(&s.mRand, 2.0) - 1.0
		}

		s.rep_time = 0
		s.rep_limit = int(math.Pow(float64(1.0-s.mParams.p_repeat_speed), 2.0)*20000 + 32)
		if s.mParams.p_repeat_speed == 0.0 {
			s.rep_limit = 0
		}
	}
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (s *SfxrInstance) asInstance() *AudioSourceInstance {
	return &s.AudioSourceInstance
}

// Sfxr mirrors class SoLoud::Sfxr.
type Sfxr struct {
	AudioSource
	mParams SfxrParams
	mRand   Prg
}

// NewSfxr mirrors Sfxr::Sfxr().
func NewSfxr() *Sfxr {
	s := &Sfxr{AudioSource: *NewAudioSource()}
	s.resetParams()
	s.mBaseSamplerate = 44100
	s.vCreateInstance = s.createInstance
	return s
}

// LoadPreset mirrors result Sfxr::loadPreset(int aPresetNo, int aRandSeed).
func (s *Sfxr) LoadPreset(aPresetNo int, aRandSeed int) Result {
	if aPresetNo < 0 || aPresetNo > 6 {
		return INVALID_PARAMETER
	}

	s.resetParams()
	s.mRand.Srand(aRandSeed)
	switch aPresetNo {
	case 0: // pickup/coin
		s.mParams.p_base_freq = 0.4 + sfxrFrnd(&s.mRand, 0.5)
		s.mParams.p_env_attack = 0.0
		s.mParams.p_env_sustain = sfxrFrnd(&s.mRand, 0.1)
		s.mParams.p_env_decay = 0.1 + sfxrFrnd(&s.mRand, 0.4)
		s.mParams.p_env_punch = 0.3 + sfxrFrnd(&s.mRand, 0.3)
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_arp_speed = 0.5 + sfxrFrnd(&s.mRand, 0.2)
			s.mParams.p_arp_mod = 0.2 + sfxrFrnd(&s.mRand, 0.4)
		}
	case 1: // laser/shoot
		s.mParams.wave_type = int(sfxrRnd(&s.mRand, 2))
		if s.mParams.wave_type == 2 && sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.wave_type = int(sfxrRnd(&s.mRand, 1))
		}
		s.mParams.p_base_freq = 0.5 + sfxrFrnd(&s.mRand, 0.5)
		s.mParams.p_freq_limit = s.mParams.p_base_freq - 0.2 - sfxrFrnd(&s.mRand, 0.6)
		if s.mParams.p_freq_limit < 0.2 {
			s.mParams.p_freq_limit = 0.2
		}
		s.mParams.p_freq_ramp = -0.15 - sfxrFrnd(&s.mRand, 0.2)
		if sfxrRnd(&s.mRand, 2) == 0 {
			s.mParams.p_base_freq = 0.3 + sfxrFrnd(&s.mRand, 0.6)
			s.mParams.p_freq_limit = sfxrFrnd(&s.mRand, 0.1)
			s.mParams.p_freq_ramp = -0.35 - sfxrFrnd(&s.mRand, 0.3)
		}
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_duty = sfxrFrnd(&s.mRand, 0.5)
			s.mParams.p_duty_ramp = sfxrFrnd(&s.mRand, 0.2)
		} else {
			s.mParams.p_duty = 0.4 + sfxrFrnd(&s.mRand, 0.5)
			s.mParams.p_duty_ramp = -sfxrFrnd(&s.mRand, 0.7)
		}
		s.mParams.p_env_attack = 0.0
		s.mParams.p_env_sustain = 0.1 + sfxrFrnd(&s.mRand, 0.2)
		s.mParams.p_env_decay = sfxrFrnd(&s.mRand, 0.4)
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_env_punch = sfxrFrnd(&s.mRand, 0.3)
		}
		if sfxrRnd(&s.mRand, 2) == 0 {
			s.mParams.p_pha_offset = sfxrFrnd(&s.mRand, 0.2)
			s.mParams.p_pha_ramp = -sfxrFrnd(&s.mRand, 0.2)
		}
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_hpf_freq = sfxrFrnd(&s.mRand, 0.3)
		}
	case 2: // explosion
		s.mParams.wave_type = 3
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_base_freq = 0.1 + sfxrFrnd(&s.mRand, 0.4)
			s.mParams.p_freq_ramp = -0.1 + sfxrFrnd(&s.mRand, 0.4)
		} else {
			s.mParams.p_base_freq = 0.2 + sfxrFrnd(&s.mRand, 0.7)
			s.mParams.p_freq_ramp = -0.2 - sfxrFrnd(&s.mRand, 0.2)
		}
		s.mParams.p_base_freq *= s.mParams.p_base_freq
		if sfxrRnd(&s.mRand, 4) == 0 {
			s.mParams.p_freq_ramp = 0.0
		}
		if sfxrRnd(&s.mRand, 2) == 0 {
			s.mParams.p_repeat_speed = 0.3 + sfxrFrnd(&s.mRand, 0.5)
		}
		s.mParams.p_env_attack = 0.0
		s.mParams.p_env_sustain = 0.1 + sfxrFrnd(&s.mRand, 0.3)
		s.mParams.p_env_decay = sfxrFrnd(&s.mRand, 0.5)
		if sfxrRnd(&s.mRand, 1) == 0 {
			s.mParams.p_pha_offset = -0.3 + sfxrFrnd(&s.mRand, 0.9)
			s.mParams.p_pha_ramp = -sfxrFrnd(&s.mRand, 0.3)
		}
		s.mParams.p_env_punch = 0.2 + sfxrFrnd(&s.mRand, 0.6)
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_vib_strength = sfxrFrnd(&s.mRand, 0.7)
			s.mParams.p_vib_speed = sfxrFrnd(&s.mRand, 0.6)
		}
		if sfxrRnd(&s.mRand, 2) == 0 {
			s.mParams.p_arp_speed = 0.6 + sfxrFrnd(&s.mRand, 0.3)
			s.mParams.p_arp_mod = 0.8 - sfxrFrnd(&s.mRand, 1.6)
		}
	case 3: // powerup
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.wave_type = 1
		} else {
			s.mParams.p_duty = sfxrFrnd(&s.mRand, 0.6)
		}
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_base_freq = 0.2 + sfxrFrnd(&s.mRand, 0.3)
			s.mParams.p_freq_ramp = 0.1 + sfxrFrnd(&s.mRand, 0.4)
			s.mParams.p_repeat_speed = 0.4 + sfxrFrnd(&s.mRand, 0.4)
		} else {
			s.mParams.p_base_freq = 0.2 + sfxrFrnd(&s.mRand, 0.3)
			s.mParams.p_freq_ramp = 0.05 + sfxrFrnd(&s.mRand, 0.2)
			if sfxrRnd(&s.mRand, 1) != 0 {
				s.mParams.p_vib_strength = sfxrFrnd(&s.mRand, 0.7)
				s.mParams.p_vib_speed = sfxrFrnd(&s.mRand, 0.6)
			}
		}
		s.mParams.p_env_attack = 0.0
		s.mParams.p_env_sustain = sfxrFrnd(&s.mRand, 0.4)
		s.mParams.p_env_decay = 0.1 + sfxrFrnd(&s.mRand, 0.4)
	case 4: // hit/hurt
		s.mParams.wave_type = int(sfxrRnd(&s.mRand, 2))
		if s.mParams.wave_type == 2 {
			s.mParams.wave_type = 3
		}
		if s.mParams.wave_type == 0 {
			s.mParams.p_duty = sfxrFrnd(&s.mRand, 0.6)
		}
		s.mParams.p_base_freq = 0.2 + sfxrFrnd(&s.mRand, 0.6)
		s.mParams.p_freq_ramp = -0.3 - sfxrFrnd(&s.mRand, 0.4)
		s.mParams.p_env_attack = 0.0
		s.mParams.p_env_sustain = sfxrFrnd(&s.mRand, 0.1)
		s.mParams.p_env_decay = 0.1 + sfxrFrnd(&s.mRand, 0.2)
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_hpf_freq = sfxrFrnd(&s.mRand, 0.3)
		}
	case 5: // jump
		s.mParams.wave_type = 0
		s.mParams.p_duty = sfxrFrnd(&s.mRand, 0.6)
		s.mParams.p_base_freq = 0.3 + sfxrFrnd(&s.mRand, 0.3)
		s.mParams.p_freq_ramp = 0.1 + sfxrFrnd(&s.mRand, 0.2)
		s.mParams.p_env_attack = 0.0
		s.mParams.p_env_sustain = 0.1 + sfxrFrnd(&s.mRand, 0.3)
		s.mParams.p_env_decay = 0.1 + sfxrFrnd(&s.mRand, 0.2)
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_hpf_freq = sfxrFrnd(&s.mRand, 0.3)
		}
		if sfxrRnd(&s.mRand, 1) != 0 {
			s.mParams.p_lpf_freq = 1.0 - sfxrFrnd(&s.mRand, 0.6)
		}
	case 6: // blip/select
		s.mParams.wave_type = int(sfxrRnd(&s.mRand, 1))
		if s.mParams.wave_type == 0 {
			s.mParams.p_duty = sfxrFrnd(&s.mRand, 0.6)
		}
		s.mParams.p_base_freq = 0.2 + sfxrFrnd(&s.mRand, 0.4)
		s.mParams.p_env_attack = 0.0
		s.mParams.p_env_sustain = 0.1 + sfxrFrnd(&s.mRand, 0.1)
		s.mParams.p_env_decay = sfxrFrnd(&s.mRand, 0.2)
		s.mParams.p_hpf_freq = 0.1
	}
	return 0
}

// resetParams mirrors void Sfxr::resetParams().
func (s *Sfxr) resetParams() {
	s.mParams.wave_type = 0

	s.mParams.p_base_freq = 0.3
	s.mParams.p_freq_limit = 0.0
	s.mParams.p_freq_ramp = 0.0
	s.mParams.p_freq_dramp = 0.0
	s.mParams.p_duty = 0.0
	s.mParams.p_duty_ramp = 0.0

	s.mParams.p_vib_strength = 0.0
	s.mParams.p_vib_speed = 0.0
	s.mParams.p_vib_delay = 0.0

	s.mParams.p_env_attack = 0.0
	s.mParams.p_env_sustain = 0.3
	s.mParams.p_env_decay = 0.4
	s.mParams.p_env_punch = 0.0

	s.mParams.filter_on = false
	s.mParams.p_lpf_resonance = 0.0
	s.mParams.p_lpf_freq = 1.0
	s.mParams.p_lpf_ramp = 0.0
	s.mParams.p_hpf_freq = 0.0
	s.mParams.p_hpf_ramp = 0.0

	s.mParams.p_pha_offset = 0.0
	s.mParams.p_pha_ramp = 0.0

	s.mParams.p_repeat_speed = 0.0

	s.mParams.p_arp_speed = 0.0
	s.mParams.p_arp_mod = 0.0

	s.mParams.master_vol = 0.05
	s.mParams.sound_vol = 0.5
}

// LoadParamsMem mirrors result Sfxr::loadParamsMem(unsigned char *aMem,
// unsigned int aLength, bool aCopy = false, bool aTakeOwnership = true).
func (s *Sfxr) LoadParamsMem(aMem []byte, aLength uint32, aCopy bool, aTakeOwnership bool) Result {
	mf := NewMemoryFile()
	res := mf.OpenMem(aMem, aLength, aCopy, aTakeOwnership)
	if res != SO_NO_ERROR {
		return res
	}
	return s.LoadParamsFile(mf)
}

// LoadParams mirrors result Sfxr::loadParams(const char *aFilename).
func (s *Sfxr) LoadParams(aFilename string) Result {
	df := NewDiskFile()
	res := df.Open(aFilename)
	if res != SO_NO_ERROR {
		return res
	}
	// The C++ DiskFile is a stack object whose destructor closes the
	// handle when loadParams returns; mirror that observable behavior.
	defer df.Close()
	return s.LoadParamsFile(df)
}

// LoadParamsFile mirrors result Sfxr::loadParamsFile(File *aFile). The C++
// reads raw ints/floats/bools from the file (native little-endian on the
// reference x86 build).
func (s *Sfxr) LoadParamsFile(aFile File) Result {
	readI32 := func() int32 {
		var b [4]byte
		aFile.Read(b[:])
		return int32(binary.LittleEndian.Uint32(b[:]))
	}
	readF32 := func() float32 {
		var b [4]byte
		aFile.Read(b[:])
		return math.Float32frombits(binary.LittleEndian.Uint32(b[:]))
	}
	readBool := func() bool {
		var b [1]byte
		aFile.Read(b[:])
		return b[0] != 0
	}

	version := readI32()
	if version != 100 && version != 101 && version != 102 {
		return FILE_LOAD_FAILED
	}

	s.mParams.wave_type = int(readI32())

	s.mParams.sound_vol = 0.5
	if version == 102 {
		s.mParams.sound_vol = readF32()
	}

	s.mParams.p_base_freq = readF32()
	s.mParams.p_freq_limit = readF32()
	s.mParams.p_freq_ramp = readF32()
	if version >= 101 {
		s.mParams.p_freq_dramp = readF32()
	}
	s.mParams.p_duty = readF32()
	s.mParams.p_duty_ramp = readF32()

	s.mParams.p_vib_strength = readF32()
	s.mParams.p_vib_speed = readF32()
	s.mParams.p_vib_delay = readF32()

	s.mParams.p_env_attack = readF32()
	s.mParams.p_env_sustain = readF32()
	s.mParams.p_env_decay = readF32()
	s.mParams.p_env_punch = readF32()

	s.mParams.filter_on = readBool()
	s.mParams.p_lpf_resonance = readF32()
	s.mParams.p_lpf_freq = readF32()
	s.mParams.p_lpf_ramp = readF32()
	s.mParams.p_hpf_freq = readF32()
	s.mParams.p_hpf_ramp = readF32()

	s.mParams.p_pha_offset = readF32()
	s.mParams.p_pha_ramp = readF32()

	s.mParams.p_repeat_speed = readF32()

	if version >= 101 {
		s.mParams.p_arp_speed = readF32()
		s.mParams.p_arp_mod = readF32()
	}

	return 0
}

// createInstance mirrors AudioSourceInstance *Sfxr::createInstance().
func (s *Sfxr) createInstance() *AudioSourceInstance {
	return NewSfxrInstance(s).asInstance()
}
