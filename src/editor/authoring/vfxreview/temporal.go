// Package vfxreview measures changes in equal-sized VFX preview images.
// Inputs are displayed premultiplied RGBA values, including the background.
package vfxreview

import (
	"context"
	"errors"
	"image"

	"kaijuengine.com/matrix"
)

// Sample describes the transition into Time. For a non-looping sequence the
// first sample has no incoming change and only interior samples have flicker.
type Sample struct {
	Time            float64 `json:"time"`
	Brightness      float64 `json:"brightness"`
	BrightnessDelta float64 `json:"brightnessDelta"`
	Change          float64 `json:"change"`
	Flicker         float64 `json:"flicker"`
}

type Report struct {
	Loop        bool     `json:"loop"`
	Samples     []Sample `json:"samples"`
	MeanChange  float64  `json:"meanChange"`
	MaxChange   float64  `json:"maxChange"`
	WorstTime   float64  `json:"worstTime"`
	MaxFlicker  float64  `json:"maxFlicker"`
	FlickerTime float64  `json:"flickerTime"`
	SeamChange  float64  `json:"seamChange"`
}

func valid(frames []*image.RGBA) bool {
	if len(frames) < 2 || frames[0] == nil || frames[0].Rect.Empty() {
		return false
	}
	for _, f := range frames {
		if f == nil || f.Rect.Size() != frames[0].Rect.Size() {
			return false
		}
	}
	return true
}

// Analyze compares adjacent images. Change is RMS RGBA. Flicker is the
// RMS local excursion outside the interval between the two neighboring
// values of each channel. A monotonic fade scores zero. A fast spark can
// score highly, so use this to find frames to inspect, not to reject art.
func Analyze(ctx context.Context, frames []*image.RGBA, times []float64, loop bool) (Report, error) {
	n := len(frames)
	if !valid(frames) || len(times) != n {
		return Report{}, errors.New("need two or more equal-sized frames with matching times")
	}
	r := Report{Loop: loop, Samples: make([]Sample, n), WorstTime: times[0], FlickerTime: times[0]}
	size := frames[0].Rect.Size()
	pixels := float64(size.X) * float64(size.Y)
	for i, f := range frames {
		if !(times[i] >= 0) || matrix.IsInf(times[i], 0) || i > 0 && times[i] <= times[i-1] {
			return Report{}, errors.New("sample times must be finite, nonnegative and strictly increasing")
		}
		prev, next := frames[(i+n-1)%n], frames[(i+1)%n]
		var light, delta, flash uint64
		for y := range size.Y {
			if err := ctx.Err(); err != nil {
				return Report{}, err
			}
			a, b, c := prev.Pix[y*prev.Stride:], f.Pix[y*f.Stride:], next.Pix[y*next.Stride:]
			for x := 0; x < size.X*4; x += 4 {
				// Rec. 709 coefficients on displayed color, not HDR radiance.
				light += 2126*uint64(b[x]) + 7152*uint64(b[x+1]) + 722*uint64(b[x+2])
				for k := x; k < x+4; k++ {
					d := int(b[k]) - int(a[k])
					delta += uint64(d * d)
					e := int(b[k]) - int(c[k])
					if d*e > 0 {
						flash += uint64(min(d*d, e*e))
					}
				}
			}
		}
		s := &r.Samples[i]
		s.Time, s.Brightness = times[i], float64(light)/(pixels*255*10000)
		if i > 0 || loop {
			s.Change = matrix.Sqrt(float64(delta)/(pixels*4)) / 255
			if s.Change > r.MaxChange {
				r.MaxChange, r.WorstTime = s.Change, s.Time
			}
		}
		if i > 0 {
			s.BrightnessDelta = s.Brightness - r.Samples[i-1].Brightness
			r.MeanChange += s.Change
		}
		if n >= 3 && (loop || i > 0 && i < n-1) {
			s.Flicker = matrix.Sqrt(float64(flash)/(pixels*4)) / 255
			if s.Flicker > r.MaxFlicker {
				r.MaxFlicker, r.FlickerTime = s.Flicker, s.Time
			}
		}
	}
	// Keep ordinary transitions separate so the seam can be compared with them.
	r.MeanChange /= float64(n - 1)
	if loop {
		r.SeamChange = r.Samples[0].Change
		r.Samples[0].BrightnessDelta = r.Samples[0].Brightness - r.Samples[n-1].Brightness
	}
	return r, nil
}

type Comparison struct {
	MaxError        float64 `json:"maxError"`
	MaxMotionError  float64 `json:"maxMotionError"`
	WorstFrame      int     `json:"worstFrame"`
	WorstTransition int     `json:"worstTransition"`
}

// Compare measures both the aligned RGBA error and the difference of
// signed temporal deltas. Use half the delta error to normalize opposite
// black-to-white and white-to-black transitions to one. Indices are 1-based.
func Compare(ctx context.Context, base, candidate []*image.RGBA, loop bool) (Comparison, error) {
	n := len(base)
	if !valid(base) || !valid(candidate) || n != len(candidate) || base[0].Rect.Size() != candidate[0].Rect.Size() {
		return Comparison{}, errors.New("expected matching VFX sequences")
	}
	size := base[0].Rect.Size()
	channels := float64(size.X) * float64(size.Y) * 4
	result := Comparison{WorstFrame: 1, WorstTransition: 2}
	for i, f := range base {
		j := (i + n - 1) % n
		g, p, q := candidate[i], base[j], candidate[j]
		var diff, motion uint64
		for y := range size.Y {
			if err := ctx.Err(); err != nil {
				return Comparison{}, err
			}
			a, b := f.Pix[y*f.Stride:], g.Pix[y*g.Stride:]
			c, d := p.Pix[y*p.Stride:], q.Pix[y*q.Stride:]
			for x := range size.X * 4 {
				e := int(a[x]) - int(b[x])
				change := e - (int(c[x]) - int(d[x]))
				diff += uint64(e * e)
				motion += uint64(change * change)
			}
		}
		if e := matrix.Sqrt(float64(diff)/channels) / 255; e > result.MaxError {
			result.MaxError, result.WorstFrame = e, i+1
		}
		if e := matrix.Sqrt(float64(motion)/channels) / 510; (i > 0 || loop) && e > result.MaxMotionError {
			result.MaxMotionError, result.WorstTransition = e, i+1
		}
	}
	return result, nil
}
