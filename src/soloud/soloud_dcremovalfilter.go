package soloud

// This file corresponds to src/filter/soloud_dcremovalfilter.cpp +
// include/soloud_dcremovalfilter.h (SoLoud 20200207).

import "math"

// DCRemovalFilterInstance mirrors class SoLoud::DCRemovalFilterInstance.
type DCRemovalFilterInstance struct {
	FilterInstance
	// mBuffer mirrors float *mBuffer.
	mBuffer []float32
	// mTotals mirrors float *mTotals.
	mTotals []float32
	// mBufferLength mirrors int mBufferLength.
	mBufferLength int
	// mParent mirrors DCRemovalFilter *mParent.
	mParent *DCRemovalFilter
	// mOffset mirrors int mOffset.
	mOffset int
}

// NewDCRemovalFilterInstance mirrors
// DCRemovalFilterInstance::DCRemovalFilterInstance(DCRemovalFilter *aParent).
func NewDCRemovalFilterInstance(aParent *DCRemovalFilter) *DCRemovalFilterInstance {
	d := &DCRemovalFilterInstance{}
	d.mParent = aParent
	// mBuffer = 0; mBufferLength = 0; mTotals = 0; mOffset = 0 — Go zero
	// values match.
	d.InitParams(1)

	// C++ overrides the base filter() virtual.
	d.vFilter = d.filter
	return d
}

// filter mirrors DCRemovalFilterInstance::filter. Assigned to vFilter.
func (d *DCRemovalFilterInstance) filter(aBuffer []float32, aSamples uint, aChannels uint, aSamplerate float32, aTime float64) {
	d.UpdateParams(aTime)

	if d.mBuffer == nil {
		// C++: (int)ceil(mParent->mLength * aSamplerate) — the product is a
		// float32 multiply, promoted to double for ceil.
		d.mBufferLength = int(math.Ceil(float64(d.mParent.mLength * aSamplerate)))
		d.mBuffer = make([]float32, d.mBufferLength*int(aChannels))
		d.mTotals = make([]float32, aChannels)
		// The C++ zero-fills both buffers; make zero-fills too.
	}

	var i, j uint
	// C++ quirk: prevofs is computed (and re-assigned in the loop) but never
	// read — kept for parity.
	prevofs := (d.mOffset + d.mBufferLength - 1) % d.mBufferLength
	_ = prevofs
	for i = 0; i < aSamples; i++ {
		for j = 0; j < aChannels; j++ {
			chofs := int(j) * d.mBufferLength
			bchofs := int(j * aSamples)

			n := aBuffer[int(i)+bchofs]
			d.mTotals[j] -= d.mBuffer[d.mOffset+chofs]
			d.mTotals[j] += n
			d.mBuffer[d.mOffset+chofs] = n

			n -= d.mTotals[j] / float32(d.mBufferLength)

			aBuffer[int(i)+bchofs] += (n - aBuffer[int(i)+bchofs]) * d.mParam[0]
		}
		prevofs = d.mOffset
		d.mOffset = (d.mOffset + 1) % d.mBufferLength
	}
}

// DCRemovalFilter mirrors class SoLoud::DCRemovalFilter.
type DCRemovalFilter struct {
	FilterBase
	// mLength mirrors float mLength.
	mLength float32
}

// NewDCRemovalFilter mirrors DCRemovalFilter::DCRemovalFilter().
func NewDCRemovalFilter() *DCRemovalFilter {
	d := &DCRemovalFilter{}
	d.mLength = 0.1
	return d
}

// SetParams mirrors DCRemovalFilter::setParams(float aLength). The C++
// default argument is aLength = 0.1f; Go callers pass it explicitly.
func (d *DCRemovalFilter) SetParams(aLength float32) Result {
	if aLength <= 0 {
		return INVALID_PARAMETER
	}

	d.mLength = aLength

	return SO_NO_ERROR
}

// CreateInstance mirrors DCRemovalFilter::createInstance.
func (d *DCRemovalFilter) CreateInstance() *FilterInstance {
	inst := NewDCRemovalFilterInstance(d)
	return &inst.FilterInstance
}
