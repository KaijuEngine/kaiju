package soloud

// This file corresponds to include/soloud_fader.h +
// src/core/soloud_fader.cpp (SoLoud 20200207).
//
// Numerical parity notes: mFrom/mTo/mDelta/mCurrent are float32 and
// mTime/mStartTime/mEndTime are float64 (C++ typedef time = double).
// Expressions mirror the C++ promotion rules exactly, including the
// explicit float casts, so fade curves are bit-identical to the scalar
// reference build.

import "math"

// Fader mirrors class SoLoud::Fader: helper class to process faders.
type Fader struct {
	// mCurrent is the current value. Used in case time rolls over.
	mCurrent float32
	// mFrom is the value to fade from.
	mFrom float32
	// mTo is the value to fade to.
	mTo float32
	// mDelta is the delta between from and to.
	mDelta float32
	// mTime is the total time to fade.
	mTime float64
	// mStartTime is the time fading started.
	mStartTime float64
	// mEndTime is the time fading will end (in LFO mode: the angular
	// frequency 2*PI/time, as in the C++ code).
	mEndTime float64
	// mActive flag; 0 means disabled, 1 is active, 2 is LFO,
	// -1 means was active, but stopped.
	mActive int
}

// NewFader mirrors Fader::Fader().
func NewFader() *Fader {
	f := &Fader{}
	f.mCurrent = 0
	f.mFrom = 0
	f.mTo = 0
	f.mDelta = 0
	f.mTime = 0
	f.mStartTime = 0
	f.mEndTime = 0
	f.mActive = 0
	return f
}

// Set mirrors Fader::set(): set up fader.
func (f *Fader) Set(aFrom float32, aTo float32, aTime float64, aStartTime float64) {
	f.mCurrent = f.mFrom // keep current position for the rollover path
	f.mFrom = aFrom
	f.mTo = aTo
	f.mTime = aTime
	f.mStartTime = aStartTime
	f.mDelta = aTo - aFrom
	f.mEndTime = f.mStartTime + f.mTime
	f.mActive = 1
}

// SetLFO mirrors Fader::setLFO(): set up LFO.
func (f *Fader) SetLFO(aFrom float32, aTo float32, aTime float64, aStartTime float64) {
	f.mActive = 2
	f.mCurrent = 0
	f.mFrom = aFrom
	f.mTo = aTo
	f.mTime = aTime
	f.mDelta = (aTo - aFrom) / 2
	if f.mDelta < 0 {
		f.mDelta = -f.mDelta
	}
	f.mStartTime = aStartTime
	// C++: mEndTime = (float)M_PI * 2 / mTime — the cast happens before the
	// multiply; the float result is then promoted for the division.
	f.mEndTime = float64(float32(M_PI)*2) / aTime
}

// Get mirrors Fader::get(float): get the current fading value.
func (f *Fader) Get(aCurrentTime float64) float32 {
	if f.mActive == 2 {
		// LFO mode
		if f.mStartTime > aCurrentTime {
			// Time rolled over.
			f.mStartTime = aCurrentTime
		}
		t := aCurrentTime - f.mStartTime
		// C++: (float)(sin(t * mEndTime) * mDelta + (mFrom + mDelta));
		// (mFrom + mDelta) is a float addition before the promotion.
		return float32(math.Sin(t*f.mEndTime)*float64(f.mDelta) + float64(f.mFrom+f.mDelta))
	}
	if f.mStartTime > aCurrentTime {
		// Time rolled over.
		// Figure out where we were..
		p := (f.mCurrent - f.mFrom) / f.mDelta // 0..1
		f.mFrom = f.mCurrent
		f.mStartTime = aCurrentTime
		f.mTime = f.mTime * (1 - float64(p)) // time left
		f.mDelta = f.mTo - f.mFrom
		f.mEndTime = f.mStartTime + f.mTime
	}
	if aCurrentTime > f.mEndTime {
		f.mActive = -1
		return f.mTo
	}
	// C++: mCurrent = (float)(mFrom + mDelta * ((aCurrentTime - mStartTime) / mTime));
	// mFrom + (mDelta * x) is computed in double, then cast to float.
	f.mCurrent = float32(float64(f.mFrom) + float64(f.mDelta)*((aCurrentTime-f.mStartTime)/f.mTime))
	return f.mCurrent
}
