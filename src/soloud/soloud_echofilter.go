package soloud

// This file corresponds to src/filter/soloud_echofilter.cpp +
// include/soloud_echofilter.h (SoLoud 20200207).

import "math"

// EchoFilter FILTERATTRIBUTE mirrors enum EchoFilter::FILTERATTRIBUTE.
// DELAY collides with FlangerFilter::FILTERPARAMS' DELAY, so it carries an
// ECHO_ prefix; the other names are unique and kept verbatim. WET = 0 is the
// shared constant.
const (
	ECHO_DELAY = 1
	DECAY      = 2
	FILTER     = 3
)

// EchoFilterInstance mirrors class SoLoud::EchoFilterInstance.
type EchoFilterInstance struct {
	FilterInstance
	// mBuffer mirrors float *mBuffer.
	mBuffer []float32
	// mBufferLength mirrors int mBufferLength.
	mBufferLength int
	// mBufferMaxLength mirrors int mBufferMaxLength.
	mBufferMaxLength int
	// mOffset mirrors int mOffset.
	mOffset int
}

// NewEchoFilterInstance mirrors
// EchoFilterInstance::EchoFilterInstance(EchoFilter *aParent).
func NewEchoFilterInstance(aParent *EchoFilter) *EchoFilterInstance {
	e := &EchoFilterInstance{}
	// mBuffer = 0; mBufferLength = 0; mBufferMaxLength = 0; mOffset = 0 —
	// Go zero values match.
	e.InitParams(4)
	e.mParam[ECHO_DELAY] = aParent.mDelay
	e.mParam[DECAY] = aParent.mDecay
	e.mParam[FILTER] = aParent.mFilter

	// C++ overrides the base filter() virtual.
	e.vFilter = e.filter
	return e
}

// filter mirrors EchoFilterInstance::filter. Assigned to vFilter.
func (e *EchoFilterInstance) filter(aBuffer []float32, aSamples uint, aChannels uint, aSamplerate float32, aTime float64) {
	e.UpdateParams(aTime)
	if e.mBuffer == nil {
		// We only know channels and sample rate at this point.. not really optimal
		e.mBufferMaxLength = int(math.Ceil(float64(e.mParam[ECHO_DELAY] * aSamplerate)))
		e.mBuffer = make([]float32, e.mBufferMaxLength*int(aChannels))
		// The C++ zero-fills; make zero-fills too.
	}

	e.mBufferLength = int(math.Ceil(float64(e.mParam[ECHO_DELAY] * aSamplerate)))
	if e.mBufferLength > e.mBufferMaxLength {
		e.mBufferLength = e.mBufferMaxLength
	}

	var i, j uint
	prevofs := (e.mOffset + e.mBufferLength - 1) % e.mBufferLength
	for i = 0; i < aSamples; i++ {
		for j = 0; j < aChannels; j++ {
			chofs := int(j) * e.mBufferLength
			bchofs := int(j * aSamples)

			e.mBuffer[e.mOffset+chofs] = e.mParam[FILTER]*e.mBuffer[prevofs+chofs] + (1-e.mParam[FILTER])*e.mBuffer[e.mOffset+chofs]

			n := aBuffer[int(i)+bchofs] + e.mBuffer[e.mOffset+chofs]*e.mParam[DECAY]
			e.mBuffer[e.mOffset+chofs] = n

			aBuffer[int(i)+bchofs] += (n - aBuffer[int(i)+bchofs]) * e.mParam[WET]
		}
		prevofs = e.mOffset
		e.mOffset = (e.mOffset + 1) % e.mBufferLength
	}
}

// EchoFilter mirrors class SoLoud::EchoFilter.
type EchoFilter struct {
	FilterBase
	// mDelay mirrors float mDelay.
	mDelay float32
	// mDecay mirrors float mDecay.
	mDecay float32
	// mFilter mirrors float mFilter.
	mFilter float32
}

// NewEchoFilter mirrors EchoFilter::EchoFilter().
func NewEchoFilter() *EchoFilter {
	e := &EchoFilter{}
	e.mDelay = 0.3
	e.mDecay = 0.7
	e.mFilter = 0.0
	return e
}

// SetParams mirrors EchoFilter::setParams(float aDelay, float aDecay = 0.7f,
// float aFilter = 0.0f). The C++ default arguments are passed explicitly.
func (e *EchoFilter) SetParams(aDelay float32, aDecay float32, aFilter float32) Result {
	if aDelay <= 0 || aDecay <= 0 || aFilter < 0 || aFilter >= 1.0 {
		return INVALID_PARAMETER
	}

	e.mDecay = aDecay
	e.mDelay = aDelay
	e.mFilter = aFilter

	return SO_NO_ERROR
}

// GetParamCount mirrors EchoFilter::getParamCount.
func (e *EchoFilter) GetParamCount() int {
	return 4
}

// GetParamName mirrors EchoFilter::getParamName. The C++ returns NULL for
// aParamIndex > 3; the Go mapping for NULL is "".
func (e *EchoFilter) GetParamName(aParamIndex uint) string {
	if aParamIndex > 3 {
		return ""
	}
	names := [4]string{
		"Wet",
		"Delay",
		"Decay",
		"Filter",
	}
	return names[aParamIndex]
}

// GetParamType mirrors EchoFilter::getParamType.
func (e *EchoFilter) GetParamType(aParamIndex uint) uint {
	return FLOAT_PARAM
}

// GetParamMax mirrors EchoFilter::getParamMax (note the C++ quirk: the DELAY
// case returns the filter's current mDelay).
func (e *EchoFilter) GetParamMax(aParamIndex uint) float32 {
	switch aParamIndex {
	case ECHO_DELAY:
		return e.mDelay
	}
	return 1
}

// GetParamMin mirrors EchoFilter::getParamMin.
func (e *EchoFilter) GetParamMin(aParamIndex uint) float32 {
	return 0
}

// CreateInstance mirrors EchoFilter::createInstance.
func (e *EchoFilter) CreateInstance() *FilterInstance {
	inst := NewEchoFilterInstance(e)
	return &inst.FilterInstance
}
