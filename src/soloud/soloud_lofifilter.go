package soloud

// This file corresponds to src/filter/soloud_lofifilter.cpp +
// include/soloud_lofifilter.h (SoLoud 20200207).

import "math"

// LofiFilter FILTERPARAMS mirrors enum LofiFilter::FILTERPARAMS (WET = 0 is
// the shared constant).
const (
	SAMPLERATE = 1
	BITDEPTH   = 2
)

// LofiChannelData mirrors struct SoLoud::LofiChannelData. Note mSamplesToSkip
// is a float in C++, not an integer.
type LofiChannelData struct {
	mSample        float32
	mSamplesToSkip float32
}

// LofiFilterInstance mirrors class SoLoud::LofiFilterInstance.
type LofiFilterInstance struct {
	FilterInstance
	// mChannelData mirrors LofiChannelData mChannelData[2] (zeroed in the
	// C++ ctor; Go zero values match).
	mChannelData [2]LofiChannelData
	// mParent mirrors LofiFilter *mParent.
	mParent *LofiFilter
}

// NewLofiFilterInstance mirrors
// LofiFilterInstance::LofiFilterInstance(LofiFilter *aParent).
func NewLofiFilterInstance(aParent *LofiFilter) *LofiFilterInstance {
	l := &LofiFilterInstance{}
	l.mParent = aParent
	l.InitParams(3)
	l.mParam[SAMPLERATE] = aParent.mSampleRate
	l.mParam[BITDEPTH] = aParent.mBitdepth
	// mChannelData[0]/[1] mSample/mSamplesToSkip = 0 — zero values match.

	l.vFilterChannel = l.filterChannel
	return l
}

// filterChannel mirrors LofiFilterInstance::filterChannel. Note that, unlike
// most filters, the C++ calls updateParams on EVERY channel (not just
// channel 0) — kept 1:1.
func (l *LofiFilterInstance) filterChannel(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	l.UpdateParams(aTime)

	var i uint
	for i = 0; i < aSamples; i++ {
		if l.mChannelData[aChannel].mSamplesToSkip <= 0 {
			l.mChannelData[aChannel].mSamplesToSkip += (aSamplerate / l.mParam[SAMPLERATE]) - 1
			// C++: float q = (float)pow(2, mParam[BITDEPTH]);
			q := float32(math.Pow(2, float64(l.mParam[BITDEPTH])))
			// C++: mSample = (float)floor(q * aBuffer[i]) / q; the floor
			// argument and result are double, the final division is float32.
			l.mChannelData[aChannel].mSample = float32(math.Floor(float64(q)*float64(aBuffer[i]))) / q
		} else {
			l.mChannelData[aChannel].mSamplesToSkip--
		}
		aBuffer[i] += (l.mChannelData[aChannel].mSample - aBuffer[i]) * l.mParam[WET]
	}

}

// LofiFilter mirrors class SoLoud::LofiFilter.
type LofiFilter struct {
	FilterBase
	// mSampleRate mirrors float mSampleRate.
	mSampleRate float32
	// mBitdepth mirrors float mBitdepth.
	mBitdepth float32
}

// NewLofiFilter mirrors LofiFilter::LofiFilter() (which calls
// setParams(4000, 3); the result is discarded in C++).
func NewLofiFilter() *LofiFilter {
	l := &LofiFilter{}
	_ = l.SetParams(4000, 3)
	return l
}

// SetParams mirrors LofiFilter::setParams(float aSampleRate, float aBitdepth).
func (l *LofiFilter) SetParams(aSampleRate float32, aBitdepth float32) Result {
	if aSampleRate <= 0 || aBitdepth <= 0 {
		return INVALID_PARAMETER
	}

	l.mSampleRate = aSampleRate
	l.mBitdepth = aBitdepth
	return SO_NO_ERROR
}

// GetParamCount mirrors LofiFilter::getParamCount.
func (l *LofiFilter) GetParamCount() int {
	return 3
}

// GetParamName mirrors LofiFilter::getParamName. The C++ returns NULL for
// aParamIndex > 2; the Go mapping for NULL is "".
func (l *LofiFilter) GetParamName(aParamIndex uint) string {
	if aParamIndex > 2 {
		return ""
	}
	names := [3]string{
		"Wet",
		"Samplerate",
		"Bitdepth",
	}
	return names[aParamIndex]
}

// GetParamType mirrors LofiFilter::getParamType.
func (l *LofiFilter) GetParamType(aParamIndex uint) uint {
	return FLOAT_PARAM
}

// GetParamMax mirrors LofiFilter::getParamMax.
func (l *LofiFilter) GetParamMax(aParamIndex uint) float32 {
	switch aParamIndex {
	case SAMPLERATE:
		return 22000
	case BITDEPTH:
		return 16
	}
	return 1
}

// GetParamMin mirrors LofiFilter::getParamMin.
func (l *LofiFilter) GetParamMin(aParamIndex uint) float32 {
	switch aParamIndex {
	case SAMPLERATE:
		return 100
	case BITDEPTH:
		return 0.5
	}
	return 0
}

// CreateInstance mirrors LofiFilter::createInstance.
func (l *LofiFilter) CreateInstance() *FilterInstance {
	inst := NewLofiFilterInstance(l)
	return &inst.FilterInstance
}
