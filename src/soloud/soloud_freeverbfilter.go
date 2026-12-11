package soloud

// This file corresponds to src/filter/soloud_freeverbfilter.cpp +
// include/soloud_freeverbfilter.h (SoLoud 20200207).
//
// The C++ namespace FreeverbImpl maps to the freeverb* prefixed types below
// (Go has no namespaces). Based on code written by Jezar at Dreampoint,
// June 2000 http://www.dreampoint.co.uk, which was placed in public domain.

// freeverbComb mirrors FreeverbImpl::Comb.
type freeverbComb struct {
	mFeedback    float32
	mFilterstore float32
	mDamp1       float32
	mDamp2       float32
	mBuffer      []float32
	mBufsize     int
	mBufidx      int
}

func (c *freeverbComb) setbuffer(aBuf []float32, aSize int) {
	c.mBuffer = aBuf
	c.mBufsize = aSize
}

func (c *freeverbComb) process(aInput float32) float32 {
	output := c.mBuffer[c.mBufidx]

	c.mFilterstore = (output * c.mDamp2) + (c.mFilterstore * c.mDamp1)

	c.mBuffer[c.mBufidx] = aInput + (c.mFilterstore * c.mFeedback)

	c.mBufidx++
	if c.mBufidx >= c.mBufsize {
		c.mBufidx = 0
	}

	return output
}

func (c *freeverbComb) mute() {
	for i := 0; i < c.mBufsize; i++ {
		c.mBuffer[i] = 0
	}
}

func (c *freeverbComb) setdamp(aVal float32) {
	c.mDamp1 = aVal
	c.mDamp2 = 1 - aVal
}

func (c *freeverbComb) setfeedback(aVal float32) {
	c.mFeedback = aVal
}

// freeverbAllpass mirrors FreeverbImpl::Allpass.
type freeverbAllpass struct {
	mFeedback float32
	mBuffer   []float32
	mBufsize  int
	mBufidx   int
}

func (a *freeverbAllpass) setbuffer(aBuf []float32, aSize int) {
	a.mBuffer = aBuf
	a.mBufsize = aSize
}

func (a *freeverbAllpass) process(aInput float32) float32 {
	bufout := a.mBuffer[a.mBufidx]

	output := -aInput + bufout
	a.mBuffer[a.mBufidx] = aInput + (bufout * a.mFeedback)

	a.mBufidx++
	if a.mBufidx >= a.mBufsize {
		a.mBufidx = 0
	}

	return output
}

func (a *freeverbAllpass) mute() {
	for i := 0; i < a.mBufsize; i++ {
		a.mBuffer[i] = 0
	}
}

func (a *freeverbAllpass) setfeedback(aVal float32) {
	a.mFeedback = aVal
}

// FreeverbImpl constants, verbatim. gInitialwet = 1 / gScalewet is a float
// division exactly like the C++ const initializer.
const (
	gNumcombs             = 8
	gNumallpasses         = 4
	gMuted        float32 = 0
	gFixedgain    float32 = 0.015
	gScalewet     float32 = 3
	gScaledry     float32 = 2
	gScaledamp    float32 = 0.4
	gScaleroom    float32 = 0.28
	gOffsetroom   float32 = 0.7
	gInitialroom  float32 = 0.5
	gInitialdamp  float32 = 0.5
	gInitialwet   float32 = 1 / gScalewet
	gInitialdry   float32 = 0
	gInitialwidth float32 = 1
	gInitialmode  float32 = 0
	gFreezemode   float32 = 0.5
	// gStereospread assumes 44.1KHz sample rate; the values were obtained by
	// listening tests.
	gStereospread = 23

	gCombtuningL1 = 1116
	gCombtuningR1 = 1116 + gStereospread
	gCombtuningL2 = 1188
	gCombtuningR2 = 1188 + gStereospread
	gCombtuningL3 = 1277
	gCombtuningR3 = 1277 + gStereospread
	gCombtuningL4 = 1356
	gCombtuningR4 = 1356 + gStereospread
	gCombtuningL5 = 1422
	gCombtuningR5 = 1422 + gStereospread
	gCombtuningL6 = 1491
	gCombtuningR6 = 1491 + gStereospread
	gCombtuningL7 = 1557
	gCombtuningR7 = 1557 + gStereospread
	gCombtuningL8 = 1617
	gCombtuningR8 = 1617 + gStereospread

	gAllpasstuningL1 = 556
	gAllpasstuningR1 = 556 + gStereospread
	gAllpasstuningL2 = 441
	gAllpasstuningR2 = 441 + gStereospread
	gAllpasstuningL3 = 341
	gAllpasstuningR3 = 341 + gStereospread
	gAllpasstuningL4 = 225
	gAllpasstuningR4 = 225 + gStereospread
)

