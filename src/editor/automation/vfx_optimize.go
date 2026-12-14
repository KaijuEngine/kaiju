package automation

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/vfxreview"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Search one continuous emission rate in a private draft. Use the same lens,
// seed, motion and control values for every candidate. A small effect should
// not be able to disappear just because most of the frame is empty, so also
// normalize error by the reference signal, per sample.
func optimizeVFX(ctx context.Context, d *authoring.VFXDraft, a Args) (Args, error) {
	if len(d.Data) == 0 {
		return nil, errors.New("vfx: load a draft before optimizing")
	}
	for key, v := range a {
		switch key {
		case "layer", "time", "times", "moving", "trigger", "parameters", "maxError", "maxMotionError", "maxInstances", "yaw", "pitch", "revision":
		default:
			return nil, fmt.Errorf("vfx: unexpected optimization option %q", key)
		}
		if v == nil {
			return nil, fmt.Errorf("vfx: %s cannot be null", key)
		}
	}
	e, err := vfx.Decode(d.Data)
	if err != nil {
		return nil, err
	}
	name, _ := a["layer"].(string)
	layer, ok := e.Layer(name)
	if !ok || layer.Rate <= 0 || layer.Appearance.Shape == "light" || layer.Appearance.Shape == "distortion" {
		return nil, errors.New("vfx: choose a visible layer with continuous emission")
	}
	if layer.Locked {
		return nil, fmt.Errorf("vfx: unlock layer %q before optimizing", name)
	}
	if a["revision"] != nil && a["revision"] != d.Revision() {
		return nil, errors.New("VFX revision changed, refresh the draft")
	}
	maxError, limit := .15, 0
	if v, ok := a["maxError"]; ok {
		if readNumber(v, &maxError) != nil || maxError < 0 || maxError > 1 {
			return nil, errors.New("vfx: maxError must be in [0,1]")
		}
	}
	if v, ok := a["maxInstances"]; ok {
		if readNumber(v, &limit) != nil || limit < 1 {
			return nil, errors.New("vfx: maxInstances must be positive")
		}
	}
	opts := maps.Clone(a)
	delete(opts, "layer")
	opts["transparent"] = true
	layout, err := VFXSamples(opts, true)
	if err != nil {
		return nil, err
	}
	motionLimit := 1.0
	if v, ok := a["maxMotionError"]; ok {
		if !increasingTimes(layout.Times) || readNumber(v, &motionLimit) != nil || motionLimit < 0 || motionLimit > 1 {
			return nil, errors.New("vfx: maxMotionError requires a limit in [0,1] and two or more increasing times")
		}
	}
	const size = 160
	opts["width"], opts["height"] = layout.Columns*size, layout.Rows()*size
	bounds, err := sampleBounds(ctx, d.Data, opts, nil)
	if err != nil {
		return nil, err
	}
	if bounds.count == 0 {
		return nil, errors.New("vfx: no visible particles at the requested times")
	}
	opts["lookAt"], opts["span"] = bounds.framing()
	var reference []*image.RGBA
	var trials []Args
	var selected authoring.VFXDraft
	best, base := 0, 0
	var chosen matrix.Float
	for _, fraction := range []matrix.Float{1, .9, .8, .7, .6, .5, .375, .25} {
		trial := *d
		rate := layer.Rate * fraction
		if fraction != 1 {
			if _, err := trial.Call(ctx, nil, "vfx.patch", Args{"layer": name, "set": Args{"rate": rate}}); err != nil {
				return nil, err
			}
		}
		r, err := captureVFX(ctx, trial.Data, opts)
		if err != nil {
			return nil, err
		}
		img, err := decodeSheet(r.PNG)
		if err != nil {
			return nil, err
		}
		peak := 0
		for _, frame := range r.Data.(Args)["frames"].([]Args) {
			peak = max(peak, frame["renderInstances"].(int))
		}
		cells := sequenceCells(img, layout.Columns, layout.Rows(), len(layout.Times))
		if reference == nil {
			reference = cells
			base = peak
		}
		worst := float64(0)
		for i := range layout.Times {
			worst = max(worst, relativeError(reference[i], cells[i]))
		}
		trialInfo := Args{"rate": rate, "instances": peak, "error": worst}
		accepted := peak > 0 && peak < base && worst <= maxError && (limit == 0 || peak <= limit)
		if increasingTimes(layout.Times) {
			difference, err := vfxreview.Compare(ctx, reference, cells, false)
			if err != nil {
				return nil, err
			}
			trialInfo["motionError"] = difference.MaxMotionError
			accepted = accepted && difference.MaxMotionError <= motionLimit
		}
		trialInfo["accepted"] = accepted
		trials = append(trials, trialInfo)
		if accepted && (selected.Data == nil || peak < best) {
			best, chosen, selected = peak, rate, trial
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if selected.Data != nil {
		*d = selected
	} else {
		chosen = layer.Rate
		best = base
	}
	return Args{"changed": selected.Data != nil, "layer": name, "rate": chosen, "instances": best, "originalInstances": base, "revision": d.Revision(), "trials": trials, "times": layout.Times,
		"measurement": "Peak expanded draw count at sampled ticks and worst relative RGBA error on 160px CPU diagnostics. Verify the selected draft in Vulkan."}, nil
}

func relativeError(a, b *image.RGBA) float64 {
	var diff, signal uint64
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() * 4 {
			v := int(a.Pix[y*a.Stride+x])
			d := v - int(b.Pix[y*b.Stride+x])
			diff += uint64(d * d)
			signal += uint64(v * v)
		}
	}
	return matrix.Sqrt(float64(diff) / float64(max(1, signal)))
}
