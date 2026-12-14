package vfxreview

import (
	"context"
	"image"
	"image/color"
	"testing"
)

func TestTemporal(t *testing.T) {
	ctx := t.Context()
	// Deliberately nonzero cell origins and a stride larger than one frame.
	sheet := image.NewRGBA(image.Rect(0, 0, 24, 20))
	frames := make([]*image.RGBA, 3)
	for i := range frames {
		rect := image.Rect(3, 4, 6, 7).Add(image.Pt(4*i, 4*i))
		for p := range 3 {
			for q := range 3 {
				v := byte(min(255, 128*i))
				sheet.SetRGBA(rect.Min.X+p, rect.Min.Y+q, color.RGBA{v, v, v, v})
			}
		}
		frames[i] = sheet.SubImage(rect).(*image.RGBA)
	}
	times := []float64{0, .5, 1}
	r, err := Analyze(ctx, frames, times, true)
	if err != nil || r.MeanChange != .5 || r.MaxChange != 1 || r.SeamChange != 1 || r.Samples[2].Brightness != 1 || r.Samples[0].BrightnessDelta != -1 {
		t.Fatal(r, err)
	}
	r, err = Analyze(ctx, frames, times, false)
	if err != nil || r.MaxFlicker != 0 || r.SeamChange != 0 || r.WorstTime != .5 {
		t.Fatal(r, err)
	}
	pulse := []*image.RGBA{frames[0], frames[2], frames[0]}
	r, err = Analyze(ctx, pulse, times, false)
	if err != nil || r.MaxFlicker != 1 || r.FlickerTime != .5 {
		t.Fatal(r, err)
	}
	same, err := Compare(ctx, frames, frames, true)
	if err != nil || same.MaxError != 0 || same.MaxMotionError != 0 {
		t.Fatal(same, err)
	}
	c, err := Compare(ctx, pulse, []*image.RGBA{frames[2], frames[0], frames[2]}, false)
	if err != nil || c.MaxError != 1 || c.MaxMotionError != 1 || c.WorstTransition != 2 {
		t.Fatal(c, err)
	}
	if _, err = Analyze(ctx, pulse, []float64{2, 1, 0}, false); err == nil {
		t.Fatal("accepted backward samples")
	}
	if _, err = Compare(ctx, pulse, frames[:2], false); err == nil {
		t.Fatal("accepted mismatched samples")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = Analyze(canceled, frames, times, false); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err = Compare(canceled, frames, pulse, false); err != context.Canceled {
		t.Fatal(err)
	}
}
