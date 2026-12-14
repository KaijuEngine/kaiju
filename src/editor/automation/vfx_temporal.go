package automation

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"maps"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring/vfxreview"
)

func sequenceCells(sheet *image.RGBA, cols, rows, n int) []*image.RGBA {
	w, h := sheet.Rect.Dx()/cols, sheet.Rect.Dy()/rows
	cells := make([]*image.RGBA, n)
	for i := range cells {
		rect := image.Rect(0, 0, w, h).Add(image.Pt(i%cols*w, i/cols*h))
		cells[i] = sheet.SubImage(rect).(*image.RGBA)
	}
	return cells
}

func increasingTimes(times []float64) bool {
	if len(times) < 2 {
		return false
	}
	for i := 1; i < len(times); i++ {
		if times[i] <= times[i-1] {
			return false
		}
	}
	return true
}

// Analyze decoded pixels after compositing, scaling, and any atlas crossfade.
// Do not substitute a CPU replay for a live editor's captured Vulkan image.
func (w *workspace) temporalCapture(ctx context.Context, a Args, auto bool, capture captureFunc) (mcp.Result, error) {
	opts, ok := a["temporal"].(Args)
	if !ok || a["shots"] != nil || a["gpuBudgetMs"] != nil || a["maxError"] != nil {
		return mcp.Result{}, errors.New("vfx: temporal requires an options table and times or flipbook, without shots or GPU selection")
	}
	delete(a, "temporal")
	_, atlas := a["flipbook"]
	loop := atlas
	var compare string
	for k, v := range opts {
		switch k {
		case "loop":
			if loop, ok = v.(bool); !ok {
				return mcp.Result{}, errors.New("vfx: temporal.loop must be boolean")
			}
		case "compare":
			if compare, ok = v.(string); !ok || compare == "" || atlas {
				return mcp.Result{}, errors.New("vfx: temporal.compare needs a named variation and times")
			}
		default:
			return mcp.Result{}, fmt.Errorf("vfx: unknown temporal option %q", k)
		}
	}
	requests := []Args{a}
	var bounds Args
	if !atlas {
		layout, err := VFXSamples(a, true)
		if err != nil {
			return mcp.Result{}, err
		}
		if !increasingTimes(layout.Times) {
			return mcp.Result{}, errors.New("vfx: temporal requires at least two increasing times on distinct 60 Hz ticks")
		}
		if compare != "" {
			// Stack two sequences and retain a one-to-one frame/cell mapping.
			// Prefer the ordinary grid, widening to the next complete row
			// layout for counts such as 3 or 5 when columns were omitted.
			if a["columns"] == nil {
				for layout.Columns < len(layout.Times) &&
					(len(layout.Times)%layout.Columns != 0 || layout.Height%(2*layout.Rows()) != 0) {
					layout.Columns++
				}
				a["columns"] = layout.Columns
			}
			if len(layout.Times)%layout.Columns != 0 || layout.Height%(2*layout.Rows()) != 0 {
				return mcp.Result{}, errors.New("vfx: temporal comparison needs columns dividing sample count and height divisible by total rows")
			}
			a["height"] = layout.Height / 2
			candidate := maps.Clone(a)
			candidate["variation"] = compare
			delete(candidate, "id")
			delete(candidate, "path")
			if _, err := w.fx.variant(candidate); err != nil {
				return mcp.Result{}, err
			}
			requests = append(requests, candidate)
		}
		if auto {
			bounds, err = w.frameShots(ctx, requests)
			if err != nil {
				return mcp.Result{}, err
			}
		}
	}
	var meta Args
	var original []*image.RGBA
	var sheet *image.RGBA
	for i, req := range requests {
		var result mcp.Result
		var err error
		if atlas {
			result, err = w.flipbook(ctx, req, auto, capture)
		} else {
			result, err = capture(ctx, req)
		}
		if err != nil {
			return mcp.Result{}, err
		}
		details, _ := result.Data.(Args)
		frames, _ := details["frames"].([]Args)
		cols, _ := details["columns"].(int)
		rows, _ := details["rows"].(int)
		img, err := decodeSheet(result.PNG)
		if err != nil {
			return mcp.Result{}, err
		}
		if cols < 1 || rows < 1 || cols > img.Rect.Dx() || rows > img.Rect.Dy() || len(frames) > cols*rows {
			return mcp.Result{}, errors.New("vfx: invalid temporal sheet layout")
		}
		times := make([]float64, len(frames))
		for j, f := range frames {
			if times[j], ok = f["time"].(float64); !ok {
				return mcp.Result{}, errors.New("vfx: missing sample time")
			}
		}
		cells := sequenceCells(img, cols, rows, len(frames))
		report, err := vfxreview.Analyze(ctx, cells, times, loop)
		if err != nil {
			return mcp.Result{}, err
		}
		if i == 0 {
			meta = details
			meta["temporal"] = report
			if bounds != nil {
				meta["bounds"] = bounds
			}
			if compare == "" {
				return result, nil
			}
			original = cells
			sheet = image.NewRGBA(image.Rect(0, 0, img.Rect.Dx(), 2*img.Rect.Dy()))
			draw.Draw(sheet, img.Rect, img, img.Rect.Min, draw.Src)
			meta["height"], meta["rows"] = sheet.Rect.Dy(), 2*rows
		} else {
			delta, err := vfxreview.Compare(ctx, original, cells, loop)
			if err != nil {
				return mcp.Result{}, err
			}
			draw.Draw(sheet, img.Rect.Add(image.Pt(0, img.Rect.Dy())), img, img.Rect.Min, draw.Src)
			meta["frames"] = append(meta["frames"].([]Args), frames...)
			meta["comparison"] = Args{"variation": compare, "temporal": report, "difference": delta}
		}
	}
	return encodeSheet(ctx, sheet, meta)
}
