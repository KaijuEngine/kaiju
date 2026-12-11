package soloud

// This file corresponds to src/filter/soloud_bassboostfilter.cpp +
// include/soloud_bassboostfilter.h (SoLoud 20200207).

// BassboostFilterInstance mirrors class SoLoud::BassboostFilterInstance
// (extends FFTFilterInstance).
//
// FILTERATTRIBUTE: WET = 0 (shared constant), BOOST = 1.
type BassboostFilterInstance struct {
	FFTFilterInstance
	// mParent mirrors BassboostFilter *mParent — the C++ field shadows
	// FFTFilterInstance::mParent (which stays nil here, as the C++ subclass
	// constructor implicitly uses the default FFTFilterInstance() ctor).
	mParent *BassboostFilter
}

// BOOST mirrors BassboostFilterInstance::FILTERATTRIBUTE's BOOST = 1.
const BOOST = 1

// NewBassboostFilterInstance mirrors
// BassboostFilterInstance::BassboostFilterInstance(BassboostFilter *aParent).
func NewBassboostFilterInstance(aParent *BassboostFilter) *BassboostFilterInstance {
	b := &BassboostFilterInstance{}
	// The implicit FFTFilterInstance() default ctor leaves the buffers nil
	// and mOffset zeroed — Go zero values match.
	b.mParent = aParent
	b.InitParams(2)
	b.mParam[BOOST] = aParent.mBoost

	// Virtuals: FFTFilterInstance::filterChannel (the promoted method) runs
	// the FFT loop and dispatches fftFilterChannel — overridden here to
	// boost the first two complex bins.
	b.vFilterChannel = b.filterChannel
	b.vFFTFilterChannel = b.fftFilterChannel
	return b
}

// fftFilterChannel mirrors
// BassboostFilterInstance::fftFilterChannel: scale the imaginary part of the
// first two bins by the boost parameter.
func (b *BassboostFilterInstance) fftFilterChannel(aFFTBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	var i uint
	for i = 0; i < 2; i++ {
		aFFTBuffer[i*2+1] *= b.mParam[BOOST]
	}
}

// BassboostFilter mirrors class SoLoud::BassboostFilter (extends FFTFilter).
type BassboostFilter struct {
	FFTFilter
	// mBoost mirrors float mBoost.
	mBoost float32
}

// NewBassboostFilter mirrors BassboostFilter::BassboostFilter().
func NewBassboostFilter() *BassboostFilter {
	b := &BassboostFilter{}
	b.mBoost = 2
	return b
}

// SetParams mirrors BassboostFilter::setParams(float aBoost).
func (b *BassboostFilter) SetParams(aBoost float32) Result {
	if aBoost < 0 {
		return INVALID_PARAMETER
	}
	b.mBoost = aBoost
	return SO_NO_ERROR
}

// GetParamCount mirrors BassboostFilter::getParamCount.
func (b *BassboostFilter) GetParamCount() int {
	return 2
}

// GetParamName mirrors BassboostFilter::getParamName.
func (b *BassboostFilter) GetParamName(aParamIndex uint) string {
	if aParamIndex == 1 {
		return "Boost"
	}
	return "Wet"
}

// GetParamType mirrors BassboostFilter::getParamType.
func (b *BassboostFilter) GetParamType(aParamIndex uint) uint {
	return FLOAT_PARAM
}

// GetParamMax mirrors BassboostFilter::getParamMax.
func (b *BassboostFilter) GetParamMax(aParamIndex uint) float32 {
	if aParamIndex == 1 {
		return 10
	}
	return 1
}

// GetParamMin mirrors BassboostFilter::getParamMin.
func (b *BassboostFilter) GetParamMin(aParamIndex uint) float32 {
	return 0
}

// CreateInstance mirrors BassboostFilter::createInstance.
func (b *BassboostFilter) CreateInstance() *FilterInstance {
	inst := NewBassboostFilterInstance(b)
	return &inst.FilterInstance
}
