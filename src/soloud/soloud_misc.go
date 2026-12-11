package soloud

// This file corresponds to include/soloud_misc.h +
// src/core/soloud_misc.cpp (SoLoud 20200207).
//
// The C++ Misc namespace maps to package-level identifiers; WAVEFORM
// constants are untyped so they can be passed both as the int parameter of
// GenerateWaveform and in comparisons, mirroring the C enum.

import "math"

// WAVEFORM mirrors enum Misc::WAVEFORM (soloud_misc.h).
const (
	WAVE_SQUARE   = 0
	WAVE_SAW      = 1
	WAVE_SIN      = 2
	WAVE_TRIANGLE = 3
	WAVE_BOUNCE   = 4
	WAVE_JAWS     = 5
	WAVE_HUMPS    = 6
	WAVE_FSQUARE  = 7
	WAVE_FSAW     = 8
)

// GenerateWaveform mirrors Misc::generateWaveform(int aWaveform, float p).
// Each case reproduces the C++ implicit float/double promotions: sin() takes
// a double argument and returns double, with explicit (float) casts where
// the C++ code has them.
func GenerateWaveform(aWaveform int, p float32) float32 {
	switch aWaveform {
	case WAVE_SAW:
		return p - 0.5
	case WAVE_SIN:
		return float32(math.Sin(float64(p)*M_PI*2.0)) * 0.5
	case WAVE_TRIANGLE:
		if p > 0.5 {
			return (1.0 - (p-0.5)*2) - 0.5
		}
		return p*2.0 - 0.5
	case WAVE_BOUNCE:
		if p < 0.5 {
			return float32(math.Sin(float64(p)*M_PI*2.0))*0.5 - 0.5
		}
		return -(float32(math.Sin(float64(p)*M_PI*2.0)) * 0.5) - 0.5
	case WAVE_JAWS:
		if p < 0.25 {
			return float32(math.Sin(float64(p)*M_PI*2.0))*0.5 - 0.5
		}
		return -0.5
	case WAVE_HUMPS:
		if p < 0.5 {
			return float32(math.Sin(float64(p)*M_PI*2.0))*0.5 - 0.5
		}
		return -0.5
	case WAVE_FSQUARE:
		f := float32(0)
		for i := 1; i < 22; i += 2 {
			// C++: f += (float)(4.0f / (M_PI * i)) * (float)sin(2 * M_PI * i * p);
			f += float32(4.0/(M_PI*float64(i))) * float32(math.Sin(2*M_PI*float64(i)*float64(p)))
		}
		return f * 0.5
	case WAVE_FSAW:
		f := float32(0)
		for i := 1; i < 15; i++ {
			// C++: f += (float)(1.0f / (M_PI * i)) * (float)sin(p * 2 * M_PI * i);
			s := float32(1.0/(M_PI*float64(i))) * float32(math.Sin(float64(p)*2*M_PI*float64(i)))
			if i&1 != 0 {
				f += s
			} else {
				f -= s
			}
		}
		return f
	default:
		// C++: default: case WAVE_SQUARE:
		if p > 0.5 {
			return 0.5
		}
		return -0.5
	}
}

// Prg mirrors class Misc::Prg: WELL512 random, public domain by Chris Lomont.
//
// The C++ constructor calls the global srand(0) as an accidental side
// effect; that seeds libc's rand(), which no SoLoud code reads afterward.
// Per plan §3.11 the side effect is documented and dropped — Prg is seeded
// from its own state only, keeping tests deterministic.
type Prg struct {
	// mState mirrors unsigned int mState[16].
	mState [16]uint32
	// mIndex mirrors unsigned int mIndex.
	mIndex uint32
}

// NewPrg mirrors Prg::Prg() (minus the dropped global srand(0) side effect).
func NewPrg() *Prg {
	p := &Prg{}
	p.Srand(0)
	return p
}

// Srand mirrors Prg::srand(int aSeed). The C++ computes aSeed + i*aSeed + i
// in 32-bit signed int arithmetic, then stores into unsigned int; Go's
// uint32 conversion performs the same two's-complement wrap.
func (p *Prg) Srand(aSeed int) {
	p.mIndex = 0
	for i := 0; i < 16; i++ {
		p.mState[i] = uint32(int32(aSeed) + int32(i)*int32(aSeed) + int32(i))
	}
}

// Rand mirrors Prg::rand(): WELL512 implementation, public domain by Chris
// Lomont. All shifts/masks operate on 32-bit unsigned values exactly as in
// the C++ code.
func (p *Prg) Rand() uint32 {
	var a, b, c, d uint32
	a = p.mState[p.mIndex]
	c = p.mState[(p.mIndex+13)&15]
	b = a ^ c ^ (a << 16) ^ (c << 15)
	c = p.mState[(p.mIndex+9)&15]
	c ^= (c >> 11)
	// C++: a = mState[mIndex] = b ^ c;
	a = b ^ c
	p.mState[p.mIndex] = a
	d = a ^ ((a << 5) & 0xDA442D24)
	p.mIndex = (p.mIndex + 15) & 15
	a = p.mState[p.mIndex]
	p.mState[p.mIndex] = a ^ b ^ d ^ (a << 2) ^ (b << 18) ^ (c << 28)
	return p.mState[p.mIndex]
}

// Rand_float mirrors Prg::rand_float(): (float)rand() * 2.3283064365386963e-10f.
// The uint32 is converted to float32 first, then multiplied by the float
// constant, matching the C++ cast/multiply order.
func (p *Prg) Rand_float() float32 {
	return float32(p.Rand()) * 2.3283064365386963e-10
}
