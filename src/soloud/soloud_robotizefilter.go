package soloud

// This file corresponds to src/filter/soloud_robotizefilter.cpp +
// include/soloud_robotizefilter.h (SoLoud 20200207).

// RobotizeFilter FILTERATTRIBUTE mirrors enum RobotizeFilter::FILTERATTRIBUTE.
// FREQ collides with FlangerFilter::FILTERPARAMS' FREQ, so it carries a
// ROBOTIZE_ prefix. WET = 0 is the shared constant.
const (
	ROBOTIZE_FREQ = 1
	WAVE          = 2
)

// RobotizeFilterInstance mirrors class SoLoud::RobotizeFilterInstance.
type RobotizeFilterInstance struct {
	FilterInstance
	// mParent mirrors RobotizeFilter *mParent.
	mParent *RobotizeFilter
}

// NewRobotizeFilterInstance mirrors
// RobotizeFilterInstance::RobotizeFilterInstance(RobotizeFilter *aParent).
func NewRobotizeFilterInstance(aParent *RobotizeFilter) *RobotizeFilterInstance {
	r := &RobotizeFilterInstance{}
	r.mParent = aParent
	r.InitParams(3)
	r.mParam[ROBOTIZE_FREQ] = aParent.mFreq
	r.mParam[WAVE] = float32(aParent.mWave)

	r.vFilterChannel = r.filterChannel
	return r
}

// filterChannel mirrors RobotizeFilterInstance::filterChannel. Note that the
// C++ does NOT call updateParams() here — a fader on the robotize parameters
// never ticks; kept 1:1.
func (r *RobotizeFilterInstance) filterChannel(aBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
	var i uint
	period := int(aSamplerate / r.mParam[ROBOTIZE_FREQ])
	start := int(aTime*float64(aSamplerate)) % period
	for i = 0; i < aSamples; i++ {
		s := aBuffer[i]
		// C++: float wpos = ((start + i) % period) / (float)period; the
		// modulo is integer math, the division float32.
		wpos := float32((start+int(i))%period) / float32(period)
		s *= GenerateWaveform(int(r.mParam[WAVE]), wpos) + 0.5
		aBuffer[i] += (s - aBuffer[i]) * r.mParam[WET]
	}
}

// RobotizeFilter mirrors class SoLoud::RobotizeFilter.
type RobotizeFilter struct {
	FilterBase
	// mFreq mirrors float mFreq.
	mFreq float32
	// mWave mirrors int mWave.
	mWave int
}

// NewRobotizeFilter mirrors RobotizeFilter::RobotizeFilter().
func NewRobotizeFilter() *RobotizeFilter {
	r := &RobotizeFilter{}
	r.mFreq = 30
	r.mWave = 0
	return r
}

// SetParams mirrors RobotizeFilter::setParams(float aFreq, int aWaveform).
// Note the C++ returns void — no validation, unlike the other filters.
func (r *RobotizeFilter) SetParams(aFreq float32, aWaveform int) {
	r.mFreq = aFreq
	r.mWave = aWaveform
}

// GetParamCount mirrors RobotizeFilter::getParamCount.
func (r *RobotizeFilter) GetParamCount() int {
	return 3
}

// GetParamName mirrors RobotizeFilter::getParamName. The C++ returns NULL for
// aParamIndex > 2; the Go mapping for NULL is "".
func (r *RobotizeFilter) GetParamName(aParamIndex uint) string {
	if aParamIndex > 2 {
		return ""
	}
	names := [3]string{
		"Wet",
		"Frequency",
		"Waveform",
	}
	return names[aParamIndex]
}

// GetParamType mirrors RobotizeFilter::getParamType.
func (r *RobotizeFilter) GetParamType(aParamIndex uint) uint {
	if aParamIndex == WAVE {
		return INT_PARAM
	}
	return FLOAT_PARAM
}

// GetParamMax mirrors RobotizeFilter::getParamMax.
func (r *RobotizeFilter) GetParamMax(aParamIndex uint) float32 {
	if aParamIndex == WAVE {
		return 6
	}
	if aParamIndex == ROBOTIZE_FREQ {
		return 100
	}
	return 1
}

// GetParamMin mirrors RobotizeFilter::getParamMin.
func (r *RobotizeFilter) GetParamMin(aParamIndex uint) float32 {
	if aParamIndex == ROBOTIZE_FREQ {
		return 0.1
	}
	return 0
}

// CreateInstance mirrors RobotizeFilter::createInstance.
func (r *RobotizeFilter) CreateInstance() *FilterInstance {
	inst := NewRobotizeFilterInstance(r)
	return &inst.FilterInstance
}