// freeverbRevmodel mirrors FreeverbImpl::Revmodel. The C++ class declares its
// comb/allpass buffers inline; the Go ctor allocates the equivalent slices.
type freeverbRevmodel struct {
	mGain      float32
	mRoomsize  float32
	mRoomsize1 float32
	mDamp      float32
	mDamp1     float32
	mWet       float32
	mWet1      float32
	mWet2      float32
	mDry       float32
	mWidth     float32
	mMode      float32

	mDirty int

	// Comb filters
	mCombL [gNumcombs]freeverbComb
	mCombR [gNumcombs]freeverbComb

	// Allpass filters
	mAllpassL [gNumallpasses]freeverbAllpass
	mAllpassR [gNumallpasses]freeverbAllpass

	// Buffers for the combs
	mBufcombL1 []float32
	mBufcombR1 []float32
	mBufcombL2 []float32
	mBufcombR2 []float32
	mBufcombL3 []float32
	mBufcombR3 []float32
	mBufcombL4 []float32
	mBufcombR4 []float32
	mBufcombL5 []float32
	mBufcombR5 []float32
	mBufcombL6 []float32
	mBufcombR6 []float32
	mBufcombL7 []float32
	mBufcombR7 []float32
	mBufcombL8 []float32
	mBufcombR8 []float32

	// Buffers for the allpasses
	mBufallpassL1 []float32
	mBufallpassR1 []float32
	mBufallpassL2 []float32
	mBufallpassR2 []float32
	mBufallpassL3 []float32
	mBufallpassR3 []float32
	mBufallpassL4 []float32
	mBufallpassR4 []float32
}

