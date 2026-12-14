package automation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"

	"kaijuengine.com/editor/authoring/vfxreview"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// GallerySheet uses the same CPU renderer as headless contact sheets. It
// takes no references to the workspace, live player or rendering thread.
// All frames use the same camera, including the optional comparison source.
type GallerySheet struct {
	Image      *image.RGBA
	Report     vfxreview.Report
	Comparison vfxreview.Comparison
	Center     matrix.Vec3
	Span       matrix.Float
}

// GalleryPlayback is copied into background jobs. Bounds and pixels for
// both sides of a comparison must replay the same tick-zero event and orbit.
type GalleryPlayback struct {
	Trigger string
	Moving  bool
}

func RenderGallerySheet(ctx context.Context, data, base []byte, times []float64, yaw matrix.Float, studio string) (GallerySheet, error) {
	return GalleryPlayback{}.RenderSheet(ctx, data, base, times, yaw, studio)
}

func (p GalleryPlayback) RenderSheet(ctx context.Context, data, base []byte, times []float64, yaw matrix.Float, studio string) (GallerySheet, error) {
	var result GallerySheet
	n := len(times)
	const width, height = 192, 108
	opts := Args{"times": times, "width": width * n, "height": height, "columns": n, "yaw": yaw, "pitch": -18, "studio": studio,
		"trigger": p.Trigger, "moving": p.Moving}
	if _, err := VFXSamples(opts, true); err != nil {
		return result, err
	}
	var bounds effectBounds
	sources := [][]byte{data}
	if base != nil && !bytes.Equal(base, data) {
		sources = append(sources, base)
	}
	for _, source := range sources {
		// The GPU preview can still inspect large plans. Avoid reserving a
		// multi-million-particle CPU mirror for an automatic thumbnail.
		plan, err := vfx.Parse(source)
		if err != nil {
			return result, err
		}
		if p.Trigger != "" && !plan.HasTrigger(p.Trigger) {
			return result, fmt.Errorf("%s has no %q trigger. Clear the preview trigger to compare", plan.Name(), p.Trigger)
		}
		if plan.RenderCapacity() > 262144 {
			return result, errors.New("use the viewport for effects above 262144 render slots")
		}
		part, err := sampleBounds(ctx, source, opts, nil)
		if err != nil {
			return result, err
		}
		bounds.include(part)
	}
	if bounds.count > 0 {
		result.Center, result.Span = bounds.framing()
		opts["lookAt"], opts["span"] = result.Center, result.Span
	}
	var candidate []*image.RGBA
	for j, source := range sources {
		r, err := captureVFX(ctx, source, opts)
		if err != nil {
			return result, err
		}
		sheet, err := decodeSheet(r.PNG)
		if err != nil {
			return result, err
		}
		frames := sequenceCells(sheet, n, 1, n)
		if j == 0 {
			result.Image = sheet
			if n == 1 {
				return result, nil
			}
			candidate = frames
			result.Report, err = vfxreview.Analyze(ctx, frames, times, false)
		} else {
			result.Comparison, err = vfxreview.Compare(ctx, frames, candidate, false)
		}
		if err != nil {
			return result, err
		}
	}
	return result, nil
}
