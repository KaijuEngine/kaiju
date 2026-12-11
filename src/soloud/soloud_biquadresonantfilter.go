package soloud

// This file corresponds to src/filter/soloud_biquadresonantfilter.cpp +
// include/soloud_biquadresonantfilter.h (SoLoud 20200207).
//
// Based on "Using the Biquad Resonant Filter",
// Phil Burk, Game Programming Gems 3, p. 606.

import "math"

// BiquadResonantFilter FILTERTYPE mirrors enum BiquadResonantFilter::FILTERTYPE.
const (
	LOWPASS  = 0
	HIGHPASS = 1
	BANDPASS = 2
)

// BiquadResonantFilter FILTERATTRIBUTE mirrors enum
// BiquadResonantFilter::FILTERATTRIBUTE (WET = 0 is the shared constant).
const (
	TYPE      = 1
	FREQUENCY = 2
	RESONANCE = 3
)

// BQRStateData mirrors struct SoLoud::BQRStateData.
type BQRStateData struct {
	mY1 float32
	mY2 float32
	mX1 float32
	mX2 float32
}

// BiquadResonantFilterInstance mirrors class
// SoLoud::BiquadResonantFilterInstance.
type BiquadResonantFilterInstance struct {
	FilterInstance
	// mState mirrors BQRStateData mState[8] (zeroed in the C++ ctor loop;
	// Go zero values match).
	mState [8]BQRStateData
	// mA0..mB2 mirror the coefficient fields.
	mA0 float32
	mA1 float32
	mA2 float32
	mB1 float32
	mB2 float32
	// mDirty mirrors int mDirty. Note the C++ snapshot never sets it to 1 —
	// it is vestigial; kept for parity.
	mDirty int
	// mSamplerate mirrors float mSamplerate.
	mSamplerate float32
	// mParent mirrors BiquadResonantFilter *mParent.
	mParent *BiquadResonantFilter
}

// calcBQRParams mirrors BiquadResonantFilterInstance::calcBQRParams.
func (b *BiquadResonantFilterInstance) calcBQRParams() {
	b.mDirty = 0

	// C++: float omega = (float)((2.0f * M_PI * mParam[FREQUENCY]) / mSamplerate);
	// 2.0f * M_PI promotes to double, the whole expression is evaluated in
	// double, then cast to float.
	omega := float32((2.0 * M_PI * float64(b.mParam[FREQUENCY])) / float64(b.mSamplerate))
	sinOmega := float32(math.Sin(float64(omega)))
	cosOmega := float32(math.Cos(float64(omega)))
	alpha := sinOmega / (2.0 * b.mParam[RESONANCE])
	scalar := 1.0 / (1.0 + alpha)

	// C++ switch((int)(mParam[TYPE])) with default: falling into the LOWPASS
	// case.
	switch int(b.mParam[TYPE]) {
	case HIGHPASS:
		b.mA0 = 0.5 * (1.0 + cosOmega) * scalar
		b.mA1 = -(1.0 + cosOmega) * scalar
		b.mA2 = b.mA0
		b.mB1 = -2.0 * cosOmega * scalar
		b.mB2 = (1.0 - alpha) * scalar
	case BANDPASS:
		b.mA0 = alpha * scalar
		b.mA1 = 0
		b.mA2 = -b.mA0
		b.mB1 = -2.0 * cosOmega * scalar
		b.mB2 = (1.0 - alpha) * scalar
	default: // LOWPASS
		b.mA0 = 0.5 * (1.0 - cosOmega) * scalar
		b.mA1 = (1.0 - cosOmega) * scalar
		b.mA2 = b.mA0
		b.mB1 = -2.0 * cosOmega * scalar
		b.mB2 = (1.0 - alpha) * scalar
	}
}

// NewBiquadResonantFilterInstance mirrors
// BiquadResonantFilterInstance::BiquadResonantFilterInstance(
// BiquadResonantFilter *aParent).
func NewBiquadResonantFilterInstance(aParent *BiquadResonantFilter) *BiquadResonantFilterInstance {
	b := &BiquadResonantFilterInstance{}
	// C++ zeroes mState[8] in a loop; Go zero values match.
	b.mParent = aParent

	b.InitParams(4)

	b.mParam[RESONANCE] = aParent.mResonance
	b.mParam[FREQUENCY] = aParent.mFrequency
	b.mParam[TYPE] = float32(aParent.mFilterType)

	b.mSamplerate = 44100

	b.calcBQRParams()

	b.vFilterChannel = b.filterChannel
	return b
}