// newFreeverbRevmodel mirrors FreeverbImpl::Revmodel::Revmodel().
func newFreeverbRevmodel() *freeverbRevmodel {
	r := &freeverbRevmodel{}

	r.mGain = 0
	r.mRoomsize = 0
	r.mRoomsize1 = 0
	r.mDamp = 0
	r.mDamp1 = 0
	r.mWet = 0
	r.mWet1 = 0
	r.mWet2 = 0
	r.mDry = 0
	r.mWidth = 0
	r.mMode = 0

	r.mDirty = 1

	// Tie the components to their buffers. The C++ inline arrays become
	// make([]float32, tuning) allocations.
	r.mBufcombL1 = make([]float32, gCombtuningL1)
	r.mBufcombR1 = make([]float32, gCombtuningR1)
	r.mBufcombL2 = make([]float32, gCombtuningL2)
	r.mBufcombR2 = make([]float32, gCombtuningR2)
	r.mBufcombL3 = make([]float32, gCombtuningL3)
	r.mBufcombR3 = make([]float32, gCombtuningR3)
	r.mBufcombL4 = make([]float32, gCombtuningL4)
	r.mBufcombR4 = make([]float32, gCombtuningR4)
	r.mBufcombL5 = make([]float32, gCombtuningL5)
	r.mBufcombR5 = make([]float32, gCombtuningR5)
	r.mBufcombL6 = make([]float32, gCombtuningL6)
	r.mBufcombR6 = make([]float32, gCombtuningR6)
	r.mBufcombL7 = make([]float32, gCombtuningL7)
	r.mBufcombR7 = make([]float32, gCombtuningR7)
	r.mBufcombL8 = make([]float32, gCombtuningL8)
	r.mBufcombR8 = make([]float32, gCombtuningR8)

	r.mBufallpassL1 = make([]float32, gAllpasstuningL1)
	r.mBufallpassR1 = make([]float32, gAllpasstuningR1)
	r.mBufallpassL2 = make([]float32, gAllpasstuningL2)
	r.mBufallpassR2 = make([]float32, gAllpasstuningR2)
	r.mBufallpassL3 = make([]float32, gAllpasstuningL3)
	r.mBufallpassR3 = make([]float32, gAllpasstuningR3)
	r.mBufallpassL4 = make([]float32, gAllpasstuningL4)
	r.mBufallpassR4 = make([]float32, gAllpasstuningR4)

	r.mCombL[0].setbuffer(r.mBufcombL1, gCombtuningL1)
	r.mCombR[0].setbuffer(r.mBufcombR1, gCombtuningR1)
	r.mCombL[1].setbuffer(r.mBufcombL2, gCombtuningL2)
	r.mCombR[1].setbuffer(r.mBufcombR2, gCombtuningR2)
	r.mCombL[2].setbuffer(r.mBufcombL3, gCombtuningL3)
	r.mCombR[2].setbuffer(r.mBufcombR3, gCombtuningR3)
	r.mCombL[3].setbuffer(r.mBufcombL4, gCombtuningL4)
	r.mCombR[3].setbuffer(r.mBufcombR4, gCombtuningR4)
	r.mCombL[4].setbuffer(r.mBufcombL5, gCombtuningL5)
	r.mCombR[4].setbuffer(r.mBufcombR5, gCombtuningR5)
	r.mCombL[5].setbuffer(r.mBufcombL6, gCombtuningL6)
	r.mCombR[5].setbuffer(r.mBufcombR6, gCombtuningR6)
	r.mCombL[6].setbuffer(r.mBufcombL7, gCombtuningL7)
	r.mCombR[6].setbuffer(r.mBufcombR7, gCombtuningR7)
	r.mCombL[7].setbuffer(r.mBufcombL8, gCombtuningL8)
	r.mCombR[7].setbuffer(r.mBufcombR8, gCombtuningR8)
	r.mAllpassL[0].setbuffer(r.mBufallpassL1, gAllpasstuningL1)
	r.mAllpassR[0].setbuffer(r.mBufallpassR1, gAllpasstuningR1)
	r.mAllpassL[1].setbuffer(r.mBufallpassL2, gAllpasstuningL2)
	r.mAllpassR[1].setbuffer(r.mBufallpassR2, gAllpasstuningR2)
	r.mAllpassL[2].setbuffer(r.mBufallpassL3, gAllpasstuningL3)
	r.mAllpassR[2].setbuffer(r.mBufallpassR3, gAllpasstuningR3)
	r.mAllpassL[3].setbuffer(r.mBufallpassL4, gAllpasstuningL4)
	r.mAllpassR[3].setbuffer(r.mBufallpassR4, gAllpasstuningR4)

	// Set default values
	r.mAllpassL[0].setfeedback(0.5)
	r.mAllpassR[0].setfeedback(0.5)
	r.mAllpassL[1].setfeedback(0.5)
	r.mAllpassR[1].setfeedback(0.5)
	r.mAllpassL[2].setfeedback(0.5)
	r.mAllpassR[2].setfeedback(0.5)
	r.mAllpassL[3].setfeedback(0.5)
	r.mAllpassR[3].setfeedback(0.5)
	r.setwet(gInitialwet)
	r.setroomsize(gInitialroom)
	r.setdry(gInitialdry)
	r.setdamp(gInitialdamp)
	r.setwidth(gInitialwidth)
	r.setmode(gInitialmode)

	// Buffer will be full of rubbish - so we MUST mute them
	r.mute()

	return r
}

func (r *freeverbRevmodel) mute() {
	if r.mMode >= gFreezemode {
		return
	}

	for i := 0; i < gNumcombs; i++ {
		r.mCombL[i].mute()
		r.mCombR[i].mute()
	}
	for i := 0; i < gNumallpasses; i++ {
		r.mAllpassL[i].mute()
		r.mAllpassR[i].mute()
	}
}

