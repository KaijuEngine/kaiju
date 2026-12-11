package soloud

// This file corresponds to src/filter/soloud_fftfilter.cpp +
// include/soloud_fftfilter.h (SoLoud 20200207).
//
// The fftFilterChannel virtual is the hook subclasses (BassboostFilter)
// override while reusing FFTFilterInstance::filterChannel; it is dispatched
// through the vFFTFilterChannel function field (the Go rendering of the C++
// vtable), because the promoted filterChannel method cannot see an outer
// struct's override.

import "math"

// FFTFilterInstance mirrors class SoLoud::FFTFilterInstance.
type FFTFilterInstance struct {
	FilterInstance
	// mTemp mirrors float *mTemp (a 256-float scratch, allocated on first
	// filterChannel call).
	mTemp []float32
	// mInputBuffer mirrors float *mInputBuffer (512 * aChannels).
	mInputBuffer []float32
	// mMixBuffer mirrors float *mMixBuffer (512 * aChannels).
	mMixBuffer []float32
	// mOffset mirrors unsigned int mOffset[MAX_CHANNELS].
	mOffset [MAX_CHANNELS]uint
	// mParent mirrors FFTFilter *mParent.
	mParent *FFTFilter

	// vFFTFilterChannel is the fftFilterChannel virtual. nil means the base
	// FFTFilterInstance::fftFilterChannel implementation.
	vFFTFilterChannel func(aFFTBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint)
}

// NewFFTFilterInstance mirrors FFTFilterInstance::FFTFilterInstance() (the
// default constructor).
func NewFFTFilterInstance() *FFTFilterInstance {
	f := &FFTFilterInstance{}
	// mTemp/mInputBuffer/mMixBuffer stay nil and mOffset zeroed by
	// construction, matching the C++ field initialization loop.
	f.vFilterChannel = f.filterChannel
	return f
}

// NewFFTFilterInstanceForParent mirrors FFTFilterInstance::FFTFilterInstance(
// FFTFilter *aParent): the default constructor plus initParams(1) and the
// parent pointer.
func NewFFTFilterInstanceForParent(aParent *FFTFilter) *FFTFilterInstance {
	f := NewFFTFilterInstance()
	f.mParent = aParent
	f.InitParams(1)
	return f
}

// filterChannel mirrors FFTFilterInstance::filterChannel. Assigned to
// vFilterChannel by the constructors.
func (f *FFTFilterInstance) filterChannel(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	if aChannel == 0 {
		f.UpdateParams(aTime)
	}

	if f.mInputBuffer == nil {
		f.mInputBuffer = make([]float32, 512*aChannels)
		f.mMixBuffer = make([]float32, 512*aChannels)
		f.mTemp = make([]float32, 256)
		// C++: memset(mInputBuffer, 0x2f, sizeof(float) * 512 * aChannels) —
		// a BYTE-wise fill, i.e. every float has all four bytes 0x2f. mMixBuffer
		// is zeroed by make.
		fill := math.Float32frombits(0x2f2f2f2f)
		for i := range f.mInputBuffer {
			f.mInputBuffer[i] = fill
		}
	}

	// float *b = mTemp;
	b := f.mTemp

	var i int
	ofs := uint(0)
	chofs := 512 * aChannel
	bofs := f.mOffset[aChannel]

	for ofs < aSamples {
		for i = 0; i < 128; i++ {
			f.mInputBuffer[chofs+((bofs+uint(i)+128)&511)] = aBuffer[ofs+uint(i)]
			f.mMixBuffer[chofs+((bofs+uint(i)+128)&511)] = 0
		}

		for i = 0; i < 256; i++ {
			b[i] = f.mInputBuffer[chofs+((bofs+uint(i))&511)]
		}
		FFT.Fft256(b)

		// do magic
		f.FFTFilterChannel(b, 128, aSamplerate, aTime, aChannel, aChannels)

		FFT.Ifft256(b)

		for i = 0; i < 256; i++ {
			// C++: b[i] * (128 - abs(128 - i)) * (1.0f / 128.0f) — the
			// triangular overlap window, 0 at the edges and 128 at i=128.
			v := 128 - i
			if v < 0 {
				v = -v
			}
			f.mMixBuffer[chofs+((bofs+uint(i))&511)] += b[i] * float32(128-v) * (1.0 / 128.0)
		}

		for i = 0; i < 128; i++ {
			aBuffer[ofs+uint(i)] += (f.mMixBuffer[chofs+((bofs+uint(i))&511)] - aBuffer[ofs+uint(i)]) * f.mParam[0]
		}
		ofs += 128
		bofs += 128
	}
	f.mOffset[aChannel] = bofs
}

// FFTFilterChannel dispatches the fftFilterChannel virtual: the override when
// one is installed, otherwise the base FFTFilterInstance::fftFilterChannel.
func (f *FFTFilterInstance) FFTFilterChannel(aFFTBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	if f.vFFTFilterChannel != nil {
		f.vFFTFilterChannel(aFFTBuffer, aSamples, aSamplerate, aTime, aChannel, aChannels)
		return
	}
	f.baseFFTFilterChannel(aFFTBuffer, aSamples, aSamplerate, aTime, aChannel, aChannels)
}

// baseFFTFilterChannel mirrors FFTFilterInstance::fftFilterChannel: cuts the
// top four complex bins (a crude lowpass in the frequency domain).
func (f *FFTFilterInstance) baseFFTFilterChannel(aFFTBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	var i uint
	for i = 4; i < aSamples; i++ {
		aFFTBuffer[(i-4)*2] = aFFTBuffer[i*2]
		aFFTBuffer[(i-4)*2+1] = aFFTBuffer[i*2+1]
	}
	for i = 0; i < 4; i++ {
		aFFTBuffer[(aSamples-4)*2+i*2] = 0
		aFFTBuffer[(aSamples-4)*2+i*2+1] = 0
	}
}

// FFTFilter mirrors class SoLoud::FFTFilter.
type FFTFilter struct {
	FilterBase
}

// NewFFTFilter mirrors FFTFilter::FFTFilter().
func NewFFTFilter() *FFTFilter {
	return &FFTFilter{}
}

// CreateInstance mirrors FFTFilter::createInstance().
func (f *FFTFilter) CreateInstance() *FilterInstance {
	inst := NewFFTFilterInstanceForParent(f)
	return &inst.FilterInstance
}
