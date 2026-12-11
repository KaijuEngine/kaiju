package soloud

// This file corresponds to src/filter/soloud_waveshaperfilter.cpp +
// include/soloud_waveshaperfilter.h (SoLoud 20200207).

import "math"

// WaveShaperFilter FILTERPARAMS mirrors enum WaveShaperFilter::FILTERPARAMS
// (WET = 0 is the shared constant).
const AMOUNT = 1

// WaveShaperFilterInstance mirrors class SoLoud::WaveShaperFilterInstance.
type WaveShaperFilterInstance struct {
	FilterInstance
	// mParent mirrors WaveShaperFilter *mParent.
	mParent *WaveShaperFilter
}

// NewWaveShaperFilterInstance mirrors
// WaveShaperFilterInstance::WaveShaperFilterInstance(WaveShaperFilter *aParent).
func NewWaveShaperFilterInstance(aParent *WaveShaperFilter) *WaveShaperFilterInstance {
	w := &WaveShaperFilterInstance{}
	w.mParent = aParent
	w.InitParams(2)
	w.mParam[AMOUNT] = aParent.mAmount

	w.vFilterChannel = w.filterChannel
	return w
}

// filterChannel mirrors WaveShaperFilterInstance::filterChannel.
func (w *WaveShaperFilterInstance) filterChannel(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	w.UpdateParams(aTime)

	var i uint
	k := float32(0)
	if w.mParam[1] == 1 {
		k = 2 * w.mParam[AMOUNT] / 0.01
	} else {
		k = 2 * w.mParam[AMOUNT] / (1 - w.mParam[1])
	}

	for i = 0; i < aSamples; i++ {
		dry := aBuffer[i]
		// C++: float wet = (1 + k) * aBuffer[i] / (1 + k * (float)fabs(aBuffer[i]));
		// every operand is float32 ((float)fabs truncates the double result).
		wet := (1 + k) * aBuffer[i] / (1 + k*float32(math.Abs(float64(aBuffer[i]))))
		aBuffer[i] += (wet - dry) * w.mParam[WET]
	}
}

// WaveShaperFilter mirrors class SoLoud::WaveShaperFilter.
type WaveShaperFilter struct {
	FilterBase
	// mAmount mirrors float mAmount.
	mAmount float32
}

// NewWaveShaperFilter mirrors WaveShaperFilter::WaveShaperFilter().
func NewWaveShaperFilter() *WaveShaperFilter {
	w := &WaveShaperFilter{}
	w.mAmount = 0.0
	return w
}

// SetParams mirrors WaveShaperFilter::setParams(float aAmount).
func (w *WaveShaperFilter) SetParams(aAmount float32) Result {
	if aAmount < -1 || aAmount > 1 {
		return INVALID_PARAMETER
	}
	w.mAmount = aAmount
	return SO_NO_ERROR
}

// GetParamCount mirrors WaveShaperFilter::getParamCount.
func (w *WaveShaperFilter) GetParamCount() int {
	return 2
}

// GetParamName mirrors WaveShaperFilter::getParamName.
func (w *WaveShaperFilter) GetParamName(aParamIndex uint) string {
	if aParamIndex == 1 {
		return "Amount"
	}
	return "Wet"
}

// GetParamType mirrors WaveShaperFilter::getParamType.
func (w *WaveShaperFilter) GetParamType(aParamIndex uint) uint {
	return FLOAT_PARAM
}

// GetParamMax mirrors WaveShaperFilter::getParamMax.
func (w *WaveShaperFilter) GetParamMax(aParamIndex uint) float32 {
	return 1
}

// GetParamMin mirrors WaveShaperFilter::getParamMin.
func (w *WaveShaperFilter) GetParamMin(aParamIndex uint) float32 {
	if aParamIndex == AMOUNT {
		return -1
	}
	return 0
}

// CreateInstance mirrors WaveShaperFilter::createInstance.
func (w *WaveShaperFilter) CreateInstance() *FilterInstance {
	inst := NewWaveShaperFilterInstance(w)
	return &inst.FilterInstance
}