// filterChannel mirrors BiquadResonantFilterInstance::filterChannel.
func (b *BiquadResonantFilterInstance) filterChannel(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	osamples := aSamples
	if aChannel == 0 {
		b.UpdateParams(aTime)

		if b.mParamChanged&((1<<FREQUENCY)|(1<<RESONANCE)|(1<<TYPE)) != 0 || aSamplerate != b.mSamplerate {
			b.mSamplerate = aSamplerate
			b.calcBQRParams()
		}
		b.mParamChanged = 0
	}
	var x float32
	var i uint
	c := 0

	// BQRStateData &s = mState[aChannel];
	s := &b.mState[aChannel]

	// make sure we access pairs of samples (one sample may be skipped)
	aSamples = aSamples &^ 1

	for i = 0; i < aSamples; i += 2 {
		// Generate outputs by filtering inputs.
		x = aBuffer[c]
		s.mY2 = (b.mA0 * x) + (b.mA1 * s.mX1) + (b.mA2 * s.mX2) - (b.mB1 * s.mY1) - (b.mB2 * s.mY2)
		aBuffer[c] += (s.mY2 - aBuffer[c]) * b.mParam[WET]

		c++

		// Permute filter operations to reduce data movement.
		// Just substitute variables instead of doing mX1=x, etc.
		s.mX2 = aBuffer[c]
		s.mY1 = (b.mA0 * s.mX2) + (b.mA1 * x) + (b.mA2 * s.mX1) - (b.mB1 * s.mY2) - (b.mB2 * s.mY1)
		aBuffer[c] += (s.mY1 - aBuffer[c]) * b.mParam[WET]

		// Only move a little data.
		s.mX1 = s.mX2
		s.mX2 = x

		// The C++ for-post is "i += 2, c++": c advances once here in
		// addition to the body's c++, i.e. two per iteration (one per
		// sample of the pair).
		c++
	}
	// If we skipped a sample earlier, patch it by just copying the previous.
	if osamples != aSamples {
		aBuffer[c] = aBuffer[c-1]
	}
}

// BiquadResonantFilter mirrors class SoLoud::BiquadResonantFilter.
type BiquadResonantFilter struct {
	FilterBase
	// mFilterType mirrors int mFilterType.
	mFilterType int
	// mFrequency mirrors float mFrequency.
	mFrequency float32
	// mResonance mirrors float mResonance.
	mResonance float32
}

// NewBiquadResonantFilter mirrors BiquadResonantFilter::BiquadResonantFilter()
// (which calls setParams(LOWPASS, 1000, 2); the result is discarded in C++).
func NewBiquadResonantFilter() *BiquadResonantFilter {
	b := &BiquadResonantFilter{}
	_ = b.SetParams(LOWPASS, 1000, 2)
	return b
}

// SetParams mirrors BiquadResonantFilter::setParams(int aType, float
// aFrequency, float aResonance).
func (b *BiquadResonantFilter) SetParams(aType int, aFrequency float32, aResonance float32) Result {
	if aType < 0 || aType > 3 || aFrequency <= 0 || aResonance <= 0 {
		return INVALID_PARAMETER
	}

	b.mFilterType = aType
	b.mFrequency = aFrequency
	b.mResonance = aResonance

	return SO_NO_ERROR
}

// GetParamCount mirrors BiquadResonantFilter::getParamCount.
func (b *BiquadResonantFilter) GetParamCount() int {
	return 4
}

// GetParamName mirrors BiquadResonantFilter::getParamName. The C++ returns
// NULL for aParamIndex > 3; the Go mapping for NULL is "".
func (b *BiquadResonantFilter) GetParamName(aParamIndex uint) string {
	if aParamIndex > 3 {
		return ""
	}

	name := [4]string{
		"Wet",
		"Type",
		"Frequency",
		"Resonance",
	}
	return name[aParamIndex]
}

// GetParamType mirrors BiquadResonantFilter::getParamType.
func (b *BiquadResonantFilter) GetParamType(aParamIndex uint) uint {
	if aParamIndex == TYPE {
		return INT_PARAM
	}
	return FLOAT_PARAM
}

// GetParamMax mirrors BiquadResonantFilter::getParamMax.
func (b *BiquadResonantFilter) GetParamMax(aParamIndex uint) float32 {
	switch aParamIndex {
	case WET:
		return 1
	case TYPE:
		return 2
	case FREQUENCY:
		return 8000
	case RESONANCE:
		return 20
	}
	return 1
}

// GetParamMin mirrors BiquadResonantFilter::getParamMin.
func (b *BiquadResonantFilter) GetParamMin(aParamIndex uint) float32 {
	switch aParamIndex {
	case FREQUENCY:
		return 10
	case RESONANCE:
		return 0.1
	}
	return 0
}

// CreateInstance mirrors BiquadResonantFilter::createInstance.
func (b *BiquadResonantFilter) CreateInstance() *FilterInstance {
	inst := NewBiquadResonantFilterInstance(b)
	return &inst.FilterInstance
}