// process mirrors FreeverbImpl::Revmodel::process(float*, long): the input
// is two channel blocks (L samples followed by R samples), the reverb
// REPLACES the buffer contents.
func (r *freeverbRevmodel) process(aSampleData []float32, aNumSamples int64) {
	inputL := aSampleData
	inputR := aSampleData[aNumSamples:]

	if r.mDirty != 0 {
		r.update()
	}
	r.mDirty = 0

	idx := int64(0)
	for aNumSamples > 0 {
		aNumSamples--
		var outL, outR, input float32
		input = (inputL[idx] + inputR[idx]) * r.mGain

		// Accumulate comb filters in parallel
		for i := 0; i < gNumcombs; i++ {
			outL += r.mCombL[i].process(input)
			outR += r.mCombR[i].process(input)
		}

		// Feed through allpasses in series
		for i := 0; i < gNumallpasses; i++ {
			outL = r.mAllpassL[i].process(outL)
			outR = r.mAllpassR[i].process(outR)
		}

		// Calculate output REPLACING anything already there
		inputL[idx] = outL*r.mWet1 + outR*r.mWet2 + inputL[idx]*r.mDry
		inputR[idx] = outR*r.mWet1 + outL*r.mWet2 + inputR[idx]*r.mDry

		// Increment sample pointers, allowing for interleave (if any)
		idx++
	}
}

func (r *freeverbRevmodel) update() {
	// Recalculate internal values after parameter change

	// C++: mWet1 = mWet * (mWidth / 2 + 0.5f); all float32.
	r.mWet1 = r.mWet * (r.mWidth/2 + 0.5)
	r.mWet2 = r.mWet * ((1 - r.mWidth) / 2)

	if r.mMode >= gFreezemode {
		r.mRoomsize1 = 1
		r.mDamp1 = 0
		r.mGain = gMuted
	} else {
		r.mRoomsize1 = r.mRoomsize
		r.mDamp1 = r.mDamp
		r.mGain = gFixedgain
	}

	for i := 0; i < gNumcombs; i++ {
		r.mCombL[i].setfeedback(r.mRoomsize1)
		r.mCombR[i].setfeedback(r.mRoomsize1)
	}

	for i := 0; i < gNumcombs; i++ {
		r.mCombL[i].setdamp(r.mDamp1)
		r.mCombR[i].setdamp(r.mDamp1)
	}
}

func (r *freeverbRevmodel) setroomsize(aValue float32) {
	r.mRoomsize = (aValue * gScaleroom) + gOffsetroom
	r.mDirty = 1
}

func (r *freeverbRevmodel) setdamp(aValue float32) {
	r.mDamp = aValue * gScaledamp
	r.mDirty = 1
}

func (r *freeverbRevmodel) setwet(aValue float32) {
	r.mWet = aValue * gScalewet
	r.mDirty = 1
}

func (r *freeverbRevmodel) setdry(aValue float32) {
	r.mDry = aValue * gScaledry
}

func (r *freeverbRevmodel) setwidth(aValue float32) {
	r.mWidth = aValue
	r.mDirty = 1
}

func (r *freeverbRevmodel) setmode(aValue float32) {
	r.mMode = aValue
	r.mDirty = 1
}

// FreeverbFilter FILTERPARAM mirrors enum FreeverbFilter::FILTERPARAM
// (WET = 0 is the shared constant).
const (
	FREEZE   = 1
	ROOMSIZE = 2
	DAMP     = 3
	WIDTH    = 4
)

// FreeverbFilterInstance mirrors class SoLoud::FreeverbFilterInstance.
type FreeverbFilterInstance struct {
	FilterInstance
	// mParent mirrors FreeverbFilter *mParent.
	mParent *FreeverbFilter
	// mModel mirrors FreeverbImpl::Revmodel *mModel.
	mModel *freeverbRevmodel
}

// NewFreeverbFilterInstance mirrors
// FreeverbFilterInstance::FreeverbFilterInstance(FreeverbFilter *aParent).
func NewFreeverbFilterInstance(aParent *FreeverbFilter) *FreeverbFilterInstance {
	f := &FreeverbFilterInstance{}

	f.mParent = aParent

	f.InitParams(5)

	f.mModel = newFreeverbRevmodel()

	f.mParam[FREEZE] = aParent.mMode
	f.mParam[ROOMSIZE] = aParent.mRoomSize
	f.mParam[DAMP] = aParent.mDamp
	f.mParam[WIDTH] = aParent.mWidth
	f.mParam[WET] = 1

	// C++ overrides the base filter() virtual.
	f.vFilter = f.freeverbFilter
	return f
}

