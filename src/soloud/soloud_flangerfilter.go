package soloud

// This file corresponds to src/filter/soloud_flangerfilter.cpp +
// include/soloud_flangerfilter.h (SoLoud 20200207).

import "math"

// FlangerFilter FILTERPARAMS mirrors enum FlangerFilter::FILTERPARAMS.
// DELAY and FREQ collide with other filters' parameter names, so they carry a
// FLANGER_ prefix. WET = 0 is the shared constant.
const (
	FLANGER_DELAY = 1
	FLANGER_FREQ  = 2
)

// FlangerFilterInstance mirrors class SoLoud::FlangerFilterInstance.
type FlangerFilterInstance struct {
	FilterInstance
	// mBuffer mirrors float *mBuffer.
	mBuffer []float32
	// mBufferLength mirrors unsigned int mBufferLength.
	mBufferLength uint32
	// mParent mirrors FlangerFilter *mParent.
	mParent *FlangerFilter
	// mOffset mirrors unsigned int mOffset (32-bit wraparound is load-bearing
	// in the -= aSamples / += aSamples dance).
	mOffset uint32
	// mIndex mirrors double mIndex.
	mIndex float64
}

// NewFlangerFilterInstance mirrors
// FlangerFilterInstance::FlangerFilterInstance(FlangerFilter *aParent).
func NewFlangerFilterInstance(aParent *FlangerFilter) *FlangerFilterInstance {
	f := &FlangerFilterInstance{}
	// mBuffer = 0; mBufferLength = 0; mOffset = 0; mIndex = 0 (mIndex is not
	// explicitly initialized in C++ but the object is new'd; Go zero values
	// match the observed initialization).
	f.mParent = aParent
	f.InitParams(3)
	f.mParam[WET] = 1
	f.mParam[FLANGER_FREQ] = aParent.mFreq
	f.mParam[FLANGER_DELAY] = aParent.mDelay

	// C++ overrides the base filter() virtual.
	f.vFilter = f.flangerFilter
	return f
}

// flangerFilter mirrors FlangerFilterInstance::filter. Assigned to vFilter.
// (Named flangerFilter to avoid clashing with the FilterInstance.Filter
// method promoted through embedding.)
func (f *FlangerFilterInstance) flangerFilter(aBuffer []float32, aSamples uint, aChannels uint, aSamplerate float32, aTime float64) {
	f.UpdateParams(aTime)

	if float32(f.mBufferLength) < f.mParam[FLANGER_DELAY]*aSamplerate {
		// C++: delete[] mBuffer; — a GC no-op.
		f.mBufferLength = uint32(math.Ceil(float64(f.mParam[FLANGER_DELAY] * aSamplerate)))
		f.mBuffer = make([]float32, int(f.mBufferLength)*int(aChannels))
		// The C++ NULL-check on new[] is unreachable in Go (make either
		// succeeds or panics), and the zero-fill matches memset.
	}

	var i, j uint
	maxsamples := int(math.Ceil(float64(f.mParam[FLANGER_DELAY] * aSamplerate)))
	// C++: double inc = mParam[FlangerFilter::FREQ] * M_PI * 2 / aSamplerate;
	inc := float64(f.mParam[FLANGER_FREQ]) * M_PI * 2 / float64(aSamplerate)
	for i = 0; i < aChannels; i++ {
		mbofs := int(i) * int(f.mBufferLength)
		abofs := int(i * aSamples)
		for j = 0; j < aSamples; j++ {
			// C++: int delay = (int)floor(maxsamples * (1 + cos(mIndex))) / 2;
			// int * double -> double floor, cast to int, integer division.
			delay := int(math.Floor(float64(maxsamples)*(1+math.Cos(f.mIndex)))) / 2
			f.mIndex += inc
			f.mBuffer[mbofs+int(f.mOffset%uint32(f.mBufferLength))] = aBuffer[abofs]
			n := 0.5 * (aBuffer[abofs] + f.mBuffer[mbofs+int((uint32(f.mBufferLength)-uint32(delay)+f.mOffset)%uint32(f.mBufferLength))])
			f.mOffset++
			aBuffer[abofs] += (n - aBuffer[abofs]) * f.mParam[WET]
			abofs++
		}
		f.mOffset -= uint32(aSamples)
	}
	f.mOffset += uint32(aSamples)
	f.mOffset %= uint32(f.mBufferLength)
}

// FlangerFilter mirrors class SoLoud::FlangerFilter.
type FlangerFilter struct {
	FilterBase
	// mDelay mirrors float mDelay.
	mDelay float32
	// mFreq mirrors float mFreq.
	mFreq float32
}

// NewFlangerFilter mirrors FlangerFilter::FlangerFilter().
func NewFlangerFilter() *FlangerFilter {
	f := &FlangerFilter{}
	f.mDelay = 0.005
	f.mFreq = 10
	return f
}

// SetParams mirrors FlangerFilter::setParams(float aDelay, float aFreq).
func (f *FlangerFilter) SetParams(aDelay float32, aFreq float32) Result {
	if aDelay <= 0 || aFreq <= 0 {
		return INVALID_PARAMETER
	}

	f.mDelay = aDelay
	f.mFreq = aFreq

	return SO_NO_ERROR
}

// GetParamCount mirrors FlangerFilter::getParamCount.
func (f *FlangerFilter) GetParamCount() int {
	return 3
}

// GetParamName mirrors FlangerFilter::getParamName. The C++ returns NULL for
// aParamIndex > 2; the Go mapping for NULL is "".
func (f *FlangerFilter) GetParamName(aParamIndex uint) string {
	if aParamIndex > 2 {
		return ""
	}
	names := [3]string{
		"Wet",
		"Delay",
		"Freq",
	}
	return names[aParamIndex]
}

// GetParamType mirrors FlangerFilter::getParamType.
func (f *FlangerFilter) GetParamType(aParamIndex uint) uint {
	return FLOAT_PARAM
}

// GetParamMax mirrors FlangerFilter::getParamMax.
func (f *FlangerFilter) GetParamMax(aParamIndex uint) float32 {
	switch aParamIndex {
	case FLANGER_DELAY:
		return 0.1
	case FLANGER_FREQ:
		return 100
	}
	return 1
}

// GetParamMin mirrors FlangerFilter::getParamMin.
func (f *FlangerFilter) GetParamMin(aParamIndex uint) float32 {
	if aParamIndex == WET {
		return 0
	}
	return 0.001
}

// CreateInstance mirrors FlangerFilter::createInstance.
func (f *FlangerFilter) CreateInstance() *FilterInstance {
	inst := NewFlangerFilterInstance(f)
	return &inst.FilterInstance
}
