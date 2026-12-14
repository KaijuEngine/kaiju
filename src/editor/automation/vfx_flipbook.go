package automation

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Sample a half-open interval, never duplicating the first pose at the end.
// Blend the tail with pre-roll leading into frame zero in premultiplied RGBA.
// This keeps the phase continuous on wrap without holding the first frame.
func (w *workspace) flipbook(ctx context.Context, a Args, auto bool, capture captureFunc) (mcp.Result, error) {
	var spec struct {
		Start    float64 `json:"start"`
		Duration float64 `json:"duration"`
		Frames   int     `json:"frames"`
		Blend    int     `json:"blend"`
	}
	raw, err := json.Marshal(a["flipbook"])
	if err != nil {
		return mcp.Result{}, err
	}
	if err = json.Unmarshal(raw, &spec, json.RejectUnknownMembers(true)); err != nil {
		return mcp.Result{}, err
	}
	n, b := spec.Frames, spec.Blend
	if a["time"] != nil || a["times"] != nil || a["profileFrames"] != nil || n < 2 || n > 16 || b < 0 || b > n/2 || spec.Duration < float64(n)*vfx.Tick || spec.Start < 0 || spec.Start+spec.Duration > 120 {
		return mcp.Result{}, errors.New("vfx: flipbook needs 2..16 frames, at least one tick per frame, start and duration within 120s, blend up to half the frames, no time(s) or profiling")
	}
	delete(a, "flipbook")
	if a["columns"] == nil {
		columns := int(matrix.Ceil(matrix.Sqrt(float64(n))))
		for n%columns != 0 {
			columns++
		}
		a["columns"] = columns
	}
	layout, err := shotLayout(a, n)
	if err != nil {
		return mcp.Result{}, err
	}
	if n%layout.Columns != 0 || layout.Width%layout.Columns != 0 || layout.Height%layout.Rows() != 0 {
		return mcp.Result{}, errors.New("vfx: flipbook must fill the grid and width and height must divide into equal cells")
	}
	width, height := layout.Width/layout.Columns, layout.Height/layout.Rows()
	step := spec.Duration / float64(n)
	if spec.Start+1e-9 < float64(b)*step {
		return mcp.Result{}, errors.New("vfx: increase start to allow blend frames before the loop")
	}
	times := make([]float64, n)
	for i := range times {
		times[i] = spec.Start + float64(i)*step
	}
	a["times"] = times
	shots := []Args{a}
	if b > 0 {
		pre := maps.Clone(a)
		lead := make([]float64, b)
		for i := range lead {
			lead[i] = max(0, spec.Start-float64(b-i)*step)
		}
		pre["times"] = lead
		cols := min(b, layout.Columns)
		rows := (b + cols - 1) / cols
		pre["columns"], pre["width"], pre["height"] = cols, cols*width, rows*height
		shots = append(shots, pre)
	}
	var bounds Args
	if auto {
		bounds, err = w.frameShots(ctx, shots)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	r, err := capture(ctx, a)
	if err != nil {
		return mcp.Result{}, err
	}
	meta, _ := r.Data.(Args)
	if meta == nil {
		return mcp.Result{}, errors.New("vfx: missing atlas metadata")
	}
	meta["flipbook"] = Args{"columns": layout.Columns, "rows": layout.Rows(), "duration": spec.Duration, "fps": 1 / step, "blend": b, "cellWidth": width, "cellHeight": height}
	if auto {
		meta["bounds"] = bounds
	}
	if b == 0 {
		return r, nil
	}
	tail, err := capture(ctx, shots[1])
	if err != nil {
		return mcp.Result{}, err
	}
	original, err := png.Decode(bytes.NewReader(r.PNG))
	if err != nil {
		return mcp.Result{}, err
	}
	lead, err := png.Decode(bytes.NewReader(tail.PNG))
	if err != nil {
		return mcp.Result{}, err
	}
	// Preserve the decoded PNG's straight alpha on all untouched cells.
	sheet := original.(draw.Image)
	for i := range b {
		j := n - b + i
		mix := func(a, c uint32) uint16 { return uint16(((b-i)*int(a) + (i+1)*int(c) + (b+1)/2) / (b + 1)) }
		for y := range height {
			if err := ctx.Err(); err != nil {
				return mcp.Result{}, err
			}
			for x := range width {
				dx, dy := j%layout.Columns*width+x, j/layout.Columns*height+y
				sx, sy := i%min(layout.Columns, b)*width+x, i/min(layout.Columns, b)*height+y
				r0, g0, b0, a0 := sheet.At(dx, dy).RGBA()
				r1, g1, b1, a1 := lead.At(sx, sy).RGBA()
				sheet.Set(dx, dy, color.RGBA64{R: mix(r0, r1), G: mix(g0, g1), B: mix(b0, b1), A: mix(a0, a1)})
			}
		}
	}
	return encodeSheet(ctx, sheet, meta)
}

func decodeSheet(data []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if r, ok := img.(*image.RGBA); ok {
		return r, nil
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, img.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, nil
}
