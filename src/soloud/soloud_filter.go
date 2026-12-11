package soloud

// This file corresponds to include/soloud_filter.h +
// src/core/soloud_filter.cpp (SoLoud 20200207).
//
// Virtual dispatch notes (plan §3.4):
//   - `Filter` is a Go interface: C++ subclasses override createInstance()
//     and usually the param getters. The default implementations live in
//     FilterBase, which concrete filters embed; overriding a virtual is
//     just defining the method on the concrete type.
//   - `FilterInstance` is a Go struct (the C++ object layout, fields are
//     accessed directly by the mixer) whose virtual methods are dispatched
//     through function fields (the Go rendering of the C++ vtable).
//     Concrete filter instances set vFilterChannel (and optionally vFilter)
//     in their constructors; the exported methods route through the fields
//     so call sites stay 1:1 with the C++ `->filter(...)` calls.

// WET is filter parameter 0 for every SoLoud filter: each C++
// FILTERATTRIBUTE/FILTERPARAMS enum starts with WET = 0. The remaining
// per-filter parameter indices are defined in their filter files; DELAY
// (EchoFilter/FlangerFilter) and FREQ (FlangerFilter/RobotizeFilter) carry a
// filter prefix because the names collide across those enums.
const WET = 0

// Filter parameter type constants mirror enum Filter::PARAMTYPE.
const (
	FLOAT_PARAM = 0
	INT_PARAM   = 1
	BOOL_PARAM  = 2
)

// Filter mirrors class SoLoud::Filter as a Go interface. CreateInstance is
// the pure virtual; the remaining methods have defaults in FilterBase which
// concrete filters inherit by embedding.
type Filter interface {
	// CreateInstance mirrors virtual FilterInstance *createInstance() = 0.
	CreateInstance() *FilterInstance

	// GetParamCount mirrors virtual int getParamCount().
	GetParamCount() int
	// GetParamName mirrors virtual const char *getParamName(unsigned int).
	GetParamName(aParamIndex uint) string
	// GetParamType mirrors virtual unsigned int getParamType(unsigned int).
	GetParamType(aParamIndex uint) uint
	// GetParamMax mirrors virtual float getParamMax(unsigned int).
	GetParamMax(aParamIndex uint) float32
	// GetParamMin mirrors virtual float getParamMin(unsigned int).
	GetParamMin(aParamIndex uint) float32
}

// FilterBase provides the default Filter virtual implementations from
// soloud_filter.cpp (the base class bodies). Concrete filters embed it.
type FilterBase struct{}

// GetParamCount mirrors Filter::getParamCount: there's always WET.
func (FilterBase) GetParamCount() int {
	return 1
}

// GetParamName mirrors Filter::getParamName.
func (FilterBase) GetParamName(aParamIndex uint) string {
	return "Wet"
}

// GetParamType mirrors Filter::getParamType.
func (FilterBase) GetParamType(aParamIndex uint) uint {
	return FLOAT_PARAM
}

// GetParamMax mirrors Filter::getParamMax.
func (FilterBase) GetParamMax(aParamIndex uint) float32 {
	return 1
}

// GetParamMin mirrors Filter::getParamMin.
func (FilterBase) GetParamMin(aParamIndex uint) float32 {
	return 0
}

// FilterInstance mirrors class SoLoud::FilterInstance.
type FilterInstance struct {
	// mNumParams mirrors unsigned int mNumParams.
	mNumParams uint
	// mParamChanged mirrors unsigned int mParamChanged.
	mParamChanged uint
	// mParam mirrors float *mParam. new[]/delete[] map to Go slices (GC).
	mParam []float32
	// mParamFader mirrors Fader *mParamFader.
	mParamFader []Fader

	// Virtual dispatch (the C++ vtable). A nil field means "use the base
	// implementation"; concrete instances assign these in their
	// constructors to override. nil-checked dispatch (rather than binding
	// method values in the ctor) keeps the struct copy-safe until an
	// override is installed — instances must not be copied after that,
	// exactly like C++ objects with vtables.
	vFilter        func(aBuffer []float32, aSamples uint, aChannels uint, aSamplerate float32, aTime float64)
	vFilterChannel func(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint)
}

// NewFilterInstance mirrors FilterInstance::FilterInstance().
func NewFilterInstance() *FilterInstance {
	f := &FilterInstance{}
	f.mNumParams = 0
	f.mParamChanged = 0
	f.mParam = nil
	f.mParamFader = nil
	return f
}