// freeverbFilter mirrors FreeverbFilterInstance::filter. Assigned to vFilter.
// (Named freeverbFilter to avoid clashing with the FilterInstance.Filter
// method promoted through embedding.)
//
// C++: SOLOUD_ASSERT(aChannels == 2) — only stereo is supported. Like the
// other commented SOLOUD_ASSERTs, the assert is not compiled in; a
// non-stereo buffer would panic on the channel-block slice in Revmodel
// process (the C++ release build has UB there instead).
func (f *FreeverbFilterInstance) freeverbFilter(aBuffer []float32, aSamples uint, aChannels uint, aSamplerate float32, aTime float64) {
	if f.mParamChanged != 0 {
		f.mModel.setdamp(f.mParam[DAMP])
		f.mModel.setmode(f.mParam[FREEZE])
		f.mModel.setroomsize(f.mParam[ROOMSIZE])
		f.mModel.setwidth(f.mParam[WIDTH])
		f.mModel.setwet(f.mParam[WET])
		f.mModel.setdry(1 - f.mParam[WET])
		f.mParamChanged = 0
	}
	f.mModel.process(aBuffer, int64(aSamples))
}

// FreeverbFilter mirrors class SoLoud::FreeverbFilter.
type FreeverbFilter struct {
	FilterBase
	// mMode mirrors float mMode.
	mMode float32
	// mRoomSize mirrors float mRoomSize.
	mRoomSize float32
	// mDamp mirrors float mDamp.
	mDamp float32
	// mWidth mirrors float mWidth.
	mWidth float32
}

// NewFreeverbFilter mirrors FreeverbFilter::FreeverbFilter() (which calls
// setParams(0, 0.5, 0.5, 1); the result is discarded in C++).
func NewFreeverbFilter() *FreeverbFilter {
	f := &FreeverbFilter{}
	_ = f.SetParams(0, 0.5, 0.5, 1)
	return f
}

// SetParams mirrors FreeverbFilter::setParams(float aFreeze, float aRoomSize,
// float aDamp, float aWidth).
func (f *FreeverbFilter) SetParams(aFreeze float32, aRoomSize float32, aDamp float32, aWidth float32) Result {
	if aFreeze < 0 || aFreeze > 1 || aRoomSize <= 0 || aDamp < 0 || aWidth <= 0 {
		return INVALID_PARAMETER
	}

	f.mMode = aFreeze
	f.mRoomSize = aRoomSize
	f.mDamp = aDamp
	f.mWidth = aWidth

	return SO_NO_ERROR
}

// GetParamCount mirrors FreeverbFilter::getParamCount.
func (f *FreeverbFilter) GetParamCount() int {
	return 5
}

// GetParamName mirrors FreeverbFilter::getParamName.
func (f *FreeverbFilter) GetParamName(aParamIndex uint) string {
	switch aParamIndex {
	case FREEZE:
		return "Freeze"
	case ROOMSIZE:
		return "Room size"
	case DAMP:
		return "Damp"
	case WIDTH:
		return "Width"
	}
	return "Wet"
}

// GetParamType mirrors FreeverbFilter::getParamType.
func (f *FreeverbFilter) GetParamType(aParamIndex uint) uint {
	if aParamIndex == FREEZE {
		return BOOL_PARAM
	}
	return FLOAT_PARAM
}

// GetParamMax mirrors FreeverbFilter::getParamMax.
func (f *FreeverbFilter) GetParamMax(aParamIndex uint) float32 {
	return 1
}

// GetParamMin mirrors FreeverbFilter::getParamMin.
func (f *FreeverbFilter) GetParamMin(aParamIndex uint) float32 {
	return 0
}

// CreateInstance mirrors FreeverbFilter::createInstance.
func (f *FreeverbFilter) CreateInstance() *FilterInstance {
	inst := NewFreeverbFilterInstance(f)
	return &inst.FilterInstance
}