// InitParams mirrors FilterInstance::initParams(int aNumParams).
//
// The C++ NULL-checks on new[] are unreachable in Go (make either succeeds
// or panics), so the OUT_OF_MEMORY path cannot trigger; this is documented
// as a benign port difference.
func (f *FilterInstance) InitParams(aNumParams int) Result {
	f.mNumParams = uint(aNumParams)
	// delete[] + new[] -> fresh slices.
	f.mParam = make([]float32, f.mNumParams)
	f.mParamFader = make([]Fader, f.mNumParams)

	var i uint
	for i = 0; i < f.mNumParams; i++ {
		f.mParam[i] = 0
		f.mParamFader[i].mActive = 0
	}
	f.mParam[0] = 1 // set 'wet' to 1

	return SO_NO_ERROR
}

// UpdateParams mirrors FilterInstance::updateParams(time aTime).
func (f *FilterInstance) UpdateParams(aTime float64) {
	var i uint
	for i = 0; i < f.mNumParams; i++ {
		if f.mParamFader[i].mActive > 0 {
			f.mParamChanged |= 1 << i
			f.mParam[i] = f.mParamFader[i].Get(aTime)
		}
	}
}

// SetFilterParameter mirrors FilterInstance::setFilterParameter.
func (f *FilterInstance) SetFilterParameter(aAttributeId uint, aValue float32) {
	if aAttributeId >= f.mNumParams {
		return
	}

	f.mParamFader[aAttributeId].mActive = 0
	f.mParam[aAttributeId] = aValue
	f.mParamChanged |= 1 << aAttributeId
}

// FadeFilterParameter mirrors FilterInstance::fadeFilterParameter.
func (f *FilterInstance) FadeFilterParameter(aAttributeId uint, aTo float32, aTime float64, aStartTime float64) {
	if aAttributeId >= f.mNumParams || aTime <= 0 || aTo == f.mParam[aAttributeId] {
		return
	}

	f.mParamFader[aAttributeId].Set(f.mParam[aAttributeId], aTo, aTime, aStartTime)
}

// OscillateFilterParameter mirrors FilterInstance::oscillateFilterParameter.
func (f *FilterInstance) OscillateFilterParameter(aAttributeId uint, aFrom float32, aTo float32, aTime float64, aStartTime float64) {
	if aAttributeId >= f.mNumParams || aTime <= 0 || aFrom == aTo {
		return
	}

	f.mParamFader[aAttributeId].SetLFO(aFrom, aTo, aTime, aStartTime)
}

// GetFilterParameter mirrors FilterInstance::getFilterParameter.
func (f *FilterInstance) GetFilterParameter(aAttributeId uint) float32 {
	if aAttributeId >= f.mNumParams {
		return 0
	}

	return f.mParam[aAttributeId]
}

// Filter mirrors FilterInstance::filter: applies the filter to all channels
// of an interleaved-by-block buffer. Dispatches through vFilter when
// overridden, like the C++ virtual call.
func (f *FilterInstance) Filter(aBuffer []float32, aSamples uint, aChannels uint, aSamplerate float32, aTime float64) {
	if f.vFilter != nil {
		f.vFilter(aBuffer, aSamples, aChannels, aSamplerate, aTime)
		return
	}
	f.baseFilter(aBuffer, aSamples, aChannels, aSamplerate, aTime)
}

// baseFilter is the default FilterInstance::filter body.
func (f *FilterInstance) baseFilter(aBuffer []float32, aSamples uint, aChannels uint, aSamplerate float32, aTime float64) {
	var i uint
	for i = 0; i < aChannels; i++ {
		// C++: filterChannel(aBuffer + i * aSamples, ...) - the per-channel
		// slice covers exactly that channel's aSamples floats.
		f.FilterChannel(aBuffer[i*aSamples:(i+1)*aSamples], aSamples, aSamplerate, aTime, i, aChannels)
	}
}

// FilterChannel mirrors FilterInstance::filterChannel. Dispatches through
// vFilterChannel when overridden; the base implementation is a no-op.
func (f *FilterInstance) FilterChannel(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	if f.vFilterChannel != nil {
		f.vFilterChannel(aBuffer, aSamples, aSamplerate, aTime, aChannel, aChannels)
	}
}

// baseFilterChannel is the default (empty) FilterInstance::filterChannel.
func (f *FilterInstance) baseFilterChannel(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
}
